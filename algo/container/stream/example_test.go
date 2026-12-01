// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package stream_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"cloudeng.io/algo/container/stream"
)

// lister stands in for a paginated API, such as a listing of files, whose
// results are fetched a page at a time.
type lister struct {
	names []string
	next  int
}

// popn is all that the stream's implementation need provide: it fills items
// with the next names, and says if there are no more.
func (l *lister) popn(_ context.Context, items []string) (int, bool, error) {
	n := copy(items, l.names[l.next:])
	l.next += n
	return n, l.next == len(l.names), nil
}

var names = []string{"a.txt", "b.txt", "c.txt", "d.txt", "e.txt"}

func ExampleScanner() {
	ctx := context.Background()
	l := &lister{names: names}

	// Batches of two names are requested, and the next batches fetched
	// whilst the names of the current one are being used.
	sc := stream.NewScanner(l.popn, stream.WithBatchSize(2), stream.WithPrefetch(1))
	defer sc.Close()
	for sc.Scan(ctx) {
		fmt.Println(sc.Data())
	}
	if err := sc.Err(); err != nil {
		fmt.Println("error:", err)
	}
	// Output:
	// a.txt
	// b.txt
	// c.txt
	// d.txt
	// e.txt
}

func ExampleIter() {
	ctx := context.Background()
	l := &lister{names: names}

	for name, err := range stream.Iter(ctx, l.popn, stream.WithBatchSize(2)) {
		if err != nil {
			fmt.Println("error:", err)
			break
		}
		fmt.Println(name)
		if name == "c.txt" {
			// Stopping early also stops the prefetching.
			break
		}
	}
	// Output:
	// a.txt
	// b.txt
	// c.txt
}

func ExamplePopNFrom() {
	ctx := context.Background()
	next := 0

	// A stream that can only supply one item at a time is adapted to a PopN
	// to be used with a Scanner or Iter.
	pop := func(context.Context) (string, bool, error) {
		if next == len(names) {
			return "", true, nil
		}
		next++
		return names[next-1], false, nil
	}
	sc := stream.NewScanner(stream.PopNFrom(pop))
	defer sc.Close()
	for sc.Scan(ctx) {
		fmt.Println(sc.Data())
	}
	// Output:
	// a.txt
	// b.txt
	// c.txt
	// d.txt
	// e.txt
}

// ExampleMap fetches the items of a stream concurrently, in order.
func ExampleMap() {
	ctx := context.Background()
	names := stream.FromSlice([]string{"a", "b", "c", "d"})
	fetch := func(_ context.Context, name string) (string, error) {
		return strings.ToUpper(name), nil // typically a slow, remote call.
	}
	sc := stream.Map(names, fetch, stream.WithConcurrency(2), stream.WithBatchSize(4))
	defer sc.Close()
	for sc.Scan(ctx) {
		fmt.Println(sc.Data())
	}
	// Output:
	// A
	// B
	// C
	// D
}

// ExampleNewIndexedScanner fetches the numbered pages of an API concurrently,
// returning the items in order.
func ExampleNewIndexedScanner() {
	ctx := context.Background()
	pages := [][]string{{"a", "b"}, {"c", "d"}, {"e"}}
	page := func(_ context.Context, seq int, items []string) (int, bool, error) {
		if seq >= len(pages) {
			return 0, true, nil
		}
		return copy(items, pages[seq]), false, nil // typically a remote call.
	}
	sc := stream.NewIndexedScanner(page, stream.WithConcurrency(2), stream.WithBatchSize(2))
	defer sc.Close()
	for sc.Scan(ctx) {
		fmt.Println(sc.Data())
	}
	// Output:
	// a
	// b
	// c
	// d
	// e
}

func compressed(text string) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write([]byte(text)) //nolint:errcheck
	zw.Close()
	return buf.Bytes()
}

// Wrapping a decompressor overlaps decompression with the processing of its
// output.
func ExampleNewReader_decompressor() {
	zr, err := gzip.NewReader(bytes.NewReader(compressed("decompressed in the background\n")))
	if err != nil {
		panic(err)
	}
	rd := stream.NewReader(zr)
	defer rd.Close()
	io.Copy(os.Stdout, rd) //nolint:errcheck
	// Output: decompressed in the background
}

// Wrapping the source of a decompressor overlaps reading the source, from
// disk or the network, with decompression.
func ExampleNewReader_source() {
	src := stream.NewReader(bytes.NewReader(compressed("read in the background\n")))
	defer src.Close()
	zr, err := gzip.NewReader(src)
	if err != nil {
		panic(err)
	}
	io.Copy(os.Stdout, zr) //nolint:errcheck,gosec // G110 does not apply to a fixed example.
	// Output: read in the background
}
