package main

import (
	"fmt"
	"path/filepath"
	"syscall"
	"unsafe"
)

// object is a COM interface pointer. Methods are called by vtable index.
// Indexes come from the C declarations in the Windows SDK headers.
type object struct{ vtbl *[256]uintptr }

const (
	queryInterface = 0
	release        = 2
)

//go:uintptrescapes
func (o *object) call(method int, args ...uintptr) uintptr {
	var a [16]uintptr
	a[0] = uintptr(unsafe.Pointer(o))
	n := copy(a[1:], args)
	r, _, _ := syscall.SyscallN(o.vtbl[method], a[:n+1]...)
	return r
}

// address keeps a variable on the heap, where Go never moves it. Convert
// pointers inside a native call when possible. Use address when the result has
// to be stored first. The variable must stay in use until the call returns.
//
//go:uintptrescapes
//go:noinline
func address(p uintptr) uintptr { return p }

type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}

// query returns another interface of the same object, or nil.
func (o *object) query(id *guid) *object {
	var out *object
	o.call(queryInterface, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&out)))
	return out
}

func (o *object) release() {
	if o != nil {
		o.call(release)
	}
}

// failure carries an error through deep GPU setup code. See attempt.
type failure struct{ error }

// must raises a failure when a call returns a failed HRESULT.
func must(what string, r uintptr) {
	if int32(r) < 0 {
		panic(failure{fmt.Errorf("%s failed (%08x)", what, uint32(r))})
	}
}

// check raises a failure for an ordinary error.
func check(err error) {
	if err != nil {
		panic(failure{err})
	}
}

// attempt turns a failure raised by must into an ordinary error.
func attempt(f func()) (err error) {
	defer func() {
		switch r := recover().(type) {
		case nil:
		case failure:
			err = r.error
		default:
			panic(r)
		}
	}()
	f()
	return nil
}

// scope releases COM objects and handles in reverse order of creation.
type scope struct{ cleanup []func() }

func (s *scope) own(o *object) *object {
	if o != nil {
		s.cleanup = append(s.cleanup, o.release)
	}
	return o
}
func (s *scope) later(f func()) { s.cleanup = append(s.cleanup, f) }
func (s *scope) close() {
	for len(s.cleanup) > 0 {
		last := len(s.cleanup) - 1
		f := s.cleanup[last]
		s.cleanup = s.cleanup[:last]
		f()
	}
}

// system resolves libraries from System32 only. A dxgi.dll or d3d12.dll left
// beside Prism by another tool must never load.
var systemDirectory = func() string {
	var path [syscall.MAX_PATH]uint16
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW")
	proc.Call(uintptr(unsafe.Pointer(&path[0])), uintptr(len(path)))
	return syscall.UTF16ToString(path[:])
}()

func system(name string) *syscall.LazyDLL {
	return syscall.NewLazyDLL(filepath.Join(systemDirectory, name))
}

func wide(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}
