// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdrunner

import (
	"os"
	"strings"
	"text/template"
)

// Expander expands command-line arguments using Go's text/template followed by
// environment variable expansion via os.Expand. Template expansion runs first,
// so a template expression may evaluate to an environment variable reference
// (e.g. "${MY_VAR}"). Environment expansion replaces every $name or ${name},
// including unset ones, with the variable's value, so use "$$" for a literal
// "$". Shell scripts are expanded with ExpandTemplate so that their own
// variables are left to the shell.
type Expander struct {
	name    string
	vars    any
	funcs   template.FuncMap
	mapping func(string) string
}

// ExpanderOption configures an Expander.
type ExpanderOption func(*Expander)

// WithTemplateVars sets the data passed to text/template execution.
func WithTemplateVars(v any) ExpanderOption {
	return func(e *Expander) { e.vars = v }
}

// WithTemplateFuncs sets the template.FuncMap available during template expansion.
func WithTemplateFuncs(funcs template.FuncMap) ExpanderOption {
	return func(e *Expander) { e.funcs = funcs }
}

// WithExpandMapping sets the variable lookup function used by os.Expand.
// The default is os.Getenv.
func WithExpandMapping(fn func(string) string) ExpanderOption {
	return func(e *Expander) { e.mapping = fn }
}

// NewExpander creates a new Expander with the supplied name and options.
func NewExpander(name string, opts ...ExpanderOption) *Expander {
	e := &Expander{
		name:    name,
		mapping: os.Getenv,
	}
	for _, opt := range opts {
		opt(e)
	}
	return e
}

// Expand expands each argument in args using text/template and then os.Expand.
// "$$" expands to a literal "$".
func (e *Expander) Expand(args ...string) ([]string, error) {
	expanded, err := e.ExpandTemplate(args...)
	if err != nil {
		return nil, err
	}
	lookup := e.mapping
	if lookup == nil {
		lookup = os.Getenv
	}
	mapping := func(name string) string {
		if name == "$" {
			return "$"
		}
		return lookup(name)
	}
	for i, arg := range expanded {
		expanded[i] = os.Expand(arg, mapping)
	}
	return expanded, nil
}

// ExpandTemplate expands each argument in args using text/template only.
func (e *Expander) ExpandTemplate(args ...string) ([]string, error) {
	expanded := make([]string, 0, len(args))
	for _, arg := range args {
		tpl, err := template.New(e.name).Funcs(e.funcs).Parse(arg)
		if err != nil {
			return nil, err
		}
		var out strings.Builder
		if err := tpl.Execute(&out, e.vars); err != nil {
			return nil, err
		}
		expanded = append(expanded, out.String())
	}
	return expanded, nil
}
