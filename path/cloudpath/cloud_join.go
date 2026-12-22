// Copyright 2024 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cloudpath

import (
	"strings"
)

// JoinRaw joins the supplied components using the supplied separator
// without collapsing multiple contiguous separators, which is appropriate for
// cloud storage paths where repeated separators may be significant. It behaves
// as follows:
//   - empty components are ignored.
//   - trailing instances of sep are preserved.
//   - separators are added only when not already present as a trailing
//     character in the previous component and leading character in the
//     next component.
//   - a leading separator is ignored/removed if the previous component
//     ended with a separator and the next component starts with a separator.
func JoinRaw(sep byte, components ...string) string {
	size := 0
	for _, c := range components {
		size += len(c)
	}
	if size == 0 {
		return ""
	}
	joined := make([]byte, 0, size+len(components)-1)
	for _, c := range components {
		if len(c) == 0 {
			continue
		}
		if lj := len(joined); lj > 0 {
			ts := joined[lj-1] == sep
			ls := c[0] == sep
			if !ts && !ls {
				joined = append(joined, sep)
			}
			if ls && ts {
				c = c[1:]
			}
		}
		joined = append(joined, c...)
	}
	return string(joined)
}

// BaseRaw is like path.Base but for cloud storage paths which may include
// a scheme (eg. s3://). It does not support URI host names, parameters etc.
// In particular:
//   - the scheme parameter should include the trailing :// or be the
//     empty string.
//   - a trailing separator means that the path is a prefix with
//     an empty base and hence BaseRaw returns "".
//   - the returned basename never includes the supplied scheme.
func BaseRaw(scheme string, separator byte, path string) string {
	p := strings.TrimPrefix(path, scheme)
	idx := strings.LastIndexByte(p, separator)
	if idx < 0 {
		return p
	}
	return p[idx+1:]
}

// PrefixRaw is like path.Dir but for cloud storage paths which may include
// a scheme (eg. s3:///). It does not support URI host names, parameters etc.
// In particular:
//   - the scheme parameter should include the trailing :// or be the
//     empty string.
//   - the returned prefix never includes the supplied scheme.
//   - the returned prefix never includes a trailing separator.
func PrefixRaw(scheme string, separator byte, path string) string {
	p := strings.TrimPrefix(path, scheme)
	if len(p) > 0 && p[len(p)-1] == separator {
		p = p[:len(p)-1] // already a prefix
		return p
	}
	if idx := strings.LastIndexByte(p, separator); idx >= 0 {
		return p[:idx]
	}
	return ""
}
