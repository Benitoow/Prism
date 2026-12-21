package main

import (
	"os"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var (
	pdh              = system("pdh.dll")
	pdhOpen          = pdh.NewProc("PdhOpenQueryW")
	pdhAdd           = pdh.NewProc("PdhAddEnglishCounterW")
	pdhCollect       = pdh.NewProc("PdhCollectQueryData")
	pdhArray         = pdh.NewProc("PdhGetFormattedCounterArrayW")
	pdhClose         = pdh.NewProc("PdhCloseQuery")
	counterGPU       = `\GPU Engine(*)\Utilization Percentage`
	counterMemory    = `\GPU Adapter Memory(*)\Dedicated Usage`
	counterProcessor = `\Processor Information(_Total)\% Processor Utility`
	counterClock     = `\Processor Information(_Total)\% Processor Performance`
)

// counters reads published Windows performance counters. Each value covers the
// time since the previous collect.
type counters struct {
	query   uintptr
	handles map[string]uintptr
}

func newCounters(paths ...string) *counters {
	c := &counters{handles: map[string]uintptr{}}
	pdhOpen.Call(0, 0, uintptr(unsafe.Pointer(&c.query)))
	for _, path := range paths {
		var handle uintptr
		if r, _, _ := pdhAdd.Call(c.query, uintptr(unsafe.Pointer(wide(path))), 0, uintptr(unsafe.Pointer(&handle))); r == 0 {
			c.handles[path] = handle
		}
	}
	c.collect()
	return c
}

func (c *counters) collect() { pdhCollect.Call(c.query) }
func (c *counters) close()   { pdhClose.Call(c.query) }

type counterItem struct {
	name   *uint16
	status uint32
	value  float64
}

func (c *counters) each(path string, visit func(instance string, value float64)) {
	const asDouble, uncapped, moreData, newData = 0x200, 0x8000, 0x800007d2, 1
	handle := c.handles[path]
	var size, count uint32
	r, _, _ := pdhArray.Call(handle, asDouble|uncapped, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0)
	if handle == 0 || uint32(r) != moreData {
		return
	}
	storage := make([]counterItem, uintptr(size)/unsafe.Sizeof(counterItem{})+1)
	r, _, _ = pdhArray.Call(handle, asDouble|uncapped, uintptr(unsafe.Pointer(&size)),
		uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&storage[0])))
	if r != 0 {
		return
	}
	for _, item := range storage[:count] {
		if item.status <= newData {
			visit(text(item.name), item.value)
		}
	}
}

func (c *counters) sum(path string) (total float64) {
	c.each(path, func(_ string, v float64) { total += v })
	return total
}

// engines visits GPU use per process and engine type in percent.
func (c *counters) engines(visit func(process int, engine string, value float64)) {
	c.each(counterGPU, func(name string, value float64) {
		_, engine, found := strings.Cut(name, "engtype_")
		id, _, _ := strings.Cut(strings.TrimPrefix(name, "pid_"), "_")
		if process, err := strconv.Atoi(id); err == nil && found {
			visit(process, strings.ToLower(engine), value)
		}
	})
}

// ownWork is the share of time the GPU spent on this process, in percent.
// Unlike timestamps, it excludes time spent waiting for other programs.
func (c *counters) ownWork() (total float64) {
	c.engines(func(process int, engine string, value float64) {
		if process == os.Getpid() && (engine == "3d" || strings.HasPrefix(engine, "compute")) {
			total += value
		}
	})
	return total
}

func text(p *uint16) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(p), 2*n)) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}
