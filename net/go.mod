module cloudeng.io/net

go 1.27.0

require (
	cloudeng.io/algo v0.0.0-20261217172529-15308d7c549f
	cloudeng.io/errors v0.0.14-0.20261211200254-402a023bdfa8
	cloudeng.io/file v0.0.0-20261217172529-15308d7c549f
	cloudeng.io/logging v0.0.0-20261217172529-15308d7c549f
	cloudeng.io/sync v0.0.14-0.20261211200254-402a023bdfa8
	golang.org/x/crypto v0.61.0
	golang.org/x/sys v0.51.0
)

require (
	cloudeng.io/os v0.0.0-20261217172529-15308d7c549f // indirect
	cloudeng.io/sys v0.0.0-20261217172529-15308d7c549f // indirect
	golang.org/x/sync v0.25.0 // indirect
)

replace cloudeng.io/algo => ../algo

replace cloudeng.io/errors => ../errors

replace cloudeng.io/file => ../file

replace cloudeng.io/sys => ../sys

replace cloudeng.io/sync => ../sync

replace cloudeng.io/logging => ../logging

replace cloudeng.io/os => ../os
