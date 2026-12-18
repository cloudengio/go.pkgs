// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package keys

import (
	"bytes"
	"testing"
)

// Clear zeroes the bytes that the store holds, not copies of them.
func TestClearZeroesStoredTokens(t *testing.T) {
	ims := NewInMemoryKeyStore()
	ims.Add(NewInfo("u", "a", []byte("secret")))
	held := ims.keys[KeySpec{User: "u", ID: "a"}].token
	ims.Clear()
	if !bytes.Equal(held, make([]byte, len(held))) {
		t.Errorf("Clear left the stored token: %q", held)
	}
}
