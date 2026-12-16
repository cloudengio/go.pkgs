// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

// Package permissions provides a configurable, extensible permissions framework
// for matching command-line actions, filtering environments, and evaluating
// system-interaction permissions against one or more cmdutil/registry instances.
package permissions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"cloudeng.io/cmdutil/cmdjson"
	"cloudeng.io/cmdutil/cmdyaml"
	"gopkg.in/yaml.v3"
)

// AllActions is the name that, in Config.ApplyPermissions, refers to every
// allow action. It cannot be used as an action name.
const AllActions = "all"

// Config defines named permission sets and allow/deny action rules.
// ApplyPermissions maps the name of a permission set in Permissions to the
// names of the allow actions, or AllActions, that gain use(name) before their
// own Permissions, so that an action can refine a shared base such as env_new().
// Sets are applied in sorted name order.
//
// Variables names values that are substituted for $name and ${name} in the
// matches, permissions and network ACLs when the configuration is compiled, so
// that a value such as a directory is written once. A value may refer to other
// variables. A reference to any other name is left as it is, so that
// a regular expression can end in $. The configuration is not changed.
type Config struct {
	Variables        map[string]string           `yaml:"variables,omitempty" json:"variables,omitempty"`
	Permissions      map[string][]string         `yaml:"permissions,omitempty" json:"permissions,omitempty"`
	ApplyPermissions map[string][]string         `yaml:"apply_permissions,omitempty" json:"apply_permissions,omitempty"`
	Network          map[string]NetworkACLConfig `yaml:"network,omitempty" json:"network,omitempty"`
	Deny             []DenySpec                  `yaml:"deny,omitempty" json:"deny,omitempty"`
	Allow            []ActionSpec                `yaml:"allow,omitempty" json:"allow,omitempty"`
}

// DenySpec defines a command that is always denied. Name is optional and is
// used for diagnostics.
type DenySpec struct {
	Name  string      `yaml:"name,omitempty" json:"name,omitempty"`
	Match ActionMatch `yaml:"match" json:"match"`
}

// NameOrMatch returns s.Name if non-empty, or the text of the match for
// anonymous actions.
func (s DenySpec) NameOrMatch() string {
	return nameOrMatch(s.Name, s.Match)
}

// ActionSpec defines a single allowed action matcher and its associated
// permissions. Name is optional and only required when ApplyPermissions or
// another action references this action by name, or for diagnostics.
type ActionSpec struct {
	Name        string      `yaml:"name,omitempty" json:"name,omitempty"`
	Match       ActionMatch `yaml:"match" json:"match"`
	Permissions []string    `yaml:"permissions,omitempty" json:"permissions,omitempty"`
}

// NameOrMatch returns s.Name if non-empty, or the text of the match for
// anonymous actions.
func (s ActionSpec) NameOrMatch() string {
	return nameOrMatch(s.Name, s.Match)
}

func nameOrMatch(name string, m ActionMatch) string {
	switch {
	case name != "":
		return name
	case m.Raw != "":
		return m.Raw
	case m.Command != "":
		return m.Command
	}
	return m.Program
}

// ActionMatch specifies how a command line (argv) is matched, either via a
// single regular expression against the joined command line (Command), or via
// per-token regular expressions for Program and Args. Command is an unanchored
// search, so should use ^ and $ as needed, whereas Program and each of Args
// must match the whole of their token. If Args is specified the number of
// arguments must match exactly. Raw holds the original match text from the
// configuration when unmarshaled from YAML or JSON.
type ActionMatch struct {
	Command string   `yaml:"command,omitempty" json:"command,omitempty"`
	Program string   `yaml:"program,omitempty" json:"program,omitempty"`
	Args    []string `yaml:"args,omitempty" json:"args,omitempty"`
	Raw     string   `yaml:"-" json:"-"`
}

type actionMatchStruct struct {
	Command string    `yaml:"command,omitempty" json:"command,omitempty"`
	Program string    `yaml:"program,omitempty" json:"program,omitempty"`
	Args    *[]string `yaml:"args,omitempty" json:"args,omitempty"`
}

func (raw actionMatchStruct) toMatch() ActionMatch {
	m := ActionMatch{Command: raw.Command, Program: raw.Program}
	if raw.Args != nil {
		m.Args = *raw.Args
	}
	return m
}

func (m ActionMatch) toStruct() actionMatchStruct {
	s := actionMatchStruct{Command: m.Command, Program: m.Program}
	if m.Args != nil {
		args := m.Args
		s.Args = &args
	}
	return s
}

// UnmarshalYAML decodes either a scalar regex string or a structured
// {command | program, args} mapping.
func (m *ActionMatch) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.ScalarNode {
		var s string
		if err := value.Decode(&s); err != nil {
			return err
		}
		*m = ActionMatch{Command: s, Raw: s}
		return nil
	}
	if value.Kind != yaml.MappingNode {
		return fmt.Errorf("match must be a string or mapping")
	}
	for i := 0; i+1 < len(value.Content); i += 2 {
		key := value.Content[i].Value
		switch key {
		case "command", "program", "args":
		default:
			return fmt.Errorf("field %s not found in type permissions.ActionMatch", key)
		}
	}
	var raw actionMatchStruct
	if err := value.Decode(&raw); err != nil {
		return err
	}
	match := raw.toMatch()
	if b, err := yaml.Marshal(value); err == nil {
		match.Raw = strings.TrimSpace(string(b))
	}
	*m = match
	return nil
}

// MarshalYAML encodes a Command-only match as a scalar string, or as a mapping
// when Program or Args are set.
func (m ActionMatch) MarshalYAML() (any, error) {
	if m.Program == "" && m.Args == nil {
		return m.Command, nil
	}
	return m.toStruct(), nil
}

// UnmarshalJSON decodes either a JSON string or a structured
// {"command" | "program", "args"} object.
func (m *ActionMatch) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return errors.New("empty match")
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		*m = ActionMatch{Command: s, Raw: s}
		return nil
	}
	var raw actionMatchStruct
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return err
	}
	match := raw.toMatch()
	var compact bytes.Buffer
	if err := json.Compact(&compact, trimmed); err == nil {
		match.Raw = compact.String()
	} else {
		match.Raw = string(trimmed)
	}
	*m = match
	return nil
}

// MarshalJSON encodes a Command-only match as a JSON string, or as an object
// when Program or Args are set.
func (m ActionMatch) MarshalJSON() ([]byte, error) {
	if m.Program == "" && m.Args == nil {
		return json.Marshal(m.Command)
	}
	return json.Marshal(m.toStruct())
}

// ParseYAML strictly parses spec into a Config, forwarding opts to
// cmdyaml.NewParser.
func ParseYAML(spec []byte, opts ...cmdyaml.Option) (*Config, error) {
	var cfg Config
	p := cmdyaml.NewParser(append([]cmdyaml.Option{cmdyaml.WithStrictFields(true)}, opts...)...)
	if err := p.Parse(&cfg, spec); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// ParseYAMLFiles strictly parses one or more YAML config files into a Config,
// forwarding opts to cmdyaml.NewParser.
func ParseYAMLFiles(ctx context.Context, filenames []string, opts ...cmdyaml.Option) (*Config, error) {
	var cfg Config
	p := cmdyaml.NewParser(append([]cmdyaml.Option{cmdyaml.WithStrictFields(true)}, opts...)...)
	if err := p.ParseFiles(ctx, &cfg, filenames...); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// WriteYAML encodes c as YAML to w.
func (c *Config) WriteYAML(w io.Writer) error {
	return cmdyaml.WriteConfig(w, c)
}

// ParseJSON strictly parses data into a Config, forwarding opts to
// cmdjson.NewParser.
func ParseJSON(data []byte, opts ...cmdjson.Option) (*Config, error) {
	var cfg Config
	p := cmdjson.NewParser(append([]cmdjson.Option{cmdjson.WithStrictFields(true)}, opts...)...)
	if err := p.Parse(&cfg, data); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// ParseJSONFiles strictly parses one or more JSON config files into a Config,
// forwarding opts to cmdjson.NewParser.
func ParseJSONFiles(ctx context.Context, filenames []string, opts ...cmdjson.Option) (*Config, error) {
	var cfg Config
	p := cmdjson.NewParser(append([]cmdjson.Option{cmdjson.WithStrictFields(true)}, opts...)...)
	if err := p.ParseFiles(ctx, &cfg, filenames...); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// WriteJSON encodes c as formatted JSON to w.
func (c *Config) WriteJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(c)
}
