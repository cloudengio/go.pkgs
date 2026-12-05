// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdconfig_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"cloudeng.io/cmdutil"
	"cloudeng.io/cmdutil/cmdconfig"
)

type orderCfg struct{ A, B string }

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestOrderedFollowsEditsToLocated(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"a.yaml": "a: a\n", "b.json": `{"B":"b"}`, "c.yaml": "a: c\n", "d.json": `{"B":"d"}`,
	})
	var ff cmdconfig.FilesFlag
	if err := ff.Set(filepath.Join(dir, "a.yaml") + "," + filepath.Join(dir, "b.json")); err != nil {
		t.Fatal(err)
	}
	loc, err := ff.Locate(cmdconfig.Spec{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	// Add files, as LoadFiles allows; they are parsed after those in Ordered.
	loc.YAML = append(loc.YAML, filepath.Join(dir, "c.yaml"))
	loc.JSON = append(loc.JSON, filepath.Join(dir, "d.json"))
	var cfg orderCfg
	if err := cmdconfig.LoadFilesWithOptions(t.Context(), &cfg, loc, cmdconfig.LoadOptions{Order: "-"}); err != nil {
		t.Fatal(err)
	}
	if got, want := cfg, (orderCfg{A: "c", B: "d"}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	// A file removed from the lists is no longer parsed.
	loc.YAML = loc.YAML[:1]
	cfg = orderCfg{}
	if err := cmdconfig.LoadFilesWithOptions(t.Context(), &cfg, loc, cmdconfig.LoadOptions{Order: "-"}); err != nil {
		t.Fatal(err)
	}
	if got, want := cfg, (orderCfg{A: "a", B: "d"}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestShowListsConfigFiles(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.yaml": "a: a\n", "b.json": `{"B":"b"}`})
	for _, tc := range []struct {
		order string
		want  []string
		not   []string
	}{
		{"", []string{"a.yaml", "b.json"}, nil},
		{"json", []string{"b.json"}, []string{"a.yaml", "none"}},
		{"yaml", []string{"a.yaml"}, []string{"b.json", "none"}},
	} {
		var ff cmdconfig.FilesFlag
		if err := ff.Set(filepath.Join(dir, "a.yaml") + "," + filepath.Join(dir, "b.json")); err != nil {
			t.Fatal(err)
		}
		var cfg orderCfg
		loc, err := cmdconfig.LoadWithOptions(t.Context(), &cfg, &ff, cmdconfig.Spec{Path: dir}, cmdconfig.LoadOptions{Order: tc.order})
		if err != nil {
			t.Fatal(err)
		}
		ctx := cmdutil.ContextWithValue(t.Context(), cfg)
		ctx = cmdutil.ContextWithValue(ctx, loc)
		var out bytes.Buffer
		if err := (cmdconfig.ConfigCommands[orderCfg]{Output: &out}).Show(ctx, nil, nil); err != nil {
			t.Fatal(err)
		}
		for _, w := range tc.want {
			if !strings.Contains(out.String(), w) {
				t.Errorf("%q: missing %q in %q", tc.order, w, out.String())
			}
		}
		for _, n := range tc.not {
			if strings.Contains(out.String(), n) {
				t.Errorf("%q: unexpected %q in %q", tc.order, n, out.String())
			}
		}
	}
}

func TestInvalidParseOrder(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.yaml": "a: a\n"})
	var ff cmdconfig.FilesFlag
	if err := ff.Set(filepath.Join(dir, "a.yaml")); err != nil {
		t.Fatal(err)
	}
	h := cmdconfig.ConfigHook[orderCfg]{Files: &ff, Spec: cmdconfig.Spec{Path: dir}, ParseOrder: "bogus"}
	_, _, _, err := h.Run(t.Context())
	if !errors.Is(err, cmdconfig.ErrInvalidParseOrder) {
		t.Fatalf("got %v", err)
	}
	if strings.Contains(err.Error(), "edit that file") {
		t.Errorf("a bad order must not be reported as a bad file: %v", err)
	}
}

func TestLocateDottedFileInSubdir(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "sub", ".cfg.yaml")
	if err := os.WriteFile(want, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := cmdconfig.LocateFilePath("sub/cfg", dir, ".yaml"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFilesFlagStringKeepsOrder(t *testing.T) {
	var ff cmdconfig.FilesFlag
	if err := ff.Set("b.json,a.yaml,x.env"); err != nil {
		t.Fatal(err)
	}
	if got, want := ff.String(), "b.json,a.yaml,x.env"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestParseOrders checks the files that each LoadOptions.Order parses, the
// order they are parsed in, and so the values that result.
func TestParseOrders(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"a.yaml":   "a: a\nb: a\n",
		"b.json":   `{"A":"b","B":"b"}`,
		"c.yaml":   "a: c\n",
		"d.json":   `{"B":"d"}`,
		"env.yaml": "a: env\n",
	})
	t.Setenv("CMDCONFIG_TEST_YAML", filepath.Join(dir, "env.yaml"))
	envSpec := cmdconfig.Spec{Path: dir, EnvVars: map[cmdconfig.FileType]string{
		cmdconfig.FileTypeYAML: "CMDCONFIG_TEST_YAML",
	}}
	plain := cmdconfig.Spec{Path: dir}
	abc := "a.yaml,b.json,c.yaml"

	for _, tc := range []struct {
		name     string
		set      string   // set on the flag.
		defaults []string // defaults of the flag.
		spec     cmdconfig.Spec
		order    string
		files    []string
		want     orderCfg
	}{
		{"default", abc, nil, plain, "", []string{"a.yaml", "c.yaml", "b.json"}, orderCfg{"b", "b"}},
		{"yaml,json", abc, nil, plain, "yaml,json", []string{"a.yaml", "c.yaml", "b.json"}, orderCfg{"b", "b"}},
		{"json,yaml", abc, nil, plain, "json,yaml", []string{"b.json", "a.yaml", "c.yaml"}, orderCfg{"c", "a"}},
		{"yaml", abc, nil, plain, "yaml", []string{"a.yaml", "c.yaml"}, orderCfg{"c", "a"}},
		{"json", abc, nil, plain, "json", []string{"b.json"}, orderCfg{"b", "b"}},
		{"flag order", abc, nil, plain, "-", []string{"a.yaml", "b.json", "c.yaml"}, orderCfg{"c", "b"}},
		{"reversed flag order", "c.yaml,b.json,a.yaml", nil, plain, "-", []string{"c.yaml", "b.json", "a.yaml"}, orderCfg{"a", "a"}},
		// Files that were not named in the flag follow those that were.
		{"env var files follow", "b.json", nil, envSpec, "-", []string{"b.json", "env.yaml"}, orderCfg{"env", "b"}},
		{"defaults follow", "b.json", []string{"a.yaml", "d.json"}, plain, "-", []string{"b.json", "a.yaml"}, orderCfg{"a", "a"}},
		{"defaults only", "", []string{"d.json", "a.yaml"}, plain, "-", []string{"d.json", "a.yaml"}, orderCfg{"a", "a"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ff cmdconfig.FilesFlag
			for _, d := range tc.defaults {
				ff.SetDefaults(filepath.Join(dir, d))
			}
			if tc.set != "" {
				if err := ff.Set(tc.set); err != nil {
					t.Fatal(err)
				}
			}
			var cfg orderCfg
			loc, err := cmdconfig.LoadWithOptions(t.Context(), &cfg, &ff, tc.spec, cmdconfig.LoadOptions{Order: tc.order})
			if err != nil {
				t.Fatal(err)
			}
			files, err := loc.ConfigFiles(tc.order)
			if err != nil {
				t.Fatal(err)
			}
			for i := range files {
				files[i] = filepath.Base(files[i])
			}
			if !slices.Equal(files, tc.files) {
				t.Errorf("parsed %v, want %v", files, tc.files)
			}
			if cfg != tc.want {
				t.Errorf("got %+v, want %+v", cfg, tc.want)
			}
		})
	}
}
