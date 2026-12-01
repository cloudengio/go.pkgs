// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdjson

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"cloudeng.io/cmdutil/envfile"
	"cloudeng.io/file"
	"cloudeng.io/file/localfs"
)

// Option configures a Parser.
type Option func(*parserOptions)

// WithStrictFields causes Parse and ParseFiles to report an error for any JSON
// field that does not map to a struct field.
func WithStrictFields(strict bool) Option {
	return func(opts *parserOptions) {
		opts.strict = strict
	}
}

// WithExpandMapping expands ${VAR} and $VAR references in the spec using fn
// before parsing. Multiple calls are chained in order.
func WithExpandMapping(fn func(string) string) Option {
	return func(opts *parserOptions) {
		if fn != nil {
			opts.expandMappings = append(opts.expandMappings, fn)
		}
	}
}

// WithUnresolvedEmpty causes a reference expanded using WithExpandMapping that
// returns an empty string to be replaced by "", rather than left as ${NAME}.
func WithUnresolvedEmpty() Option {
	return func(opts *parserOptions) {
		opts.unresolvedEmpty = true
	}
}

// WithFS sets the file system used by ParseFiles. Defaults to the local OS
// file system rooted at the current working directory.
func WithFS(fs file.ReadFileFS) Option {
	return func(opts *parserOptions) {
		opts.fs = fs
	}
}

// ExpandMappingFromEnvFiles reads the named .env files via cmdutil/envfile and
// returns a mapping function suitable for WithExpandMapping.
func ExpandMappingFromEnvFiles(filenames ...string) (func(string) string, error) {
	vars := envfile.NewVariables(nil)
	for _, f := range filenames {
		if err := vars.MergeFile(f); err != nil {
			return nil, fmt.Errorf("read env file %s: %w", f, err)
		}
	}
	return vars.Mapping, nil
}

type parserOptions struct {
	strict          bool
	fs              file.ReadFileFS
	expandMappings  []func(string) string
	expandEnv       func(string) string
	unresolvedEmpty bool
}

// Parser parses JSON configurations into a destination struct, optionally
// expanding variable references. Create one with NewParser.
type Parser struct {
	parserOptions
}

// NewParser returns a Parser configured with the supplied options.
func NewParser(opts ...Option) *Parser {
	p := &Parser{}
	for _, opt := range opts {
		opt(&p.parserOptions)
	}
	if p.fs == nil {
		p.fs = localfs.New()
	}
	if len(p.expandMappings) > 0 {
		p.expandEnv = envfile.ChainMapping(p.expandMappings...)
	}
	return p
}

func (p *Parser) expand(spec []byte) []byte {
	if p.expandEnv == nil {
		return spec
	}
	return expandJSON(spec, p.expandEnv, p.unresolvedEmpty)
}

func expandJSON(spec []byte, mapping func(string) string, unresolvedEmpty bool) []byte {
	plainMap := func(name string) string {
		if rs := mapping(name); len(rs) > 0 {
			return rs
		}
		if unresolvedEmpty {
			return ""
		}
		return "${" + name + "}"
	}
	stringMap := func(name string) string {
		if rs := mapping(name); len(rs) > 0 {
			return escapeJSONStringContent(rs)
		}
		if unresolvedEmpty {
			return ""
		}
		return escapeJSONStringContent("${" + name + "}")
	}

	var out bytes.Buffer
	out.Grow(len(spec))
	i := 0
	for i < len(spec) {
		// Outside a JSON string literal: scan up to the next '"'.
		start := i
		for i < len(spec) && spec[i] != '"' {
			i++
		}
		if i > start {
			out.WriteString(os.Expand(string(spec[start:i]), plainMap))
		}
		if i >= len(spec) {
			break
		}
		// Inside a JSON string literal starting at spec[i] == '"'.
		out.WriteByte('"')
		i++ // skip opening '"'
		i = expandJSONStringBody(&out, spec, i, stringMap)
		if i < len(spec) && spec[i] == '"' {
			out.WriteByte('"')
			i++ // skip closing '"'
		}
	}
	return out.Bytes()
}

func expandJSONStringBody(out *bytes.Buffer, spec []byte, i int, stringMap func(string) string) int {
	segStart := i
	for i < len(spec) && spec[i] != '"' {
		if spec[i] == '\\' && i+1 < len(spec) {
			if i > segStart {
				out.WriteString(os.Expand(string(spec[segStart:i]), stringMap))
			}
			out.WriteByte(spec[i])
			out.WriteByte(spec[i+1])
			i += 2
			segStart = i
			continue
		}
		i++
	}
	if i > segStart {
		out.WriteString(os.Expand(string(spec[segStart:i]), stringMap))
	}
	return i
}

func escapeJSONStringContent(s string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	// enc.Encode appends `"` + content + `"\n`.
	b := buf.Bytes()
	return string(b[1 : len(b)-2])
}

func (p *Parser) decode(spec []byte, cfg any) error {
	dec := json.NewDecoder(bytes.NewReader(p.expand(spec)))
	if p.strict {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(cfg); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("unexpected trailing data after JSON config")
	}
	return nil
}

// Parse decodes each JSON spec into cfg in order.
func (p *Parser) Parse(cfg any, specs ...[]byte) error {
	if len(specs) == 0 {
		return fmt.Errorf("no config specs provided")
	}
	for _, spec := range specs {
		if err := p.decode(spec, cfg); err != nil {
			return err
		}
	}
	return nil
}

// ParseFiles reads and decodes each named JSON file into cfg in order.
func (p *Parser) ParseFiles(ctx context.Context, cfg any, filenames ...string) error {
	if len(filenames) == 0 {
		return fmt.Errorf("no config files specified")
	}
	for _, filename := range filenames {
		if len(filename) == 0 {
			return fmt.Errorf("one of the filenames in %v is empty", filenames)
		}
		spec, err := p.fs.ReadFileCtx(ctx, filename)
		if err != nil {
			return fmt.Errorf("read %s: %w", filename, err)
		}
		if err := p.decode(spec, cfg); err != nil {
			return fmt.Errorf("%s: %w", filename, err)
		}
	}
	return nil
}
