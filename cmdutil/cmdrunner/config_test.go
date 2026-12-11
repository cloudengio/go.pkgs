// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdrunner_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"cloudeng.io/cmdutil/cmdrunner"
)

func TestCommandsConfigValidate(t *testing.T) {
	valid := cmdrunner.CommandsConfig{
		{Name: "vet", Command: "go vet ./..."},
		{Name: "sh", Command: "echo hi", Shell: true},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}

	for _, tc := range []struct {
		name string
		cfg  cmdrunner.CommandsConfig
		want string
	}{
		{"empty command", cmdrunner.CommandsConfig{{Command: "  "}}, "[0]: command must not be empty"},
		{"named empty", cmdrunner.CommandsConfig{{Name: "bad", Command: ""}}, "[0] (bad): command must not be empty"},
		{"shell with args", cmdrunner.CommandsConfig{{Name: "bad", Command: "echo", Args: []string{"hi"}, Shell: true}}, "[0] (bad): args cannot be used when shell is true"},
	} {
		err := tc.cfg.Validate()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestCommandConfigLabel(t *testing.T) {
	if got, want := (cmdrunner.CommandConfig{Name: "n"}).Label(3), "n"; got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	if got, want := (cmdrunner.CommandConfig{}).Label(3), "#4"; got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func expandPKG(s string) (string, error) {
	return strings.ReplaceAll(s, "$PKG", "./..."), nil
}

func TestCommandConfigSpec(t *testing.T) {
	boom := errors.New("boom")
	failOn := func(bad string) func(string) (string, error) {
		return func(s string) (string, error) {
			if strings.Contains(s, bad) {
				return "", boom
			}
			return s, nil
		}
	}
	for _, tc := range []struct {
		name    string
		cfg     cmdrunner.CommandConfig
		base    string
		expand  func(string) (string, error)
		want    cmdrunner.Spec
		wantErr error
	}{
		{
			name: "split and expand", cfg: cmdrunner.CommandConfig{Command: "go vet $PKG", Dir: "sub"},
			base: "/repo", expand: expandPKG,
			want: cmdrunner.Spec{Name: "go", Args: []string{"vet", "./..."}, Dir: filepath.Join("/repo", "sub")},
		},
		{
			name: "extra args", cfg: cmdrunner.CommandConfig{Command: "tool", Args: []string{"--flag", "$PKG"}},
			base: "/repo", expand: expandPKG,
			want: cmdrunner.Spec{Name: "tool", Args: []string{"--flag", "./..."}, Dir: "/repo"},
		},
		{
			name: "shell unexpanded", cfg: cmdrunner.CommandConfig{Command: "echo $PKG", Shell: true, Dir: "/abs"},
			base: "/repo", expand: expandPKG,
			want: cmdrunner.Spec{Name: "echo $PKG", Dir: "/abs", Shell: true},
		},
		{
			name: "nil expand, no base", cfg: cmdrunner.CommandConfig{Command: "ls -l", Dir: "d"},
			want: cmdrunner.Spec{Name: "ls", Args: []string{"-l"}, Dir: "d"},
		},
		{name: "expand dir error", cfg: cmdrunner.CommandConfig{Command: "ls", Dir: "bad"}, expand: failOn("bad"), wantErr: boom},
		{name: "expand name error", cfg: cmdrunner.CommandConfig{Command: "bad"}, expand: failOn("bad"), wantErr: boom},
		{name: "expand arg error", cfg: cmdrunner.CommandConfig{Command: "ok", Args: []string{"bad"}}, expand: failOn("bad"), wantErr: boom},
	} {
		got, err := tc.cfg.Spec(tc.base, tc.expand)
		if tc.wantErr != nil {
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("%s: got %v, want %v", tc.name, err, tc.wantErr)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got.Name != tc.want.Name || !slices.Equal(got.Args, tc.want.Args) || got.Dir != tc.want.Dir || got.Shell != tc.want.Shell {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
	if _, err := (cmdrunner.CommandConfig{}).Spec("", nil); err == nil {
		t.Error("expected a validation error")
	}
}

// recorder returns an Executor that records the specs it is given.
func recorder(specs *[]cmdrunner.Spec, fail string) cmdrunner.Executor {
	return cmdrunner.ExecutorFunc(func(_ context.Context, s cmdrunner.Spec) (cmdrunner.Result, error) {
		*specs = append(*specs, s)
		if s.Name == fail {
			return cmdrunner.Result{Spec: s}, errors.New("failed")
		}
		return cmdrunner.Result{Spec: s}, nil
	})
}

func TestCommandsConfigRun(t *testing.T) {
	cfg := cmdrunner.CommandsConfig{
		{Name: "vet", Command: "go vet $PKG"},
		{Name: "script", Command: "echo hi", Shell: true},
	}
	var specs []cmdrunner.Spec
	chain := cfg.Run(context.Background(), "/repo", expandPKG, cmdrunner.WithExecutor(recorder(&specs, "")))
	if err := chain.Err(); err != nil {
		t.Fatal(err)
	}
	if len(specs) != 2 || specs[0].Name != "go" || !specs[1].Shell {
		t.Errorf("specs = %+v", specs)
	}

	// A dry run executor sees the same commands via RunOn.
	var dry []string
	dryChain := cmdrunner.New(cmdrunner.WithExecutor(cmdrunner.NewDryRunExecutor(func(s cmdrunner.Spec) {
		dry = append(dry, s.CommandLine())
	})))
	if err := cfg.RunOn(context.Background(), dryChain, "/repo", expandPKG).Err(); err != nil {
		t.Fatal(err)
	}
	if want := []string{"go vet ./...", `sh -c "echo hi"`}; !slices.Equal(dry, want) {
		t.Errorf("got %q, want %q", dry, want)
	}
}

func TestCommandsConfigRunErrors(t *testing.T) {
	ctx := context.Background()
	var specs []cmdrunner.Spec

	// An invalid configuration runs nothing.
	invalid := cmdrunner.CommandsConfig{{Command: "ok"}, {Name: "bad", Command: ""}}
	err := invalid.Run(ctx, "", nil, cmdrunner.WithExecutor(recorder(&specs, ""))).Err()
	if err == nil || !strings.Contains(err.Error(), "(bad)") || len(specs) != 0 {
		t.Errorf("got %v, ran %v commands", err, len(specs))
	}

	// A command that cannot be built is reported with its label.
	boom := errors.New("boom")
	expand := func(s string) (string, error) {
		if s == "bad" {
			return "", boom
		}
		return s, nil
	}
	cfg := cmdrunner.CommandsConfig{{Command: "first"}, {Name: "second", Command: "bad"}, {Command: "third"}}
	specs = nil
	err = cfg.Run(ctx, "", expand, cmdrunner.WithExecutor(recorder(&specs, ""))).Err()
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "second") || len(specs) != 1 {
		t.Errorf("got %v, ran %v commands", err, len(specs))
	}

	// After a failure no later command is built or run.
	calls := 0
	specs = nil
	counting := func(s string) (string, error) { calls++; return s, nil }
	cfg = cmdrunner.CommandsConfig{{Command: "fail"}, {Command: "second"}, {Command: "third"}}
	err = cfg.Run(ctx, "", counting, cmdrunner.WithExecutor(recorder(&specs, "fail"))).Err()
	if err == nil || len(specs) != 1 || calls != 1 {
		t.Errorf("got %v, ran %v commands with %v expansions", err, len(specs), calls)
	}
}

// TestCommandsConfigRunNoDoubleExpansion verifies that a Chain's Expander is
// applied once, with the expand function limited to directories.
func TestCommandsConfigRunNoDoubleExpansion(t *testing.T) {
	ex := cmdrunner.NewExpander("x", cmdrunner.WithExpandMapping(func(name string) string { return "<" + name + ">" }))
	expand := func(s string) (string, error) {
		out, err := ex.Expand(s)
		if err != nil {
			return "", err
		}
		return out[0], nil
	}
	cfg := cmdrunner.CommandsConfig{{Command: "echo cost $$5 $HOME", Dir: "$D"}}
	var specs []cmdrunner.Spec
	err := cfg.Run(context.Background(), "/repo", expand,
		cmdrunner.WithExecutor(recorder(&specs, "")), cmdrunner.WithExpander(ex)).Err()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"cost", "$5", "<HOME>"}; !slices.Equal(specs[0].Args, want) {
		t.Errorf("got %q, want %q", specs[0].Args, want)
	}
	if got, want := specs[0].Dir, filepath.Join("/repo", "<D>"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
