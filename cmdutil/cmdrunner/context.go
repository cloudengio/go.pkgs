// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdrunner

import (
	"context"
	"os"
)

type dirKey struct{}

// ContextWithDir returns a new context carrying dir as the working directory
// for commands executed by cmdrunner.
func ContextWithDir(ctx context.Context, dir string) context.Context {
	return context.WithValue(ctx, dirKey{}, dir)
}

// DirFromContext returns the working directory stored in ctx by ContextWithDir,
// or an empty string if none was set.
func DirFromContext(ctx context.Context) string {
	dir, _ := ctx.Value(dirKey{}).(string)
	return dir
}

// AppendToOSEnv returns a copy of os.Environ() with v appended.
func AppendToOSEnv(v ...string) []string {
	env := os.Environ()
	out := make([]string, len(env), len(env)+len(v))
	copy(out, env)
	return append(out, v...)
}
