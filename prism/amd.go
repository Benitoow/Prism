package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// Declarations for AMD's ffx-api from FSR SDK 2.4. The signed DLLs stay outside
// this repository. The loader finds one provider library per effect beside it.

const (
	amdLoader    = "amd_fidelityfx_loader_dx12.dll"
	amdUpscaler  = "amd_fidelityfx_upscaler_dx12.dll"
	amdGenerator = "amd_fidelityfx_framegeneration_dx12.dll"

	descBackend         = 0x2
	descVersions        = 0x4
	descOverride        = 0x5
	descUpscale         = 0x10000
	descUpscaleDispatch = 0x10001
	descUpscaleVersion  = 0x1000b
	descGenerate        = 0x20001
	descConfigure       = 0x20002
	descGenerateFrame   = 0x20003
	descGenerateMemory  = 0x20007
	descPrepare         = 0x2000c
	descGenerateVersion = 0x2000e

	upscaleVersion  = 4<<22 | 1<<12 | 2
	generateVersion = 4<<22 | 0<<12 | 2

	// Prism presents both frames itself, so AMD's swapchain is not involved.
	generateWithoutSwapchain = 1 << 3
)

type amdHeader struct {
	kind uint64
	next unsafe.Pointer
}
type amdVersion struct {
	amdHeader
	version uint32
}
type amdBackend struct {
	amdHeader
	device *object
}
type amdPair [2]uint32
type amdVector [2]float32
type amdRect struct{ left, top, width, height int32 }
type amdResource struct {
	resource                                                 *object
	kind, format, width, height, depth, levels, flags, usage uint32
	state                                                    uint32
}
type amdUpscale struct {
	amdHeader
	flags          uint32
	render, output amdPair
	message        uintptr
}
type amdUpscaleDispatch struct {
	amdHeader
	list                                  *object
	color, depth, motion                  amdResource
	exposure, reactive, transparency      amdResource
	output                                amdResource
	jitter, motionScale                   amdVector
	render, target                        amdPair
	sharpen                               bool
	sharpness, milliseconds, exposureBase float32
	reset                                 bool
	near, far, fov, meters                float32
	flags                                 uint32
}
type amdGenerate struct {
	amdHeader
	flags           uint32
	display, render amdPair
	format          uint32
}
type amdConfigure struct {
	amdHeader
	swapChain, present, presentContext uintptr
	generate, generateContext          uintptr
	enabled, async                     bool
	hudless                            amdResource
	flags                              uint32
	onlyGenerated                      bool
	area                               amdRect
	frame                              uint64
}
type amdPrepare struct {
	amdHeader
	frame                        uint64
	flags                        uint32
	list                         *object
	render                       amdPair
	jitter, motionScale          amdVector
	milliseconds                 float32
	reset                        bool
	near, far, fov, meters       float32
	depth, motion                amdResource
	position, up, right, forward [3]float32
}
type amdGenerateFrame struct {
	amdHeader
	list      *object
	color     amdResource
	outputs   [4]amdResource
	count     uint32
	reset     bool
	transfer  uint32
	luminance [2]float32
	area      amdRect
	frame     uint64
}

// amd holds the exported functions of the loader and what this card supports.
type amd struct {
	create, destroy, configure, query, dispatch uintptr
	upscalers, generators                       []provider
}

func loadAMD(directory string, device *object) (*amd, error) {
	path := filepath.Join(directory, amdLoader)
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("%s not found in %s", amdLoader, directory)
	}
	const besideLibrary, system32 = 0x100, 0x800
	module, _, err := kernel32.NewProc("LoadLibraryExW").Call(uintptr(unsafe.Pointer(wide(path))), 0, besideLibrary|system32)
	if module == 0 {
		return nil, fmt.Errorf("%s: %w", amdLoader, err)
	}
	api := &amd{}
	for name, target := range map[string]*uintptr{"ffxCreateContext": &api.create, "ffxDestroyContext": &api.destroy,
		"ffxConfigure": &api.configure, "ffxQuery": &api.query, "ffxDispatch": &api.dispatch} {
		if *target, err = syscall.GetProcAddress(syscall.Handle(module), name); *target == 0 {
			return nil, fmt.Errorf("%s: missing %s", amdLoader, name)
		}
	}
	api.upscalers = api.providers(device, descUpscale)
	api.generators = api.providers(device, descGenerate)
	return api, nil
}

// provider is one implementation of an effect. The loader only offers those the
// graphics card and driver support, starting with the one AMD prefers.
type provider struct {
	id   uint64
	name string
}

// generation is what the settings call a version: fsr4 for 4.1.2.
func (p provider) generation() string {
	major, _, _ := strings.Cut(p.name, ".")
	return "fsr" + major
}

// upscaling finds the newest version of a generation.
func (a *amd) upscaling(generation string) (provider, bool) {
	for _, p := range a.upscalers {
		if p.generation() == generation {
			return p, true
		}
	}
	return provider{}, false
}

func (a *amd) providers(device *object, effect uint64) (offered []provider) {
	backend := &amdBackend{amdHeader{kind: descBackend}, device}
	count := new(uint64)
	query := &struct {
		amdHeader
		effect uint64
		device *object
		count  *uint64
		ids    *uint64
		names  **byte
	}{amdHeader: amdHeader{descVersions, unsafe.Pointer(backend)}, effect: effect, device: device, count: count}
	if syscall.SyscallN(a.query, 0, uintptr(unsafe.Pointer(query))); *count == 0 || *count > 64 {
		return nil
	}
	ids, text := make([]uint64, *count), make([]*byte, *count)
	query.ids, query.names = &ids[0], &text[0]
	syscall.SyscallN(a.query, 0, uintptr(unsafe.Pointer(query)))
	for i := range min(int(*count), len(ids)) {
		offered = append(offered, provider{ids[i], terminated(text[i])})
	}
	return offered
}

func terminated(p *byte) string {
	if p == nil {
		return "unknown"
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

// effect is one AMD context. AMD requires creation data to outlive it.
type effect struct {
	api     *amd
	context unsafe.Pointer
	version string
	keep    []any
}

func (a *amd) open(device *object, desc *amdHeader, version *amdVersion, from provider) (*effect, error) {
	choice := &struct {
		amdHeader
		id uint64
	}{amdHeader{descOverride, unsafe.Pointer(version)}, from.id}
	backend := &amdBackend{amdHeader{descBackend, unsafe.Pointer(choice)}, device}
	desc.next = unsafe.Pointer(backend)
	e := &effect{api: a, version: from.name, keep: []any{desc, backend, choice, version}}
	if r, _, _ := syscall.SyscallN(a.create, uintptr(unsafe.Pointer(&e.context)), uintptr(unsafe.Pointer(desc)), 0); r != 0 {
		return nil, fmt.Errorf("AMD %s refused this size (%d)", from.name, uint32(r))
	}
	return e, nil
}

func (e *effect) close() {
	syscall.SyscallN(e.api.destroy, uintptr(unsafe.Pointer(&e.context)), 0)
}

func (e *effect) dispatch(desc unsafe.Pointer) error {
	if r, _, _ := syscall.SyscallN(e.api.dispatch, uintptr(unsafe.Pointer(&e.context)), uintptr(desc)); r != 0 {
		return fmt.Errorf("AMD dispatch %#x failed (%d)", (*amdHeader)(desc).kind, uint32(r))
	}
	return nil
}

func amdTexture(t *texture) amdResource {
	formats := map[uint32]uint32{formatRGBA16F: 4, formatRGBA8: 10, formatBGRA8: 14, formatRG16F: 18, formatR16F: 21, formatR32F: 28}
	states := map[uint32]uint32{stateUnordered: 2, stateComputeRead: 4, stateRead: 12}
	const texture2D, writable = 2, 2
	r := amdResource{t.resource, texture2D, formats[t.format], t.width, t.height, 1, 1, 0, 0, states[t.state]}
	if t.state == stateUnordered {
		r.usage = writable
	}
	return r
}

// upscaler enlarges the captured image with temporal history.
type upscaler struct {
	*effect
	render, target amdPair
}

func (a *amd) upscaler(device *object, from provider, render, target amdPair) (*upscaler, error) {
	const autoExposure, gammaEncoded = 1 << 5, 1 << 8
	desc := &amdUpscale{amdHeader: amdHeader{kind: descUpscale}, flags: autoExposure | gammaEncoded,
		render: render, output: target}
	e, err := a.open(device, &desc.amdHeader, &amdVersion{amdHeader{kind: descUpscaleVersion}, upscaleVersion}, from)
	if err != nil {
		return nil, err
	}
	e.keep = append(e.keep, desc)
	return &upscaler{e, render, target}, nil
}

func (u *upscaler) record(list *object, color, depth, motion, output *texture, elapsed, sharpness float32, reset bool) error {
	const colorIsSRGB = 1 << 1
	return u.dispatch(unsafe.Pointer(&amdUpscaleDispatch{amdHeader: amdHeader{kind: descUpscaleDispatch}, list: list,
		color: amdTexture(color), depth: amdTexture(depth), motion: amdTexture(motion), output: amdTexture(output),
		motionScale: amdVector{1, 1}, render: u.render, target: u.target,
		sharpen: sharpness > 0, sharpness: sharpness, milliseconds: elapsed, exposureBase: 1, reset: reset,
		near: .1, far: 1000, fov: 1, meters: 1, flags: colorIsSRGB}))
}

// generator creates the frame halfway between the last two images.
type generator struct {
	*effect
	render amdPair
	frame  uint64
}

func (a *amd) generator(device *object, from provider, render amdPair, display *texture) (*generator, error) {
	desc := &amdGenerate{amdHeader: amdHeader{kind: descGenerate}, display: amdPair{display.width, display.height},
		render: render, format: amdTexture(display).format}
	e, err := a.open(device, &desc.amdHeader, &amdVersion{amdHeader{kind: descGenerateVersion}, generateVersion}, from)
	if err != nil {
		return nil, err
	}
	e.keep = append(e.keep, desc)
	return &generator{e, render, 0}, nil
}

func (g *generator) record(list *object, color, depth, motion, output *texture, elapsed float32, reset bool) error {
	g.frame++
	configure := &amdConfigure{amdHeader: amdHeader{kind: descConfigure}, enabled: true,
		flags: generateWithoutSwapchain, frame: g.frame}
	if r, _, _ := syscall.SyscallN(g.api.configure, uintptr(unsafe.Pointer(&g.context)), uintptr(unsafe.Pointer(configure))); r != 0 {
		return fmt.Errorf("AMD frame generation setup failed (%d)", uint32(r))
	}
	// Depth and the camera are unknown outside the game. A fixed camera and a
	// flat depth leave the decision to the motion vectors and optical flow.
	err := g.dispatch(unsafe.Pointer(&amdPrepare{amdHeader: amdHeader{kind: descPrepare}, frame: g.frame,
		flags: generateWithoutSwapchain, list: list, render: g.render, motionScale: amdVector{1, 1},
		milliseconds: elapsed, reset: reset, near: .1, far: 1000, fov: 1, meters: 1,
		depth: amdTexture(depth), motion: amdTexture(motion),
		up: [3]float32{0, 1, 0}, right: [3]float32{1, 0, 0}, forward: [3]float32{0, 0, 1}}))
	if err != nil {
		return err
	}
	return g.dispatch(unsafe.Pointer(&amdGenerateFrame{amdHeader: amdHeader{kind: descGenerateFrame}, list: list,
		color: amdTexture(color), outputs: [4]amdResource{amdTexture(output)}, count: 1, reset: reset,
		area: amdRect{0, 0, int32(color.width), int32(color.height)}, frame: g.frame}))
}

// memory returns the video memory used by the context in bytes.
func (g *generator) memory() uint64 {
	usage := new([2]uint64)
	query := &struct {
		amdHeader
		usage *[2]uint64
	}{amdHeader{kind: descGenerateMemory}, usage}
	syscall.SyscallN(g.api.query, uintptr(unsafe.Pointer(&g.context)), uintptr(unsafe.Pointer(query)))
	return usage[0]
}
