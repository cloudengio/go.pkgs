// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package pagedlog_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cloudeng.io/logging/pagedlog"
)

// BenchmarkLongLine measures reading past a line much longer than a chunk,
// which must be linear, not quadratic, in the line's length.
func BenchmarkLongLine(b *testing.B) {
	for _, mb := range []int{1, 16} {
		name := filepath.Join(b.TempDir(), "log.jsonl")
		data := `{"n":0}` + "\n" + `{"pad":"` + strings.Repeat("x", mb<<20) + `"}` + "\n" + `{"n":1}` + "\n"
		if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
			b.Fatal(err)
		}
		r := pagedlog.NewReader[rec](pagedlog.JSONDecoder[rec](), []string{name})
		b.Run(fmt.Sprintf("%dMiB", mb), func(b *testing.B) {
			b.SetBytes(int64(len(data)))
			for b.Loop() {
				if _, err := r.Latest(b.Context(), 10); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
