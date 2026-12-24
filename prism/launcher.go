package main

import (
	"errors"
	"unsafe"
)

func (h hwnd) screenClient() rect {
	r := h.client()
	var origin struct{ x, y int32 }
	if !isTrue(clientToScreen, uintptr(h), uintptr(unsafe.Pointer(&origin))) {
		return rect{}
	}
	return rect{origin.x, origin.y, origin.x + r.width(), origin.y + r.height()}
}

func (s *session) align() error {
	r := s.source.screenClient()
	o := s.overlay
	if r.width() <= 0 || r.height() <= 0 {
		return errors.New("Window position unavailable.")
	}
	if r.left == o.bounds.left && r.top == o.bounds.top {
		return nil
	}
	const noSizeNoZOrderNoActivate = 1 | 4 | 16
	if !isTrue(setWindowPos, uintptr(o.window), 0, uintptr(r.left), uintptr(r.top), 0, 0, noSizeNoZOrderNoActivate) {
		return errors.New("Cannot follow this window.")
	}
	o.bounds = r
	return nil
}

// Back off quickly under sustained pressure and probe for recovery slowly.
// GPU timestamps measure Prism's passes, not utilization of the entire GPU.
type frameBudget struct{ limit, samples, late, stable int }

func (b *frameBudget) cap(requested, maximum int, reset bool) int {
	if requested != 0 {
		return min(requested, maximum)
	}
	if reset || b.limit == 0 {
		*b = frameBudget{limit: maximum}
	}
	return min(maximum, b.limit)
}

func (b *frameBudget) sample(cost, interval float64, skipped bool) {
	if b.limit == 0 || interval <= 0 {
		return
	}
	b.samples++
	if skipped || cost > interval*.75 {
		b.late++
	}
	if b.samples < 24 {
		return
	}
	switch {
	case b.late >= 6:
		b.limit = max(1, b.limit-1)
		b.stable = 0
	case b.late == 0:
		b.stable++
		if b.stable >= 5 {
			b.limit = min(mostImages, b.limit+1)
			b.stable = 0
		}
	default:
		b.stable = 0
	}
	b.samples, b.late = 0, 0
}
