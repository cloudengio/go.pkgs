// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdconfig

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"cloudeng.io/cmdutil/cmdjson"
	"cloudeng.io/cmdutil/cmdyaml"
	"cloudeng.io/cmdutil/envfile"
	"cloudeng.io/file"
)

// LoadOptions configures how LoadWithOptions and LoadFilesWithOptions parse
// YAML and JSON configuration files.
type LoadOptions struct {
	YAML []cmdyaml.Option
	JSON []cmdjson.Option
	// Order controls which configuration file types are parsed and in what
	// order: "yaml,json" (default when empty), "json,yaml", "yaml", "json",
	// or "-" (the order in which files appeared in FilesFlag, followed by any
	// that did not, such as those named by Spec.EnvVars or defaults of a type
	// that the flag also has values for, YAML before JSON). Where several
	// files set a value the last one parsed takes precedence. Files of a type
	// that is not named are not parsed. Any other value is an
	// ErrInvalidParseOrder.
	Order string
}

// Load locates the files held by ff, as per spec, and parses the YAML and JSON
// files among them into cfg. Parsing is strict, see WithStrictFields, and $VAR
// and ${VAR} references are expanded from the process environment and, for any
// variable that it does not define, from the environment variables files, see
// envfile.ExpandingMapping; where several define a variable the later file
// takes precedence. opts are applied after, and so can override, those. The
// files that were located are returned, even if there was an error parsing
// them, so that they can be reported, but not if there was an error locating
// them.
//
// Once any files have been parsed, or if there are none, the SetDefaults
// method of cfg, if it has one, is called, so that it can fill in whatever the
// files did not set, whether or not there were any. It is not an error for there
// to be no config file: a caller for which one is required should check the
// result.
func Load(ctx context.Context, cfg any, ff *FilesFlag, spec Spec, opts ...cmdyaml.Option) (*Located, error) {
	return LoadWithOptions(ctx, cfg, ff, spec, LoadOptions{YAML: opts})
}

// LoadWithOptions is like Load but accepts LoadOptions to configure both YAML
// and JSON parsing and the order in which they are applied.
func LoadWithOptions(ctx context.Context, cfg any, ff *FilesFlag, spec Spec, opts LoadOptions) (*Located, error) {
	loc, err := ff.LocateCtx(ctx, spec)
	if err != nil {
		return nil, err
	}
	return loc, LoadFilesWithOptions(ctx, cfg, loc, opts)
}

// LoadFiles is like Load for files that have already been located. Callers
// can add to or edit the files in loc first, for example to add a YAML file
// that is not named by a FilesFlag.
func LoadFiles(ctx context.Context, cfg any, loc *Located, opts ...cmdyaml.Option) error {
	return LoadFilesWithOptions(ctx, cfg, loc, LoadOptions{YAML: opts})
}

// LoadFilesWithOptions is like LoadFiles but accepts LoadOptions to configure
// both YAML and JSON parsing and the order in which they are applied. It
// records opts.Order in loc.ParseOrder.
func LoadFilesWithOptions(ctx context.Context, cfg any, loc *Located, opts LoadOptions) error {
	files, err := loc.parseList(opts.Order)
	if err != nil {
		return err
	}
	mapping, err := loc.ExpandMappingCtx(ctx)
	if err != nil {
		return err
	}
	loc.ParseOrder = opts.Order
	for i := 0; i < len(files); {
		j := i + 1
		for j < len(files) && files[j].typ == files[i].typ {
			j++
		}
		if err := parseFiles(ctx, cfg, loc.FS, mapping, opts, files[i].typ, files[i:j]); err != nil {
			return &parseError{err}
		}
		i = j
	}
	if d, ok := cfg.(interface{ SetDefaults() }); ok {
		d.SetDefaults()
	}
	return nil
}

// ErrInvalidParseOrder is returned, wrapped, for an unsupported LoadOptions.Order.
var ErrInvalidParseOrder = errors.New("unsupported parse order")

// parseError wraps an error from parsing a configuration file, as opposed to
// one from setting up to do so.
type parseError struct{ err error }

func (e *parseError) Error() string { return e.err.Error() }
func (e *parseError) Unwrap() error { return e.err }

// parseFile is a configuration file and the type it is parsed as.
type parseFile struct {
	name string
	typ  FileType
}

func parseFilesOf(names []string, typ FileType) []parseFile {
	files := make([]parseFile, len(names))
	for i, n := range names {
		files[i] = parseFile{n, typ}
	}
	return files
}

// parseList returns the files to be parsed, with the type each is parsed as,
// in the order they are parsed for order.
func (l *Located) parseList(order string) ([]parseFile, error) {
	yamlFiles, jsonFiles := parseFilesOf(l.YAML, FileTypeYAML), parseFilesOf(l.JSON, FileTypeJSON)
	switch order {
	case "", "yaml,json":
		return slices.Concat(yamlFiles, jsonFiles), nil
	case "json,yaml":
		return slices.Concat(jsonFiles, yamlFiles), nil
	case "yaml":
		return yamlFiles, nil
	case "json":
		return jsonFiles, nil
	case "-":
		all := slices.Concat(yamlFiles, jsonFiles)
		var files []parseFile
		for _, name := range l.Ordered {
			if i := slices.IndexFunc(all, func(f parseFile) bool { return f.name == name }); i >= 0 {
				files = append(files, all[i])
				all = slices.Delete(all, i, i+1)
			}
		}
		return slices.Concat(files, all), nil
	}
	return nil, fmt.Errorf("%w %q", ErrInvalidParseOrder, order)
}

// ConfigFiles returns the YAML and JSON files that are parsed for order, see
// LoadOptions.Order, in the order that they are parsed.
func (l *Located) ConfigFiles(order string) ([]string, error) {
	files, err := l.parseList(order)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = f.name
	}
	return names, nil
}

func parseFiles(ctx context.Context, cfg any, fsys file.FS, mapping func(string) string, opts LoadOptions, typ FileType, files []parseFile) error {
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = f.name
	}
	if typ == FileTypeJSON {
		return parseJSONFiles(ctx, cfg, fsys, mapping, opts.JSON, names...)
	}
	return parseYAMLFiles(ctx, cfg, fsys, mapping, opts.YAML, names...)
}

func parseYAMLFiles(ctx context.Context, cfg any, fsys file.FS, mapping func(string) string, opts []cmdyaml.Option, files ...string) error {
	if len(files) == 0 {
		return nil
	}
	all := []cmdyaml.Option{cmdyaml.WithStrictFields(true), cmdyaml.WithExpandMapping(mapping)}
	if rfs := readFileFS(fsys); rfs != nil {
		all = append(all, cmdyaml.WithFS(rfs))
	}
	all = append(all, opts...)
	return cmdyaml.NewParser(all...).ParseFiles(ctx, cfg, files...)
}

func parseJSONFiles(ctx context.Context, cfg any, fsys file.FS, mapping func(string) string, opts []cmdjson.Option, files ...string) error {
	if len(files) == 0 {
		return nil
	}
	all := []cmdjson.Option{cmdjson.WithStrictFields(true), cmdjson.WithExpandMapping(mapping)}
	if rfs := readFileFS(fsys); rfs != nil {
		all = append(all, cmdjson.WithFS(rfs))
	}
	all = append(all, opts...)
	return cmdjson.NewParser(all...).ParseFiles(ctx, cfg, files...)
}

// ExpandMapping returns the mapping, with the signature expected by
// os.Expand, that Load and LoadFiles expand references in the YAML and JSON
// files with: from the process environment and then from the environment
// variables files in l, see envfile.ExpandingMapping, followed by then, see
// envfile.ChainMapping. It is for a caller that needs to extend that mapping,
// for example with defaults, or to record the variables that are not defined,
// and passes the result to them via cmdyaml.WithExpandMapping /
// cmdjson.WithExpandMapping:
//
//	var unresolved envfile.Unresolved
//	mapping, err := loc.ExpandMapping(envfile.DefaultsMapping(defaults), unresolved.Mapping)
//	...
//	err = cmdconfig.LoadFiles(ctx, &cfg, loc, cmdyaml.WithUnresolvedEmpty(), cmdyaml.WithExpandMapping(mapping))
//	...
//	if err := unresolved.Err(); err != nil { ... }
func (l *Located) ExpandMapping(then ...func(string) string) (func(string) string, error) {
	return l.ExpandMappingCtx(context.Background(), then...)
}

// ExpandMappingCtx is like ExpandMapping, reading environment variable files
// from l.FS when set (defaulting to local files when l.FS is nil).
func (l *Located) ExpandMappingCtx(ctx context.Context, then ...func(string) string) (func(string) string, error) {
	vars := &envfile.Variables{}
	for _, filename := range l.Env {
		if l.FS != nil {
			data, err := readFSFile(ctx, l.FS, filename)
			if err != nil {
				return nil, fmt.Errorf("read environment variables from %v: %w", filename, err)
			}
			if err := vars.Merge(bytes.NewReader(data)); err != nil {
				return nil, fmt.Errorf("read environment variables from %v: %w", filename, err)
			}
			continue
		}
		if err := vars.MergeFile(filename); err != nil {
			return nil, fmt.Errorf("read environment variables from %v: %w", filename, err)
		}
	}
	return envfile.ChainMapping(append([]func(string) string{envfile.ExpandingMapping(vars)}, then...)...), nil
}

func readFSFile(ctx context.Context, fsys file.FS, filename string) ([]byte, error) {
	if rfs, ok := fsys.(file.ReadFileFS); ok {
		return rfs.ReadFileCtx(ctx, filename)
	}
	f, err := fsys.OpenCtx(ctx, filename)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// readFileFS returns fsys as a file.ReadFileFS, adapting one that can only be
// opened, or nil if fsys is nil.
func readFileFS(fsys file.FS) file.ReadFileFS {
	switch f := fsys.(type) {
	case nil:
		return nil
	case file.ReadFileFS:
		return f
	}
	return openReader{fsys}
}

type openReader struct{ file.FS }

func (r openReader) ReadFile(name string) ([]byte, error) {
	return r.ReadFileCtx(context.Background(), name)
}

func (r openReader) ReadFileCtx(ctx context.Context, name string) ([]byte, error) {
	return readFSFile(ctx, r.FS, name)
}
