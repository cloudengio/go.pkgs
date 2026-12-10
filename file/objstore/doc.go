// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

// Package objstore provides interfaces, implementations and helpers for
// storing small named objects such as session and login state, OAuth 2.0
// state and refresh tokens, key store items and leases.
//
// Two contracts are provided:
//
//   - ObjectFS offers no locking or atomicity guarantees and is intended
//     for bulk or cache storage where concurrent access either does not
//     occur or does not matter.
//   - Store offers atomic operations, conditional (compare-and-swap) writes
//     against an opaque Version, and an atomic single-use Take. Each Store
//     reports the Scope over which these guarantees hold: a single process,
//     all processes on a single host, or all clients.
//
// The Store contract is defined in terms of conditional operations rather
// than locks so that it can be implemented by backends that cannot hold
// locks, such as cloud object stores, as well as by local filesystems that
// use locks internally. Update, Acquire (leases) and Expiring (values with a
// time to live) are implemented once, in terms of Store, and hence work with
// any implementation.
//
// Locker is an interface for distributed locks that implementations of Store
// can use to extend their Scope, and NewLeaseLocker implements it using
// leases held in a Store.
//
// NewMemory provides an in-memory Store, FromObjectFS adapts an ObjectFS to
// a Store whose guarantees hold within a single process, and the localstore
// sub-package provides a Store backed by local files whose guarantees hold
// across all processes on a host. The objstoretest sub-package provides a
// conformance test suite for Store implementations.
package objstore
