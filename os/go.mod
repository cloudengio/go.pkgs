module cloudeng.io/os

go 1.27.0

require (
	cloudeng.io/algo v0.0.0-20261202200107-dcb220c723da
	cloudeng.io/errors v0.0.14-0.20260312171538-61fcde6ce278
	cloudeng.io/windows v0.0.0-20261213010356-000921b92db1
	golang.org/x/sys v0.51.0
)

replace cloudeng.io/errors => ../errors

replace cloudeng.io/algo => ../algo
