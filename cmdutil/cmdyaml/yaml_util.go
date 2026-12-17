// Copyright 2023 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdyaml

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"cloudeng.io/cmdutil/envfile"
	"cloudeng.io/file"
	"cloudeng.io/file/localfs"
	"gopkg.in/yaml.v3"
)

// suffixes are the filename suffixes that this package's configuration file
// functions search for, in order of preference.
var suffixes = []string{".yaml", ".yml"}

// Suffixes returns the filename suffixes that this package's configuration
// file functions search for, in order of preference. It exists so that a
// caller using the cmdutil functions directly, eg. to search for a yaml file
// alongside one of some other kind, can ask for the same ones.
func Suffixes() []string {
	return slices.Clone(suffixes)
}

// Option configures a Parser.
type Option func(*parserOptions)

// WithStrictFields causes Parse and ParseFiles to report an error for any YAML
// field that does not map to a struct field. Mapping fields at any level whose
// values carry a YAML anchor (&name) are permitted.
func WithStrictFields(strict bool) Option {
	return func(opts *parserOptions) {
		opts.strict = strict
	}
}

// WithYAMLVariables instructs the parser to collect scalar key-value pairs
// from the named top-level mapping and expand $VAR and ${VAR} references in
// specs before parsing.
func WithYAMLVariables(mapName string) Option {
	return func(opts *parserOptions) {
		opts.variablesMapName = mapName
	}
}

// WithExpandMapping expands ${VAR} and $VAR references in the spec
// using fn before parsing. Multiple calls are chained in order.
func WithExpandMapping(fn func(string) string) Option {
	return func(opts *parserOptions) {
		if fn != nil {
			opts.expandMappings = append(opts.expandMappings, fn)
		}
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

// WithUnresolvedEmpty causes a reference that is expanded using the mapping
// of WithExpandMapping, and for which it returns an empty string, to be
// replaced by it, ie. to expand to nothing, as os.Expand does, rather than
// being left in the spec as ${NAME}.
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

// WithSequenceMerge enables list merging via a special single-key mapping
// element. When a sequence contains an element of the form {key: *anchor}
// where key matches mergeKey and *anchor resolves to another sequence, the
// referenced sequence's items are inlined at that position. Cross-spec anchors
// are supported: an anchor defined in an earlier spec can be merged into a
// sequence in a later spec. The conventional value for mergeKey is "<<",
// mirroring YAML's map merge key.
func WithSequenceMerge(mergeKey string) Option {
	return func(opts *parserOptions) {
		opts.seqMergeKey = mergeKey
	}
}

// WithAppendSequences causes Parse and ParseFiles to append the elements of
// sequences (lists) with the same key in later specs/files to those of earlier
// ones, instead of replacing them. Mappings are merged by key and any other
// value, such as a scalar, is replaced by the later one. A merge key (<<) is
// treated as an ordinary key, and aliases are expanded before merging so that
// appending to one sequence does not change another that was an alias for it.
//
// The specs are decoded into cfg once all of them have been merged, so a
// slice already in cfg is replaced by the merged result rather than appended
// to, and cfg is not modified if any spec is invalid. Each spec is also
// decoded on its own to report errors against its file and line, so custom
// unmarshalers may be called twice.
func WithAppendSequences() Option {
	return func(opts *parserOptions) {
		opts.appendSequences = true
	}
}

type parserOptions struct {
	strict           bool
	variablesMapName string
	seqMergeKey      string
	appendSequences  bool
	fs               file.ReadFileFS
	expandMappings   []func(string) string
	expandEnv        func(string) string
	unresolvedEmpty  bool
}

// Parser parses and merges YAML configurations into a destination struct,
// optionally expanding environment variables and YAML-defined variables.
// Create one with NewParser.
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

// expand expands the references in spec using the mapping, if there is one.
// References in YAML comments are left untouched.
func (p *Parser) expand(spec []byte) []byte {
	if p.expandEnv == nil {
		return spec
	}
	if p.unresolvedEmpty {
		return expandYAMLText(spec, func(s string) string {
			return os.Expand(s, p.expandEnv)
		})
	}
	return expandEnvPreserving(spec, p.expandEnv)
}

func expandEnvPreserving(spec []byte, mapping func(string) string) []byte {
	if mapping == nil {
		return spec
	}
	return expandYAMLText(spec, func(s string) string {
		return os.Expand(s, func(name string) string {
			rs := mapping(name)
			if len(rs) == 0 {
				return "${" + name + "}"
			}
			return rs
		})
	})
}

type yamlQuoteState struct {
	inSingleQuote bool
	inDoubleQuote bool
}

func (s *yamlQuoteState) findComment(line []byte) int {
	for i := 0; i < len(line); i++ {
		c := line[i]
		if s.inSingleQuote {
			if c == '\'' {
				if i+1 < len(line) && line[i+1] == '\'' {
					i++ // escaped single quote ''
				} else {
					s.inSingleQuote = false
				}
			}
			continue
		}
		if s.inDoubleQuote {
			switch c {
			case '\\':
				i++ // escaped character in double quotes
			case '"':
				s.inDoubleQuote = false
			}
			continue
		}
		switch c {
		case '\'':
			s.inSingleQuote = true
		case '"':
			s.inDoubleQuote = true
		case '#':
			if i == 0 || line[i-1] == ' ' || line[i-1] == '\t' {
				return i
			}
		}
	}
	return -1
}

// expandYAMLText expands references in spec using expandFn on non-comment parts
// of each line, leaving comments untouched so that variable references in
// comments are neither expanded nor looked up.
func expandYAMLText(spec []byte, expandFn func(string) string) []byte {
	if len(spec) == 0 {
		return spec
	}
	var buf bytes.Buffer
	buf.Grow(len(spec))

	var state yamlQuoteState
	start := 0
	for start < len(spec) {
		end := bytes.IndexByte(spec[start:], '\n')
		var line []byte
		if end == -1 {
			line = spec[start:]
			start = len(spec)
		} else {
			line = spec[start : start+end+1]
			start += end + 1
		}

		commentIdx := state.findComment(line)
		if commentIdx == -1 {
			buf.WriteString(expandFn(string(line)))
		} else {
			if commentIdx > 0 {
				buf.WriteString(expandFn(string(line[:commentIdx])))
			}
			buf.Write(line[commentIdx:])
		}
	}
	return buf.Bytes()
}

// Parse merges the YAML content of each spec into cfg. Specs are processed in
// order; a field present in a later spec overrides the value set by an earlier
// one, while fields only in an earlier spec are retained.
func (p *Parser) Parse(cfg any, specs ...[]byte) error {
	if len(specs) == 0 {
		return fmt.Errorf("no config specs provided")
	}
	ps := newParseState(p.strict, p.variablesMapName, p.seqMergeKey, p.appendSequences)
	for _, spec := range specs {
		spec = p.expand(spec)
		if err := ps.parse("", spec, cfg); err != nil {
			return err
		}
	}
	return ps.finish(cfg)
}

// ParseFiles reads and merges the YAML contents of each named file into cfg.
// Files are processed in order; a field present in a later file overrides the
// value set by an earlier one, while fields only in an earlier file are
// retained. At least one filename must be supplied.
func (p *Parser) ParseFiles(ctx context.Context, cfg any, filenames ...string) error {
	if len(filenames) == 0 {
		return fmt.Errorf("no config files specified")
	}
	ps := newParseState(p.strict, p.variablesMapName, p.seqMergeKey, p.appendSequences)
	for _, filename := range filenames {
		if len(filename) == 0 {
			return fmt.Errorf("one of the filenames in %v is empty", filenames)
		}
		spec, err := p.fs.ReadFileCtx(ctx, filename)
		if err != nil {
			return fmt.Errorf("read %s: %w", filename, err)
		}
		spec = p.expand(spec)
		if err := ps.parse(filename, spec, cfg); err != nil {
			return err
		}
	}
	return ps.finish(cfg)
}

// ParseConfigs merges the YAML content of each spec into cfg. Specs are
// processed in order; a field present in a later spec overrides the value set
// by an earlier one, while fields only in an earlier spec are retained.
func ParseConfigs(cfg any, specs ...[]byte) error {
	return NewParser().Parse(cfg, specs...)
}

// ParseConfigsStrict is like ParseConfigs but reports an error if there are
// unknown fields in the yaml specification. Mapping fields at any level
// whose values carry a YAML anchor (&name) are permitted.
func ParseConfigsStrict(cfg any, specs ...[]byte) error {
	return NewParser(WithStrictFields(true)).Parse(cfg, specs...)
}

// ParseConfigFiles reads and merges the YAML contents of each named file into
// cfg. Files are processed in order; a field present in a later file overrides
// the value set by an earlier one, while fields only in an earlier file are
// retained. At least one filename must be supplied.
func ParseConfigFiles(ctx context.Context, cfg any, filenames ...string) error {
	return NewParser().ParseFiles(ctx, cfg, filenames...)
}

// ParseConfigFilesStrict is like ParseConfigFiles but reports an error if any
// file contains unknown fields.
func ParseConfigFilesStrict(ctx context.Context, cfg any, filenames ...string) error {
	return NewParser(WithStrictFields(true)).ParseFiles(ctx, cfg, filenames...)
}

type parseState struct {
	strict           bool
	variablesMapName string
	seqMergeKey      string
	appendSequences  bool
	anchors          map[string]anchorNode
	order            []string
	variables        *Variables
	mergedDoc        *yaml.Node
}

func newParseState(strict bool, variablesMapName, seqMergeKey string, appendSequences bool) *parseState {
	p := &parseState{
		strict:           strict,
		variablesMapName: variablesMapName,
		seqMergeKey:      seqMergeKey,
		appendSequences:  appendSequences,
		anchors:          map[string]anchorNode{},
		order:            []string{},
	}
	if variablesMapName != "" {
		p.variables = NewVariables()
	}
	return p
}

func (p *parseState) buildPreamble() ([]byte, error) {
	if len(p.anchors) == 0 {
		return nil, nil
	}
	content := make([]*yaml.Node, 0, 2*len(p.anchors))
	for _, name := range p.order {
		if an, ok := p.anchors[name]; ok {
			content = append(content, an.key, an.value)
		}
	}
	data, err := yaml.Marshal(&yaml.Node{Kind: yaml.MappingNode, Content: content})
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (p *parseState) expandEnvPreserving(spec []byte) []byte {
	if p.variables == nil {
		return spec
	}
	return expandEnvPreserving(spec, p.variables.Mapping)
}

func (p *parseState) withPreamble(filename string, spec []byte) (preamble, combined []byte, lineAdjustment int, err error) {
	preamble, err = p.buildPreamble()
	if err != nil {
		if len(filename) > 0 {
			return nil, nil, 0, fmt.Errorf("error building YAML preamble for file %s: %w", filename, err)
		}
		return nil, nil, 0, fmt.Errorf("error building YAML preamble: %w", err)
	}
	if len(preamble) == 0 {
		return nil, spec, 0, nil
	}
	combined = append(append(preamble, preambleSep...), spec...)
	lineAdjustment = bytes.Count(preamble, []byte{'\n'}) + bytes.Count(preambleSep, []byte{'\n'})
	return preamble, combined, lineAdjustment, nil
}

var unknownFieldRE = regexp.MustCompile(`field\s+(\S+)\s+not\s+found\s+in\s+type`)
var preambleSep = []byte("\n---\n")

func (p *parseState) expandPreamble(preamble, decodeSpec []byte) ([]byte, int) {
	if len(preamble) == 0 {
		return decodeSpec, 0
	}
	decPreamble := p.expandEnvPreserving(preamble)
	expanded := append(append(decPreamble, preambleSep...), decodeSpec...)
	lineAdjustment := bytes.Count(decPreamble, []byte{'\n'}) + bytes.Count(preambleSep, []byte{'\n'})
	return expanded, lineAdjustment
}

func (p *parseState) parse(filename string, spec []byte, cfg any) error {
	// Build the preamble from anchors accumulated by previous specs, then
	// register this spec's own anchors (for use by future specs and for
	// error filtering below).
	preamble, combined, _, err := p.withPreamble(filename, spec)
	if err != nil {
		return err
	}
	p.preParse(combined)

	// decodeSpec is the spec as the decoder will actually see it (after
	// structural and textual transformations). It is also the source used for
	// error line reporting, so its line structure must match what the decoder
	// processes (minus the preamble).
	decodeSpec := spec
	if p.seqMergeKey != "" {
		// Parse combined so cross-spec aliases are resolved, then flatten
		// sequence merge nodes in the spec document and re-marshal.
		if merged := p.applySequenceMerge(combined, len(preamble) > 0); merged != nil {
			decodeSpec = merged
		}
	}
	decodeSpec = p.expandEnvPreserving(decodeSpec)

	// Rebuild the full decode stream: (var-expanded) preamble + sep + decodeSpec.
	// Recompute lineAdjustment from the actual preamble bytes used.
	expanded, lineAdjustment := p.expandPreamble(preamble, decodeSpec)

	if p.appendSequences {
		return p.mergeStream(cfg, filename, lineAdjustment, decodeSpec, expanded, len(preamble) > 0)
	}

	dec := yaml.NewDecoder(bytes.NewReader(expanded))
	dec.KnownFields(p.strict)

	for {
		err := dec.Decode(cfg)
		if errors.Is(err, io.EOF) {
			break
		}
		if err == nil {
			continue
		}
		if err := p.filterDecodeErr(filename, lineAdjustment, decodeSpec, err); err != nil {
			return err
		}
	}
	return nil
}

func (p *parseState) filterDecodeErr(filename string, lineAdjustment int, decodeSpec []byte, err error) error {
	if len(p.anchors) == 0 && p.variablesMapName == "" {
		return errorWithSource(filename, lineAdjustment, decodeSpec, err)
	}
	yerr, ok := errors.AsType[*yaml.TypeError](err)
	if !ok {
		return errorWithSource(filename, lineAdjustment, decodeSpec, err)
	}
	var remaining []string
	for _, errStr := range yerr.Errors {
		matches := unknownFieldRE.FindStringSubmatch(errStr)
		if len(matches) == 2 {
			fieldName := matches[1]
			if _, ok := p.anchors[fieldName]; ok {
				continue
			}
			if fieldName == p.variablesMapName {
				continue
			}
		}
		remaining = append(remaining, errStr)
	}
	if len(remaining) > 0 {
		yerr.Errors = remaining
		return errorWithSource(filename, lineAdjustment, decodeSpec, yerr)
	}
	return nil
}

// mergeStream validates the spec against cfg's type, to report errors against
// its own file and lines, and merges its documents into p.mergedDoc.
// If hasPreamble is set the first document is the preamble of anchors and
// variables from earlier specs, see withPreamble, and is not merged.
func (p *parseState) mergeStream(cfg any, filename string, lineAdjustment int, decodeSpec, expanded []byte, hasPreamble bool) error {
	if err := p.validateSpec(cfg, filename, lineAdjustment, decodeSpec, expanded); err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(expanded))
	skip := hasPreamble
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return errorWithSource(filename, lineAdjustment, decodeSpec, err)
		}
		if skip {
			skip = false
			continue
		}
		if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
			continue
		}
		doc.Content[0] = cloneNode(doc.Content[0])
		if p.mergedDoc == nil {
			p.mergedDoc = &doc
		} else {
			p.mergedDoc.Content[0] = mergeYAMLNodes(p.mergedDoc.Content[0], doc.Content[0])
		}
	}
}

// validateSpec decodes the spec into a new value of the type of cfg, so that
// any errors refer to the spec rather than to the merged document.
func (p *parseState) validateSpec(cfg any, filename string, lineAdjustment int, decodeSpec, expanded []byte) error {
	rv := reflect.ValueOf(cfg)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return nil
	}
	scratch := reflect.New(rv.Type().Elem()).Interface()
	dec := yaml.NewDecoder(bytes.NewReader(expanded))
	dec.KnownFields(p.strict)
	for {
		err := dec.Decode(scratch)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			if err := p.filterDecodeErr(filename, lineAdjustment, decodeSpec, err); err != nil {
				return err
			}
		}
	}
}

// cloneNode returns a deep copy of n in which aliases are replaced by copies
// of the nodes that they refer to and anchors are dropped.
func cloneNode(n *yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.AliasNode && n.Alias != nil {
		return cloneNode(n.Alias)
	}
	c := *n
	c.Anchor = ""
	c.Content = make([]*yaml.Node, len(n.Content))
	for i, ch := range n.Content {
		c.Content[i] = cloneNode(ch)
	}
	return &c
}

// mergeYAMLNodes merges src into dst, which it modifies: mappings are merged
// by key, sequences are concatenated and any other node is replaced by src.
func mergeYAMLNodes(dst, src *yaml.Node) *yaml.Node {
	if dst == nil {
		return src
	}
	if src == nil {
		return dst
	}
	if dst.Kind == yaml.SequenceNode && src.Kind == yaml.SequenceNode {
		dst.Content = append(dst.Content, src.Content...)
		return dst
	}
	if dst.Kind != yaml.MappingNode || src.Kind != yaml.MappingNode {
		return src
	}
	idxByKey := make(map[string]int, len(dst.Content)/2)
	for i := 0; i+1 < len(dst.Content); i += 2 {
		if dst.Content[i].Kind == yaml.ScalarNode {
			idxByKey[nodeKey(dst.Content[i])] = i + 1
		}
	}
	for i := 0; i+1 < len(src.Content); i += 2 {
		k, v := src.Content[i], src.Content[i+1]
		if k.Kind == yaml.ScalarNode {
			if valIdx, ok := idxByKey[nodeKey(k)]; ok {
				dst.Content[valIdx] = mergeYAMLNodes(dst.Content[valIdx], v)
				continue
			}
			idxByKey[nodeKey(k)] = len(dst.Content) + 1
		}
		dst.Content = append(dst.Content, k, v)
	}
	return dst
}

// nodeKey identifies a scalar mapping key by its type and value, so that 1
// and "1" are different keys.
func nodeKey(k *yaml.Node) string {
	return k.ShortTag() + "\x00" + k.Value
}

func (p *parseState) finish(cfg any) error {
	if !p.appendSequences || p.mergedDoc == nil {
		return nil
	}
	mergedBytes, err := yaml.Marshal(p.mergedDoc)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(mergedBytes))
	dec.KnownFields(p.strict)
	if err := dec.Decode(cfg); err != nil && !errors.Is(err, io.EOF) {
		return p.filterDecodeErr("", 0, mergedBytes, err)
	}
	return nil
}

type anchorNode struct {
	key   *yaml.Node
	value *yaml.Node
}

// preParse parses spec to:
//  1. collect the names and values of all mapping keys whose values carry YAML
//     anchors (&name) into p.anchors, these fields exist solely to define r
//     reusable anchors and are not themselves configuration and hence must
//     be ignored when parsing in strict mode.
//
// 2. collect a mapping keyed by p.variablesMapName of scalar key-value pairs
// from the named top-level mapping, if present, into p.variables.
func (p *parseState) preParse(spec []byte) {
	dec := yaml.NewDecoder(bytes.NewReader(spec))
	for {
		var doc yaml.Node
		if err := dec.Decode(&doc); err != nil {
			break // catches io.EOF
		}
		p.collectAnchorFields(&doc)
		if p.variables != nil {
			// ignore errors here since the variables block may be absent or malformed, and in either case we just won't have any variables to expand.
			_ = p.variables.mergeFromNode(&doc, p.variablesMapName)
		}
	}
}

func (p *parseState) collectAnchorFields(node *yaml.Node) {
	if node == nil {
		return
	}
	switch node.Kind {
	case yaml.DocumentNode:
		for _, child := range node.Content {
			p.collectAnchorFields(child)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			keyNode := node.Content[i]
			valNode := node.Content[i+1]
			if keyNode.Kind == yaml.ScalarNode && valNode.Anchor != "" {
				if _, ok := p.anchors[keyNode.Value]; !ok {
					p.order = append(p.order, keyNode.Value)
				}
				p.anchors[keyNode.Value] = anchorNode{key: keyNode, value: valNode}
			}
			p.collectAnchorFields(valNode)
		}
	case yaml.SequenceNode:
		for _, child := range node.Content {
			p.collectAnchorFields(child)
		}
		// AliasNode: skip — the anchor is recorded at its definition site.
	}
}

// applySequenceMerge parses combined as a YAML stream (so cross-spec aliases
// are resolved), applies flattenSequenceMerges to every spec document, and
// returns the re-marshalled spec bytes. hasPreamble indicates that the first
// document in combined is the injected anchor preamble and should be skipped.
// Returns nil if parsing or marshalling fails, in which case the caller should
// use the original spec and let the main decoder surface the parse error.
func (p *parseState) applySequenceMerge(combined []byte, hasPreamble bool) []byte {
	var docs []*yaml.Node
	dec := yaml.NewDecoder(bytes.NewReader(combined))
	for {
		var doc yaml.Node
		if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil
		}
		docs = append(docs, &doc)
	}
	firstSpec := 0
	if hasPreamble {
		firstSpec = 1
	}
	if firstSpec >= len(docs) {
		return nil
	}
	var out []byte
	for i, doc := range docs[firstSpec:] {
		flattenSequenceMerges(doc, p.seqMergeKey)
		b, err := yaml.Marshal(doc)
		if err != nil {
			return nil
		}
		if i > 0 {
			out = append(out, preambleSep...)
		}
		out = append(out, b...)
	}
	return out
}

// flattenSequenceMerges walks the AST and replaces every sequence element of
// the form {mergeKey: *anchor} — where *anchor resolves to a sequence — with
// the referenced sequence's items inlined at that position. The merge target
// is recursively flattened before its content is inlined, so cross-spec
// anchors whose own contents contain sequence merges are fully resolved.
// A visited map guards against re-processing the same node and prevents
// infinite recursion if the node graph contains cycles.
func flattenSequenceMerges(node *yaml.Node, mergeKey string) {
	flattenSeqMergesVisited(node, mergeKey, map[*yaml.Node]bool{})
}

func flattenSeqMergesVisited(node *yaml.Node, mergeKey string, visited map[*yaml.Node]bool) {
	if node == nil || visited[node] {
		return
	}
	visited[node] = true
	switch node.Kind {
	case yaml.DocumentNode, yaml.MappingNode:
		for _, child := range node.Content {
			flattenSeqMergesVisited(child, mergeKey, visited)
		}
	case yaml.SequenceNode:
		var flat []*yaml.Node
		for _, child := range node.Content {
			if target := seqMergeTarget(child, mergeKey); target != nil {
				flattenSeqMergesVisited(target, mergeKey, visited)
				flat = append(flat, target.Content...)
			} else {
				flat = append(flat, child)
				flattenSeqMergesVisited(child, mergeKey, visited)
			}
		}
		node.Content = flat
	}
}

// seqMergeTarget returns the sequence node to inline when node is a
// single-key mapping whose key equals mergeKey and whose value is an alias
// to a sequence. Returns nil otherwise.
func seqMergeTarget(node *yaml.Node, mergeKey string) *yaml.Node {
	if node.Kind != yaml.MappingNode || len(node.Content) != 2 {
		return nil
	}
	key, val := node.Content[0], node.Content[1]
	if key.Kind != yaml.ScalarNode || key.Value != mergeKey {
		return nil
	}
	if val.Kind == yaml.AliasNode && val.Alias.Kind == yaml.SequenceNode {
		return val.Alias
	}
	return nil
}

// errorWithSource returns an error that includes the yaml source
// code that was the cause of the error to help with debugging YAML
// errors.
// Note that the errors reported for the yaml parser may be inaccurate
// in terms of the lines the error is reported on. This seems to be particularly
// true for lists where errors with use of tabs to indent are often reported
// against the previous line rather than the offending one.
func errorWithSource(filename string, lineAdjustment int, spec []byte, err error) error {
	specLines := bytes.Split(spec, []byte{'\n'})
	if yerr, ok := errors.AsType[*yaml.TypeError](err); ok {
		return yamlTypeErrorWithSource(filename, lineAdjustment, specLines, yerr)
	}
	return yamlOtherErrorWithSource(filename, lineAdjustment, specLines, err)
}

var yamlPanicErrsRE = regexp.MustCompile(`(.*)line (\d+):\s*(.*)`)

func yamlOtherErrorWithSource(filename string, lineAdjustment int, specLines [][]byte, err error) error {

	sc := bufio.NewScanner(bytes.NewReader([]byte(err.Error())))
	var newError strings.Builder
	for sc.Scan() {
		errLine := sc.Text()
		matches := yamlPanicErrsRE.FindStringSubmatch(errLine)
		if len(matches) != 4 {
			newError.WriteString(errLine)
			newError.WriteRune('\n')
			continue
		}
		l, err := strconv.ParseInt(matches[2], 10, 32)
		l -= int64(lineAdjustment)
		if err != nil || l < 1 || int(l) > len(specLines) {
			newError.WriteString(errLine)
			newError.WriteRune('\n')
			continue
		}
		if filename != "" {
			fmt.Fprintf(&newError, "%s: line %d: %q: %v", filename, l, specLines[l-1], matches[3]) //nolint:gosec // G705: XSS via taint analysis not relevant here.
		} else {
			fmt.Fprintf(&newError, "%vline %d: %q: %v", matches[1], l, specLines[l-1], matches[3]) //nolint:gosec // G705: XSS via taint analysis not relevant here.
		}
	}
	return errors.New(newError.String())
}

var yamlTypeErrsRE = regexp.MustCompile(`\s*line (\d+):\s*(.*)`)

func yamlTypeErrorWithSource(filename string, lineAdjustment int, specLines [][]byte, err *yaml.TypeError) error {
	newErrors := make([]string, 0, len(err.Errors))
	for _, errLine := range err.Errors {
		matches := yamlTypeErrsRE.FindStringSubmatch(errLine)
		if len(matches) != 3 {
			newErrors = append(newErrors, errLine)
			continue
		}
		l, err := strconv.ParseInt(matches[1], 10, 32)
		if err != nil {
			newErrors = append(newErrors, errLine)
			continue
		}
		errLineNum := l - int64(lineAdjustment)
		if errLineNum < 1 || int(errLineNum) > len(specLines) {
			newErrors = append(newErrors, errLine)
			continue
		}
		if filename != "" {
			newErrors = append(newErrors, fmt.Sprintf("%s: line %d: %q: %v", filename, errLineNum, specLines[errLineNum-1], matches[2]))
		} else {
			newErrors = append(newErrors, fmt.Sprintf("line %d: %q: %v", errLineNum, specLines[errLineNum-1], matches[2]))
		}
	}
	return &yaml.TypeError{Errors: newErrors}
}

// WriteConfig writes cfg as YAML to wr. Returns an error if the write fails.
func WriteConfig(wr io.Writer, cfg any) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if _, err := wr.Write(data); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}
