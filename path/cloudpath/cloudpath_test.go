// Copyright 2020 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cloudpath_test

import (
	"fmt"
	"math/rand"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"cloudeng.io/errors"
	"cloudeng.io/path/cloudpath"
)

func TestSplitJoin(t *testing.T) {
	j := joinComponents
	for i, tc := range []struct {
		path               string
		comps              []string
		absolute, filepath bool
		joined             string
	}{
		{"", nil, false, false, ""},
		{j(sep), nil, true, false, sep},
		{j(sep, "a"), []string{"a"}, true, true, j(sep, "a")},
		{j(sep, "a", sep), []string{"a"}, true, false, j(sep, "a", sep)},
		{"a", []string{"a"}, false, true, "a"},
		{j("a", sep), []string{"a"}, false, false, j("a", sep)},
		{j(sep, "a", sep, "bc"), []string{"a", "bc"}, true, true, j(sep, "a", sep, "bc")},
		{j(sep, "a", sep, "bc", sep), []string{"a", "bc"}, true, false, j(sep, "a", sep, "bc", sep)},
		{j("a", sep, "bc"), []string{"a", "bc"}, false, true, j("a", sep, "bc")},
		{j("a", sep, "bc", sep), []string{"a", "bc"}, false, false, j("a", sep, "bc", sep)},

		// Add in some repeat separators.
		{"", nil, false, false, ""},
		{j(sep, sep), nil, true, false, sep},
		{j(sep, sep, "a"), []string{"a"}, true, true, j(sep, "a")},
		{j(sep, sep, "a", sep), []string{"a"}, true, false, j(sep, "a", sep)},
		{"a", []string{"a"}, false, true, "a"},
		{j(sep, sep, "a", sep, sep, sep), []string{"a"}, true, false, j(sep, "a", sep)},
		{"a", []string{"a"}, false, true, "a"},
		{j("a", sep, sep), []string{"a"}, false, false, j("a", sep)},
		{j(sep, sep, "a", sep, sep, "bc"), []string{"a", "bc"}, true, true, j(sep, "a", sep, "bc")},
		{j(sep, "a", sep, sep, "bc", sep), []string{"a", "bc"}, true, false, j(sep, "a", sep, "bc", sep)},
		{j("a", sep, sep, "bc"), []string{"a", "bc"}, false, true, j("a", sep, "bc")},
		{j("a", sep, "bc", sep, sep), []string{"a", "bc"}, false, false, j("a", sep, "bc", sep)},
	} {
		path := cloudpath.Split(tc.path, filepath.Separator)
		if got := slices.Collect(path.Components()); !slices.Equal(got, tc.comps) {
			t.Errorf("%v: components got %#v, want %#v", i, got, tc.comps)
		}
		if got, want := path.Len(), len(tc.comps); got != want {
			t.Errorf("%v: len got %v, want %v", i, got, want)
		}
		if got, want := path.IsAbsolute(), tc.absolute; got != want {
			t.Errorf("%v: got %v, want %v", i, got, want)
		}
		if got, want := path.IsFilepath(), tc.filepath; got != want {
			t.Errorf("%v: got %v, want %v", i, got, want)
		}
		if got, want := path.Join(filepath.Separator), tc.joined; got != want {
			t.Errorf("%v: got %v, want %v", i, got, want)
		}
	}

	if got, want := cloudpath.Split("/", '/').IsRoot(), true; got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	if got, want := cloudpath.Split("/a", '/').IsRoot(), false; got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

type matcherTestSpec struct {
	input                                   string
	scheme, host, region, volume, path, key string
	separator                               rune
	parameters                              map[string][]string
}

func testMatcher(fn cloudpath.Matcher, testSpecs []matcherTestSpec) error {
	return testMatcherSpec([]cloudpath.Matcher{fn}, testSpecs)
}

func testMatcherSpec(ms cloudpath.MatcherSpec, testSpecs []matcherTestSpec) error {
	errs := &errors.M{}
	for i, tc := range testSpecs {
		if tc.parameters == nil {
			tc.parameters = map[string][]string{}
		}
		testSpecs[i] = tc
	}
	for i, tc := range testSpecs {
		match := ms.Match(tc.input)
		if len(match.Matched) == 0 {
			errs.Append(fmt.Errorf("%v: %v: no match", i, tc.input))
			continue
		}
		scheme := match.Scheme
		volume := match.Volume
		region := match.Region
		host := match.Host
		key, ksep := match.Key, match.Separator
		path := match.Path
		parameters := match.Parameters
		if parameters == nil {
			parameters = map[string][]string{}
		}
		if got, want := match.Matched, tc.input; got != want {
			errs.Append(fmt.Errorf("%v: %v: matched: got %v, want %v", i, tc.input, got, want))
		}
		if got, want := scheme, tc.scheme; got != want {
			errs.Append(fmt.Errorf("%v: %v: scheme: got %v, want %v", i, tc.input, got, want))
		}
		if got, want := volume, tc.volume; got != want {
			errs.Append(fmt.Errorf("%v: %v: volume: got %v, want %v", i, tc.input, got, want))
		}
		if got, want := host, tc.host; got != want {
			errs.Append(fmt.Errorf("%v: %v: host: got %v, want %v", i, tc.input, got, want))
		}
		if got, want := region, tc.region; got != want {
			errs.Append(fmt.Errorf("%v: %v: region: got %v, want %v", i, tc.input, got, want))
		}
		if got, want := path, tc.path; got != want {
			errs.Append(fmt.Errorf("%v: %v: path: got %v, want %v", i, tc.input, got, want))
		}
		if got, want := key, tc.key; got != want {
			errs.Append(fmt.Errorf("%v: %v: key: got %v, want %v", i, tc.input, got, want))
		}
		if got, want := ksep, tc.separator; got != want {
			errs.Append(fmt.Errorf("%v: %v: key separator: got %v, want %v", i, tc.input, got, want))
		}
		if got, want := parameters, tc.parameters; !reflect.DeepEqual(got, want) {
			errs.Append(fmt.Errorf("%v: %v: parameters: got %v, want %v", i, tc.input, got, want))
		}
	}
	return errs.Err()
}

func testNoMatch(fn cloudpath.Matcher, testCases []string) error {
	errs := &errors.M{}
	for i, tc := range testCases {
		if m := fn(tc); len(m.Matched) > 0 {
			errs.Append(fmt.Errorf("%v: unexpected match for %q: %v", i, tc, m.Scheme))
		}
	}
	return errs.Err()
}

func TestLongestPrefixSuffix(t *testing.T) {
	ij := func(paths ...string) []cloudpath.T {
		r := []cloudpath.T{}
		for _, p := range paths {
			r = append(r, cloudpath.Split(p, '/'))
		}
		return r
	}
	oj := func(path string) cloudpath.T {
		if len(path) == 0 {
			return cloudpath.T{}
		}
		return cloudpath.Split(path, '/')
	}
	for i, tc := range []struct {
		input          []cloudpath.T
		prefix, suffix cloudpath.T
	}{
		{nil, oj(""), oj("")},
		{ij("", ""), oj(""), oj("")},
		{ij("a"), oj("a"), oj("a")},
		{ij("a", ""), oj(""), oj("")},
		{ij("a", "aa"), oj(""), oj("")},
		{ij("a/aa", "aa/aaa"), oj(""), oj("")},
		{ij("a/b", "a"), oj("a"), oj("")},
		{ij("a/b", "a/"), oj("a/"), oj("")},
		{ij("a/b/c", "a/b"), oj("a/b"), oj("")},
		{ij("a/b/c/", "a/b/"), oj("a/b/"), oj("")},
		{ij("/a/b/c/", "/a/b/"), oj("/a/b/"), oj("")},
		{ij("/a/b/c/x/y", "/a/b/x/y"), oj("/a/b/"), oj("x/y")},
		{ij("/a/b/c/x/y/", "/a/b/x/y/"), oj("/a/b/"), oj("x/y/")},
		{ij("/a/b/c/x/y/", "/a/b/x/y/", "/a/b/z/x/y/"), oj("/a/b/"), oj("x/y/")},
		{ij("/a/b/c/x/y/", "/a/b/x/y/", "/a/b/z/A/y/"), oj("/a/b/"), oj("y/")},
	} {
		if got, want := cloudpath.LongestCommonPrefix(tc.input), tc.prefix; !got.Equal(want) {
			t.Errorf("%v: prefix: got %#v, want %#v", i, got, want)
		}
		if got, want := cloudpath.LongestCommonSuffix(tc.input), tc.suffix; !got.Equal(want) {
			t.Errorf("%v: suffix: got %#v, want %#v", i, got, want)
		}
	}
}

func TestPrefix(t *testing.T) {
	sl := func(p string) cloudpath.T {
		return cloudpath.Split(p, '/')
	}
	for i, tc := range []struct {
		input   cloudpath.T
		prefix  cloudpath.T
		trimmed cloudpath.T
		has     bool
	}{
		{sl(""), sl(""), sl(""), true},
		{sl(""), sl("a"), sl(""), false},
		{sl("a"), sl(""), sl("a"), true},
		{sl("a"), sl("b"), sl("a"), false},

		{sl("a"), sl("a"), sl(""), true},
		{sl("a"), sl("/a"), sl("a"), false},
		{sl("a"), sl("a/"), sl("a"), false},
		{sl("/a"), sl("a"), sl("/a"), false},
		{sl("/a"), sl("/a"), sl(""), true},
		{sl("/a"), sl("a/"), sl("/a"), false},

		{sl("a/b"), sl("/a"), sl("a/b"), false},
		{sl("a/b"), sl("a"), sl("/b"), true},
		{sl("a/b"), sl("a/"), sl("b"), true},
		{sl("a/b/"), sl("/a"), sl("a/b/"), false},
		{sl("a/b/"), sl("a"), sl("/b/"), true},
		{sl("a/b/"), sl("a/"), sl("b/"), true},

		{sl("a/b/c"), sl("/a"), sl("a/b/c"), false},
		{sl("a/b/c"), sl("a"), sl("/b/c"), true},
		{sl("a/b/c"), sl("a/"), sl("b/c"), true},
		{sl("a/b/c/"), sl("/a"), sl("a/b/c/"), false},
		{sl("a/b/c/"), sl("a"), sl("/b/c/"), true},
		{sl("a/b/c/"), sl("a/"), sl("b/c/"), true},

		{sl("a/b/c"), sl("/a/b"), sl("a/b/c"), false},
		{sl("a/b/c"), sl("a/b"), sl("/c"), true},
		{sl("a/b/c"), sl("a/b/"), sl("c"), true},
		{sl("a/b/c/"), sl("/a/b"), sl("a/b/c/"), false},
		{sl("a/b/c/"), sl("a/b"), sl("/c/"), true},
		{sl("a/b/c/"), sl("a/b"), sl("/c/"), true},

		{sl("/a/b/c"), sl("/a"), sl("/b/c"), true},
		{sl("/a/b/c"), sl("/a/"), sl("b/c"), true},
		{sl("/a/b/c"), sl("/a/b"), sl("/c"), true},
		{sl("/a/b/c"), sl("/a/b/"), sl("c"), true},
	} {
		if got, want := cloudpath.HasPrefix(tc.input, tc.prefix), tc.has; got != want {
			t.Errorf("%v: got %v, want %v", i, got, want)
		}
		if got, want := cloudpath.TrimPrefix(tc.input, tc.prefix), tc.trimmed; !got.Equal(want) {
			t.Errorf("%v: got %#v, want %#v", i, got, want)
		}
	}
	for i, tc := range []struct {
		input  cloudpath.T
		prefix cloudpath.T
	}{
		{sl(""), sl("")},
		{sl("a"), sl("")},
		{sl("a/"), sl("a/")},
		{sl("/a/"), sl("/a/")},
		{sl("/a/b/c"), sl("/a/b/")},
		{sl("/a/b/c/"), sl("/a/b/c/")},
	} {
		if got, want := tc.input.Prefix(), tc.prefix; !got.Equal(want) {
			t.Errorf("%v: got %#v, want %#v", i, got, want)
		}
	}
	for i, tc := range []struct {
		input    cloudpath.T
		prefix   cloudpath.T
		filepath cloudpath.T
	}{
		{sl(""), sl(""), sl("")},
		{sl("a"), sl("a/"), sl("a")},
		{sl("a/"), sl("a/"), sl("a")},
	} {
		if got, want := tc.input.AsPrefix(), tc.prefix; !got.Equal(want) {
			t.Errorf("%v: got %#v, want %#v", i, got, want)
		}
		if got, want := tc.input.AsFilepath(), tc.filepath; !got.Equal(want) {
			t.Errorf("%v: got %#v, want %#v", i, got, want)
		}
	}
}

func TestSuffix(t *testing.T) {
	sl := func(p string) cloudpath.T {
		return cloudpath.Split(p, '/')
	}
	for i, tc := range []struct {
		input   cloudpath.T
		suffix  cloudpath.T
		trimmed cloudpath.T
		has     bool
	}{
		{sl(""), sl(""), sl(""), true},
		{sl(""), sl("a"), sl(""), false},
		{sl("a"), sl(""), sl("a"), true},
		{sl("a"), sl("b"), sl("a"), false},
		{sl("a/b"), sl("a/b"), sl(""), true},
		{sl("a/b"), sl("a/b/"), sl("a/b"), false},
		{sl("a/b/"), sl("a/b"), sl("a/b/"), false},
		{sl("a/b/"), sl("a/b/"), sl(""), true},
		{sl("/a/b"), sl("a/b"), sl("/"), true},
		{sl("/a/b"), sl("a/b/"), sl("/a/b"), false},
		{sl("/a/b/"), sl("a/b"), sl("/a/b/"), false},
		{sl("/a/b/"), sl("a/b/"), sl("/"), true},

		// An absolute suffix matches only the whole of an absolute path.
		{sl("/a/b/c"), sl("/b/c"), sl("/a/b/c"), false},
		{sl("a/b/c"), sl("/b/c"), sl("a/b/c"), false},
		{sl("/a/b/c/"), sl("/b/c/"), sl("/a/b/c/"), false},
		{sl("/a/b/c"), sl("/a/b/c"), sl(""), true},
		{sl("a/b/c"), sl("/a/b/c"), sl("a/b/c"), false},
	} {
		if got, want := tc.input.HasSuffix(tc.suffix), tc.has; got != want {
			t.Errorf("%v: got %v, want %v", i, got, want)
		}
		if got, want := tc.input.TrimSuffix(tc.suffix), tc.trimmed; !got.Equal(want) {
			t.Errorf("%v: got %#v, want %#v", i, got, want)
		}
	}
	for i, tc := range []struct {
		input cloudpath.T
		base  string
	}{
		{sl(""), ""},
		{sl("a"), "a"},
		{sl("/a"), "a"},
		{sl("/a/"), ""},
	} {
		if got, want := tc.input.Base(), tc.base; !reflect.DeepEqual(got, want) {
			t.Errorf("%v: got %#v, want %#v", i, got, want)
		}
	}
}

func TestPop(t *testing.T) {
	sl := func(p string) cloudpath.T {
		return cloudpath.Split(p, '/')
	}
	for i, tc := range []struct {
		input     cloudpath.T
		remainder cloudpath.T
		popped    string
	}{
		{sl(""), sl(""), ""},
		{sl("/"), sl("/"), ""},
		{sl("./"), sl(""), "."},
		{sl("a"), sl(""), "a"},
		{sl("a/b"), sl("a/"), "b"},
		{sl("a/b/c"), sl("a/b/"), "c"},
		{sl("a/"), sl(""), "a"},
		{sl("a/b/"), sl("a/"), "b"},
		{sl("a/b/c/"), sl("a/b/"), "c"},
		{sl("/a/"), sl("/"), "a"},
		{sl("/a/b/"), sl("/a/"), "b"},
		{sl("/a/b/c/"), sl("/a/b/"), "c"},
	} {
		rem, popped := tc.input.Pop()
		if got, want := rem, tc.remainder; !got.Equal(want) {
			t.Errorf("%v: got %#v, want %#v", i, got, want)
		}
		if got, want := popped, tc.popped; got != want {
			t.Errorf("%v: got %v, want %v", i, got, want)
		}
		if got, want := rem.IsFilepath(), false; got != want {
			t.Errorf("%v: got %v, want %v", i, got, want)
		}
	}
}

func TestPush(t *testing.T) {
	sl := func(p string) cloudpath.T {
		return cloudpath.Split(p, '/')
	}
	for i, tc := range []struct {
		input  cloudpath.T
		push   string
		pushed cloudpath.T
	}{

		{sl(""), "b", sl("b")},
		{sl("/"), "b", sl("/b")},
		{sl("a"), "b", sl("a/b")},
		{sl("/a"), "b", sl("/a/b")},
		{sl("a/"), "b", sl("a/b")},
		{sl("/a/"), "b", sl("/a/b")},

		// Components are split as Split would, and are relative.
		{sl(""), "/b/c/", sl("b/c")},
		{sl("/"), "b/c", sl("/b/c")},
		{sl("a"), "b//c", sl("a/b/c")},
		{sl("/a/"), "//b///c//", sl("/a/b/c")},
		{sl("a/b/"), "c/d", sl("a/b/c/d")},
	} {
		pushed := tc.input.Push(tc.push)
		if got, want := pushed, tc.pushed; !got.Equal(want) {
			t.Errorf("%v: got %#v, want %#v", i, got, want)
		}
		if got, want := pushed.IsFilepath(), true; got != want {
			t.Errorf("%v: got %v, want %v", i, got, want)
		}
	}
	for i, tc := range []struct {
		input  cloudpath.T
		pushed cloudpath.T
	}{
		{sl(""), sl("")},
		{sl("/"), sl("/")},
		{sl("a"), sl("a")},
		{sl("/a"), sl("/a")},
		{sl("a/"), sl("a")},
		{sl("/a/"), sl("/a")},
	} {
		pushed := tc.input.Push("")
		if got, want := pushed, tc.pushed; !got.Equal(want) {
			t.Errorf("%v: got %#v, want %#v", i, got, want)
		}
		if got, want := pushed, tc.input.AsFilepath(); !got.Equal(want) {
			t.Errorf("%v: got %#v, want %#v", i, got, want)
		}
	}
}

func TestString(t *testing.T) {
	for i, tc := range []struct {
		input  string
		output string
	}{
		{"", ""},
		{"+", "/"},
		{"+a", "/a"},
		{"+a+bb", "/a/bb"},
		{"+a+bb+", "/a/bb/"},
	} {
		if got, want := cloudpath.Split(tc.input, '+').String(), tc.output; got != want {
			t.Errorf("%v: got %#v, want %#v", i, got, want)
		}
	}
}

func TestComponentsAndBounds(t *testing.T) {
	p := cloudpath.Split("/a/bb/ccc/", '/')
	if got := slices.Collect(p.Components()); !slices.Equal(got, []string{"a", "bb", "ccc"}) {
		t.Errorf("Components: %v", got)
	}
	if got := slices.Collect(p.BackwardComponents()); !slices.Equal(got, []string{"ccc", "bb", "a"}) {
		t.Errorf("BackwardComponents: %v", got)
	}
	if p.HasPrefix(cloudpath.Split("/a/bb/ccc/dddd", '/')) {
		t.Error("longer prefix matched")
	}
	if p.HasSuffix(cloudpath.Split("x/a/bb/ccc/", '/')) {
		t.Error("longer suffix matched")
	}
	lcp := cloudpath.LongestCommonPrefix([]cloudpath.T{
		cloudpath.Split("/a/b/c", '/'),
		cloudpath.Split("/a", '/'),
	})
	if !lcp.Equal(cloudpath.Split("/a", '/')) {
		t.Errorf("LongestCommonPrefix shorter path: got %v", lcp)
	}
}

// collapse is the normalization that Split applies to a path.
func collapse(s string) string {
	for strings.Contains(s, "//") {
		s = strings.ReplaceAll(s, "//", "/")
	}
	return s
}

func components(s string) []string {
	var out []string
	for c := range strings.SplitSeq(s, "/") {
		if c != "" {
			out = append(out, c)
		}
	}
	return out
}

// TestOperationInvariants compares the operations on T, which work on an
// index of separator offsets, with the same operations on the strings and the
// component lists, for random paths. Every T that is derived must also be
// the same as splitting its own string form.
func TestOperationInvariants(t *testing.T) {
	r := rand.New(rand.NewSource(1)) // #nosec G404 -- a fixed seed is wanted.
	parts := []string{"a", "b", "ab", "/", "/", "//", "c"}
	gen := func() string {
		var sb strings.Builder
		for range r.Intn(6) {
			sb.WriteString(parts[r.Intn(len(parts))])
		}
		return sb.String()
	}
	for range 20000 {
		in := gen()
		p := cloudpath.Split(in, '/')
		checkSplit(t, in, p)
		if p.IsEmpty() {
			continue
		}
		checkDerived(t, in, p)
		checkPush(t, in, p, gen())
		checkHasPrefixSuffix(t, p, cloudpath.Split(gen(), '/'))
	}
}

func checkSplit(t *testing.T, in string, p cloudpath.T) {
	t.Helper()
	want := collapse(in)
	if got := p.String(); got != want {
		t.Fatalf("String(%q) = %q, want %q", in, got, want)
	}
	wc := components(want)
	if got := slices.Collect(p.Components()); !slices.Equal(got, wc) || p.Len() != len(wc) {
		t.Fatalf("Components(%q) = %v, want %v", in, got, wc)
	}
	if got, w := p.Join('\\'), strings.ReplaceAll(want, "/", "\\"); got != w {
		t.Fatalf("Join(%q) = %q, want %q", in, got, w)
	}
}

func checkCanonical(t *testing.T, what, in string, got cloudpath.T) {
	t.Helper()
	if want := cloudpath.Split(got.String(), '/'); !want.Equal(got) {
		t.Errorf("%s(%q): %q is not canonical", what, in, got.String())
	}
}

func checkDerived(t *testing.T, in string, p cloudpath.T) {
	t.Helper()
	want := collapse(in)
	wc := components(want)
	checkCanonical(t, "AsPrefix", in, p.AsPrefix())
	checkCanonical(t, "AsFilepath", in, p.AsFilepath())
	checkCanonical(t, "Prefix", in, p.Prefix())
	if p.IsRoot() {
		return
	}
	if got := p.AsPrefix().AsFilepath().String(); got != strings.TrimSuffix(want, "/") {
		t.Fatalf("AsPrefix/AsFilepath(%q) = %q", in, got)
	}
	rem, base := p.Pop()
	checkCanonical(t, "Pop", in, rem)
	if base != wc[len(wc)-1] {
		t.Fatalf("Pop(%q) base = %q, want %q", in, base, wc[len(wc)-1])
	}
	if got := rem.Push(base).String(); got != strings.TrimSuffix(want, "/") {
		t.Fatalf("Pop/Push(%q) = %q", in, got)
	}
}

// checkPush pushes comp, which may contain interior separators.
func checkPush(t *testing.T, in string, p cloudpath.T, comp string) {
	t.Helper()
	pushed := p.Push(comp)
	checkCanonical(t, "Push", in+" + "+comp, pushed)
	want := slices.Concat(components(collapse(in)), components(comp))
	if got := slices.Collect(pushed.Components()); !slices.Equal(got, want) {
		t.Fatalf("Push(%q, %q) components = %v, want %v", in, comp, got, want)
	}
	if len(components(comp)) > 0 && !pushed.IsFilepath() {
		t.Fatalf("Push(%q, %q) is not a filepath", in, comp)
	}
}

// checkHasPrefixSuffix checks that a true result agrees with the component
// lists, an absolute suffix only matching the whole of an absolute path.
func checkHasPrefixSuffix(t *testing.T, p, q cloudpath.T) {
	t.Helper()
	if q.IsEmpty() {
		return
	}
	pc, qc := slices.Collect(p.Components()), slices.Collect(q.Components())
	if p.IsAbsolute() == q.IsAbsolute() && p.HasPrefix(q) {
		if len(qc) > len(pc) || !slices.Equal(pc[:len(qc)], qc) {
			t.Fatalf("HasPrefix(%q, %q) is true but the components differ", p, q)
		}
	}
	if p.HasSuffix(q) {
		if len(qc) > len(pc) || !slices.Equal(pc[len(pc)-len(qc):], qc) ||
			(q.IsAbsolute() && (!p.IsAbsolute() || len(qc) != len(pc))) {
			t.Fatalf("HasSuffix(%q, %q) is true but the components differ", p, q)
		}
	}
}
