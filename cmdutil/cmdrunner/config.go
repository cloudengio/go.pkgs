// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdrunner

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// CommandConfig describes a single command or shell script to run. Commands
// are run as written: shell scripts, in particular, are run by "sh -c", so
// configuration must come from a trusted source.
type CommandConfig struct {
	Name    string   `yaml:"name,omitempty" doc:"optional name for the command used in log and error messages"`
	Command string   `yaml:"command" doc:"executable (with optional space-separated arguments, e.g. 'go vet ./...', quoting is not supported), or shell script when shell is true"`
	Args    []string `yaml:"args,omitempty" doc:"optional additional arguments for command (disallowed when shell is true)"`
	Shell   bool     `yaml:"shell,omitempty" doc:"run command via sh -c"`
	Dir     string   `yaml:"dir,omitempty" doc:"working directory for the command, relative to the base directory (or the current directory if there is none), or absolute"`
}

// Label returns c.Name if non-empty, or "#<index+1>".
func (c CommandConfig) Label(index int) string {
	if c.Name != "" {
		return c.Name
	}
	return fmt.Sprintf("#%d", index+1)
}

// Validate checks that c has a non-empty command and does not combine shell
// with args.
func (c CommandConfig) Validate() error {
	if strings.TrimSpace(c.Command) == "" {
		return errors.New("command must not be empty")
	}
	if c.Shell && len(c.Args) > 0 {
		return errors.New("args cannot be used when shell is true")
	}
	return nil
}

// Spec builds a Spec from c relative to baseDir. If expand is non-nil, it is
// called on Dir and (for non-shell commands) on the executable and each
// argument, after the command has been split on white space; each expanded
// word remains a single argument. Shell scripts are not passed to expand so
// that the shell handles its own variables.
func (c CommandConfig) Spec(baseDir string, expand func(string) (string, error)) (Spec, error) {
	return c.spec(baseDir, expand, expand)
}

// spec is Spec with separate expansion functions for the directory and for
// the executable and arguments, either of which may be nil.
func (c CommandConfig) spec(baseDir string, expandDir, expandWords func(string) (string, error)) (Spec, error) {
	if err := c.Validate(); err != nil {
		return Spec{}, err
	}
	spec := Spec{Name: c.Command, Dir: baseDir, Shell: c.Shell}
	if c.Dir != "" {
		dir, err := applyExpand(expandDir, c.Dir)
		if err != nil {
			return Spec{}, err
		}
		if !filepath.IsAbs(dir) && baseDir != "" {
			dir = filepath.Join(baseDir, dir)
		}
		spec.Dir = dir
	}
	if c.Shell {
		return spec, nil
	}
	words := slices.Concat(strings.Fields(c.Command), c.Args)
	for i, w := range words {
		expanded, err := applyExpand(expandWords, w)
		if err != nil {
			return Spec{}, err
		}
		words[i] = expanded
	}
	spec.Name = words[0]
	if len(words) > 1 {
		spec.Args = words[1:]
	}
	return spec, nil
}

func applyExpand(fn func(string) (string, error), s string) (string, error) {
	if fn == nil {
		return s, nil
	}
	return fn(s)
}

// CommandsConfig is an ordered list of CommandConfig entries.
type CommandsConfig []CommandConfig

// Validate validates every entry in cc.
func (cc CommandsConfig) Validate() error {
	for i, c := range cc {
		if err := c.Validate(); err != nil {
			if c.Name != "" {
				return fmt.Errorf("[%d] (%s): %w", i, c.Name, err)
			}
			return fmt.Errorf("[%d]: %w", i, err)
		}
	}
	return nil
}

// Run constructs a Chain with opts and executes all commands in cc in order,
// returning the Chain. See RunOn.
func (cc CommandsConfig) Run(ctx context.Context, baseDir string, expand func(string) (string, error), opts ...Option) *Chain {
	return cc.RunOn(ctx, New(opts...), baseDir, expand)
}

// RunOn validates cc and, if it is valid, executes all commands in cc in
// order on chain, stopping at the first failure, and returns chain. An invalid
// cc, or a command that cannot be built, is reported as the error of chain
// without running anything further. See CommandConfig.Spec for how baseDir
// and expand are applied. If chain has an Expander (see WithExpander) then it,
// not expand, expands each executable and argument, and expand is used only
// for directories, so that values are never expanded twice. expand may be
// called concurrently if chain is used with ForEachDir.
func (cc CommandsConfig) RunOn(ctx context.Context, chain *Chain, baseDir string, expand func(string) (string, error)) *Chain {
	if err := cc.Validate(); err != nil {
		return chain.Do(ctx, func(context.Context, Result) error { return err })
	}
	expandWords := expand
	if chain.opts.expander != nil {
		expandWords = nil
	}
	for i, c := range cc {
		if chain.Err() != nil {
			return chain
		}
		spec, err := c.spec(baseDir, expand, expandWords)
		if err != nil {
			return chain.Do(ctx, func(context.Context, Result) error {
				return fmt.Errorf("command %s: %w", c.Label(i), err)
			})
		}
		chain.RunSpec(ctx, spec)
	}
	return chain
}
