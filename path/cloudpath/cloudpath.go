// Copyright 2020 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

// Package cloudpath provides utility routines for working with paths
// across both local and distributed storage systems. The set of schemes
// supported can be extended by providing additional implementations of
// the Matcher function. A cloudpath encodes two types of information:
//  1. the path name itself which can be used to access the data it names.
//  2. metadata about the where that filename is hosted.
//
// For example, s3://my-bucket/a/b, contains the path '/my-bucket/a/b' as
// well the indication that this path is hosted on S3. Most cloud storage
// systems either use URI formats natively or support their use. Both AWS S3
// and Google Cloud Storage support URLs: eg. storage.cloud.google.com/bucket/obj.
//
// cloudpath provides operations for extracting both metadata and the path
// component, and operations for working with the extracted path directly.
// A common usage is to determine the 'scheme' (eg. s3, windows, unix etc) of
// a filename and to then operate on it appropriately.
// cloudpath represents a 'path' as an immutable normalized string with an index
// of separator byte offsets to simplify operations such as finding common
// prefixes and suffixes that are aware of the structure of the path. For
// example it should be possible to easily determine that s3://bucket/a/b is a
// prefix of https://s3.us-west-2.amazonaws.com/bucket/a/b/c.
//
// All of the metadata for a path is represented using the Match type.
//
// For manipulation, the path is converted to a cloudpath.T.
package cloudpath

import (
	"iter"
	"strings"
	"unicode/utf8"
)

type pathFlags uint8

const (
	flagNonEmpty pathFlags = 1 << iota
	flagAbsolute           // started with separator
	flagPrefix             // ended with separator (or is root)
	flagRoot               // single separator only, e.g. "/"
)

// T represents a normalized cloudpath. Instances of T are created from native
// storage system paths and/or URLs and retain whether the path was absolute vs.
// relative and whether it was a prefix (trailing separator) vs. a filepath.
// Multiple consecutive separators are collapsed to a single separator.
// The zero value of T represents the empty path "".
type T struct {
	data  string
	seps  []uint32
	sep   rune
	flags pathFlags
}

func (t T) separator() rune {
	if t.sep == 0 {
		return '/'
	}
	return t.sep
}

func (t T) sepLen() int {
	l := utf8.RuneLen(t.separator())
	if l < 1 {
		return 1
	}
	return l
}

// IsEmpty returns true if t represents the empty path "".
func (t T) IsEmpty() bool {
	return t.flags&flagNonEmpty == 0
}

// IsAbsolute returns true if the path was derived from an absolute path.
func (t T) IsAbsolute() bool {
	return t.flags&flagAbsolute != 0
}

// IsFilepath returns true if the path was derived from a filepath.
func (t T) IsFilepath() bool {
	return t.flags&flagNonEmpty != 0 && t.flags&flagPrefix == 0
}

// IsRoot returns true if the path was derived from the 'root', ie.
// a single separator such as /.
func (t T) IsRoot() bool {
	return t.flags&flagRoot != 0
}

// Equal reports whether t and other represent the same normalized path and separator.
func (t T) Equal(other T) bool {
	if t.IsEmpty() && other.IsEmpty() {
		return true
	}
	return t.flags == other.flags && t.separator() == other.separator() && t.data == other.data
}

// Len returns the number of named path components in t.
// Both "" and root "/" have 0 components.
func (t T) Len() int {
	if t.IsEmpty() || t.IsRoot() {
		return 0
	}
	internal := len(t.seps)
	if t.flags&flagAbsolute != 0 {
		internal--
	}
	if t.flags&flagPrefix != 0 {
		internal--
	}
	return internal + 1
}

// At returns the i-th named component of t without allocating.
// It panics if i < 0 or i >= t.Len().
func (t T) At(i int) string {
	n := t.Len()
	if i < 0 || i >= n {
		panic("cloudpath.T.At: index out of range")
	}
	sepLen := t.sepLen()
	firstInternal := 0
	if t.flags&flagAbsolute != 0 {
		firstInternal = 1
	}
	var start int
	if i == 0 {
		if t.flags&flagAbsolute != 0 {
			start = int(t.seps[0]) + sepLen
		}
	} else {
		start = int(t.seps[firstInternal+i-1]) + sepLen
	}
	var end int
	if i == n-1 {
		if t.flags&flagPrefix != 0 {
			end = int(t.seps[len(t.seps)-1])
		} else {
			end = len(t.data)
		}
	} else {
		end = int(t.seps[firstInternal+i])
	}
	return t.data[start:end]
}

// Components returns an iterator over the named components of t in order.
func (t T) Components() iter.Seq[string] {
	return func(yield func(string) bool) {
		n := t.Len()
		for i := range n {
			if !yield(t.At(i)) {
				return
			}
		}
	}
}

// BackwardComponents returns an iterator over the named components of t in reverse order.
func (t T) BackwardComponents() iter.Seq[string] {
	return func(yield func(string) bool) {
		for i := t.Len() - 1; i >= 0; i-- {
			if !yield(t.At(i)) {
				return
			}
		}
	}
}

// String implements fmt.Stringer. It calls t.Join('/').
func (t T) String() string {
	return t.Join('/')
}

// Split slices path into an instance of T, collapsing consecutive instances
// of separator.
func Split(path string, separator rune) T {
	if len(path) == 0 {
		return T{}
	}
	if separator == 0 {
		separator = '/'
	}
	sepLen := utf8.RuneLen(separator)
	if sepLen < 1 {
		sepLen = 1
	}

	var stack [16]uint32
	seps, hasDup := scanSeparators(path, separator, sepLen, stack[:0])

	var data string
	if !hasDup {
		data = path
	} else {
		data, seps = collapseSeparators(path, separator, sepLen)
	}

	var outSeps []uint32
	if len(seps) > 0 {
		outSeps = make([]uint32, len(seps))
		copy(outSeps, seps)
	}

	flags := flagNonEmpty
	if len(outSeps) > 0 && outSeps[0] == 0 {
		flags |= flagAbsolute
	}
	if len(outSeps) > 0 && int(outSeps[len(outSeps)-1])+sepLen == len(data) {
		flags |= flagPrefix
		if len(outSeps) == 1 && len(data) == sepLen {
			flags |= flagRoot
		}
	}
	return T{
		data:  data,
		seps:  outSeps,
		sep:   separator,
		flags: flags,
	}
}

func scanSeparators(path string, separator rune, sepLen int, seps []uint32) ([]uint32, bool) {
	prevSep := false
	pos := 0
	for pos < len(path) {
		idx := indexRuneAt(path[pos:], separator)
		if idx < 0 {
			break
		}
		sepPos := pos + idx
		if idx == 0 && prevSep {
			return nil, true
		}
		seps = append(seps, uint32(sepPos)) // #nosec G115
		prevSep = true
		pos = sepPos + sepLen
	}
	return seps, false
}

func indexRuneAt(s string, r rune) int {
	if r < utf8.RuneSelf {
		return strings.IndexByte(s, byte(r))
	}
	return strings.IndexRune(s, r)
}

func collapseSeparators(path string, separator rune, sepLen int) (string, []uint32) {
	var b strings.Builder
	b.Grow(len(path))
	var seps []uint32
	prevSep := false
	pos := 0
	for pos < len(path) {
		idx := indexRuneAt(path[pos:], separator)
		if idx < 0 {
			b.WriteString(path[pos:])
			break
		}
		if idx > 0 {
			b.WriteString(path[pos : pos+idx])
			prevSep = false
		}
		if !prevSep {
			seps = append(seps, uint32(b.Len())) // #nosec G115
			b.WriteRune(separator)
			prevSep = true
		}
		pos += idx + sepLen
	}
	return b.String(), seps
}

// SplitPath calls Split with the results of Path(path).
func SplitPath(path string) T {
	p, s := Path(path)
	return Split(p, s)
}

// Join creates a string path from t using separator.
// If separator matches the separator t was split with, Join returns t.data
// with zero allocations.
func (t T) Join(separator rune) string {
	if t.IsEmpty() {
		return ""
	}
	if separator == t.separator() {
		return t.data
	}
	sepLen := t.sepLen()
	var b strings.Builder
	b.Grow(len(t.data))
	prev := 0
	for _, s := range t.seps {
		pos := int(s)
		b.WriteString(t.data[prev:pos])
		b.WriteRune(separator)
		prev = pos + sepLen
	}
	b.WriteString(t.data[prev:])
	return b.String()
}

// Prefix returns the prefix component of t.
func (t T) Prefix() T {
	if t.IsEmpty() || t.flags&flagPrefix != 0 {
		return t
	}
	rem, _ := t.Pop()
	return rem
}

// Base returns the 'base', or 'filename' component of t, ie. the last one.
// If t is empty or a prefix, an empty string is returned.
func (t T) Base() string {
	if t.IsEmpty() || t.flags&flagPrefix != 0 {
		return ""
	}
	return t.At(t.Len() - 1)
}

// Pop returns a new T with the trailing component removed and returned.
// Pop on a path for which IsRoot is true will return the root again.
// IsFilepath will always be false for the returned T.
func (t T) Pop() (T, string) {
	if t.IsEmpty() || t.IsRoot() {
		return t, ""
	}
	n := t.Len()
	popped := t.At(n - 1)
	if n == 1 && !t.IsAbsolute() {
		return T{}, popped
	}
	idx := len(t.seps) - 1
	if t.flags&flagPrefix != 0 {
		idx--
	}
	sepPos := int(t.seps[idx])
	sepLen := t.sepLen()
	flags := flagNonEmpty | flagPrefix | (t.flags & flagAbsolute)
	if idx == 0 && t.flags&flagAbsolute != 0 {
		flags |= flagRoot
	}
	return T{
		data:  t.data[:sepPos+sepLen],
		seps:  t.seps[: idx+1 : idx+1],
		sep:   t.sep,
		flags: flags,
	}, popped
}

// Push returns a new T with the supplied component appended. IsFilepath
// will always be true for the returned value unless comp is empty, or only
// separators, in which case Push is equivalent to t.AsFilepath().
//
// comp is treated as a relative path: leading and trailing separators are
// dropped and consecutive separators collapsed, as Split would, so that
// pushing "a/b" appends the two components "a" and "b".
func (t T) Push(comp string) T {
	sep := t.separator()
	comp = strings.Trim(comp, string(sep))
	if len(comp) == 0 {
		return t.AsFilepath()
	}
	body := Split(comp, sep)
	if t.IsEmpty() {
		return body
	}
	joint := 0
	if t.flags&flagPrefix == 0 {
		joint = 1 // the separator to be added between t and comp.
	}
	sepLen := t.sepLen()
	data := make([]byte, 0, len(t.data)+joint*sepLen+len(body.data))
	data = append(data, t.data...)
	seps := make([]uint32, len(t.seps), len(t.seps)+joint+len(body.seps))
	copy(seps, t.seps)
	if joint == 1 {
		seps = append(seps, uint32(len(data))) // #nosec G115
		data = utf8.AppendRune(data, sep)
	}
	offset := uint32(len(data)) // #nosec G115
	data = append(data, body.data...)
	for _, s := range body.seps {
		seps = append(seps, s+offset)
	}
	return T{
		data:  string(data),
		seps:  seps,
		sep:   t.sep,
		flags: t.flags &^ (flagPrefix | flagRoot),
	}
}

// AsPrefix returns t as a path prefix if it is not already one.
func (t T) AsPrefix() T {
	if t.IsEmpty() || t.flags&flagPrefix != 0 {
		return t
	}
	sep := t.separator()
	newSeps := make([]uint32, len(t.seps)+1)
	copy(newSeps, t.seps)
	newSeps[len(t.seps)] = uint32(len(t.data)) // #nosec G115
	return T{
		data:  t.data + string(sep),
		seps:  newSeps,
		sep:   sep,
		flags: t.flags | flagPrefix,
	}
}

// AsFilepath returns t as a filepath if it is not already one, provided
// that it is not root or empty.
func (t T) AsFilepath() T {
	if t.IsEmpty() || t.IsRoot() || t.flags&flagPrefix == 0 {
		return t
	}
	lastSep := int(t.seps[len(t.seps)-1])
	var newSeps []uint32
	if k := len(t.seps) - 1; k > 0 {
		newSeps = t.seps[:k:k]
	}
	return T{
		data:  t.data[:lastSep],
		seps:  newSeps,
		sep:   t.sep,
		flags: t.flags &^ flagPrefix,
	}
}

// HasPrefix returns true if path has the specified prefix.
func HasPrefix(path, prefix T) bool {
	if prefix.IsEmpty() {
		return true
	}
	if path.IsEmpty() {
		return false
	}
	if path.IsAbsolute() != prefix.IsAbsolute() {
		return false
	}
	pn, xn := path.Len(), prefix.Len()
	if xn > pn {
		return false
	}
	if prefix.flags&flagPrefix != 0 && xn == pn && path.flags&flagPrefix == 0 {
		return false
	}
	for i := range xn {
		if path.At(i) != prefix.At(i) {
			return false
		}
	}
	return true
}

// HasPrefix returns true if t has the specified prefix.
func (t T) HasPrefix(prefix T) bool {
	return HasPrefix(t, prefix)
}

// TrimPrefix removes the specified prefix from path. It returns the empty T{}
// if path and prefix are identical.
func TrimPrefix(path, prefix T) T {
	if prefix.IsEmpty() {
		return path
	}
	if !HasPrefix(path, prefix) {
		return path
	}
	pn, xn := path.Len(), prefix.Len()
	if pn == xn {
		if path.flags&flagPrefix != 0 && prefix.flags&flagPrefix == 0 {
			// e.g. TrimPrefix("/a/", "/a") -> "/"
			return T{
				data:  string(path.separator()),
				seps:  []uint32{0},
				sep:   path.separator(),
				flags: flagNonEmpty | flagAbsolute | flagPrefix | flagRoot,
			}
		}
		return T{}
	}
	// Remainder starts at component xn.
	sep := path.separator()
	sepLen := path.sepLen()
	// Find byte offset in path.data of component xn (or the separator before it
	// if prefix was not a prefix path).
	firstInternal := 0
	if path.IsAbsolute() {
		firstInternal = 1
	}
	var start int
	var absFlag pathFlags
	switch {
	case xn == 0:
		// prefix is root "/": remainder is relative without leading sep.
		start = int(path.seps[0]) + sepLen
	case prefix.flags&flagPrefix != 0:
		// prefix ended with sep, so trim that sep too -> relative remainder.
		start = int(path.seps[firstInternal+xn-1]) + sepLen
	default:
		// prefix did not end with sep, so keep the sep before component xn -> absolute remainder.
		start = int(path.seps[firstInternal+xn-1])
		absFlag = flagAbsolute
	}
	remData := path.data[start:]
	var remSeps []uint32
	sepStartIdx := firstInternal + xn
	if absFlag != 0 {
		sepStartIdx--
	}
	if sepStartIdx < len(path.seps) {
		remSeps = make([]uint32, len(path.seps)-sepStartIdx)
		for i, s := range path.seps[sepStartIdx:] {
			remSeps[i] = s - uint32(start) // #nosec G115
		}
	}
	flags := flagNonEmpty | absFlag | (path.flags & flagPrefix)
	return T{
		data:  remData,
		seps:  remSeps,
		sep:   sep,
		flags: flags,
	}
}

// TrimPrefix removes the specified prefix from t.
func (t T) TrimPrefix(prefix T) T {
	return TrimPrefix(t, prefix)
}

// HasSuffix returns true if t has the specified suffix.
func (t T) HasSuffix(suffix T) bool {
	if suffix.IsEmpty() {
		return true
	}
	if t.IsEmpty() {
		return false
	}
	tn, sn := t.Len(), suffix.Len()
	if sn > tn {
		return false
	}
	if (t.flags&flagPrefix != 0) != (suffix.flags&flagPrefix != 0) {
		return false
	}
	// An absolute suffix names a whole path: it can only match an absolute
	// t of the same length.
	if suffix.IsAbsolute() && (!t.IsAbsolute() || sn != tn) {
		return false
	}
	if suffix.IsRoot() {
		return t.IsRoot()
	}
	for i := range sn {
		if t.At(tn-1-i) != suffix.At(sn-1-i) {
			return false
		}
	}
	return true
}

// TrimSuffix removes the specified suffix from t. It returns the empty T{}
// if t and suffix are identical.
func (t T) TrimSuffix(suffix T) T {
	if suffix.IsEmpty() || !t.HasSuffix(suffix) {
		return t
	}
	tn, sn := t.Len(), suffix.Len()
	if tn == sn {
		if t.IsAbsolute() && !suffix.IsAbsolute() {
			sep := t.separator()
			return T{
				data:  string(sep),
				seps:  []uint32{0},
				sep:   sep,
				flags: flagNonEmpty | flagAbsolute | flagPrefix | flagRoot,
			}
		}
		return T{}
	}
	// Remainder keeps the first (tn - sn) components as a prefix.
	remCount := tn - sn
	firstInternal := 0
	if t.IsAbsolute() {
		firstInternal = 1
	}
	sepIdx := firstInternal + remCount - 1
	sepPos := int(t.seps[sepIdx])
	sepLen := t.sepLen()
	return T{
		data:  t.data[:sepPos+sepLen],
		seps:  t.seps[: sepIdx+1 : sepIdx+1],
		sep:   t.sep,
		flags: flagNonEmpty | flagPrefix | (t.flags & flagAbsolute),
	}
}

// LongestCommonPrefix returns the longest prefix common to the specified
// cloudpaths.
func LongestCommonPrefix(paths []T) T {
	switch len(paths) {
	case 0:
		return T{}
	case 1:
		return paths[0]
	}
	first := paths[0]
	if first.IsEmpty() {
		return T{}
	}
	abs := first.IsAbsolute()
	minLen := first.Len()
	for _, p := range paths[1:] {
		if p.IsEmpty() || p.IsAbsolute() != abs {
			return T{}
		}
		if l := p.Len(); l < minLen {
			minLen = l
		}
	}
	commonLen := commonPrefixCount(paths, minLen)
	if commonLen == 0 {
		if !abs {
			return T{}
		}
		sep := first.separator()
		return T{
			data:  string(sep),
			seps:  []uint32{0},
			sep:   sep,
			flags: flagNonEmpty | flagAbsolute | flagPrefix | flagRoot,
		}
	}
	isPrefix := commonLen < minLen || anyPrefixAt(paths, commonLen)
	firstInternal := 0
	if abs {
		firstInternal = 1
	}
	sepLen := first.sepLen()
	if isPrefix {
		sepIdx := firstInternal + commonLen - 1
		if sepIdx < len(first.seps) {
			sepPos := int(first.seps[sepIdx])
			return T{
				data:  first.data[:sepPos+sepLen],
				seps:  first.seps[: sepIdx+1 : sepIdx+1],
				sep:   first.sep,
				flags: flagNonEmpty | flagPrefix | (first.flags & flagAbsolute),
			}
		}
		// first had no trailing sep at commonLen (another path had trailing sep).
		return first.slicePrefix(commonLen).AsPrefix()
	}
	return first.slicePrefix(commonLen)
}

func commonPrefixCount(paths []T, minLen int) int {
	first := paths[0]
	for commonLen := range minLen {
		comp := first.At(commonLen)
		for _, p := range paths[1:] {
			if p.At(commonLen) != comp {
				return commonLen
			}
		}
	}
	return minLen
}

func anyPrefixAt(paths []T, length int) bool {
	for _, p := range paths {
		if p.Len() == length && p.flags&flagPrefix != 0 {
			return true
		}
	}
	return false
}

func (t T) slicePrefix(count int) T {
	if count == t.Len() && t.flags&flagPrefix == 0 {
		return t
	}
	firstInternal := 0
	if t.IsAbsolute() {
		firstInternal = 1
	}
	sepIdx := firstInternal + count - 1
	end := len(t.data)
	if sepIdx < len(t.seps) {
		end = int(t.seps[sepIdx])
	}
	var newSeps []uint32
	if sepIdx > 0 {
		newSeps = t.seps[:sepIdx:sepIdx]
	}
	return T{
		data:  t.data[:end],
		seps:  newSeps,
		sep:   t.sep,
		flags: flagNonEmpty | (t.flags & flagAbsolute),
	}
}

// LongestCommonSuffix returns the longest suffix common to the specified
// cloudpaths.
func LongestCommonSuffix(paths []T) T {
	switch len(paths) {
	case 0:
		return T{}
	case 1:
		return paths[0]
	}
	first := paths[0]
	if first.IsEmpty() {
		return T{}
	}
	wantPrefix := first.flags & flagPrefix
	minLen := first.Len()
	for _, p := range paths[1:] {
		if p.IsEmpty() || (p.flags&flagPrefix) != wantPrefix {
			return T{}
		}
		if l := p.Len(); l < minLen {
			minLen = l
		}
	}
	commonLen := commonSuffixCount(paths, minLen)
	if commonLen == 0 {
		return T{}
	}
	// Slice the last commonLen components from first.
	n := first.Len()
	if commonLen == n && allAbsoluteOfLen(paths, n) {
		return first
	}
	return first.sliceSuffix(commonLen, wantPrefix)
}

func (t T) sliceSuffix(count int, wantPrefix pathFlags) T {
	startIdx := t.Len() - count
	firstInternal := 0
	if t.IsAbsolute() {
		firstInternal = 1
	}
	var start int
	if startIdx == 0 {
		if t.IsAbsolute() {
			start = int(t.seps[0]) + t.sepLen()
		}
	} else {
		start = int(t.seps[firstInternal+startIdx-1]) + t.sepLen()
	}
	sepStart := firstInternal + startIdx
	var newSeps []uint32
	if sepStart < len(t.seps) {
		newSeps = make([]uint32, len(t.seps)-sepStart)
		for i, s := range t.seps[sepStart:] {
			newSeps[i] = s - uint32(start) // #nosec G115
		}
	}
	return T{
		data:  t.data[start:],
		seps:  newSeps,
		sep:   t.sep,
		flags: flagNonEmpty | wantPrefix,
	}
}

func commonSuffixCount(paths []T, minLen int) int {
	first := paths[0]
	fn := first.Len()
	for commonLen := range minLen {
		comp := first.At(fn - 1 - commonLen)
		for _, p := range paths[1:] {
			if p.At(p.Len()-1-commonLen) != comp {
				return commonLen
			}
		}
	}
	return minLen
}

func allAbsoluteOfLen(paths []T, n int) bool {
	for _, p := range paths {
		if !p.IsAbsolute() || p.Len() != n {
			return false
		}
	}
	return true
}
