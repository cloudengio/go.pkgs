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

func TestParserExpandJSONStringEscaping(t *testing.T) {
	type cfg struct {
		Root    string `json:"root"`
		Quoted  string `json:"quoted"`
		Control string `json:"control"`
		Keep    string `json:"keep"`
		Port    int    `json:"port"`
	}

	vars := map[string]string{
		"ROOT":    `C:\temp\dir`,
		"QUOTED":  `say "hi"`,
		"CONTROL": "line1\nline2\t\x00end",
		"PORT":    "8080",
	}
	mapping := func(k string) string { return vars[k] }

	spec := []byte(`{"root":"${ROOT}","quoted":"prefix\t${QUOTED}","control":"${CONTROL}","keep":"${UNSET}","port":${PORT}}`)

	p := cmdjson.NewParser(cmdjson.WithStrictFields(true), cmdjson.WithExpandMapping(mapping))
	var got cfg
	if err := p.Parse(&got, spec); err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if got.Root != `C:\temp\dir` {
		t.Errorf("Root = %q, want %q", got.Root, `C:\temp\dir`)
	}
	if got.Quoted != "prefix\tsay \"hi\"" {
		t.Errorf("Quoted = %q, want %q", got.Quoted, "prefix\tsay \"hi\"")
	}
	if got.Control != "line1\nline2\t\x00end" {
		t.Errorf("Control = %q, want %q", got.Control, "line1\nline2\t\x00end")
	}
	if got.Keep != "${UNSET}" {
		t.Errorf("Keep = %q, want %q", got.Keep, "${UNSET}")
	}
	if got.Port != 8080 {
		t.Errorf("Port = %d, want 8080", got.Port)
	}

	pEmpty := cmdjson.NewParser(cmdjson.WithStrictFields(true), cmdjson.WithUnresolvedEmpty(), cmdjson.WithExpandMapping(mapping))
	var gotEmpty cfg
	if err := pEmpty.Parse(&gotEmpty, spec); err != nil {
		t.Fatalf("Parse (WithUnresolvedEmpty) failed: %v", err)
	}
	if gotEmpty.Root != `C:\temp\dir` || gotEmpty.Quoted != "prefix\tsay \"hi\"" || gotEmpty.Control != "line1\nline2\t\x00end" || gotEmpty.Keep != "" || gotEmpty.Port != 8080 {
		t.Errorf("unexpected cfg with WithUnresolvedEmpty: %+v", gotEmpty)
	}
}
