// Copyright 2025 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package keys

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"

	"cloudeng.io/text/textutil"
	"gopkg.in/yaml.v3"
)

// KeySpec represents the id of a key and the user associated with the key, if any.
// It is used as a key in the InMemoryKeyStore.
type KeySpec struct {
	User string `yaml:"user" json:"user"`
	ID   string `yaml:"key_id" json:"key_id"`
}

func (ko KeySpec) String() string {
	if ko.User != "" {
		return ko.ID + "[" + ko.User + "]"
	}
	return ko.ID
}

// KeySpecValue represents a string value that can be parsed into a KeySpec.
// Its format is: "id" or "id[user]".
type KeySpecValue string

// ParseKeySpecValue parses a string value into a KeySpec. The expected format is either "id" or "id[user]".
func ParseKeySpecValue(s string) KeySpec {
	if openBracket := strings.Index(s, "["); openBracket >= 0 {
		if closeBracket := strings.LastIndex(s, "]"); closeBracket > openBracket {
			return KeySpec{
				User: s[openBracket+1 : closeBracket],
				ID:   s[:openBracket],
			}
		}
	}
	return KeySpec{ID: s}
}

// Token represents an API token. It is intended for temporary use
// with the Clear() method being called to zero the token value when
// it is no longer needed, typically using a defer statement.
// It consists of an ID and a token value with the ID purely for
// identification purposes.
type Token struct {
	KeySpec
	token []byte
}

// Value returns the value of the token.
func (t Token) Value() []byte {
	return t.token
}

// Clear zeros the token value.
func (t Token) Clear() {
	clear(t.token)
}

func (t Token) String() string {
	return t.KeySpec.String() + ":****"
}

// Format implements fmt.Formatter so that all verbs, including %s, %x, %v,
// %+v and %#v, print the redacted representation of t. Width and flags are
// ignored.
func (t Token) Format(f fmt.State, _ rune) {
	formatRedacted(f, t.String())
}

// LogValue implements slog.LogValuer to log the redacted representation
// of t.
func (t Token) LogValue() slog.Value {
	return slog.StringValue(t.String())
}

const DefaultRedactionLimit = 6

// LastN returns a string representation of the token value with all but the
// last N characters redacted, N is capped at DefaultRedactionLimit.
// If the token value is shorter than N characters then the entire value is redacted.
func (t Token) LastN(keep int) string {
	keep = min(keep, DefaultRedactionLimit)
	return string(RedactBytesTail(t.token, keep))
}

// FirstN returns a string representation of the token value with all but the
// first N characters redacted, N is capped at DefaultRedactionLimit.
// If the token value is shorter than N characters then the entire value is redacted.
func (t Token) FirstN(keep int) string {
	keep = min(keep, DefaultRedactionLimit)
	return RedactStringHead(string(t.token), keep)
}

// NewToken creates a new Token instance, cloning the provided value
// and zeroing the input slice.
func NewToken(user, id string, value []byte) Token {
	t := Token{KeySpec: KeySpec{User: user, ID: id}, token: slices.Clone(value)}
	for i := range value {
		value[i] = 0
	}
	return t
}

// Info represents a specific key and associated information and is intended
// to be reused and referred to by it's ID.
// It can be parsed from json or yaml representations with the following fields:
//   - user: optional user associated with the key
//   - key_id: the identifier for the key
//   - token: the token value
//   - extra: optional extra information as a json or yaml object
//
// In addition, extra information can be set directly using WithExtra and
// retrieved using UnmarshalExtra. If WithExtra is called and the KeyInfo
// instance has already been unmarshaled from json or yaml then the
// extra information from unmarshaling will be deleted and the new extra
// information will be stored in its place.
//
// An Info instance can be created/populated using NewInfo or by unmarshaling
// from json or yaml.
type Info struct {
	User      string
	ID        string
	token     []byte
	extraJSON jsontext.Value
	extraYAML yaml.Node
	extraAny  any
}

// NewInfo creates a new Info instance with the specified user, id, token.
// The token slice is cloned and the input slice is zeroed. Extra information
// can be set using WithExtra and accessed using UnmarshalExtra.
func NewInfo(user, id string, token []byte) Info {
	i := Info{
		User:  user,
		ID:    id,
		token: slices.Clone(token),
	}
	for i := range token {
		token[i] = 0
	}
	return i
}

// WithExtra sets the extra information for the key. Extra information can
// be accessed using UnmarshalExtra or GetExtra. WithExtra is intended to be
// used to associate extra information that is not obtained via unmarshaling
// from json or yaml.
func (k *Info) WithExtra(v any) {
	k.extraAny = v
	k.extraJSON = nil
	k.extraYAML = yaml.Node{}
}

type keyInfo struct {
	User      string         `yaml:"user" json:"user"`
	ID        string         `yaml:"key_id" json:"key_id"`
	Token     string         `yaml:"token" json:"token"`
	ExtraJSON jsontext.Value `yaml:"-" json:"extra,omitempty"`
	ExtraYAML yaml.Node      `yaml:"extra,omitempty" json:"-"`
}

// String returns a string representation of the KeyInfo with the Token
// and Extra fields redacted.
func (k Info) String() string {
	return k.ID + "[" + k.User + "]"
}

// Format implements fmt.Formatter so that all verbs, including %s, %x, %v,
// %+v and %#v, print the redacted representation of k. Width and flags are
// ignored.
func (k Info) Format(f fmt.State, _ rune) {
	formatRedacted(f, k.String())
}

// LogValue implements slog.LogValuer to log the redacted representation
// of k. Without it, slog's JSON handler would log the token via MarshalJSON.
func (k Info) LogValue() slog.Value {
	return slog.StringValue(k.String())
}

func (k Info) Token() Token {
	return Token{KeySpec: KeySpec{User: k.User, ID: k.ID}, token: slices.Clone(k.token)}
}

func (k Info) KeySpec() KeySpec {
	return KeySpec{User: k.User, ID: k.ID}
}

func (k Info) extraFromJSON(v any) error {
	if err := json.Unmarshal(k.extraJSON, v); err != nil {
		return fmt.Errorf("failed to unmarshal extra json for key_id: %v: %w", k.ID, err)
	}
	return nil
}

func (k Info) extraFromYAML(v any) error {
	if err := k.extraYAML.Decode(v); err != nil {
		return fmt.Errorf("failed to unmarshal extra yaml for key_id: %v: %w", k.ID, err)
	}
	return nil
}

// UnmarshalJSON implements the json.Unmarshaler interface and
// calls textutil.TrimUnicodeQuotes on the ID, User, and Token fields.
func (k *Info) UnmarshalJSON(data []byte) error {
	var kv keyInfo
	if err := json.Unmarshal(data, &kv); err != nil {
		return err
	}
	k.User = textutil.TrimUnicodeQuotes(kv.User)
	k.ID = textutil.TrimUnicodeQuotes(kv.ID)
	k.token = []byte(textutil.TrimUnicodeQuotes(kv.Token))
	k.extraJSON = kv.ExtraJSON
	return nil
}

// UnmarshalYAML implements the yaml.Unmarshaler interface and
// calls textutil.TrimUnicodeQuotes on the ID, User, and Token fields.
func (k *Info) UnmarshalYAML(node *yaml.Node) error {
	var kv keyInfo
	if err := node.Decode(&kv); err != nil {
		return err
	}
	k.User = textutil.TrimUnicodeQuotes(kv.User)
	k.ID = textutil.TrimUnicodeQuotes(kv.ID)
	k.token = []byte(textutil.TrimUnicodeQuotes(kv.Token))
	k.extraYAML = kv.ExtraYAML
	return nil
}

func (k Info) MarshalJSON() ([]byte, error) {
	kv := keyInfo{
		User:  k.User,
		ID:    k.ID,
		Token: string(k.token),
	}
	var err error
	switch {
	case k.extraAny != nil:
		kv.ExtraJSON, err = json.Marshal(k.extraAny)
		if err != nil {
			return nil, err
		}
	case k.extraJSON != nil:
		kv.ExtraJSON = k.extraJSON
	case k.extraYAML.Kind != 0:
		var ka any
		if err := k.extraYAML.Decode(&ka); err != nil {
			return nil, err
		}
		kv.ExtraJSON, err = json.Marshal(ka)
		if err != nil {
			return nil, err
		}
	}
	return json.Marshal(kv)
}

type keyInfoYAMLAny struct {
	User  string `yaml:"user"`
	ID    string `yaml:"key_id"`
	Token string `yaml:"token"`
	Extra any    `yaml:"extra,omitempty"`
}

func (k Info) MarshalYAML() (any, error) {
	kv := keyInfoYAMLAny{
		User:  k.User,
		ID:    k.ID,
		Token: string(k.token),
	}
	switch {
	case k.extraAny != nil:
		kv.Extra = k.extraAny
	case k.extraJSON != nil:
		if err := json.Unmarshal(k.extraJSON, &kv.Extra); err != nil {
			return nil, err
		}
	case k.extraYAML.Kind != 0:
		// ExtraYAML to be a yaml.Node and not any, otherwise the
		// yaml package will panic.
		return keyInfo{
			User:      k.User,
			ID:        k.ID,
			Token:     string(k.token),
			ExtraYAML: k.extraYAML,
		}, nil
	}
	return kv, nil
}

func copyInfo(src keyInfo) Info {
	return Info{
		User:      textutil.TrimUnicodeQuotes(src.User),
		ID:        textutil.TrimUnicodeQuotes(src.ID),
		token:     []byte(textutil.TrimUnicodeQuotes(src.Token)),
		extraJSON: src.ExtraJSON,
		extraYAML: src.ExtraYAML,
	}
}

func (k Info) handleExtra(v any) error {
	if k.extraAny == nil {
		return fmt.Errorf("UnmarshalExtra: no extra unmarshalled information for key_id: %v", k.ID)
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer {
		return fmt.Errorf("UnmarshalExtra: value must be a pointer, but got %T for key_id: %v", v, k.ID)
	}
	et := reflect.TypeOf(k.extraAny)
	if et.AssignableTo(rv.Elem().Type()) {
		rv.Elem().Set(reflect.ValueOf(k.extraAny))
		return nil
	}
	return fmt.Errorf("UnmarshalExtra: extra information of type %v is not assignable to argument of type %v for key_id: %v", et, rv.Elem().Type(), k.ID)
}

// UnmarshalExtra unmarshals the extra json, yaml, or explicitly stored extra
// information into the provided value. It does not modify the stored extra
// information. If the extra information is stored as a json.RawMessage then it
// will be unmarshaled into the provided value. If the extra information is
// stored as a yaml.Node then it will be decoded into the provided value. If the
// extra information was provided using WithExtra then it will be assigned to
// the supplied value v, provided that v is a pointer to a type to which the
// extra information is assignable.
func (k Info) UnmarshalExtra(v any) error {
	if k.extraJSON == nil && k.extraYAML.Kind == 0 {
		return k.handleExtra(v)
	}
	if k.extraJSON != nil {
		return k.extraFromJSON(v)
	}
	return k.extraFromYAML(v)
}

// GetExtra returns the extra information for the key.
func (k Info) GetExtra() any {
	return k.extraAny
}

// CloneNoToken returns a copy of the key info without the token. This is
// generally useful for extracting metadata without exposing the sensitive token.
func (k Info) CloneNoToken() Info {
	return Info{
		User:      k.User,
		ID:        k.ID,
		extraJSON: slices.Clone(k.extraJSON),
		extraYAML: k.extraYAML,
		extraAny:  k.extraAny,
	}
}
