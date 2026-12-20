// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdconfig_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cloudeng.io/cmdutil"
	"cloudeng.io/cmdutil/cmdconfig"
	"cloudeng.io/cmdutil/cmdyaml"
	"cloudeng.io/cmdutil/subcmd"
	"cloudeng.io/file/objstore"
	"cloudeng.io/file/objstore/localstore"
)

type hookStoreSub struct {
	Min int `yaml:"min" json:"min"`
}

func (s hookStoreSub) Validate() error {
	if s.Min < 0 {
		return errors.New("min must be >= 0")
	}
	return nil
}

type hookStoreConfig struct {
	Name string       `yaml:"name" json:"name"`
	Sub  hookStoreSub `yaml:"sub" json:"sub"`
}

func runHookWithStore(t *testing.T, dir string, ovFn func(context.Context, hookStoreConfig, *cmdconfig.Located) (objstore.Store, string, error), validateFields bool) (hookStoreConfig, *cmdconfig.Store[hookStoreConfig], error) {
	t.Helper()
	var globals hookGlobals
	globals.Config.SetDefaults(filepath.Join(dir, "app.yaml"))
	fs := subcmd.NewFlagSet().MustRegisterFlagStruct(&globals, nil, nil)
	var (
		gotCfg   hookStoreConfig
		gotStore *cmdconfig.Store[hookStoreConfig]
	)
	hook := cmdconfig.ConfigHook[hookStoreConfig]{
		Files:          &globals.Config,
		Spec:           cmdconfig.Spec{Path: dir},
		Initial:        hookStoreConfig{Name: "initial", Sub: hookStoreSub{Min: 1}},
		ValidateFields: validateFields,
		OverrideStore:  ovFn,
		Store: func(ctx context.Context, cfg hookStoreConfig, _ *cmdconfig.Located) context.Context {
			gotCfg = cfg
			gotStore, _ = cmdutil.ContextValue[*cmdconfig.Store[hookStoreConfig]](ctx)
			return ctx
		},
	}
	cmd := subcmd.NewCommand("cmd", subcmd.NewFlagSet(),
		func(context.Context, any, []string) error { return nil },
		subcmd.WithoutArguments(), subcmd.WithPreHooks(hook.Run))
	cmd.Document("test command")
	cs := subcmd.NewCommandSet(cmd)
	cs.WithGlobalFlags(fs)
	err := cs.DispatchWithArgs(context.Background(), "test", "cmd")
	return gotCfg, gotStore, err
}

func TestConfigHookOverrideStore(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte("name: from-yaml\nsub:\n  min: 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ovDir := filepath.Join(dir, "overrides")
	ovFn := func(_ context.Context, _ hookStoreConfig, _ *cmdconfig.Located) (objstore.Store, string, error) {
		s, err := localstore.New(ovDir)
		return s, "settings.json", err
	}

	cfg, store, err := runHookWithStore(t, dir, ovFn, true)
	if err != nil {
		t.Fatalf("runHookWithStore: %v", err)
	}
	if store == nil {
		t.Fatal("expected *Store[hookStoreConfig] in context")
	}
	if cfg.Name != "from-yaml" || cfg.Sub.Min != 2 {
		t.Fatalf("unexpected initial cfg: %+v", cfg)
	}

	// Update via the store; next hook run should pick up the override.
	if err := store.Update(t.Context(), func(c *hookStoreConfig) error {
		c.Name = "from-override"
		return nil
	}); err != nil {
		t.Fatalf("store.Update: %v", err)
	}

	cfg, _, err = runHookWithStore(t, dir, ovFn, true)
	if err != nil {
		t.Fatalf("second runHookWithStore: %v", err)
	}
	if cfg.Name != "from-override" || cfg.Sub.Min != 2 {
		t.Fatalf("expected override applied, got %+v", cfg)
	}

	// Write an invalid field override directly so ValidateFields catches it on load.
	ovStore, err := localstore.New(ovDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ovStore.Put(t.Context(), "settings.json", []byte(`{"sub":{"min":-1}}`), objstore.PutOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runHookWithStore(t, dir, ovFn, true); err == nil || !strings.Contains(err.Error(), "min must be >= 0") {
		t.Fatalf("expected ValidateFields error, got %v", err)
	}
}

func TestConfigHookOverrideStoreReadOnlyAndError(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte("name: yaml\nsub:\n  min: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Nil objstore.Store yields a read-only *Store[T].
	_, store, err := runHookWithStore(t, dir, func(context.Context, hookStoreConfig, *cmdconfig.Located) (objstore.Store, string, error) {
		return nil, "settings.json", nil
	}, false)
	if err != nil {
		t.Fatalf("runHookWithStore read-only: %v", err)
	}
	if err := store.Update(t.Context(), func(*hookStoreConfig) error { return nil }); !errors.Is(err, cmdconfig.ErrNoOverrideStore) {
		t.Fatalf("expected ErrNoOverrideStore, got %v", err)
	}

	// Error from OverrideStore callback is returned.
	wantErr := errors.New("boom")
	if _, _, err := runHookWithStore(t, dir, func(context.Context, hookStoreConfig, *cmdconfig.Located) (objstore.Store, string, error) {
		return nil, "", wantErr
	}, false); !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
}

func runHookDirect[T any](t *testing.T, dir string, hook cmdconfig.ConfigHook[T]) (context.Context, error) {
	t.Helper()
	var files cmdconfig.FilesFlag
	files.SetDefaults(filepath.Join(dir, "app.yaml"))
	hook.Files = &files
	hook.Spec = cmdconfig.Spec{Path: dir}
	ctx, _, _, err := hook.Run(t.Context())
	return ctx, err
}

func overrideAt(dir string) func(context.Context, hookStoreConfig, *cmdconfig.Located) (objstore.Store, string, error) {
	return func(context.Context, hookStoreConfig, *cmdconfig.Located) (objstore.Store, string, error) {
		s, err := localstore.New(filepath.Join(dir, "overrides"))
		return s, "settings.json", err
	}
}

type yamlTypesConfig struct {
	Re   cmdyaml.Regexp      `yaml:"re" json:"re"`
	When cmdyaml.RFC3339Time `yaml:"when" json:"when"`
	Dur  time.Duration       `yaml:"dur" json:"dur"`
	Size cmdyaml.ByteSize    `yaml:"size" json:"size"`
	Name string              `yaml:"name" json:"name"`
}

// The types of cmdyaml must survive being used through a Store, with and
// without overrides.
func TestConfigHookOverrideStoreYAMLTypes(t *testing.T) {
	dir := t.TempDir()
	yml := "re: 'a+'\nwhen: 2026-01-02T03:04:05Z\ndur: 5s\nsize: 3KB\nname: n\n"
	if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte(yml), 0o600); err != nil {
		t.Fatal(err)
	}
	hook := cmdconfig.ConfigHook[yamlTypesConfig]{
		OverrideStore: func(context.Context, yamlTypesConfig, *cmdconfig.Located) (objstore.Store, string, error) {
			s, err := localstore.New(filepath.Join(dir, "overrides"))
			return s, "settings.json", err
		},
	}
	check := func(name string, c yamlTypesConfig) {
		t.Helper()
		if c.Re.Regexp == nil || c.Re.String() != "a+" ||
			!time.Time(c.When).Equal(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)) ||
			c.Dur != 5*time.Second || c.Size != 3*cmdyaml.KB || c.Name != name {
			t.Errorf("configuration altered: %+v", c)
		}
	}
	ctx, err := runHookDirect(t, dir, hook)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := cmdutil.ContextValue[yamlTypesConfig](ctx)
	check("n", cfg)

	store, _ := cmdutil.ContextValue[*cmdconfig.Store[yamlTypesConfig]](ctx)
	if err := store.Update(t.Context(), func(c *yamlTypesConfig) error {
		c.Name = "changed"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ctx, err = runHookDirect(t, dir, hook)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ = cmdutil.ContextValue[yamlTypesConfig](ctx)
	check("changed", cfg)
}

func TestConfigHookOverrideStoreOptionsAndMessages(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte("name: a\nsub:\n  min: 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// StoreOptions are applied: a full save writes every field.
	hook := cmdconfig.ConfigHook[hookStoreConfig]{
		OverrideStore:  overrideAt(dir),
		StoreOptions:   []cmdconfig.StoreOption{cmdconfig.WithSaveMode(cmdconfig.SaveFull)},
		ValidateFields: true,
	}
	ctx, err := runHookDirect(t, dir, hook)
	if err != nil {
		t.Fatal(err)
	}
	store, _ := cmdutil.ContextValue[*cmdconfig.Store[hookStoreConfig]](ctx)
	if err := store.Update(ctx, func(c *hookStoreConfig) error { c.Name = "b"; return nil }); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "overrides", "settings.json"))
	if err != nil || !strings.Contains(string(data), `"Min"`) && !strings.Contains(string(data), `"min"`) {
		t.Errorf("SaveFull not applied: %q, %v", data, err)
	}

	// An invalid override is attributed to the override, not to a file.
	if err := os.WriteFile(filepath.Join(dir, "overrides", "settings.json"), []byte(`{"sub":{"min":-1}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = runHookDirect(t, dir, hook)
	if err == nil || !strings.Contains(err.Error(), "overrides stored at") || strings.Contains(err.Error(), "edit that file") {
		t.Errorf("unexpected error: %v", err)
	}

	// An invalid static file is still attributed to the file.
	if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte("name: a\nsub:\n  min: -3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = runHookDirect(t, dir, hook)
	if err == nil || !strings.Contains(err.Error(), "edit that file") {
		t.Errorf("unexpected error: %v", err)
	}
}

// Without a file, and without an override store to hold anything, there is
// nothing to validate and a Required hook still complains.
func TestConfigHookOverrideStoreNoFiles(t *testing.T) {
	dir := t.TempDir()
	var calls int
	hook := cmdconfig.ConfigHook[hookStoreConfig]{
		Initial: hookStoreConfig{Sub: hookStoreSub{Min: -1}}, // would not validate
		OverrideStore: func(context.Context, hookStoreConfig, *cmdconfig.Located) (objstore.Store, string, error) {
			calls++
			return nil, "settings.json", nil
		},
		ValidateFields: true,
	}
	ctx, err := runHookDirect(t, dir, hook)
	if err != nil {
		t.Fatalf("read-only store without files: %v", err)
	}
	if _, ok := cmdutil.ContextValue[*cmdconfig.Store[hookStoreConfig]](ctx); !ok || calls != 1 {
		t.Errorf("store in context: %v, OverrideStore calls: %d", ok, calls)
	}
	hook.Required = true
	if _, err := runHookDirect(t, dir, hook); err == nil || !strings.Contains(err.Error(), "no configuration file found") {
		t.Errorf("Required: got %v", err)
	}
	// Without OverrideStore there is no store in the context.
	hook.OverrideStore, hook.Required = nil, false
	ctx, err = runHookDirect(t, dir, hook)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cmdutil.ContextValue[*cmdconfig.Store[hookStoreConfig]](ctx); ok {
		t.Error("unexpected store in the context")
	}
}
