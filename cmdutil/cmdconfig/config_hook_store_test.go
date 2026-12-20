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

	"cloudeng.io/cmdutil"
	"cloudeng.io/cmdutil/cmdconfig"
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
