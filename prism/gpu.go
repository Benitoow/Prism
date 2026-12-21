package main

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"sync"
	"syscall"
	"unsafe"
)

//go:embed prism.hlsl
var shaderSource []byte

var (
	createDevice11 = system("d3d11.dll").NewProc("D3D11CreateDevice")
	createDevice12 = system("d3d12.dll").NewProc("D3D12CreateDevice")
	debugInterface = system("d3d12.dll").NewProc("D3D12GetDebugInterface")
	compile        = system("d3dcompiler_47.dll").NewProc("D3DCompile")
)

var computePasses = []string{"pyramid", "explore", "search", "fill", "refine", "vectors", "blend"}

// shaders are compiled once, in the background, while the user opens a game.
var shaders = sync.OnceValues(func() (map[string][]byte, error) {
	compiled := map[string][]byte{}
	profiles := map[string]string{"cover": "vs_5_0", "enlarge": "ps_5_0"}
	for _, name := range computePasses {
		profiles[name] = "cs_5_0"
	}
	for name, profile := range profiles {
		entry, target := append([]byte(name), 0), append([]byte(profile), 0)
		var code, message *object
		r, _, _ := compile.Call(uintptr(unsafe.Pointer(&shaderSource[0])), uintptr(len(shaderSource)),
			0, 0, 0, uintptr(unsafe.Pointer(&entry[0])), uintptr(unsafe.Pointer(&target[0])),
			1<<15, 0, uintptr(unsafe.Pointer(&code)), uintptr(unsafe.Pointer(&message)))
		if int32(r) < 0 {
			return nil, fmt.Errorf("shader %s: %s", name, blob(message))
		}
		message.release()
		compiled[name] = blob(code)
		code.release()
	}
	return compiled, nil
})

func blob(o *object) []byte {
	if o == nil {
		return nil
	}
	data := o.call(blobPointer)
	return append([]byte(nil), unsafe.Slice(*(**byte)(unsafe.Pointer(&data)), o.call(blobSize))...)
}

type texture struct {
	resource              *object
	format, width, height uint32
	state                 uint32
}

// gpu owns a D3D11 device for Windows Graphics Capture and a D3D12 device on
// the same adapter for everything else. Both share one fence timeline.
type gpu struct {
	scope
	owner                *scope // releases new objects
	name, driver         string
	device11, context11  *object
	context4, fence11    *object
	device, queue, fence *object
	list                 *object
	compute, graphics    *object // root signatures
	passes               map[string]*object
	views, targets       *object
	nextView, nextTarget uintptr
	viewSize, targetSize uintptr
	tick                 uint64
	frequency            uint64
	completed            syscall.Handle
	info                 *object
}

func newGPU(priority int32) (g *gpu, err error) {
	g = &gpu{}
	g.owner = &g.scope
	err = attempt(func() { g.open(priority) })
	if err != nil {
		g.close()
		return nil, err
	}
	return g, nil
}

func (g *gpu) open(priority int32) {
	debug := os.Getenv("PRISM_DEBUG") != ""
	if debug {
		var layer *object
		if r, _, _ := debugInterface.Call(uintptr(unsafe.Pointer(&iidDebug)), uintptr(unsafe.Pointer(&layer))); r == 0 {
			layer.call(debugEnable)
			layer.release()
		}
	}
	const hardware, bgra, version = 1, 0x20, 7
	r, _, _ := createDevice11.Call(0, hardware, 0, bgra, 0, 0, version,
		uintptr(unsafe.Pointer(&g.device11)), 0, uintptr(unsafe.Pointer(&g.context11)))
	must("D3D11CreateDevice", r)
	g.own(g.device11)
	g.own(g.context11)
	// The capture pool raises events on its own threads.
	if threads := g.context11.query(&iidD3D11Threads); threads != nil {
		threads.call(d3d11SetProtected, 1)
		threads.release()
	}
	dxgi := g.own(g.device11.query(&iidDXGIDevice))
	// Best effort. A late copy delays every following step.
	dxgi.call(dxgiSetThreadPriority, 7)
	var adapter *object
	must("GetAdapter", dxgi.call(dxgiGetAdapter, uintptr(unsafe.Pointer(&adapter))))
	g.own(adapter)
	if detailed := adapter.query(&iidDXGIAdapter1); detailed != nil {
		var desc adapterDesc
		detailed.call(dxgiGetDesc1, uintptr(unsafe.Pointer(&desc)))
		detailed.release()
		g.name = syscall.UTF16ToString(desc.name[:])
	}
	var v [4]uint16
	if r := adapter.call(dxgiCheckSupport, uintptr(unsafe.Pointer(&iidDXGIDevice)), uintptr(unsafe.Pointer(&v))); r == 0 {
		g.driver = fmt.Sprintf("%d.%d.%d.%d", v[3], v[2], v[1], v[0])
	}
	const level11 = 0xb000
	r, _, _ = createDevice12.Call(uintptr(unsafe.Pointer(adapter)), level11,
		uintptr(unsafe.Pointer(&iidDevice)), uintptr(unsafe.Pointer(&g.device)))
	must("D3D12CreateDevice", r)
	g.own(g.device)
	if debug {
		g.info = g.own(g.device.query(&iidInfoQueue))
	}
	queue := queueDesc{priority: priority}
	g.queue = g.make("CreateCommandQueue", deviceCreateQueue, &iidQueue, uintptr(unsafe.Pointer(&queue)))
	must("GetTimestampFrequency", g.queue.call(queueFrequency, uintptr(unsafe.Pointer(&g.frequency))))

	const shared, all = 1, 0x10000000
	g.fence = g.make("CreateFence", deviceCreateFence, &iidFence, 0, shared)
	var handle syscall.Handle
	must("CreateSharedHandle", g.device.call(deviceCreateSharedHandle, uintptr(unsafe.Pointer(g.fence)), 0, all, 0,
		uintptr(unsafe.Pointer(&handle))))
	defer syscall.CloseHandle(handle)
	device5 := g.device11.query(&iidD3D11Device5)
	g.context4 = g.own(g.context11.query(&iidD3D11Context4))
	if device5 == nil || g.context4 == nil {
		check(errors.New("Direct3D 11.4 is unavailable"))
	}
	defer device5.release()
	must("OpenSharedFence", device5.call(d3d11OpenSharedFence, uintptr(handle),
		uintptr(unsafe.Pointer(&iidD3D11Fence)), uintptr(unsafe.Pointer(&g.fence11))))
	g.own(g.fence11)
	g.completed = newEvent(false)
	g.later(func() { syscall.CloseHandle(g.completed) })

	const visible = 1
	g.views, g.viewSize = g.descriptors(0, 256, visible)
	g.targets, g.targetSize = g.descriptors(2, 16, 0)
	allocator := g.allocator()
	g.list = g.make("CreateCommandList", deviceCreateList, &iidList, 0, 0, uintptr(unsafe.Pointer(allocator)), 0)
	must("Close", g.list.call(listClose))
	g.pipelines()
}

// make calls a creation method whose last arguments are an IID and a result.
//
//go:uintptrescapes
func (g *gpu) make(what string, method int, id *guid, args ...uintptr) *object {
	var out *object
	args = append(append([]uintptr(nil), args...), uintptr(unsafe.Pointer(id)), address(uintptr(unsafe.Pointer(&out))))
	must(what, g.device.call(method, args...))
	return g.owner.own(out)
}

// lend lets a scope own everything created until the returned function runs.
// Closing the scope also frees the shader views. Scopes close in reverse order.
func (g *gpu) lend(s *scope) (done func()) {
	owner, view, target := g.owner, g.nextView, g.nextTarget
	s.later(func() { g.nextView, g.nextTarget = view, target })
	g.owner = s
	return func() { g.owner = owner }
}

func (g *gpu) descriptors(kind int32, count, flags uint32) (*object, uintptr) {
	desc := descriptorHeapDesc{kind, count, flags, 0}
	heap := g.make("CreateDescriptorHeap", deviceCreateHeap, &iidDescriptorHeap, uintptr(unsafe.Pointer(&desc)))
	return heap, g.device.call(deviceIncrement, uintptr(kind))
}

func (g *gpu) allocator() *object {
	return g.make("CreateCommandAllocator", deviceCreateAllocator, &iidAllocator, 0)
}

func (g *gpu) pipelines() {
	code, err := shaders()
	check(err)
	signature := func(shader []byte) *object {
		return g.make("CreateRootSignature", deviceCreateSignature, &iidSignature, 0,
			uintptr(unsafe.Pointer(&shader[0])), uintptr(len(shader)))
	}
	shader := func(name string) bytecode {
		return bytecode{unsafe.Pointer(&code[name][0]), uintptr(len(code[name]))}
	}
	g.passes = map[string]*object{}
	g.compute = signature(code["pyramid"])
	for _, name := range computePasses {
		desc := computeDesc{signature: g.compute, shader: shader(name)}
		g.passes[name] = g.make("CreateComputePipelineState", deviceCreateCompute, &iidPipeline, uintptr(unsafe.Pointer(&desc)))
	}
	g.graphics = signature(code["enlarge"])
	desc := graphicsDesc{signature: g.graphics, vertex: shader("cover"), pixel: shader("enlarge"),
		sampleMask: ^uint32(0), topology: 3, count: 1, sample: sample{1, 0}}
	desc.raster.fill, desc.raster.cull, desc.raster.depthClip = 3, 1, 1
	desc.blend.targets[0].mask = 15
	desc.formats[0] = formatRGBA8
	g.passes["enlarge"] = g.make("CreateGraphicsPipelineState", deviceCreateGraphics, &iidPipeline, uintptr(unsafe.Pointer(&desc)))
}

func heapStart(heap *object, method int) (handle uintptr) {
	heap.call(method, uintptr(unsafe.Pointer(&handle)))
	return handle
}

// table writes the shader views of a compute pass: four inputs, four outputs.
// Unused places repeat the last texture, because older GPUs require valid views.
func (g *gpu) table(inputs, outputs []*texture) uintptr {
	first := g.view(inputs[0])
	for i := 1; i < 4; i++ {
		g.view(inputs[min(i, len(inputs)-1)])
	}
	for i := range 4 {
		t := outputs[min(i, len(outputs)-1)]
		g.device.call(deviceCreateUAV, uintptr(unsafe.Pointer(t.resource)), 0, 0, g.place())
	}
	return first
}

// view makes one texture readable by a pass and returns its table.
func (g *gpu) view(t *texture) uintptr {
	index := g.nextView
	g.device.call(deviceCreateSRV, uintptr(unsafe.Pointer(t.resource)), 0, g.place())
	return heapStart(g.views, heapGPU) + index*g.viewSize
}

func (g *gpu) place() uintptr {
	g.nextView++
	return heapStart(g.views, heapCPU) + (g.nextView-1)*g.viewSize
}

// bind selects Prism's shader views and signatures. AMD's code replaces them.
func (g *gpu) bind() {
	heaps := [1]*object{g.views}
	g.list.call(listHeaps, 1, uintptr(unsafe.Pointer(&heaps[0])))
	g.list.call(listComputeSignature, uintptr(unsafe.Pointer(g.compute)))
	g.list.call(listGraphicsSignature, uintptr(unsafe.Pointer(g.graphics)))
}

// run records a compute pass over a grid in groups of 8x8.
func (g *gpu) run(pass string, p params, table uintptr, width, height uint32) {
	g.runGroups(pass, p, table, (width+7)/8, (height+7)/8)
}

func (g *gpu) runGroups(pass string, p params, table uintptr, columns, rows uint32) {
	g.list.call(listPipeline, uintptr(unsafe.Pointer(g.passes[pass])))
	g.list.call(listComputeConstants, 0, unsafe.Sizeof(p)/4, uintptr(unsafe.Pointer(&p)), 0)
	g.list.call(listComputeTable, 1, table)
	g.list.call(listDispatch, uintptr(columns), uintptr(rows), 1)
}

func (g *gpu) renderTarget(t *texture) uintptr {
	handle := heapStart(g.targets, heapCPU) + g.nextTarget*g.targetSize
	g.device.call(deviceCreateRTV, uintptr(unsafe.Pointer(t.resource)), 0, handle)
	g.nextTarget++
	return handle
}

func (g *gpu) texture(format, width, height, flags, state uint32) *texture {
	heap := heapProperties{kind: 1}
	desc := resourceDesc{dimension: 3, width: uint64(width), height: height, depth: 1, levels: 1,
		format: format, sample: sample{1, 0}, flags: flags}
	resource := g.make("CreateTexture", deviceCreateResource, &iidResource, uintptr(unsafe.Pointer(&heap)), 0,
		uintptr(unsafe.Pointer(&desc)), uintptr(state), 0)
	return &texture{resource, format, width, height, state}
}

// buffer creates CPU memory for uploads (kind 2) or readback (kind 3).
func (g *gpu) buffer(kind int32, size uint64) (*object, []byte) {
	heap := heapProperties{kind: kind}
	desc := resourceDesc{dimension: 1, width: size, height: 1, depth: 1, levels: 1, sample: sample{1, 0}, layout: 1}
	state := uintptr(0xac3) // GENERIC_READ
	if kind == 3 {
		state = stateCopyDest
	}
	resource := g.make("CreateBuffer", deviceCreateResource, &iidResource, uintptr(unsafe.Pointer(&heap)), 0,
		uintptr(unsafe.Pointer(&desc)), state, 0)
	var data *byte
	must("Map", resource.call(resourceMap, 0, 0, uintptr(unsafe.Pointer(&data))))
	return resource, unsafe.Slice(data, size)
}

// shared creates a texture that D3D11 writes and D3D12 reads.
func (g *gpu) shared(format, width, height uint32) (d3d11 *object, d3d12 *texture) {
	const shaderResource, renderTarget, sharedHandle, sharedResource = 0x8, 0x20, 0x800, 0x2
	desc := texture11Desc{width: width, height: height, levels: 1, layers: 1, format: format,
		sample: sample{1, 0}, bind: shaderResource | renderTarget, misc: sharedHandle | sharedResource}
	must("CreateTexture2D", g.device11.call(d3d11CreateTexture2D, uintptr(unsafe.Pointer(&desc)), 0,
		uintptr(unsafe.Pointer(&d3d11))))
	g.owner.own(d3d11)
	resource := d3d11.query(&iidDXGIResource1)
	defer resource.release()
	const readWrite = 0x80000000 | 1
	var handle syscall.Handle
	must("CreateSharedHandle", resource.call(dxgiCreateSharedHandle, 0, readWrite, 0, uintptr(unsafe.Pointer(&handle))))
	defer syscall.CloseHandle(handle)
	d3d12 = &texture{format: format, width: width, height: height, state: stateCommon}
	must("OpenSharedHandle", g.device.call(deviceOpenSharedHandle, uintptr(handle),
		uintptr(unsafe.Pointer(&iidResource)), uintptr(unsafe.Pointer(&d3d12.resource))))
	g.owner.own(d3d12.resource)
	return d3d11, d3d12
}

// transition moves textures to a state and skips those already there.
func (g *gpu) transition(state uint32, textures ...*texture) {
	const every = ^uint32(0)
	barriers := make([]barrier, 0, 8)
	for _, t := range textures {
		if t.state != state {
			barriers = append(barriers, barrier{0, 0, t.resource, every, t.state, state})
			t.state = state
		}
	}
	if len(barriers) > 0 {
		g.list.call(listBarrier, uintptr(len(barriers)), uintptr(unsafe.Pointer(&barriers[0])))
	}
}

func (g *gpu) begin(allocator *object) {
	must("Reset", g.list.call(listReset, uintptr(unsafe.Pointer(allocator)), 0))
}

func (g *gpu) submit() {
	must("Close", g.list.call(listClose))
	lists := [1]*object{g.list}
	g.queue.call(queueExecute, 1, uintptr(unsafe.Pointer(&lists[0])))
}

// signal marks the end of the submitted work and returns its fence value.
func (g *gpu) signal() uint64 {
	g.tick++
	must("Signal", g.queue.call(queueSignal, uintptr(unsafe.Pointer(g.fence)), uintptr(g.tick)))
	return g.tick
}

func (g *gpu) done(tick uint64) bool { return uint64(g.fence.call(fenceCompleted)) >= tick }

// wait blocks until the GPU reaches a fence value.
func (g *gpu) wait(tick uint64) {
	if g.done(tick) {
		return
	}
	must("SetEventOnCompletion", g.fence.call(fenceSetEvent, uintptr(tick), uintptr(g.completed)))
	if waitFor(g.completed, 2000) != 0 && !g.done(tick) {
		must("GetDeviceRemovedReason", g.device.call(deviceRemovedReason))
		check(errors.New("the GPU stopped responding"))
	}
}

// idle waits for all submitted work. Call it before releasing resources.
func (g *gpu) idle() { attempt(func() { g.wait(g.signal()) }) }

// messages returns and clears D3D12 validation messages. Needs PRISM_DEBUG.
func (g *gpu) messages() (text []string) {
	if g.info == nil {
		return nil
	}
	for i := range g.info.call(infoQueueCount) {
		var size uintptr
		g.info.call(infoQueueGetMessage, i, 0, uintptr(unsafe.Pointer(&size)))
		data := make([]uint64, size/8+1)
		message := (*struct {
			category, severity, id int32
			text                   *byte
			length                 uintptr
		})(unsafe.Pointer(&data[0]))
		g.info.call(infoQueueGetMessage, i, uintptr(unsafe.Pointer(message)), uintptr(unsafe.Pointer(&size)))
		// Clearing without a preset color is only slower. Swapchains have none.
		const presetColor = 820
		if message.severity <= 2 && message.length > 0 && message.id != presetColor {
			text = append(text, string(unsafe.Slice(message.text, message.length-1)))
		}
	}
	g.info.call(infoQueueClear)
	return text
}
