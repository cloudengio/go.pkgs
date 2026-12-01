// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdjson_test

import (
	"os"
	"path/filepath"
	"testing"

	"cloudeng.io/cmdutil/cmdjson"
)

func TestParserExpandAndStrict(t *testing.T) {
	type cfg struct {
		Root string `json:"root"`
		Keep string `json:"keep"`
	}

	dir := t.TempDir()
	envPath := filepath.Join(dir, "test.env")
	if err := os.WriteFile(envPath, []byte("ROOT=/srv/app\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mapping, err := cmdjson.ExpandMappingFromEnvFiles(envPath)
	if err != nil {
		t.Fatal(err)
	}

	p := cmdjson.NewParser(cmdjson.WithStrictFields(true), cmdjson.WithExpandMapping(mapping))
	var got cfg
	if err := p.Parse(&got, []byte(`{"root":"${ROOT}","keep":"${UNSET}"}`)); err != nil {
		t.Fatal(err)
	}
	if got.Root != "/srv/app" || got.Keep != "${UNSET}" {
		t.Fatalf("unexpected cfg: %+v", got)
	}

	pEmpty := cmdjson.NewParser(cmdjson.WithUnresolvedEmpty(), cmdjson.WithExpandMapping(mapping))
	var gotEmpty cfg
	if err := pEmpty.Parse(&gotEmpty, []byte(`{"root":"${ROOT}","keep":"${UNSET}"}`)); err != nil {
		t.Fatal(err)
	}
	if gotEmpty.Root != "/srv/app" || gotEmpty.Keep != "" {
		t.Fatalf("unexpected cfg with WithUnresolvedEmpty: %+v", gotEmpty)
	}

	if err := p.Parse(&got, []byte(`{"unknown":1}`)); err == nil {
		t.Fatal("expected error for unknown field")
	}
	if err := p.Parse(&got, []byte(`{}{}`)); err == nil {
		t.Fatal("expected error for trailing JSON data")
	}
}
