package main

import "unsafe"

// Minimal D3D11, D3D12 and DXGI declarations. layout_test.go checks every
// structure against sizes reported by the Windows SDK compiler.

const (
	formatRGBA16F = 10
	formatRGB10   = 24
	formatRGBA8   = 28
	formatRG16F   = 34
	formatR32F    = 41
	formatR16F    = 54
	formatBGRA8   = 87

	stateCommon      = 0
	stateRender      = 0x4
	stateUnordered   = 0x8
	stateComputeRead = 0x40
	statePixelRead   = 0x80
	stateRead        = stateComputeRead | statePixelRead
	stateCopyDest    = 0x400
	stateCopySource  = 0x800

	flagRender    = 0x1
	flagUnordered = 0x4
)

// Vtable indexes.
const (
	d3d11CreateTexture2D       = 5
	d3d11OpenSharedFence       = 67
	d3d11CopySubresourceRegion = 46
	d3d11Flush                 = 111
	d3d11Signal                = 147
	d3d11SetProtected          = 5

	dxgiGetParent            = 6
	dxgiGetAdapter           = 7
	dxgiCheckSupport         = 9
	dxgiSetThreadPriority    = 10
	dxgiGetDesc1             = 10
	dxgiCreateSharedHandle   = 13
	dxgiCreateSwapChain      = 15
	swapPresent              = 8
	swapGetBuffer            = 9
	swapGetFrameStatistics   = 16
	swapGetLastPresentCount  = 17
	swapSetMaximumLatency    = 31
	swapGetWaitable          = 33
	swapGetCurrentBackBuffer = 36

	deviceCreateQueue        = 8
	deviceCreateAllocator    = 9
	deviceCreateGraphics     = 10
	deviceCreateCompute      = 11
	deviceCreateList         = 12
	deviceCreateHeap         = 14
	deviceIncrement          = 15
	deviceCreateSignature    = 16
	deviceCreateSRV          = 18
	deviceCreateUAV          = 19
	deviceCreateRTV          = 20
	deviceCreateResource     = 27
	deviceCreateSharedHandle = 31
	deviceOpenSharedHandle   = 32
	deviceCreateFence        = 36
	deviceRemovedReason      = 37
	deviceCreateQueryHeap    = 39

	queueExecute   = 10
	queueSignal    = 14
	queueWait      = 15
	queueFrequency = 16
	fenceCompleted = 8
	fenceSetEvent  = 9
	resourceMap    = 8
	heapCPU        = 9
	heapGPU        = 10

	allocatorReset        = 8
	listClose             = 9
	listReset             = 10
	listDraw              = 12
	listDispatch          = 14
	listCopyTexture       = 16
	listCopyResource      = 17
	listTopology          = 20
	listViewports         = 21
	listScissors          = 22
	listPipeline          = 25
	listBarrier           = 26
	listHeaps             = 28
	listComputeSignature  = 29
	listGraphicsSignature = 30
	listComputeTable      = 31
	listGraphicsTable     = 32
	listComputeConstants  = 35
	listGraphicsConstants = 36
	listRenderTargets     = 46
	listClearRenderTarget = 48
	listEndQuery          = 53
	listResolveQueries    = 54
	debugEnable           = 3
	infoQueueClear        = 4
	infoQueueGetMessage   = 5
	infoQueueCount        = 8
	blobPointer           = 3
	blobSize              = 4
)

var (
	iidD3D11Device5   = guid{0x8ffde202, 0xa0e7, 0x45df, [8]byte{0x9e, 0x01, 0xe8, 0x37, 0x80, 0x1b, 0x5e, 0xa0}}
	iidD3D11Context4  = guid{0x917600da, 0xf58c, 0x4c33, [8]byte{0x98, 0xd8, 0x3e, 0x15, 0xb3, 0x90, 0xfa, 0x24}}
	iidD3D11Threads   = guid{0x9b7e4e00, 0x342c, 0x4106, [8]byte{0xa1, 0x9f, 0x4f, 0x27, 0x04, 0xf6, 0x89, 0xf0}}
	iidD3D11Texture   = guid{0x6f15aaf2, 0xd208, 0x4e89, [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
	iidDXGIDevice     = guid{0x54ec77fa, 0x1377, 0x44e6, [8]byte{0x8c, 0x32, 0x88, 0xfd, 0x5f, 0x44, 0xc8, 0x4c}}
	iidDXGIResource1  = guid{0x30961379, 0x4609, 0x4a41, [8]byte{0x99, 0x8e, 0x54, 0xfe, 0x56, 0x7e, 0xe0, 0xc1}}
	iidDXGIFactory2   = guid{0x50c83a1c, 0xe072, 0x4c48, [8]byte{0x87, 0xb0, 0x36, 0x30, 0xfa, 0x36, 0xa6, 0xd0}}
	iidDXGIAdapter1   = guid{0x29038f61, 0x3839, 0x4626, [8]byte{0x91, 0xfd, 0x08, 0x68, 0x79, 0x01, 0x1a, 0x05}}
	iidSwapChain3     = guid{0x94d99bdb, 0xf1f8, 0x4ab0, [8]byte{0xb2, 0x36, 0x7d, 0xa0, 0x17, 0x0e, 0xda, 0xb1}}
	iidDevice         = guid{0x189819f1, 0x1db6, 0x4b57, [8]byte{0xbe, 0x54, 0x18, 0x21, 0x33, 0x9b, 0x85, 0xf7}}
	iidQueue          = guid{0x0ec870a6, 0x5d7e, 0x4c22, [8]byte{0x8c, 0xfc, 0x5b, 0xaa, 0xe0, 0x76, 0x16, 0xed}}
	iidAllocator      = guid{0x6102dee4, 0xaf59, 0x4b09, [8]byte{0xb9, 0x99, 0xb4, 0x4d, 0x73, 0xf0, 0x9b, 0x24}}
	iidList           = guid{0x5b160d0f, 0xac1b, 0x4185, [8]byte{0x8b, 0xa8, 0xb3, 0xae, 0x42, 0xa5, 0xa4, 0x55}}
	iidDescriptorHeap = guid{0x8efb471d, 0x616c, 0x4f49, [8]byte{0x90, 0xf7, 0x12, 0x7b, 0xb7, 0x63, 0xfa, 0x51}}
	iidFence          = guid{0x0a753dcf, 0xc4d8, 0x4b91, [8]byte{0xad, 0xf6, 0xbe, 0x5a, 0x60, 0xd9, 0x5a, 0x76}}
	iidD3D11Fence     = guid{0xaffde9d1, 0x1df7, 0x4bb7, [8]byte{0x8a, 0x34, 0x0f, 0x46, 0x25, 0x1d, 0xab, 0x80}}
	iidResource       = guid{0x696442be, 0xa72e, 0x4059, [8]byte{0xbc, 0x79, 0x5b, 0x5c, 0x98, 0x04, 0x0f, 0xad}}
	iidSignature      = guid{0xc54a6b66, 0x72df, 0x4ee8, [8]byte{0x8b, 0xe5, 0xa9, 0x46, 0xa1, 0x42, 0x92, 0x14}}
	iidPipeline       = guid{0x765a30f3, 0xf624, 0x4c6f, [8]byte{0xa8, 0x28, 0xac, 0xe9, 0x48, 0x62, 0x24, 0x45}}
	iidQueryHeap      = guid{0x0d9658ae, 0xed45, 0x469e, [8]byte{0xa6, 0x1d, 0x97, 0x0e, 0xc5, 0x83, 0xca, 0xb4}}
	iidDebug          = guid{0x344488b7, 0x6846, 0x474b, [8]byte{0xb9, 0x89, 0xf0, 0x27, 0x44, 0x82, 0x45, 0xe0}}
	iidInfoQueue      = guid{0x0742a90b, 0xc387, 0x483f, [8]byte{0xb9, 0x46, 0x30, 0xa7, 0xe4, 0xe6, 0x14, 0x58}}
)

type sample struct{ count, quality uint32 }

type queueDesc struct {
	kind, priority int32
	flags, node    uint32
}

type descriptorHeapDesc struct {
	kind                int32
	count, flags, nodes uint32
}

type heapProperties struct {
	kind, page, pool int32
	create, visible  uint32
}

type resourceDesc struct {
	dimension     int32
	alignment     uint64
	width         uint64
	height        uint32
	depth, levels uint16
	format        uint32
	sample        sample
	layout, flags uint32
}

// Only transitions are needed.
type barrier struct {
	kind, flags                uint32
	resource                   *object
	subresource, before, after uint32
}

type bytecode struct {
	data unsafe.Pointer
	size uintptr
}

type computeDesc struct {
	signature *object
	shader    bytecode
	node      uint32
	cached    bytecode
	flags     uint32
}

type blendTarget struct {
	enable, logic                                        int32
	source, dest, op, sourceAlpha, destAlpha, opA, logOp uint32
	mask                                                 uint8
}

type graphicsDesc struct {
	signature                       *object
	vertex, pixel, domain, hull, gs bytecode
	stream                          struct {
		declaration unsafe.Pointer
		entries     uint32
		strides     unsafe.Pointer
		count, last uint32
	}
	blend struct {
		coverage, independent int32
		targets               [8]blendTarget
	}
	sampleMask uint32
	raster     struct {
		fill, cull                    uint32
		front, bias                   int32
		clamp, slope                  float32
		depthClip, multisample, lines int32
		forced, conservative          uint32
	}
	depth struct {
		enable              int32
		write, compare      uint32
		stencil             int32
		readMask, writeMask uint8
		front, back         [4]uint32
	}
	input struct {
		elements unsafe.Pointer
		count    uint32
	}
	strip, topology, count uint32
	formats                [8]uint32
	depthFormat            uint32
	sample                 sample
	node                   uint32
	cached                 bytecode
	flags                  uint32
}

type queryHeapDesc struct{ kind, count, node uint32 }

type textureLocation struct {
	resource                                *object
	kind                                    uint32
	offset                                  uint64 // subresource index for textures
	format, width, height, depth, rowLength uint32
}

type viewport struct{ x, y, width, height, near, far float32 }

type rect struct{ left, top, right, bottom int32 }

func (r rect) width() int32  { return r.right - r.left }
func (r rect) height() int32 { return r.bottom - r.top }

type texture11Desc struct {
	width, height, levels, layers, format uint32
	sample                                sample
	usage, bind, access, misc             uint32
}

type box struct{ left, top, front, right, bottom, back uint32 }

type swapChainDesc struct {
	width, height, format               uint32
	stereo                              int32
	sample                              sample
	usage, count, scaling, effect, mode uint32
	flags                               uint32
}

type frameStatistics struct {
	presents, presentRefresh, syncRefresh uint32
	qpc, gpu                              int64
}

type adapterDesc struct {
	name                                          [128]uint16
	vendor, device, subsystem, revision           uint32
	dedicatedVideo, dedicatedSystem, sharedSystem uintptr
	luid                                          [2]uint32
	flags                                         uint32
}
