// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdrunner

import "runtime"

// Shell turns a script into the argv that runs it, which must not be empty. It is used for a Spec
// with Shell set, and is the only part of command execution that differs
// between operating systems. It uses only standard types so that it can be
// satisfied by types in packages that do not import this one.
type Shell interface {
	Argv(script string) []string
}

// ShellFunc is an adapter to allow the use of ordinary functions as Shells.
type ShellFunc func(script string) []string

// Argv calls f(script).
func (f ShellFunc) Argv(script string) []string { return f(script) }

// ShellCommand is a Shell that runs a script as the last argument to the
// executable Path, after Flags.
type ShellCommand struct {
	Path  string
	Flags []string
}

// ShellPath returns a ShellCommand that runs path with flags followed by the
// script, for example ShellPath("bash", "-euo", "pipefail", "-c").
func ShellPath(path string, flags ...string) ShellCommand {
	return ShellCommand{Path: path, Flags: flags}
}

// Argv implements Shell.
func (s ShellCommand) Argv(script string) []string {
	argv := make([]string, 0, len(s.Flags)+2)
	argv = append(argv, s.Path)
	argv = append(argv, s.Flags...)
	return append(argv, script)
}

// The shells provided by this package. They are plain data and so can be
// used, and tested, on any operating system.
var (
	// Sh runs scripts via "sh -c".
	Sh = ShellPath("sh", "-c")
	// CmdExe runs scripts via "cmd.exe /C".
	CmdExe = ShellPath("cmd.exe", "/C")
	// PowerShell runs scripts via "powershell.exe -Command".
	PowerShell = ShellPath("powershell.exe", "-NoProfile", "-NonInteractive", "-Command")
)

// DefaultShell returns the shell used when none is configured: PowerShell on
// Windows and Sh elsewhere.
func DefaultShell() Shell {
	if runtime.GOOS == "windows" {
		return PowerShell
	}
	return Sh
}

// argv returns the command line that runs spec, using shell for a shell Spec
// and the default shell if shell is nil.
func (s Spec) argv(shell Shell) []string {
	if !s.Shell {
		argv := make([]string, 0, 1+len(s.Args))
		argv = append(argv, s.Name)
		return append(argv, s.Args...)
	}
	if shell == nil {
		shell = DefaultShell()
	}
	if argv := shell.Argv(s.Name); len(argv) > 0 {
		return argv
	}
	// A Shell that returns nothing runs nothing: exec reports "no command".
	return []string{""}
}
