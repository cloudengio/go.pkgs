module cloudeng.io/security

go 1.27.0

require (
	cloudeng.io/encoding v0.0.0-20261026191912-bcd1dece5d6c
	cloudeng.io/file v0.0.0-20261026191912-bcd1dece5d6c
	cloudeng.io/os v0.0.0-20261213005701-54057fd3561a
)

require (
	cloudeng.io/algo v0.0.0-20261213005701-54057fd3561a // indirect
	cloudeng.io/errors v0.0.14-0.20261211200254-402a023bdfa8 // indirect
	cloudeng.io/path v0.0.10-0.20261211200254-402a023bdfa8 // indirect
	cloudeng.io/sync v0.0.14-0.20261211200254-402a023bdfa8 // indirect
	cloudeng.io/sys v0.0.0-20261213005701-54057fd3561a // indirect
	cloudeng.io/types v0.0.0-20261026191912-bcd1dece5d6c // indirect
	golang.org/x/sys v0.51.0 // indirect
)

replace (
	cloudeng.io/encoding => ../encoding
	cloudeng.io/types => ../types
)

replace cloudeng.io/algo => ../algo

replace cloudeng.io/errors => ../errors

replace cloudeng.io/file => ../file

replace cloudeng.io/os => ../os

replace cloudeng.io/sync => ../sync
