// Copyright 2020 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cloudpath

import (
	"net/url"
	"strings"
)

// GoogleCloudStorageMatcher implements Matcher for Google Cloud Storage
// object names. It returns GoogleCloudStorage for its scheme result.
func GoogleCloudStorageMatcher(p string) Match {
	m := Match{
		Matched:   p,
		Scheme:    GoogleCloudStorage,
		Separator: '/',
	}
	if len(p) >= 5 && p[0:5] == "gs://" {
		m.Path = p[5:]
		m.Volume, m.Key = bucketAndKey(m.Path, byte(m.Separator))
		return m
	}
	u, err := url.Parse(p)
	if err != nil {
		return Match{}
	}
	m.Parameters = parametersFromQuery(u)
	switch u.Scheme {
	case "http", "https":
	default:
		return Match{}
	}
	m.Host = u.Host
	m.Path = u.Path
	switch u.Host {
	default:
		return Match{}
	case "storage.cloud.google.com":
		// https://storage.cloud.google.com/[BUCKET_NAME]/[OBJECT_NAME]
		m.Volume, m.Key = bucketAndKey(u.Path, byte(m.Separator))
		return m
	case "storage.googleapis.com":
		/*
			https://storage.googleapis.com/storage/v1/PATH_TO_RESOURCE
			https://storage.googleapis.com/batch/storage/v1/PATH_TO_RESOURCE
			https://storage.googleapis.com/download/storage/v1/b/BUCKET_NAME/o/OBJECT_NAME?alt=media
			https://storage.googleapis.com/upload/storage/v1/b/BUCKET_NAME/o?name=OBJECT_NAME
		*/
		endpoint := "storage/v1/b"
		idx := strings.Index(u.Path, endpoint)
		if idx < 0 {
			return Match{}
		}
		m.Path = u.Path[idx+len(endpoint):]
		op := u.Path[:idx]
		switch op {
		default:
			return Match{}
		case "/":
			m.Volume, m.Key = bucketAndKey(m.Path, byte(m.Separator))
		case "/download/":
			oidx := strings.Index(m.Path, "/o/")
			if oidx < 0 {
				return Match{}
			}
			m.Volume = m.Path[1:oidx]
			m.Key = m.Path[oidx+3:]
		case "/upload/":
			if !strings.HasSuffix(m.Path, "/o") {
				return Match{}
			}
			oidx := len(m.Path) - 2
			m.Volume = m.Path[1:oidx]
			m.Key = u.Query().Get("name")
		case "/batch/":
			return m
		}
		return m
	}
}
