module cloudeng.io/vms

go 1.26.2

require (
	cloudeng.io/algo v0.0.0-20261202200107-dcb220c723da
	cloudeng.io/cicd v0.0.0-20261026191912-bcd1dece5d6c
	cloudeng.io/errors v0.0.14-0.20260312171538-61fcde6ce278
	cloudeng.io/logging v0.0.0-20261027225206-401592c3d504
	cloudeng.io/os v0.0.0-20260527194618-4cb6d4558850
	cloudeng.io/sync v0.0.12-0.20260804222138-e9281ed260ba
	gopkg.in/yaml.v3 v3.0.1
)

require (
	cloudeng.io/debug v0.0.0-20260527194618-4cb6d4558850 // indirect
	github.com/kr/pretty v0.3.1 // indirect
	github.com/rogpeppe/go-internal v1.14.1 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	gopkg.in/check.v1 v1.0.0-20201130134442-10cb98267c6c // indirect
)

replace cloudeng.io/cicd => ../cicd

replace cloudeng.io/errors => ../errors

replace cloudeng.io/os => ../os

replace cloudeng.io/sync => ../sync

replace cloudeng.io/algo => ../algo

replace cloudeng.io/logging => ../logging
