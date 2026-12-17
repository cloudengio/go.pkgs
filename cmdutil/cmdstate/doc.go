// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

// Package cmdstate provides persistent, observable application state backed by
// cloudeng.io/file/objstore and broadcast to subscribers via
// cloudeng.io/sync/patterns.PubSub.
//
// It offers two models sharing the same codec, options, and ordered broadcast
// machinery:
//   - Store[T] manages a single typed state value at one objstore key, ideal
//     for CLI/TUI settings, selections, and single-document application state.
//   - Collection[T] manages multiple independent keyed items under a common
//     prefix, suitable for multi-entity TUI views or web applications.
package cmdstate
