package main

import "testing"

func TestDesktopBudget(t *testing.T) {
	var b frameBudget
	if b.cap(0, 4, true) != 4 {
		t.Fatal("initial cap")
	}
	for i := range 72 {
		b.sample(14, 16, i%2 == 0)
	}
	if b.cap(0, 4, false) != 1 {
		t.Fatal("sustained pressure")
	}
	for range 119 {
		b.sample(1, 16, false)
	}
	if b.cap(0, 4, false) != 1 {
		t.Fatal("premature recovery")
	}
	b.sample(1, 16, false)
	if b.cap(0, 4, false) != 2 {
		t.Fatal("gradual recovery")
	}
	if b.cap(4, 2, false) != 2 || b.cap(1, 4, false) != 1 {
		t.Fatal("provider and manual limits")
	}
	b.cap(0, 4, true)
	for range 24 {
		b.sample(0, 20, true)
	}
	if b.cap(0, 4, false) != 3 {
		t.Fatal("capture drops")
	}
}
