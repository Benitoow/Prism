package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

// trace follows the Present calls of one process through the events Windows
// publishes for Direct3D 10 to 12. It needs administrator rights or membership
// in the Performance Log Users group.

var (
	advapi       = system("advapi32.dll")
	startTrace   = advapi.NewProc("StartTraceW")
	controlTrace = advapi.NewProc("ControlTraceW")
	enableTrace  = advapi.NewProc("EnableTraceEx2")
	openTrace    = advapi.NewProc("OpenTraceW")
	processTrace = advapi.NewProc("ProcessTrace")
	closeTrace   = advapi.NewProc("CloseTrace")

	dxgiProvider = guid{0xca11c036, 0x0102, 0x4a2d, [8]byte{0xa6, 0xad, 0xf0, 0x3c, 0xfe, 0xd5, 0xd3, 0xc9}}
)

const traceName = "PrismRecorder"

type traceProperties struct {
	size, _                          uint32
	_, _                             uint64
	_                                guid
	clock, flags                     uint32
	buffer, minimum, maximum, length uint32
	mode, flush, enable, age         uint32
	_                                [6]uint32
	_                                uintptr
	fileOffset, nameOffset           uint32
	name                             [32]uint16
}

type traceSource struct {
	_       [8]byte
	name    *uint16
	_       [12]byte
	mode    uint32
	_       [392]byte
	record  uintptr
	_       [8]byte
	context uintptr
}

type traceEvent struct {
	_       [4]byte
	flags   uint16
	_       [2]byte
	thread  uint32
	process uint32
	time    int64
	_       [16]byte
	id      uint16
	_       [44]byte
	length  uint16
	_       [8]byte
	data    unsafe.Pointer
	context uintptr
}

type traceFilter struct {
	data       uint64
	size, kind uint32
}

type traceParameters struct {
	version, property, control uint32
	source                     guid
	filters                    *traceFilter
	count                      uint32
}

func newProperties() *traceProperties {
	const tracedGUID, realTime = 0x20000, 0x100
	p := &traceProperties{clock: 1, flags: tracedGUID, mode: realTime, flush: 1}
	p.size = uint32(unsafe.Sizeof(*p))
	p.nameOffset = uint32(unsafe.Offsetof(p.name))
	return p
}

// stopTrace also ends a session left by a killed process. Real-time sessions
// outlive the program that started them.
func stopTrace() {
	const stop = 1
	controlTrace.Call(0, uintptr(unsafe.Pointer(wide(traceName))), uintptr(unsafe.Pointer(newProperties())), stop)
}

// presentCall is one finished Present.
type presentCall struct {
	start, end int64 // QPC
	interval   uint32
}

type trace struct {
	process  uint32
	calls    map[uint32]presentCall // unfinished, by thread
	received func(presentCall)
	done     chan struct{}
}

// activeTrace receives the events. Only one session exists at a time.
var activeTrace *trace

var traceCallback = syscall.NewCallback(func(event *traceEvent) uintptr {
	if t := activeTrace; t != nil {
		t.handle(event)
	}
	return 0
})

func (t *trace) handle(event *traceEvent) {
	const started, finished, header32, test = 42, 43, 0x20, 1
	if event.process != t.process {
		return
	}
	switch event.id {
	case started: // swapchain pointer, flags, sync interval
		offset := uintptr(8)
		if event.flags&header32 != 0 {
			offset = 4
		}
		if uintptr(event.length) < offset+8 {
			return
		}
		fields := *(*[2]uint32)(unsafe.Add(event.data, offset))
		// Occlusion checks reuse Present with a test flag. They show no image.
		if fields[0]&test == 0 {
			t.calls[event.thread] = presentCall{start: event.time, interval: fields[1]}
		}
	case finished:
		if call, ok := t.calls[event.thread]; ok {
			delete(t.calls, event.thread)
			call.end = event.time
			t.received(call)
		}
	}
}

func newTrace(process uint32, received func(presentCall)) *trace {
	stopTrace()
	var session uintptr
	if r, _, _ := startTrace.Call(uintptr(unsafe.Pointer(&session)), uintptr(unsafe.Pointer(wide(traceName))),
		uintptr(unsafe.Pointer(newProperties()))); r != 0 {
		return nil
	}
	const byProcess, byEvent, enable, information, version2 = 0x80000004, 0x80000200, 1, 4, 2
	events := &struct {
		include, _ uint8
		count      uint16
		ids        [2]uint16
	}{include: 1, count: 2, ids: [2]uint16{42, 43}}
	id := &process
	filters := &[2]traceFilter{
		{uint64(address(uintptr(unsafe.Pointer(id)))), 4, byProcess},
		{uint64(address(uintptr(unsafe.Pointer(events)))), 8, byEvent}}
	parameters := &traceParameters{version: version2, filters: &filters[0], count: 2}
	r, _, _ := enableTrace.Call(session, uintptr(unsafe.Pointer(&dxgiProvider)), enable, information, 0, 0, 0,
		uintptr(unsafe.Pointer(parameters)))
	runtime.KeepAlive(id)
	runtime.KeepAlive(events)
	if r != 0 {
		stopTrace()
		return nil
	}
	t := &trace{process: process, calls: map[uint32]presentCall{}, received: received, done: make(chan struct{})}
	activeTrace = t
	const realTime, asRecord, rawTime = 0x100, 0x10000000, 0x1000
	source := &traceSource{name: wide(traceName), mode: realTime | asRecord | rawTime, record: traceCallback}
	handle, _, _ := openTrace.Call(uintptr(unsafe.Pointer(source)))
	if handle == ^uintptr(0) {
		stopTrace()
		return nil
	}
	go func() {
		runtime.LockOSThread()
		processTrace.Call(uintptr(unsafe.Pointer(&handle)), 1, 0, 0)
		closeTrace.Call(handle)
		close(t.done)
	}()
	return t
}

// close returns after the last event was delivered.
func (t *trace) close() {
	if t != nil {
		stopTrace()
		<-t.done
		activeTrace = nil
	}
}
