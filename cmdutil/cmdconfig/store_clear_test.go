// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdconfig_test

import (
	"regexp"
	"testing"
	"time"

	"cloudeng.io/cmdutil/cmdconfig"
	"cloudeng.io/cmdutil/cmdyaml"
	"cloudeng.io/file/objstore"
)

type clearConfig struct {
	Dur  time.Duration     `yaml:"dur,omitempty"`
	Port int               `yaml:"port,omitempty"`
	Tags map[string]string `yaml:"tags,omitempty"`
	Re   cmdyaml.Regexp    `yaml:"re,omitempty"`
}

func (c *clearConfig) SetDefaults() {
	if c.Port == 0 {
		c.Port = 1
	}
}

func openClearStore(t *testing.T, mode cmdconfig.SaveMode) (*cmdconfig.Store[clearConfig], objstore.Store) {
	t.Helper()
	ctx := t.Context()
	overrides := objstore.NewMemory()
	// Open with a static base built from a file so that it has non-zero values.
	dir := t.TempDir()
	writeFile(t, dir, "config.yaml", "dur: 5s\ntags: {a: b, c: d}\nre: 'x+'\n")
	var ff cmdconfig.FilesFlag
	ff.SetDefaults("config.yaml")
	st, err := cmdconfig.Open[clearConfig](ctx, &ff, cmdconfig.Spec{Dirs: []string{dir}},
		overrides, "k", cmdconfig.WithSaveMode(mode))
	if err != nil {
		t.Fatal(err)
	}
	return st, overrides
}

func reopened(t *testing.T, st *cmdconfig.Store[clearConfig]) clearConfig {
	t.Helper()
	if err := st.Reload(t.Context()); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	return st.Get()
}

func TestStoreClearDurationAndMap(t *testing.T) {
	st, _ := openClearStore(t, cmdconfig.SaveDiff)
	err := st.Update(t.Context(), func(c *clearConfig) error {
		c.Dur = 0
		c.Tags = nil
		return nil
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	for _, c := range []clearConfig{st.Get(), reopened(t, st)} {
		if c.Dur != 0 || len(c.Tags) != 0 || c.Re.String() != "x+" {
			t.Errorf("not cleared: %+v", c)
		}
	}
}

// A full save omits cleared omitempty fields, which loading then leaves at
// their static values, so it is an error rather than a silent loss.
func TestStoreSaveFullClearIsAnError(t *testing.T) {
	st, _ := openClearStore(t, cmdconfig.SaveFull)
	err := st.Update(t.Context(), func(c *clearConfig) error {
		c.Dur = 0
		return nil
	})
	if err == nil {
		t.Fatal("expected an error")
	}
	if got := st.Get(); got.Dur != 5*time.Second {
		t.Errorf("active configuration changed: %+v", got)
	}
}

func TestStoreClearRegexpIsAnError(t *testing.T) {
	st, overrides := openClearStore(t, cmdconfig.SaveDiff)
	err := st.Update(t.Context(), func(c *clearConfig) error {
		c.Re = cmdyaml.Regexp{}
		return nil
	})
	if err == nil {
		t.Fatal("expected an error clearing a Regexp")
	}
	if _, _, err := overrides.Get(t.Context(), "k"); err == nil {
		t.Error("overrides were persisted")
	}
	if got := st.Get(); got.Re.String() != "x+" {
		t.Errorf("active configuration changed: %+v", got)
	}
	// Replacing it is expressible.
	if err := st.Update(t.Context(), func(c *clearConfig) error {
		c.Re = cmdyaml.Regexp{Regexp: regexp.MustCompile("y+")}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := reopened(t, st); got.Re.String() != "y+" {
		t.Errorf("got %+v", got)
	}
}
