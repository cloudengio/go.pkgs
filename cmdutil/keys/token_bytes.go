// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package keys

import (
	"encoding/json/jsontext"
	"fmt"
	"io"
	"log/slog"
	"slices"

	"gopkg.in/yaml.v3"
)

// TokenBytes is a secret value, such as a password, client secret or API
// token, held as a byte slice so that it can be zeroed by calling Clear once
// it is no longer needed, typically using a defer statement. Unlike Token it
// carries no identifying information and is intended for use as a field in
// configuration or credential types that are unmarshaled from JSON or YAML.
//
// The fmt and log/slog representations of a TokenBytes are redacted; use
// the slice itself to access the secret. TokenBytes is marshaled to and
// unmarshaled from JSON and YAML as a string.
type TokenBytes []byte

// NewTokenBytes returns a TokenBytes holding a copy of value and zeroes
// value.
func NewTokenBytes(value []byte) TokenBytes {
	t := TokenBytes(slices.Clone(value))
	clear(value)
	return t
}

// Clear zeros the token value.
func (t TokenBytes) Clear() {
	clear(t)
}

// String returns a redacted representation of t: the empty string if t
// is empty, "****" otherwise.
func (t TokenBytes) String() string {
	if len(t) == 0 {
		return ""
	}
	return "****"
}

// Format implements fmt.Formatter so that all verbs, including %s, %x, %v
// and %#v, print the redacted representation of t. Width and flags are
// ignored.
func (t TokenBytes) Format(f fmt.State, _ rune) {
	formatRedacted(f, t.String())
}

// formatRedacted writes the redacted representation s for every fmt verb.
func formatRedacted(f fmt.State, s string) {
	_, _ = io.WriteString(f, s)
}

// LogValue implements slog.LogValuer to log the redacted representation
// of t.
func (t TokenBytes) LogValue() slog.Value {
	return slog.StringValue(t.String())
}

// MarshalJSON encodes t as a JSON string.
func (t TokenBytes) MarshalJSON() ([]byte, error) {
	return jsontext.AppendQuote(nil, t)
}

// UnmarshalJSON decodes a JSON string, or null, into t.
func (t *TokenBytes) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*t = nil
		return nil
	}
	v, err := jsontext.AppendUnquote(nil, data)
	if err != nil {
		return fmt.Errorf("token must be a JSON string: %w", err)
	}
	*t = v
	return nil
}

// MarshalYAML encodes t as a YAML string.
func (t TokenBytes) MarshalYAML() (any, error) {
	return string(t), nil
}

// UnmarshalYAML decodes a YAML scalar into t.
func (t *TokenBytes) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.ScalarNode {
		return fmt.Errorf("line %d: token must be a YAML scalar", node.Line)
	}
	if node.Tag == "!!null" {
		*t = nil
		return nil
	}
	*t = TokenBytes(node.Value)
	return nil
}
