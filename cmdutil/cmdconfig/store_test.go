// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdconfig_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"cloudeng.io/cmdutil/cmdconfig"
	"cloudeng.io/file"
	"cloudeng.io/file/objstore"
	"cloudeng.io/file/objstore/localstore"
)

type remoteTestFS struct {
	file.FS
	scheme string
	files  map[string][]byte
}

func (r *remoteTestFS) Scheme() string { return r.scheme }

func (r *remoteTestFS) Open(name string) (fs.File, error) {
	return r.OpenCtx(context.Background(), name)
}

func (r *remoteTestFS) OpenCtx(_ context.Context, name string) (fs.File, error) {
	data, ok := r.files[name]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return &remoteFile{name: name, data: data, Reader: bytes.NewReader(data)}, nil
}

func (r *remoteTestFS) ReadFile(name string) ([]byte, error) {
	return r.ReadFileCtx(context.Background(), name)
}

func (r *remoteTestFS) ReadFileCtx(_ context.Context, name string) ([]byte, error) {
	data, ok := r.files[name]
	if !ok {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
	}
	return data, nil
}

func (r *remoteTestFS) Readlink(context.Context, string) (string, error) {
	return "", fs.ErrInvalid
}

func (r *remoteTestFS) Stat(_ context.Context, name string) (file.Info, error) {
	data, ok := r.files[name]
	if !ok {
		return file.Info{}, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
	}
	return file.NewInfo(name, int64(len(data)), 0600, time.Time{}, nil), nil
}

func (r *remoteTestFS) Lstat(ctx context.Context, name string) (file.Info, error) {
	return r.Stat(ctx, name)
}

func (r *remoteTestFS) XAttr(context.Context, string, file.Info) (file.XAttr, error) {
	return file.XAttr{}, nil
}

func (r *remoteTestFS) IsPermissionError(err error) bool { return errors.Is(err, fs.ErrPermission) }
func (r *remoteTestFS) IsNotExist(err error) bool        { return errors.Is(err, fs.ErrNotExist) }

type remoteFile struct {
	name string
	data []byte
	*bytes.Reader
}

func (f *remoteFile) Stat() (fs.FileInfo, error) {
	return file.NewInfo(f.name, int64(len(f.data)), 0600, time.Time{}, nil), nil
}
func (f *remoteFile) Close() error { return nil }

type storeTestConfig struct {
	Service string `yaml:"service" json:"service"`
	Port    int    `yaml:"port" json:"port"`
	Theme   string `yaml:"theme" json:"theme"`
}

func (c *storeTestConfig) SetDefaults() {
	if c.Theme == "" {
		c.Theme = "light"
	}
}

func (c *storeTestConfig) Validate() error {
	if c.Port < 0 || c.Port > 65535 {
		return fmt.Errorf("invalid port %d", c.Port)
	}
	return nil
}

func TestRemoteFSAndDirs(t *testing.T) {
	ctx := t.Context()
	rfs := &remoteTestFS{
		scheme: "s3",
		files: map[string][]byte{
			"s3://cfg-bucket/shared/app.env":   []byte("SVC_NAME=remote-svc\n"),
			"s3://cfg-bucket/prod/config.yaml": []byte("service: ${SVC_NAME}\nport: 8443\n"),
		},
	}

	var ff cmdconfig.FilesFlag
	ff.SetDefaults("config.yaml", "app.env")

	var cfg storeTestConfig
	loc, err := cmdconfig.LoadWithOptions(ctx, &cfg, &ff, cmdconfig.Spec{
		FS:   rfs,
		Dirs: []string{"s3://cfg-bucket/prod", "s3://cfg-bucket/shared"},
	}, cmdconfig.LoadOptions{})
	if err != nil {
		t.Fatalf("LoadWithOptions: %v", err)
	}
	if got, want := loc.YAML, []string{"s3://cfg-bucket/prod/config.yaml"}; len(got) != 1 || got[0] != want[0] {
		t.Errorf("loc.YAML = %v, want %v", got, want)
	}
	if cfg.Service != "remote-svc" || cfg.Port != 8443 || cfg.Theme != "light" {
		t.Errorf("unexpected cfg: %+v", cfg)
	}
}

func TestStoreSparseDiffAndLifecycle(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	yamlPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(yamlPath, []byte("service: api\nport: 8080\n"), 0600); err != nil {
		t.Fatal(err)
	}

	var ff cmdconfig.FilesFlag
	ff.SetDefaults("config.yaml")
	spec := cmdconfig.Spec{Dirs: []string{dir}}
	overrides := objstore.NewMemory()

	st, err := cmdconfig.Open[storeTestConfig](ctx, &ff, spec, overrides, "ui-overrides.json")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got := st.Get(); got.Service != "api" || got.Port != 8080 || got.Theme != "light" {
		t.Fatalf("initial Get() = %+v", got)
	}

	// Update only Port via UI.
	if err := st.Update(ctx, func(c *storeTestConfig) error {
		c.Port = 9090
		return nil
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	// Verify only "port" was persisted as a sparse diff.
	raw, _, err := overrides.Get(ctx, "ui-overrides.json")
	if err != nil {
		t.Fatalf("overrides.Get: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if len(m) != 1 || m["port"] != float64(9090) {
		t.Fatalf("expected sparse diff {\"port\":9090}, got %s", raw)
	}

	// Update static YAML's Service field; re-opening must pick up the new
	// YAML value while keeping the dynamic Port override.
	if err := os.WriteFile(yamlPath, []byte("service: api-v2\nport: 8080\n"), 0600); err != nil {
		t.Fatal(err)
	}
	st2, err := cmdconfig.Open[storeTestConfig](ctx, &ff, spec, overrides, "ui-overrides.json")
	if err != nil {
		t.Fatalf("re-Open: %v", err)
	}
	if got := st2.Get(); got.Service != "api-v2" || got.Port != 9090 {
		t.Fatalf("re-Open Get() = %+v, want service=api-v2 port=9090", got)
	}
}

func TestStoreValidateReloadReset(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("service: api\nport: 8080\n"), 0600); err != nil {
		t.Fatal(err)
	}

	var ff cmdconfig.FilesFlag
	ff.SetDefaults("config.yaml")
	spec := cmdconfig.Spec{Dirs: []string{dir}}
	overrides := objstore.NewMemory()

	st2, err := cmdconfig.Open[storeTestConfig](ctx, &ff, spec, overrides, "ui-overrides.json")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := st2.Update(ctx, func(c *storeTestConfig) error {
		c.Port = 9090
		return nil
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	// Failed Validate leaves store unchanged.
	if err := st2.Update(ctx, func(c *storeTestConfig) error {
		c.Port = -1
		return nil
	}); err == nil {
		t.Fatal("expected Validate error for negative port")
	}
	if got := st2.Get(); got.Port != 9090 {
		t.Fatalf("Get() after failed Validate = %+v", got)
	}

	// Reverting Port back to 8080 deletes the override key since diff is empty.
	if err := st2.Update(ctx, func(c *storeTestConfig) error {
		c.Port = 8080
		return nil
	}); err != nil {
		t.Fatalf("Update revert: %v", err)
	}
	if _, _, err := overrides.Get(ctx, "ui-overrides.json"); !errors.Is(err, objstore.ErrNotExist) {
		t.Fatalf("expected ErrNotExist after reverting diff, got %v", err)
	}

	// Another replica writes an override; Reload picks it up.
	if _, err := overrides.Put(ctx, "ui-overrides.json", []byte(`{"theme":"dark"}`), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := st2.Reload(ctx); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if got := st2.Get(); got.Theme != "dark" {
		t.Fatalf("Get().Theme after Reload = %q, want dark", got.Theme)
	}

	// Reset removes overrides and restores defaults.
	if err := st2.Reset(ctx); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if got := st2.Get(); got.Theme != "light" {
		t.Fatalf("Get().Theme after Reset = %q, want light", got.Theme)
	}
}

func TestStoreLocalstoreAndConcurrency(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("service: svc\nport: 8000\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ls, err := localstore.New(filepath.Join(dir, "state"))
	if err != nil {
		t.Fatal(err)
	}

	var ff cmdconfig.FilesFlag
	ff.SetDefaults("config.yaml")
	st, err := cmdconfig.Open[storeTestConfig](ctx, &ff, cmdconfig.Spec{Dirs: []string{dir}}, ls, "overrides.json")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			if err := st.Update(ctx, func(c *storeTestConfig) error {
				c.Port = 9000 + i
				return nil
			}); err != nil {
				t.Errorf("concurrent Update: %v", err)
			}
		})
	}
	wg.Wait()

	if got := st.Get().Port; got < 9000 || got > 9007 {
		t.Errorf("unexpected final port: %d", got)
	}
	// The in-memory configuration is the one that was stored last.
	reopened, err := cmdconfig.Open[storeTestConfig](ctx, &ff, cmdconfig.Spec{Dirs: []string{dir}}, ls, "overrides.json")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := st.Get().Port, reopened.Get().Port; got != want {
		t.Errorf("in-memory port %d, stored port %d", got, want)
	}

	// Nil overrideStore returns ErrNoOverrideStore.
	ro, err := cmdconfig.Open[storeTestConfig](ctx, &ff, cmdconfig.Spec{Dirs: []string{dir}}, nil, "")
	if err != nil {
		t.Fatalf("Open read-only: %v", err)
	}
	if err := ro.Update(ctx, func(*storeTestConfig) error { return nil }); !errors.Is(err, cmdconfig.ErrNoOverrideStore) {
		t.Errorf("expected ErrNoOverrideStore, got %v", err)
	}
}

type storeOmitConfig struct {
	Name  string `json:"name,omitempty"`
	Count int    `json:"count,omitempty"`
	Note  string `json:"note,omitempty"`
}

func TestStoreClearOmitemptyAndDollar(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("name: base\ncount: 3\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var ff cmdconfig.FilesFlag
	ff.SetDefaults("config.yaml")
	spec := cmdconfig.Spec{Dirs: []string{dir}}
	overrides := objstore.NewMemory()
	open := func() *cmdconfig.Store[storeOmitConfig] {
		st, err := cmdconfig.Open[storeOmitConfig](ctx, &ff, spec, overrides, "o.json")
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	st := open()
	if err := st.Update(ctx, func(c *storeOmitConfig) error {
		c.Name, c.Count, c.Note = "", 0, "cost $5 ${HOME}"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, s := range []*cmdconfig.Store[storeOmitConfig]{st, open()} {
		if got := s.Get(); got.Name != "" || got.Count != 0 || got.Note != "cost $5 ${HOME}" {
			t.Errorf("got %+v", got)
		}
	}
	if err := st.Update(ctx, func(*storeOmitConfig) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if got := open().Get().Note; got != "cost $5 ${HOME}" {
		t.Errorf("note changed to %q", got)
	}
}

func TestStoreInvalidStoredOverrides(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("service: api\nport: 8080\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var ff cmdconfig.FilesFlag
	ff.SetDefaults("config.yaml")
	spec := cmdconfig.Spec{Dirs: []string{dir}}
	overrides := objstore.NewMemory()
	if _, err := overrides.Put(ctx, "o.json", []byte(`{"port": 70000}`), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := cmdconfig.Open[storeTestConfig](ctx, &ff, spec, overrides, "o.json"); err == nil || !strings.Contains(err.Error(), "Reset") {
		t.Fatalf("expected an error mentioning Reset, got %v", err)
	}
}
