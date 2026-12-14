module cloudeng.io/file

go 1.27.0

require (
	cloudeng.io/algo v0.0.0-20261213005701-54057fd3561a
	cloudeng.io/cmdutil v0.0.0-20260527194618-4cb6d4558850
	cloudeng.io/errors v0.0.14-0.20261211200254-402a023bdfa8
	cloudeng.io/logging v0.0.0-20261213005701-54057fd3561a
	cloudeng.io/os v0.0.0-20261213005701-54057fd3561a
	cloudeng.io/path v0.0.10-0.20261211200254-402a023bdfa8
	cloudeng.io/sync v0.0.14-0.20261211200254-402a023bdfa8
	cloudeng.io/sys v0.0.0-20261213005701-54057fd3561a
	cloudeng.io/text v0.0.16-0.20261211200254-402a023bdfa8
	cloudeng.io/windows v0.0.0-20261213010356-000921b92db1
	golang.org/x/net v0.65.0
	golang.org/x/sys v0.51.0
	gopkg.in/yaml.v3 v3.0.1
)

require (
	cloudeng.io/debug v0.0.0-20260527194618-4cb6d4558850 // indirect
	github.com/kr/pretty v0.3.1 // indirect
	github.com/rogpeppe/go-internal v1.14.1 // indirect
	golang.org/x/sync v0.25.0 // indirect
	gopkg.in/check.v1 v1.0.0-20201130134442-10cb98267c6c // indirect
)

replace cloudeng.io/algo => ../algo

replace cloudeng.io/cmdutil => ../cmdutil

replace cloudeng.io/errors => ../errors

replace cloudeng.io/logging => ../logging

replace cloudeng.io/os => ../os

replace cloudeng.io/path => ../path

replace cloudeng.io/sync => ../sync

replace cloudeng.io/sys => ../sys

replace cloudeng.io/text => ../text
