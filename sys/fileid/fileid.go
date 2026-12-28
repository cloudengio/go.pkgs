// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

// Package fileid identifies files by their identity in the file system,
// rather than by their names, so that a file can be recognised after it has
// been renamed, and distinguished from a new file of the same name.
//
// An ID is made up of a file's device (volume on Windows), its inode (file
// index on Windows) and, where the operating system and file system record
// one, its birth (creation) time. The device is needed since inodes are
// unique only within a file system, and the birth time since file systems
// reuse the inodes of deleted files: a new file that reuses an inode will
// almost always have a different birth time. The birth time is available on
// Darwin, FreeBSD, NetBSD and Windows, and on Linux where the kernel (4.11
// or later) and file system support statx and record it. It is zero on
// other systems.
//
// An ID is not guaranteed to be unique over time. A file created within the
// same tick of a coarse file system clock as a deleted file whose inode it
// reuses may have the same ID, as may a file whose birth time has been set
// explicitly, as some copy and backup tools do. On Windows, NTFS may give a
// new file the creation time of a recently deleted or renamed file of the
// same name (file system tunneling), but its file index then differs since
// it includes a sequence number.
package fileid

import "os"

// ID identifies a file. IDs are comparable.
type ID struct {
	// Device is the device, or volume serial number on Windows, of the
	// file system holding the file.
	Device uint64
	// Inode is the file's inode, or file index on Windows.
	Inode uint64
	// Birth is the file's birth (creation) time, in nanoseconds since the
	// Unix epoch, or zero if it is not known.
	Birth int64
}

// HasBirthTime reports whether id includes the file's birth time.
func (id ID) HasBirthTime() bool {
	return id.Birth != 0
}

// Get returns the identity and size of the open file f, using a single
// system call where possible.
func Get(f *os.File) (ID, int64, error) {
	return get(f)
}

// Stat returns the identity and size of the named file, following symbolic
// links.
func Stat(name string) (ID, int64, error) {
	return stat(name)
}
