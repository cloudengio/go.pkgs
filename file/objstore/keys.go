// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package objstore

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"path"
	"strings"
)

// ValidateKey returns an error wrapping ErrInvalidKey unless key is a
// non-empty, relative, '/' separated name whose segments are non-empty, do
// not start with '.' (which is reserved for use by implementations) and do
// not contain NUL or '\' characters.
func ValidateKey(key string) error {
	if key == "" {
		return fmt.Errorf("%w: empty key", ErrInvalidKey)
	}
	for seg := range strings.SplitSeq(key, "/") {
		if seg == "" || seg[0] == '.' || strings.ContainsAny(seg, "\x00\\") {
			return fmt.Errorf("%w: %q", ErrInvalidKey, key)
		}
	}
	return nil
}

// maxReadableKeyLen is the maximum length of the readable portion of keys
// created by HashedKey.
const maxReadableKeyLen = 64

// HashedKey returns a valid key, below prefix, that uniquely identifies
// parts. Distinct values of parts always yield distinct keys (with
// overwhelming probability), even when they contain characters that are not
// valid in keys. The key is made up of a readable, sanitized, form of parts
// followed by a digest of parts. prefix must be empty or a valid key.
func HashedKey(prefix string, parts ...string) string {
	h := sha256.New()
	var readable strings.Builder
	for i, p := range parts {
		// Length prefixing makes the encoding of parts unambiguous.
		_ = binary.Write(h, binary.BigEndian, uint64(len(p)))
		h.Write([]byte(p))
		if i > 0 {
			readable.WriteByte('_')
		}
		readable.WriteString(p)
	}
	name := sanitize(readable.String())
	digest := hex.EncodeToString(h.Sum(nil)[:16])
	if name == "" {
		name = digest
	} else {
		name += "-" + digest
	}
	if prefix == "" {
		return name
	}
	return path.Join(prefix, name)
}

func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		if b.Len() >= maxReadableKeyLen {
			break
		}
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || (r == '.' && b.Len() > 0) {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}
