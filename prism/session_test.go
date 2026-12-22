package main

import (
	"io"
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

// laboratory is an app that projects a plain window behind all others.
func laboratory(t *testing.T) *app {
	runtime.LockOSThread()
	t.Setenv("LOCALAPPDATA", t.TempDir())
	setDpiAwareness.Call(^uintptr(3))
	a := newApp()
	a.runtime = t.TempDir()
	if _, err := a.device(); err != nil {
		t.Skip(err)
	}
	a.outlet = newOutlet(io.Discard)
	source := newFixture(320, 200)
	a.study(source)
	t.Cleanup(func() {
		messages := a.gpu.messages()
		if len(messages) > 0 {
			t.Error(messages[0])
		}
		source.destroy()
		a.outlet.close()
		a.release()
	})
	return a
}

// A driver problem inside AMD's libraries must not end the projection.
func TestBrokenAMD(t *testing.T) {
	a := laboratory(t)
	accept := syscall.NewCallback(func(_, _, _ uintptr) uintptr { return 0 })
	refuse := syscall.NewCallback(func(_, _ uintptr) uintptr { return 3 })
	a.missing = nil
	a.api = &amd{create: accept, destroy: accept, configure: accept, query: accept, dispatch: refuse,
		upscalers: []provider{{1, "4.1.2"}}, generators: []provider{{2, "3.1.6"}}}
	saved := settings{"fsr4", framesAMD, 4, 25}
	a.apply(saved)
	s, err := a.open(rect{0, 0, 480, 300})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	if err := s.run(300); err != nil {
		t.Fatal(err)
	}
	if s.count == 0 {
		t.Fatal("no image was captured")
	}
	if a.Upscaling != spatial || a.Frames != framesPrism {
		t.Errorf("goes on with %s and %s", a.Upscaling, a.Frames)
	}
	if p := s.pipeline; p.upscaler != nil || p.generator != nil || p.generated == nil {
		t.Errorf("the new pipeline does %s and %s", p.upscaling(), p.generation())
	}
	if loadSettings() != saved {
		t.Errorf("the saved settings became %+v", loadSettings())
	}
}

// Prism stays open for whole evenings, so starting often must not cost memory.
func TestRepeatedStarts(t *testing.T) {
	a := laboratory(t)
	a.Frames = framesPrism
	countHandles := kernel32.NewProc("GetProcessHandleCount")
	memoryInfo := kernel32.NewProc("K32GetProcessMemoryInfo")
	use := func() (handles, megabytes int) {
		runtime.GC()
		self, _ := syscall.GetCurrentProcess()
		var count uint32
		countHandles.Call(uintptr(self), uintptr(unsafe.Pointer(&count)))
		var memory [10]uintptr // PROCESS_MEMORY_COUNTERS_EX, private bytes last
		memoryInfo.Call(uintptr(self), uintptr(unsafe.Pointer(&memory[0])), unsafe.Sizeof(memory))
		return int(count), int(memory[9] >> 20)
	}
	var handles, megabytes int
	const warm, total = 6, 18
	for i := range total {
		if i == warm {
			handles, megabytes = use()
		}
		s, err := a.open(rect{0, 0, 1280, 800})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.run(30); err != nil {
			t.Fatal(err)
		}
		s.close()
	}
	moreHandles, moreMegabytes := use()
	t.Logf("%d starts: from %d handles and %d MB to %d and %d", total-warm, handles, megabytes, moreHandles, moreMegabytes)
	if moreHandles > handles+(total-warm)/2 || moreMegabytes > megabytes+20 {
		t.Errorf("%d starts added %d handles and %d MB", total-warm, moreHandles-handles, moreMegabytes-megabytes)
	}
}

// Laptops lower the refresh rate on battery. The pace has to follow, whoever
// gives the orders.
func TestRefreshRateChange(t *testing.T) {
	a := laboratory(t)
	listener := a.outlet
	defer func() { a.outlet = listener }()
	for name, outlet := range map[string]*outlet{"program": listener, "console": nil} {
		a.outlet = outlet
		s, err := a.open(rect{0, 0, 480, 300})
		if err != nil {
			t.Fatal(err)
		}
		s.refresh++ // as if the display had changed since
		a.announce = false
		begin := ticks()
		err = s.run(2500)
		spent := milliseconds(ticks() - begin)
		s.close()
		if err != nil || spent > 2000 {
			t.Errorf("%s: still projecting after %.0f ms (%v)", name, spent, err)
		}
		if !a.announce {
			t.Errorf("%s: the next projection would keep its new refresh rate to itself", name)
		}
	}
}
