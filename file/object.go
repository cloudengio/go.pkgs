// Copyright 2023 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package file

import "cloudeng.io/file/objstore"

// ObjectFS represents a writeable object store.
//
// Deprecated: use cloudeng.io/file/objstore.ObjectFS. This alias will be
// removed once its remaining users have migrated.
type ObjectFS = objstore.ObjectFS
