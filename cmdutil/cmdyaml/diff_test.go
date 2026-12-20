// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdyaml_test

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"cloudeng.io/cmdutil/cmdyaml"
	"gopkg.in/yaml.v3"
)

type diffSub struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
}

type diffConfig struct {
	Name    string              `yaml:"name"`
	Count   int                 `yaml:"count,omitempty"`
	Tags    []string            `yaml:"tags"`
	Sub     diffSub             `yaml:"sub"`
	Enabled bool                `yaml:"enabled"`
	Timeout time.Duration       `yaml:"timeout"`
	Start   cmdyaml.RFC3339Time `yaml:"start"`
	Size    cmdyaml.ByteSize    `yaml:"size"`
	Pattern cmdyaml.Regexp      `yaml:"pattern"`
}

func TestDiff(t *testing.T) {
	base := diffConfig{
		Name:    "app",
		Count:   5,
		Tags:    []string{"a", "b"},
		Sub:     diffSub{Host: "localhost", Port: 8080},
		Timeout: time.Second,
		Start:   cmdyaml.RFC3339Time(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)),
		Size:    3 * cmdyaml.KB,
		Pattern: cmdyaml.Regexp{Regexp: regexp.MustCompile(`^a+$`)},
	}

	// Identical structs produce nil.
	out, err := cmdyaml.Diff(base, base)
	if err != nil {
		t.Fatalf("Diff identical: %v", err)
	}
	if out != nil {
		t.Fatalf("expected nil for identical structs, got %s", out)
	}

	// Modified nested field, slice, and cmdyaml types.
	updated := base
	updated.Sub.Port = 9090
	updated.Tags = []string{"a", "c"}
	updated.Timeout = 30 * time.Second
	updated.Size = 4 * cmdyaml.MiB
	out, err = cmdyaml.Diff(base, updated)
	if err != nil {
		t.Fatalf("Diff modified: %v", err)
	}

	var got map[string]any
	if err := yaml.Unmarshal(out, &got); err != nil {
		t.Fatalf("Unmarshal diff: %v", err)
	}
	want := map[string]any{
		"tags":    []any{"a", "c"},
		"sub":     map[string]any{"port": 9090},
		"timeout": "30s",
		"size":    "4MiB",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v\n%s", got, want, out)
	}

	// Applying the sparse diff onto a copy of base reproduces updated, while
	// preserving any unrelated changes made to base later.
	newBase := base
	newBase.Name = "renamed-in-yaml"
	newBase.Sub.Host = "prod.example.com"
	if err := cmdyaml.ParseConfigs(&newBase, out); err != nil {
		t.Fatalf("apply diff: %v\n%s", err, out)
	}
	if newBase.Name != "renamed-in-yaml" || newBase.Sub.Host != "prod.example.com" {
		t.Errorf("sparse diff clobbered unrelated fields: %+v", newBase)
	}
	if newBase.Sub.Port != 9090 || !reflect.DeepEqual(newBase.Tags, []string{"a", "c"}) ||
		newBase.Timeout != 30*time.Second || newBase.Size != 4*cmdyaml.MiB {
		t.Errorf("sparse diff did not apply overrides: %+v", newBase)
	}
}

func TestDiffRawBytesAndRemovedKeys(t *testing.T) {
	base := []byte("a: 1\nb: 2\nnested:\n  x: 10\n  y: 20\n")
	updated := []byte("a: 1\nnested:\n  x: 10\n  y: 30\n")

	out, err := cmdyaml.Diff(base, updated)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	var got map[string]any
	if err := yaml.Unmarshal(out, &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	want := map[string]any{
		"b":      0,
		"nested": map[string]any{"y": 30},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestDiffClearedOmitempty(t *testing.T) {
	base := diffConfig{Name: "app", Count: 5, Tags: []string{"a"}}
	updated := base
	updated.Count = 0
	updated.Tags = nil

	out, err := cmdyaml.Diff(base, updated)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	got := base
	if err := cmdyaml.ParseConfigs(&got, out); err != nil {
		t.Fatalf("ParseConfigs: %v\n%s", err, out)
	}
	if got.Count != 0 || len(got.Tags) != 0 {
		t.Errorf("got Count=%d Tags=%v", got.Count, got.Tags)
	}
}

func TestDiffErrors(t *testing.T) {
	if _, err := cmdyaml.Diff(42, diffConfig{}); err == nil || !strings.Contains(err.Error(), "mapping") {
		t.Errorf("unexpected error: %v", err)
	}
	if _, err := cmdyaml.Diff(diffConfig{}, "not a mapping"); err == nil || !strings.Contains(err.Error(), "mapping") {
		t.Errorf("unexpected error: %v", err)
	}
	if _, err := cmdyaml.Diff([]byte(":\n  - [unclosed"), diffConfig{}); err == nil {
		t.Error("expected parse error")
	}
}

func TestRFC3339TimeValueMarshal(t *testing.T) {
	// A value, as opposed to a pointer, used to marshal as {}.
	cfg := struct {
		T cmdyaml.RFC3339Time `yaml:"t"`
	}{cmdyaml.RFC3339Time(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))}
	var sb strings.Builder
	if err := cmdyaml.WriteConfig(&sb, cfg); err != nil {
		t.Fatal(err)
	}
	if got, want := sb.String(), "t: \"2026-01-02T03:04:05Z\"\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
