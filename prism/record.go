package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// recorder writes JSON Lines from system counters and present events that
// Windows publishes. It never opens, reads or modifies the game process.
// Window titles, paths and images stay out of the file.
type recorder struct {
	file    *os.File
	target  hwnd
	process uint32
	origin  float64
	trace   *trace
	quit    chan struct{}
	worker  sync.WaitGroup

	mutex   sync.Mutex
	pending bytes.Buffer
	written int
}

const largestRecording = 512 << 20

func recordings() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Prism", "logs")
}

func automaticRecording() string {
	return filepath.Join(recordings(), time.Now().Format("prism-20060102-150405.jsonl"))
}

func (r *recorder) active() bool { return r.file != nil }

// at converts a QPC value to milliseconds since the start of the recording.
func (r *recorder) at(qpc int64) float64 { return milliseconds(qpc) - r.origin }

// start records a window. The graphics card is named when Prism already uses it.
func (r *recorder) start(target hwnd, path string, g *gpu) error {
	r.stop()
	process := target.process()
	if process == 0 {
		return fmt.Errorf("the window is unavailable")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	r.file, r.target, r.process, r.origin = file, target, process, milliseconds(ticks())
	r.written, r.quit = 0, make(chan struct{})
	r.trace = newTrace(process, func(c presentCall) {
		r.line(`{"k":"p","t":%.3f,"b":%.3f,"v":%d}`, r.at(c.start), milliseconds(c.end-c.start), c.interval)
	})
	if g == nil {
		g = &gpu{}
	}
	r.line(`{"k":"start","t":0,"schema":2,"presents":%t,"gpu":%q,"driver":%q}`, r.trace != nil, g.name, g.driver)
	if r.trace == nil {
		fmt.Println("Game frame times unavailable. Add this account to Performance Log Users.")
	}
	r.worker.Go(r.sampling)
	return nil
}

func (r *recorder) stop() {
	if r.file == nil {
		return
	}
	r.trace.close()
	close(r.quit)
	r.worker.Wait()
	r.flush()
	r.file.Close()
	r.file, r.trace = nil, nil
}

func (r *recorder) line(format string, values ...any) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if r.file == nil || r.written > largestRecording {
		return
	}
	n, _ := fmt.Fprintf(&r.pending, format+"\n", values...)
	r.written += n
}

func (r *recorder) flush() {
	r.mutex.Lock()
	data := bytes.Clone(r.pending.Bytes())
	r.pending.Reset()
	r.mutex.Unlock()
	r.file.Write(data)
}

func (r *recorder) sampling() {
	c := newCounters(counterGPU, counterMemory, counterProcessor, counterClock)
	defer c.close()
	compositors := processes("dwm.exe")
	second := time.NewTicker(time.Second)
	defer second.Stop()
	for {
		select {
		case <-r.quit:
			return
		case <-second.C:
			if r.target.exists() {
				r.sample(c, compositors)
			}
			r.flush()
		}
	}
}

var (
	memoryStatus = kernel32.NewProc("GlobalMemoryStatusEx")
	powerStatus  = kernel32.NewProc("GetSystemPowerStatus")
)

func (r *recorder) sample(c *counters, compositors []int) {
	c.collect()
	var game, prism, dwm, other, codec float64
	c.engines(func(process int, engine string, value float64) {
		if strings.HasPrefix(engine, "video") {
			codec += value
		}
		if engine != "3d" && !strings.HasPrefix(engine, "compute") {
			return
		}
		switch {
		case process == int(r.process):
			game += value
		case process == os.Getpid():
			prism += value
		case slices.Contains(compositors, process):
			dwm += value
		default:
			other += value
		}
	})
	memory := struct {
		size, load       uint32
		total, available uint64
		_                [5]uint64
	}{size: 64}
	memoryStatus.Call(uintptr(unsafe.Pointer(&memory)))
	var power [12]byte
	powerStatus.Call(uintptr(unsafe.Pointer(&power[0])))
	client := r.target.client()
	mode, saved := monitorOf(r.target).modes()
	r.line(`{"k":"s","t":%.3f,"game":%.1f,"prism":%.1f,"dwm":%.1f,"other":%.1f,"codec":%.1f,"cpu":%.1f,`+
		`"clock":%.1f,"vram":%.0f,"free":%d,"ac":%t,"fg":%t,"w":%d,"h":%d,"dw":%d,"dh":%d,"hz":%d,"sw":%d,"sh":%d}`,
		r.at(ticks()), game, prism, dwm, other, codec, c.sum(counterProcessor), c.sum(counterClock),
		c.sum(counterMemory)/(1<<20), memory.available>>20, power[0] == 1, foreground() == r.target,
		client.width(), client.height(), mode.width, mode.height, mode.refresh, saved.width, saved.height)
}

// processes lists the identifiers of running programs with a name.
func processes(name string) (ids []int) {
	const all = 2
	snapshot, err := syscall.CreateToolhelp32Snapshot(all, 0)
	if err != nil {
		return nil
	}
	defer syscall.CloseHandle(snapshot)
	entry := syscall.ProcessEntry32{Size: uint32(unsafe.Sizeof(syscall.ProcessEntry32{}))}
	for err = syscall.Process32First(snapshot, &entry); err == nil; err = syscall.Process32Next(snapshot, &entry) {
		if strings.EqualFold(syscall.UTF16ToString(entry.ExeFile[:]), name) {
			ids = append(ids, int(entry.ProcessID))
		}
	}
	return ids
}
