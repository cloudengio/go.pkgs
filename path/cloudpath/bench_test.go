// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cloudpath_test

import (
	"testing"

	"cloudeng.io/path/cloudpath"
)

func BenchmarkSplit(b *testing.B) {
	const p = "/a/b/c/d/e/f/g/h/file.txt"
	b.ReportAllocs()
	for b.Loop() {
		_ = cloudpath.Split(p, '/')
	}
}

func BenchmarkJoin(b *testing.B) {
	p := cloudpath.Split("/a/b/c/d/e/f/g/h/file.txt", '/')
	b.ReportAllocs()
	for b.Loop() {
		_ = p.Join('/')
	}
}

func BenchmarkPrefixPop(b *testing.B) {
	p := cloudpath.Split("/a/b/c/d/e/f/g/h/file.txt", '/')
	b.ReportAllocs()
	for b.Loop() {
		pref, base := p.Pop()
		_ = pref.Base()
		_ = base
	}
}

func BenchmarkHasPrefix(b *testing.B) {
	p := cloudpath.Split("/a/b/c/d/e/f/g/h/file.txt", '/')
	pref := cloudpath.Split("/a/b/c/d/", '/')
	b.ReportAllocs()
	for b.Loop() {
		_ = p.HasPrefix(pref)
	}
}

func BenchmarkLongestCommonPrefix(b *testing.B) {
	paths := []cloudpath.T{
		cloudpath.Split("/a/b/c/d/e/f/g/1", '/'),
		cloudpath.Split("/a/b/c/d/e/f/g/2", '/'),
		cloudpath.Split("/a/b/c/d/e/x/y/3", '/'),
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = cloudpath.LongestCommonPrefix(paths)
	}
}
