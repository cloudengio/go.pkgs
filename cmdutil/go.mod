module cloudeng.io/cmdutil

go 1.27.0

require (
	cloudeng.io/errors v0.0.14-0.20261211200254-402a023bdfa8
	cloudeng.io/file v0.0.0-20261026191912-bcd1dece5d6c
	cloudeng.io/logging v0.0.0-20261213005701-54057fd3561a
	cloudeng.io/sync v0.0.14-0.20261211200254-402a023bdfa8
	cloudeng.io/text v0.0.16-0.20261211200254-402a023bdfa8
	cloudeng.io/types v0.0.0-20261213005701-54057fd3561a
	gopkg.in/yaml.v3 v3.0.1
)

require (
	cloudeng.io/algo v0.0.0-20261213005701-54057fd3561a // indirect
	cloudeng.io/os v0.0.0-20261213005701-54057fd3561a // indirect
	cloudeng.io/path v0.0.10-0.20261211200254-402a023bdfa8 // indirect
	cloudeng.io/sys v0.0.0-20261228224046-f52e6dac40a0 // indirect
	github.com/kr/text v0.2.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
)

replace cloudeng.io/errors => ../errors

replace cloudeng.io/file => ../file

replace cloudeng.io/logging => ../logging

replace cloudeng.io/sync => ../sync

replace cloudeng.io/text => ../text

replace cloudeng.io/sys => ../sys

replace cloudeng.io/algo => ../algo

replace cloudeng.io/os => ../os

replace cloudeng.io/types => ../types

replace cloudeng.io/path => ../path
