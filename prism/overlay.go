package main

import (
	"errors"
	"syscall"
	"unsafe"
)

// overlay is Prism's window. Clicks pass through and it never takes the focus.
type overlay struct {
	scope
	window   hwnd
	bounds   rect
	swap     *object
	images   []*texture
	handles  []uintptr
	waitable syscall.Handle
	waiting  int // presented images that Windows has not used yet
}

// newOverlay makes room for a number of images per captured one.
func newOverlay(g *gpu, bounds rect, topmost bool, images int) (o *overlay, err error) {
	// A late image may still wait when the next ones arrive. The waitable object
	// starts with one signal for each place in the queue.
	o = &overlay{bounds: bounds, waiting: images + 1}
	if err = attempt(func() { o.open(g, topmost) }); err != nil {
		o.close()
		return nil, err
	}
	return o, nil
}

func (o *overlay) open(g *gpu, topmost bool) {
	defer g.lend(&o.scope)()
	queued := uint32(o.waiting)
	buffers := queued + 1 // the last one is on screen
	style := uint32(styleLayered | styleTransparent)
	if topmost {
		style |= styleTopmost
	}
	o.window = newWindow("STATIC", style, o.bounds, 0)
	if o.window == 0 {
		check(errors.New("the overlay window is unavailable"))
	}
	o.later(o.window.destroy)
	const useAlpha = 2
	setLayered.Call(uintptr(o.window), 0, 255, useAlpha)

	dxgi := g.device11.query(&iidDXGIDevice)
	defer dxgi.release()
	var adapter, factory, swap *object
	must("GetAdapter", dxgi.call(dxgiGetAdapter, uintptr(unsafe.Pointer(&adapter))))
	defer adapter.release()
	must("GetParent", adapter.call(dxgiGetParent, uintptr(unsafe.Pointer(&iidDXGIFactory2)), uintptr(unsafe.Pointer(&factory))))
	defer factory.release()
	const renderTarget, flipDiscard, latencyWaitable = 0x20, 4, 64
	desc := swapChainDesc{width: uint32(o.bounds.width()), height: uint32(o.bounds.height()), format: formatRGBA8,
		sample: sample{1, 0}, usage: renderTarget, count: buffers, effect: flipDiscard, flags: latencyWaitable}
	must("CreateSwapChainForHwnd", factory.call(dxgiCreateSwapChain, uintptr(unsafe.Pointer(g.queue)), uintptr(o.window),
		uintptr(unsafe.Pointer(&desc)), 0, 0, uintptr(unsafe.Pointer(&swap))))
	defer swap.release()
	o.swap = o.own(swap.query(&iidSwapChain3))
	must("SetMaximumFrameLatency", o.swap.call(swapSetMaximumLatency, uintptr(queued)))
	o.waitable = syscall.Handle(o.swap.call(swapGetWaitable))
	o.later(func() { syscall.CloseHandle(o.waitable) })
	for i := range buffers {
		image := &texture{format: formatRGBA8, width: desc.width, height: desc.height, state: stateCommon}
		must("GetBuffer", o.swap.call(swapGetBuffer, uintptr(i), uintptr(unsafe.Pointer(&iidResource)),
			uintptr(unsafe.Pointer(&image.resource))))
		o.own(image.resource)
		o.images, o.handles = append(o.images, image), append(o.handles, g.renderTarget(image))
	}
}

// drain waits until at most count images are left in the queue and reports
// success. Waiting here instead of in Present lets Prism take a newer image.
func (o *overlay) drain(count int, milliseconds uint32) bool {
	for o.waiting > count {
		if waitFor(o.waitable, milliseconds) != 0 {
			return false
		}
		o.waiting--
	}
	return true
}

// backlog counts the images still in the queue.
func (o *overlay) backlog() int {
	o.drain(0, 0)
	return o.waiting
}

func (o *overlay) target() (*texture, uintptr) {
	i := o.swap.call(swapGetCurrentBackBuffer)
	return o.images[i], o.handles[i]
}

// present queues the current image. The previous one stays on screen for at
// least interval refreshes, so Windows paces both images without timers here.
func (o *overlay) present(interval uint32) {
	if r := o.swap.call(swapPresent, uintptr(interval), 0); int32(r) < 0 {
		must("Present", r)
	}
	o.waiting++
}

// show reveals the window without activating it. Diagnostics keep it behind
// every other window.
func (o *overlay) show(behind bool) {
	if behind {
		setWindowPos.Call(uintptr(o.window), windowBottom, 0, 0, 0, 0, placeQuietly|placeVisible)
		return
	}
	showWindow.Call(uintptr(o.window), showNoActivate)
}

func (o *overlay) hide() { showWindow.Call(uintptr(o.window), 0) }

// shown describes the newest image that reached the screen.
type shown struct {
	present uint32 // number of the image, as counted by last
	time    int64  // QPC time of a refresh
	behind  uint32 // refreshes between the image and that time
}

func (o *overlay) last() (count uint32) {
	o.swap.call(swapGetLastPresentCount, uintptr(unsafe.Pointer(&count)))
	return count
}

func (o *overlay) statistics() shown {
	var f frameStatistics
	if r := o.swap.call(swapGetFrameStatistics, uintptr(unsafe.Pointer(&f))); int32(r) < 0 || f.presents == 0 {
		return shown{}
	}
	return shown{f.presents, f.qpc, f.syncRefresh - f.presentRefresh}
}
