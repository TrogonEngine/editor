module github.com/trogonengine/editor

go 1.27

toolchain go1.27.1

require (
	github.com/go-gl/mathgl v1.2.0
	github.com/gogpu/ui v0.1.56-0.20261211114805-680fdff770e7
	github.com/qmuntal/gltf v0.29.0
	github.com/trogonengine/assets v0.0.0-20261213031254-d59ef9b8f239
	github.com/trogonengine/characters v0.1.0-alpha.3
	github.com/trogonengine/core v0.0.0-20261213010916-26ec47ad9a0d
	github.com/trogonengine/gameui v0.1.0-alpha.2.0.20261214100600-705941166592
	github.com/trogonengine/procedural v0.1.0-alpha.2
	github.com/trogonengine/render v0.1.0-alpha.5
	github.com/trogonengine/text v0.1.0-alpha.4
	github.com/trogonengine/ui/style v0.0.0-20261213022205-2279a747a28d
	github.com/trogonengine/worlds v0.1.0-alpha.2
)

require (
	github.com/coregx/signals v0.1.1 // indirect
	github.com/fsnotify/fsnotify v1.10.1 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/go-webgpu/goffi v0.6.8 // indirect
	github.com/go-webgpu/webgpu v0.6.0 // indirect
	github.com/gogpu/gg v0.52.9 // indirect
	github.com/gogpu/gogpu v0.56.0 // indirect
	github.com/gogpu/gpucontext v0.32.1 // indirect
	github.com/gogpu/gputypes v0.9.2 // indirect
	github.com/gogpu/naga v0.22.8 // indirect
	github.com/gogpu/wgpu v0.35.6 // indirect
	github.com/mlange-42/ark v0.8.3 // indirect
	golang.org/x/image v0.45.0 // indirect
	golang.org/x/sys v0.47.0 // indirect
	golang.org/x/text v0.41.0 // indirect
)

// Use the TrogonEngine forks at these versions so workspace checkouts still take precedence.
replace (
	github.com/go-webgpu/goffi v0.6.8 => github.com/trogonengine/goffi v0.6.9-0.20261214042732-b20c249ebb35
	github.com/gogpu/gogpu v0.56.0 => github.com/trogonengine/platform v0.56.1-0.20261214043541-d0c41e9de3cd
	github.com/gogpu/naga v0.22.8 => github.com/trogonengine/shader v0.22.9-0.20261214023147-7d50e350bfcd
	github.com/gogpu/ui v0.1.56-0.20261211114805-680fdff770e7 => github.com/trogonengine/ui v0.0.0-20261213023417-4880990b6629
	github.com/gogpu/wgpu v0.35.6 => github.com/trogonengine/gpu v0.0.0-20261214042956-d54f58316b9b
)
