package main

import (
	"errors"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

// Windows Graphics Capture, called through its published COM interfaces.
// Methods start at 6 because every interface derives from IInspectable.

var (
	combase             = system("combase.dll")
	keepRuntime         = combase.NewProc("CoIncrementMTAUsage")
	roActivationFactory = combase.NewProc("RoGetActivationFactory")
	createString        = combase.NewProc("WindowsCreateString")
	deleteString        = combase.NewProc("WindowsDeleteString")
	wrapDevice          = system("d3d11.dll").NewProc("CreateDirect3D11DeviceFromDXGIDevice")

	iidUnknown       = guid{0, 0, 0, [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidAgile         = guid{0x94ea2b94, 0xe9cc, 0x49e0, [8]byte{0xc0, 0xff, 0xee, 0x64, 0xca, 0x8f, 0x5b, 0x90}}
	iidClosable      = guid{0x30d5a829, 0x7fa4, 0x4026, [8]byte{0x83, 0xbb, 0xd7, 0x5b, 0xae, 0x4e, 0xa9, 0x9e}}
	iidDevice3D      = guid{0xa37624ab, 0x8d5f, 0x4650, [8]byte{0x9d, 0x3e, 0x9e, 0xae, 0x3d, 0x9b, 0xc6, 0x70}}
	iidAccess        = guid{0xa9b3d012, 0x3df2, 0x4ee3, [8]byte{0xb8, 0xd1, 0x86, 0x95, 0xf4, 0x57, 0xd3, 0xc1}}
	iidItemInterop   = guid{0x3628e81b, 0x3cac, 0x4c60, [8]byte{0xb7, 0xf4, 0x23, 0xce, 0x0e, 0x0c, 0x33, 0x56}}
	iidItem          = guid{0x79c3f95b, 0x31f7, 0x4ec2, [8]byte{0xa4, 0x64, 0x63, 0x2e, 0xf5, 0xd3, 0x07, 0x60}}
	iidPoolStatics   = guid{0x589b103f, 0x6bbc, 0x5df5, [8]byte{0xa9, 0x91, 0x02, 0xe2, 0x8b, 0x3b, 0x66, 0xd5}}
	iidSessionCheck  = guid{0x2224a540, 0x5974, 0x49aa, [8]byte{0xb2, 0x32, 0x08, 0x82, 0x53, 0x6f, 0x4c, 0xb5}}
	iidSessionCursor = guid{0x2c39ae40, 0x7d2e, 0x5044, [8]byte{0x80, 0x4e, 0x8b, 0x67, 0x99, 0xd4, 0xcf, 0x9e}}
	iidSessionRate   = guid{0x67c0ea62, 0x1f85, 0x5061, [8]byte{0x92, 0x5a, 0x23, 0x9b, 0xe0, 0xac, 0x09, 0xcb}}
	iidArrived       = guid{0x51a947f7, 0x79cf, 0x5a3e, [8]byte{0xa3, 0xa5, 0x12, 0x89, 0xcf, 0xa6, 0xdf, 0xe8}}
)

const (
	closableClose         = 6
	interopCreateItem     = 3
	accessGetInterface    = 3
	itemSize              = 7
	poolCreate            = 6
	poolNextFrame         = 7
	poolAddArrived        = 8
	poolRemoveArrived     = 9
	poolCreateSession     = 10
	frameSurface          = 6
	frameTime             = 7
	frameContentSize      = 8
	sessionStart          = 6
	sessionSetCursor      = 7
	sessionSetRate        = 7
	sessionStaticSupports = 6
)

type extent struct{ width, height int32 }

// value packs the structure the way the calling convention passes it.
func (e extent) value() uintptr { return uintptr(uint32(e.width)) | uintptr(uint32(e.height))<<32 }

// arrival is the COM event handler Windows calls when an image is ready.
type arrival struct {
	vtbl  *[4]uintptr
	ready syscall.Handle
	at    atomic.Int64 // QPC time of the newest image
	used  bool
}

var (
	arrivalMethods = [4]uintptr{
		syscall.NewCallback(func(this *arrival, id *guid, out **arrival) uintptr {
			if *id == iidUnknown || *id == iidAgile || *id == iidArrived {
				*out = this
				return 0
			}
			*out = nil
			return 0x80004002 // E_NOINTERFACE
		}),
		// Handlers stay alive for the whole process, so references are not counted.
		syscall.NewCallback(func(*arrival) uintptr { return 2 }),
		syscall.NewCallback(func(*arrival) uintptr { return 1 }),
		syscall.NewCallback(func(this *arrival, pool, arguments uintptr) uintptr {
			this.at.Store(ticks())
			setEvent.Call(uintptr(this.ready))
			return 0
		}),
	}
	// Windows may still call a handler after its session ends, so none is freed.
	// The next session uses it again.
	arrivals []*arrival

	// Windows loses a handle whenever the last capture item goes, so the newest
	// one always stays.
	newestItem *object
)

func listen() *arrival {
	for _, a := range arrivals {
		if !a.used {
			a.used = true
			return a
		}
	}
	a := &arrival{vtbl: &arrivalMethods, ready: newEvent(false), used: true}
	arrivals = append(arrivals, a)
	return a
}

// joinRuntime makes every thread ready for Windows Runtime objects.
var joinRuntime = sync.OnceFunc(func() {
	var cookie uintptr
	r, _, _ := keepRuntime.Call(uintptr(unsafe.Pointer(&cookie)))
	must("CoIncrementMTAUsage", r)
})

func runtimeClass(name string, id *guid) *object {
	joinRuntime()
	text, err := syscall.UTF16FromString(name)
	check(err)
	var handle uintptr
	r, _, _ := createString.Call(uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)-1), uintptr(unsafe.Pointer(&handle)))
	must("WindowsCreateString", r)
	defer deleteString.Call(handle)
	var factory *object
	r, _, _ = roActivationFactory.Call(handle, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&factory)))
	must(name, r)
	return factory
}

// capture receives the images of one window. It never opens its process.
type capture struct {
	scope
	pool    *object
	size    extent // the whole window image, including borders
	arrival *arrival
}

// frame is one captured image. Release it before asking for the next one.
type frame struct {
	object  *object
	texture *object
	size    extent
	time    int64 // QPC time in 100 ns units of the composition it belongs to
	skipped int   // older images replaced by this one
}

func newCapture(g *gpu, window hwnd) (c *capture, err error) {
	c = &capture{}
	if err = attempt(func() { c.open(g, window) }); err != nil {
		c.close()
		return nil, err
	}
	return c, nil
}

func (c *capture) open(g *gpu, window hwnd) {
	if newestItem == nil {
		statics := runtimeClass("Windows.Graphics.Capture.GraphicsCaptureSession", &iidSessionCheck)
		defer statics.release()
		var supported byte
		must("IsSupported", statics.call(sessionStaticSupports, uintptr(unsafe.Pointer(&supported))))
		if supported == 0 {
			check(errors.New("Windows Graphics Capture is unavailable"))
		}
	}
	interop := runtimeClass("Windows.Graphics.Capture.GraphicsCaptureItem", &iidItemInterop)
	defer interop.release()
	var item *object
	must("CreateForWindow", interop.call(interopCreateItem, uintptr(window), uintptr(unsafe.Pointer(&iidItem)),
		uintptr(unsafe.Pointer(&item))))
	newestItem.release()
	newestItem = item
	must("Size", item.call(itemSize, uintptr(unsafe.Pointer(&c.size))))

	dxgi := g.device11.query(&iidDXGIDevice)
	defer dxgi.release()
	var inspectable *object
	r, _, _ := wrapDevice.Call(uintptr(unsafe.Pointer(dxgi)), uintptr(unsafe.Pointer(&inspectable)))
	must("CreateDirect3D11DeviceFromDXGIDevice", r)
	defer inspectable.release()
	device := c.own(inspectable.query(&iidDevice3D))

	pools := runtimeClass("Windows.Graphics.Capture.Direct3D11CaptureFramePool", &iidPoolStatics)
	defer pools.release()
	const buffers = 2
	must("CreateFreeThreaded", pools.call(poolCreate, uintptr(unsafe.Pointer(device)), formatBGRA8, buffers,
		c.size.value(), uintptr(unsafe.Pointer(&c.pool))))
	c.own(c.pool)
	c.later(func() { closeRuntime(c.pool) })

	c.arrival = listen()
	c.later(func() { c.arrival.used = false })
	var token int64
	must("FrameArrived", c.pool.call(poolAddArrived, uintptr(unsafe.Pointer(c.arrival)), uintptr(unsafe.Pointer(&token))))
	c.later(func() { c.pool.call(poolRemoveArrived, uintptr(token)) })

	var session *object
	must("CreateCaptureSession", c.pool.call(poolCreateSession, uintptr(unsafe.Pointer(item)), uintptr(unsafe.Pointer(&session))))
	c.own(session)
	c.later(func() { closeRuntime(session) })
	if options := session.query(&iidSessionCursor); options != nil {
		options.call(sessionSetCursor, 0) // the pointer is already drawn above the overlay
		options.release()
	}
	// Recent Windows 11 versions limit captures to about 60 images per second.
	if options := session.query(&iidSessionRate); options != nil {
		const millisecond = 10000
		options.call(sessionSetRate, millisecond)
		options.release()
	}
	must("StartCapture", session.call(sessionStart))
}

func closeRuntime(o *object) {
	if closable := o.query(&iidClosable); closable != nil {
		closable.call(closableClose)
		closable.release()
	}
}

// next returns the newest image, or nil when none is waiting.
func (c *capture) next() *frame {
	var newest *frame
	for {
		var o *object
		c.pool.call(poolNextFrame, uintptr(unsafe.Pointer(&o)))
		if o == nil {
			return newest
		}
		f := &frame{object: o}
		if newest != nil {
			f.skipped = newest.skipped + 1
			newest.release()
		}
		newest = f
		o.call(frameTime, uintptr(unsafe.Pointer(&f.time)))
		o.call(frameContentSize, uintptr(unsafe.Pointer(&f.size)))
	}
}

// image returns the captured D3D11 texture.
func (f *frame) image() *object {
	if f.texture == nil {
		var surface *object
		must("Surface", f.object.call(frameSurface, uintptr(unsafe.Pointer(&surface))))
		defer surface.release()
		access := surface.query(&iidAccess)
		defer access.release()
		must("GetInterface", access.call(accessGetInterface, uintptr(unsafe.Pointer(&iidD3D11Texture)),
			uintptr(unsafe.Pointer(&f.texture))))
	}
	return f.texture
}

func (f *frame) release() {
	f.texture.release()
	closeRuntime(f.object)
	f.object.release()
}
