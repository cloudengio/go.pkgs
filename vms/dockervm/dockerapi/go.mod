module cloudeng.io/vms/dockervm/dockerapi

go 1.27.0

require (
	cloudeng.io/algo v0.0.0-20261202200107-dcb220c723da
	cloudeng.io/cicd v0.0.0-20261026191912-bcd1dece5d6c
	cloudeng.io/vms v0.0.0-20260527194618-4cb6d4558850
	github.com/containerd/errdefs v1.0.0
	github.com/docker/go-sdk/client v0.1.0-alpha014
	github.com/moby/moby/api v1.57.1
	github.com/moby/moby/client v0.6.4
)

require (
	cloudeng.io/errors v0.0.14-0.20260312171538-61fcde6ce278 // indirect
	cloudeng.io/logging v0.0.0-20261027225206-401592c3d504 // indirect
	cloudeng.io/os v0.0.0-20260527194618-4cb6d4558850 // indirect
	cloudeng.io/sync v0.0.12-0.20260804222138-e9281ed260ba // indirect
	github.com/Microsoft/go-winio v0.6.4 // indirect
	github.com/caarlos0/env/v11 v11.4.2 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/containerd/errdefs/pkg v0.3.0 // indirect
	github.com/distribution/reference v0.6.0 // indirect
	github.com/docker/go-connections v0.8.2 // indirect
	github.com/docker/go-sdk/config v0.1.0-alpha014 // indirect
	github.com/docker/go-sdk/context v0.1.0-alpha014 // indirect
	github.com/docker/go-units v0.5.0 // indirect
	github.com/felixge/httpsnoop v1.1.0 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/moby/docker-image-spec v1.3.1 // indirect
	github.com/opencontainers/go-digest v1.0.0 // indirect
	github.com/opencontainers/image-spec v1.1.1 // indirect
	github.com/stretchr/testify v1.12.1 // indirect
	go.opentelemetry.io/auto/sdk v1.2.2 // indirect
	go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp v0.73.0 // indirect
	go.opentelemetry.io/otel v1.48.0 // indirect
	go.opentelemetry.io/otel/log v1.48.0 // indirect
	go.opentelemetry.io/otel/metric v1.48.0 // indirect
	go.opentelemetry.io/otel/trace v1.48.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
)

replace cloudeng.io/vms => ../..

replace cloudeng.io/errors => ../../../errors

replace cloudeng.io/os => ../../../os

replace cloudeng.io/algo => ../../../algo

replace cloudeng.io/sync => ../../../sync
