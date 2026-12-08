module cloudeng.io/security

go 1.27.0

require (
	cloudeng.io/encoding v0.0.0-20261026191912-bcd1dece5d6c
	cloudeng.io/file v0.0.0-20261026191912-bcd1dece5d6c
	cloudeng.io/os v0.0.0-20261202200107-dcb220c723da
)

require (
	cloudeng.io/algo v0.0.0-20261202200107-dcb220c723da // indirect
	cloudeng.io/errors v0.0.14-0.20260312171538-61fcde6ce278 // indirect
	cloudeng.io/sync v0.0.12-0.20260804222138-e9281ed260ba // indirect
	cloudeng.io/sys v0.0.0-20261024235640-5050ffdc866a // indirect
	cloudeng.io/types v0.0.0-20261026191912-bcd1dece5d6c // indirect
	golang.org/x/sys v0.50.0 // indirect
)

replace (
	cloudeng.io/encoding => ../encoding
	cloudeng.io/types => ../types
)
