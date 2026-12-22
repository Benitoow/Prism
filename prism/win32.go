package main

import (
	"syscall"
	"unsafe"
)

var (
	kernel32 = system("kernel32.dll")
	user32   = system("user32.dll")
	gdi32    = system("gdi32.dll")
	dwmapi   = system("dwmapi.dll")

	createEvent          = kernel32.NewProc("CreateEventW")
	setEvent             = kernel32.NewProc("SetEvent")
	performanceCounter   = kernel32.NewProc("QueryPerformanceCounter")
	performanceFrequency = kernel32.NewProc("QueryPerformanceFrequency")
	getModule            = kernel32.NewProc("GetModuleHandleW")
	getConsoleWindow     = kernel32.NewProc("GetConsoleWindow")
	getThreadID          = kernel32.NewProc("GetCurrentThreadId")

	setDpiAwareness     = user32.NewProc("SetProcessDpiAwarenessContext")
	registerHotKey      = user32.NewProc("RegisterHotKey")
	peekMessage         = user32.NewProc("PeekMessageW")
	dispatchMessage     = user32.NewProc("DispatchMessageW")
	postMessage         = user32.NewProc("PostMessageW")
	postThreadMessage   = user32.NewProc("PostThreadMessageW")
	waitMessages        = user32.NewProc("MsgWaitForMultipleObjectsEx")
	registerClass       = user32.NewProc("RegisterClassW")
	createWindow        = user32.NewProc("CreateWindowExW")
	destroyWindow       = user32.NewProc("DestroyWindow")
	defaultProcedure    = user32.NewProc("DefWindowProcW")
	showWindow          = user32.NewProc("ShowWindow")
	setWindowPos        = user32.NewProc("SetWindowPos")
	setLayered          = user32.NewProc("SetLayeredWindowAttributes")
	isWindow            = user32.NewProc("IsWindow")
	isIconic            = user32.NewProc("IsIconic")
	getForeground       = user32.NewProc("GetForegroundWindow")
	getClientRect       = user32.NewProc("GetClientRect")
	clientToScreen      = user32.NewProc("ClientToScreen")
	monitorFromWindow   = user32.NewProc("MonitorFromWindow")
	getMonitorInfo      = user32.NewProc("GetMonitorInfoW")
	enumDisplaySettings = user32.NewProc("EnumDisplaySettingsW")
	getWindowThread     = user32.NewProc("GetWindowThreadProcessId")
	getWindowDPI        = user32.NewProc("GetDpiForWindow")
	setTimer            = user32.NewProc("SetTimer")
	killTimer           = user32.NewProc("KillTimer")
	invalidateRect      = user32.NewProc("InvalidateRect")
	updateWindow        = user32.NewProc("UpdateWindow")
	beginPaint          = user32.NewProc("BeginPaint")
	endPaint            = user32.NewProc("EndPaint")
	fillRect            = user32.NewProc("FillRect")
	drawText            = user32.NewProc("DrawTextW")

	windowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")
)

type hwnd uintptr

const (
	wmTimer  = 0x113
	wmPaint  = 0x0f
	wmHotkey = 0x312

	styleTopmost     = 0x8
	styleTransparent = 0x20
	styleToolWindow  = 0x80
	styleLayered     = 0x80000
	styleNoActivate  = 0x8000000
	stylePopup       = 0x80000000

	windowBottom   = 1
	showNoActivate = 4
	placeQuietly   = 0x1 | 0x2 | 0x10 // no size, no move, no activation
	placeVisible   = 0x40
)

type message struct {
	window hwnd
	id     uint32
	wparam uintptr
	lparam uintptr
	time   uint32
	x, y   int32
}

//go:uintptrescapes
func isTrue(p *syscall.LazyProc, args ...uintptr) bool {
	r, _, _ := p.Call(args...)
	return r != 0
}

func (h hwnd) exists() bool    { return h != 0 && isTrue(isWindow, uintptr(h)) }
func (h hwnd) minimized() bool { return isTrue(isIconic, uintptr(h)) }
func (h hwnd) destroy() {
	if h != 0 {
		destroyWindow.Call(uintptr(h))
	}
}
func (h hwnd) client() (r rect) {
	getClientRect.Call(uintptr(h), uintptr(unsafe.Pointer(&r)))
	return r
}

// clientOrigin locates the client area inside the captured window image.
func (h hwnd) clientOrigin() (x, y int32) {
	const extendedFrameBounds = 9
	var corner struct{ x, y int32 }
	var frame rect
	clientToScreen.Call(uintptr(h), uintptr(unsafe.Pointer(&corner)))
	windowAttribute.Call(uintptr(h), extendedFrameBounds, uintptr(unsafe.Pointer(&frame)), unsafe.Sizeof(frame))
	return corner.x - frame.left, corner.y - frame.top
}
func (h hwnd) process() (id uint32) {
	getWindowThread.Call(uintptr(h), uintptr(unsafe.Pointer(&id)))
	return id
}

func currentThreadID() uint32 {
	r, _, _ := getThreadID.Call()
	return uint32(r)
}

func foreground() hwnd {
	r, _, _ := getForeground.Call()
	return hwnd(r)
}

func console() hwnd {
	r, _, _ := getConsoleWindow.Call()
	return hwnd(r)
}

type monitor struct {
	handle uintptr
	bounds rect
	device [32]uint16
}

func monitorOf(h hwnd) (m monitor) {
	const nearest = 2
	m.handle, _, _ = monitorFromWindow.Call(uintptr(h), nearest)
	info := struct {
		size         uint32
		bounds, work rect
		flags        uint32
		device       [32]uint16
	}{size: 104}
	getMonitorInfo.Call(m.handle, uintptr(unsafe.Pointer(&info)))
	m.bounds, m.device = info.bounds, info.device
	return m
}

type displayMode struct{ width, height, refresh uint32 }

type deviceMode struct {
	_              [68]byte
	size           uint16
	_              [102]byte
	width, height  uint32
	flags, refresh uint32
	_              [32]byte
}

// modes returns the display mode in use and the one saved in Windows settings.
// They differ while an exclusive or fullscreen game changes the resolution.
func (m monitor) modes() (current, saved displayMode) {
	read := func(index uint32) displayMode {
		mode := deviceMode{size: uint16(unsafe.Sizeof(deviceMode{}))}
		enumDisplaySettings.Call(uintptr(unsafe.Pointer(&m.device[0])), uintptr(index), uintptr(unsafe.Pointer(&mode)))
		return displayMode{mode.width, mode.height, mode.refresh}
	}
	return read(^uint32(0)), read(^uint32(1))
}

func newEvent(manual bool) syscall.Handle {
	reset := uintptr(0)
	if manual {
		reset = 1
	}
	r, _, _ := createEvent.Call(0, reset, 0, 0)
	return syscall.Handle(r)
}

// waitFor returns zero when the handle is signaled in time.
func waitFor(h syscall.Handle, milliseconds uint32) uint32 {
	r, _ := syscall.WaitForSingleObject(h, milliseconds)
	return r
}

// waitInput returns when a handle is signaled, a message arrives or time ends.
func waitInput(milliseconds uint32, handles ...syscall.Handle) {
	const allInput, inputAvailable = 0x4ff, 4
	var first uintptr
	if len(handles) > 0 {
		first = address(uintptr(unsafe.Pointer(&handles[0])))
	}
	waitMessages.Call(uintptr(len(handles)), first, uintptr(milliseconds), allInput, inputAvailable)
}

// nextMessage removes one message from this thread's queue.
func nextMessage(m *message) bool {
	return isTrue(peekMessage, uintptr(unsafe.Pointer(m)), 0, 0, 0, 1)
}

func dispatch(m *message) { dispatchMessage.Call(uintptr(unsafe.Pointer(m))) }

func instance() uintptr {
	r, _, _ := getModule.Call(0)
	return r
}

// newWindow creates a borderless window that never takes the keyboard focus.
func newWindow(class string, extended uint32, r rect, owner hwnd) hwnd {
	h, _, _ := createWindow.Call(uintptr(extended|styleNoActivate|styleToolWindow),
		uintptr(unsafe.Pointer(wide(class))), uintptr(unsafe.Pointer(wide("Prism"))), stylePopup,
		uintptr(r.left), uintptr(r.top), uintptr(r.width()), uintptr(r.height()), uintptr(owner), 0, instance(), 0)
	return hwnd(h)
}

type windowClass struct {
	style                    uint32
	procedure                uintptr
	classExtra, windowExtra  int32
	instance                 uintptr
	icon, cursor, background uintptr
	menu, name               *uint16
}

func newClass(name string, procedure, background uintptr) {
	class := windowClass{procedure: procedure, instance: instance(), background: background, name: wide(name)}
	registerClass.Call(uintptr(unsafe.Pointer(&class)))
}

var counterScale = func() float64 {
	var frequency int64
	performanceFrequency.Call(uintptr(unsafe.Pointer(&frequency)))
	return 1000 / float64(frequency)
}()

func ticks() (value int64) {
	performanceCounter.Call(uintptr(unsafe.Pointer(&value)))
	return value
}

func milliseconds(span int64) float64 { return float64(span) * counterScale }
