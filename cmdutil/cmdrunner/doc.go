// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

// Package cmdrunner provides a monadic, fluent API for executing chains of
// subcommands and custom steps in sequence, with pluggable execution
// (OS process execution, dry-run, and test fakes), per-step timing and
// verbose reporting, directory scoping, concurrent directory fan-out, and
// optional template/environment argument expansion.
package cmdrunner
