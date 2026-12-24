package main

import (
	"os"
	"slices"
	"syscall"
	"unsafe"
)

// candidate is a window that Prism could project.
type candidate struct {
	Window  hwnd   `json:"window"`
	Title   string `json:"title"`
	Program string `json:"program"`
	Width   int32  `json:"width"` // zero while minimized
	Height  int32  `json:"height"`
}

var (
	enumWindows    = user32.NewProc("EnumWindows")
	isVisible      = user32.NewProc("IsWindowVisible")
	getWindow      = user32.NewProc("GetWindow")
	getAncestor    = user32.NewProc("GetAncestor")
	getWindowLong  = user32.NewProc("GetWindowLongPtrW")
	getWindowText  = user32.NewProc("GetWindowTextW")
	getWindowClass = user32.NewProc("GetClassNameW")

	eachWindow = syscall.NewCallback(func(h hwnd, list *[]hwnd) uintptr {
		*list = append(*list, h)
		return 1
	})
)

func (h hwnd) text(p *syscall.LazyProc) string {
	var text [256]uint16
	p.Call(uintptr(h), uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)))
	return syscall.UTF16ToString(text[:])
}

// windows lists what people see as open programs, the last used one first. Like
// everything in Prism, it only asks Windows and never opens a process.
func (a *app) windows() []candidate {
	var all []hwnd
	enumWindows.Call(eachWindow, uintptr(unsafe.Pointer(&all)))
	names, list := programs(), []candidate{}
	for _, h := range all {
		// Asking a window of Prism for its title would wait for the main thread.
		if !isTrue(isVisible, uintptr(h)) || h.process() == uint32(os.Getpid()) || a.own(h) {
			continue
		}
		const extendedStyle, owner, cloaked = ^uintptr(19), 4, 14
		style, _, _ := getWindowLong.Call(uintptr(h), extendedStyle)
		var hidden uint32 // on another desktop or suspended
		windowAttribute.Call(uintptr(h), cloaked, uintptr(unsafe.Pointer(&hidden)), 4)
		if style&styleToolWindow != 0 || hidden != 0 || isTrue(getWindow, uintptr(h), owner) {
			continue
		}
		if title := h.text(getWindowText); title != "" {
			var size rect
			if !h.minimized() {
				size = h.client()
			}
			list = append(list, candidate{h, title, names[h.process()], size.width(), size.height()})
		}
	}
	return list
}

// own finds windows that make no sense to project: the desktop, the terminal
// Prism runs in and the program that controls it.
func (a *app) own(h hwnd) bool {
	if slices.Contains([]string{"Progman", "WorkerW", "Shell_TrayWnd", "PrismDesktop"}, h.text(getWindowClass)) {
		return true
	}
	// Terminals give each program a hidden window that belongs to the real one.
	const rootOwner = 3
	terminal, _, _ := getAncestor.Call(uintptr(console()), rootOwner)
	return h == hwnd(terminal) || h == console() || a.outlet != nil && h.process() == uint32(os.Getppid())
}

// programs names the running programs by process.
func programs() map[uint32]string {
	const all = 2
	names := map[uint32]string{}
	snapshot, err := syscall.CreateToolhelp32Snapshot(all, 0)
	if err != nil {
		return names
	}
	defer syscall.CloseHandle(snapshot)
	entry := syscall.ProcessEntry32{Size: uint32(unsafe.Sizeof(syscall.ProcessEntry32{}))}
	for err = syscall.Process32First(snapshot, &entry); err == nil; err = syscall.Process32Next(snapshot, &entry) {
		names[entry.ProcessID] = syscall.UTF16ToString(entry.ExeFile[:])
	}
	return names
}
