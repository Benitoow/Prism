package main

import (
	"syscall"
	"unsafe"
)

var (
	setBrushColor = gdi32.NewProc("SetDCBrushColor")
	stockObject   = gdi32.NewProc("GetStockObject")
	setBackMode   = gdi32.NewProc("SetBkMode")
	setTextColor  = gdi32.NewProc("SetTextColor")
	createFont    = gdi32.NewProc("CreateFontW")
	selectObject  = gdi32.NewProc("SelectObject")
	deleteObject  = gdi32.NewProc("DeleteObject")
)

// hint is a small status window that disappears by itself.
type hint struct {
	window         hwnd
	title, details string
}

// status is the only hint. The window procedure draws its text.
var status hint

const hintClass = "PrismHint"

func rgb(r, g, b uintptr) uintptr { return r | g<<8 | b<<16 }

func hintProcedure(h hwnd, id uint32, wparam, lparam uintptr) uintptr {
	switch id {
	case wmPaint:
		var paint struct {
			context uintptr
			erase   int32
			area    rect
			_       [40]byte
		}
		beginPaint.Call(uintptr(h), uintptr(unsafe.Pointer(&paint)))
		status.draw(paint.context, h.client())
		endPaint.Call(uintptr(h), uintptr(unsafe.Pointer(&paint)))
		return 0
	case wmTimer:
		killTimer.Call(uintptr(h), wparam)
		showWindow.Call(uintptr(h), 0)
		return 0
	}
	r, _, _ := defaultProcedure.Call(uintptr(h), uintptr(id), wparam, lparam)
	return r
}

func (s *hint) draw(context uintptr, area rect) {
	const colorBrush, transparent = 18, 1
	brush, _, _ := stockObject.Call(colorBrush)
	fill := func(r rect, color uintptr) {
		setBrushColor.Call(context, color)
		fillRect.Call(context, uintptr(unsafe.Pointer(&r)), brush)
	}
	unit := area.bottom / 5
	fill(area, rgb(12, 15, 21))
	fill(rect{0, 0, unit / 4, area.bottom}, rgb(138, 187, 255))
	setBackMode.Call(context, transparent)
	line := func(text string, top, height int32, color, weight uintptr) {
		const antialiased = 4
		font, _, _ := createFont.Call(uintptr(-height), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, antialiased, 0,
			uintptr(unsafe.Pointer(wide("Segoe UI"))))
		old, _, _ := selectObject.Call(context, font)
		setTextColor.Call(context, color)
		r := rect{unit, top, area.right - unit/2, top + 2*unit}
		const middle, single, ellipsis, plain = 0x4, 0x20, 0x8000, 0x800
		drawText.Call(context, uintptr(unsafe.Pointer(wide(text))), ^uintptr(0), uintptr(unsafe.Pointer(&r)),
			middle|single|ellipsis|plain)
		selectObject.Call(context, old)
		deleteObject.Call(font)
	}
	line(s.title, unit/2, unit+2, rgb(246, 248, 252), 600)
	line(s.details, unit*5/2, unit-1, rgb(173, 198, 231), 400)
}

// show displays two lines at the corner of a monitor.
func (s *hint) show(near hwnd, bounds rect, title, details string) {
	s.title, s.details = title, details
	if s.window == 0 {
		newClass(hintClass, syscall.NewCallback(hintProcedure), 0)
		s.window = newWindow(hintClass, styleLayered|styleTransparent|styleTopmost, rect{0, 0, 1, 1}, 0)
		const useAlpha = 2
		setLayered.Call(uintptr(s.window), 0, 244, useAlpha)
	}
	dpi, _, _ := getWindowDPI.Call(uintptr(near))
	unit := int32(16 * max(dpi, 96) / 96)
	const noActivate, visible, topmost = 0x10, 0x40, ^uintptr(0)
	setWindowPos.Call(uintptr(s.window), topmost, uintptr(bounds.left+unit), uintptr(bounds.top+unit),
		uintptr(26*unit), uintptr(5*unit), noActivate|visible)
	setTimer.Call(uintptr(s.window), 1, 1800, 0)
	invalidateRect.Call(uintptr(s.window), 0, 0)
	updateWindow.Call(uintptr(s.window))
}
