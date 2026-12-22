package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// With PRISM_RUN, the test binary is Prism itself.
func TestMain(m *testing.M) {
	if os.Getenv("PRISM_RUN") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

// pilot plays the program in control. It runs beside the engine, so it reports
// a problem and then ends the connection.
type pilot struct {
	t       *testing.T
	orders  io.WriteCloser
	notices chan pilotNotice
	id      int64
}

type pilotNotice struct {
	Event string
	ID    int64
	Data  json.RawMessage
	Error string
}

func newPilot(t *testing.T, orders io.WriteCloser, answers io.Reader) *pilot {
	p := &pilot{t: t, orders: orders, notices: make(chan pilotNotice, 1000)}
	go func() {
		defer close(p.notices)
		for lines := bufio.NewScanner(answers); lines.Scan(); {
			var n pilotNotice
			if err := json.Unmarshal(lines.Bytes(), &n); err != nil {
				t.Errorf("not a JSON line: %s", lines.Text())
				continue
			}
			p.notices <- n
		}
	}()
	return p
}

// wait returns the next event of a kind that contains every given part.
func (p *pilot) wait(event string, parts ...string) pilotNotice {
	p.t.Helper()
	var last string
	limit := time.After(8 * time.Second)
	for {
		select {
		case n, open := <-p.notices:
			if !open {
				p.t.Errorf("the engine ended before %s %v", event, parts)
				runtime.Goexit()
			}
			if n.Event != event {
				continue
			}
			last = string(n.Data) + n.Error
			fits := true
			for _, part := range parts {
				fits = fits && strings.Contains(last, part)
			}
			if fits {
				return n
			}
		case <-limit:
			p.t.Errorf("no event %s %v, the last one is %s", event, parts, last)
			runtime.Goexit()
		}
	}
}

func (p *pilot) give(order string, values ...any) {
	p.id++
	fmt.Fprintf(p.orders, `{"id":%d,%s}`+"\n", p.id, fmt.Sprintf(order, values...))
}

// ask gives an order and returns its answer. Events before it are skipped.
func (p *pilot) ask(order string, values ...any) pilotNotice {
	p.t.Helper()
	p.give(order, values...)
	for {
		if n := p.wait("reply"); n.ID == p.id {
			return n
		}
	}
}

func (p *pilot) accept(order string, values ...any) pilotNotice {
	p.t.Helper()
	n := p.ask(order, values...)
	if n.Error != "" {
		p.t.Errorf("%s: %s", fmt.Sprintf(order, values...), n.Error)
	}
	return n
}

func (p *pilot) refuse(problem, order string, values ...any) {
	p.t.Helper()
	if n := p.ask(order, values...); !strings.Contains(n.Error, problem) || n.Error == "" {
		p.t.Errorf("%s: the error is %q, without %q", fmt.Sprintf(order, values...), n.Error, problem)
	}
}

// TestControl drives the whole engine like another program does. The projected
// window is a plain one that stays behind all others.
func TestControl(t *testing.T) {
	runtime.LockOSThread()
	t.Setenv("LOCALAPPDATA", t.TempDir())
	setDpiAwareness.Call(^uintptr(3))
	var focus atomic.Uintptr
	a := newApp()
	a.runtime, a.behind = t.TempDir(), true
	a.focus = func() hwnd { return hwnd(focus.Load()) }
	if _, err := a.device(); err != nil {
		t.Skip(err)
	}
	source, other := newFixture(320, 200), newFixture(100, 100)
	defer source.destroy()
	defer other.destroy()
	thread := a.inbox.thread
	input, orders := io.Pipe()
	answers, output := io.Pipe()
	p := newPilot(t, orders, answers)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		defer orders.Close()
		p.wait("hello", `"version"`, a.gpu.name, `"toggle"`, `"spatial"`, `"sharpness":25`, amdLoader)
		p.wait("state", `"idle"`)

		// Mistakes are answered and change nothing.
		fmt.Fprintln(orders, "{")
		p.wait("reply", "order")
		p.refuse("dance", `"do":"dance"`)
		p.refuse("no longer exists", `"do":"start","window":4294967`)
		p.refuse("one of spatial", `"do":"set","settings":{"upscaling":"fsr4"}`)
		p.accept(`"do":"stop"`)

		// A chosen window waits for the focus and follows it.
		p.accept(`"do":"start","window":%d`, source)
		p.wait("state", `"waiting"`, fmt.Sprint(uint64(source)))
		focus.Store(uintptr(source))
		p.wait("state", `"projecting"`, `"size":[320,200]`, `"upscaling":"Spatial"`, `"frames":"Off"`)
		focus.Store(uintptr(other))
		p.wait("state", `"waiting"`)
		focus.Store(uintptr(source))
		p.wait("state", `"projecting"`)

		// Changes apply at once and are remembered.
		p.accept(`"do":"set","settings":{"frames":"prism","images":3}`)
		p.wait("state", `"frames":"Prism"`)
		if s := loadSettings(); s.Frames != framesPrism || s.Images != 3 {
			t.Errorf("saved %+v", s)
		}
		press := func(do string) {
			for i, k := range hotkeys {
				if k.do == do {
					postThreadMessage.Call(uintptr(thread), wmHotkey, uintptr(i), 0)
				}
			}
		}
		press("sharpness")
		p.wait("settings", `"sharpness":50`)
		p.wait("state", `"sharpness":50`)
		press("frames")
		p.wait("state", `"frames":"Off"`)

		// Recordings can be listed and read while the projection goes on.
		p.give(`"do":"record"`)
		p.wait("recording", `"active":true`)
		p.wait("stats", `"captured"`, `"refresh"`, `"gpu"`)
		// The first sample comes a second after Windows has opened its counters.
		sampled := func() bool {
			return strings.Contains(string(p.ask(`"do":"report"`).Data), `"size":[320,200]`)
		}
		for limit := time.Now().Add(8 * time.Second); !sampled() && time.Now().Before(limit); {
			time.Sleep(50 * time.Millisecond)
		}
		p.give(`"do":"record"`)
		p.wait("recording", `"active":false`)
		if n := p.accept(`"do":"recordings"`); strings.Count(string(n.Data), `"file"`) != 1 {
			t.Errorf("recordings: %s", n.Data)
		}
		if n := p.accept(`"do":"report"`); !strings.Contains(string(n.Data), `"size":[320,200]`) {
			t.Errorf("report: %s", n.Data)
		}
		if n := p.accept(`"do":"windows"`); strings.Contains(string(n.Data), fmt.Sprintf(`"window":%d,`, source)) {
			t.Errorf("a window of Prism is listed: %s", n.Data)
		}
		p.refuse("Stop", `"do":"bench"`)

		// The window changes its size, hides and comes back.
		const noMove, noOrder, quietly = 0x2, 0x4, 0x10
		setWindowPos.Call(uintptr(source), 0, 0, 0, 400, 240, noMove|noOrder|quietly)
		p.wait("state", `"projecting"`, `"size":[400,240]`)
		const minimize = 6
		showWindow.Call(uintptr(source), minimize)
		p.wait("state", `"waiting"`)
		showWindow.Call(uintptr(source), showNoActivate)
		p.wait("state", `"projecting"`)

		// The hotkey stops the focused window and starts another one.
		press("toggle")
		p.wait("state", `"idle"`)
		focus.Store(uintptr(other))
		press("toggle")
		p.wait("state", `"projecting"`, fmt.Sprint(uint64(other)))
		focus.Store(uintptr(source))
		p.wait("state", `"waiting"`)
		press("toggle")
		p.wait("state", `"projecting"`, fmt.Sprint(uint64(source)))
		// A recording ends with its game, also when nothing is projected.
		record := func(window hwnd) {
			p.give(`"do":"record","window":%d`, window)
			p.wait("recording", `"active":true`)
		}
		const wmClose = 0x10
		record(source)
		postMessage.Call(uintptr(source), wmClose, 0, 0)
		p.wait("recording", `"active":false`)
		p.wait("state", `"idle"`)
		record(other)
		postMessage.Call(uintptr(other), wmClose, 0, 0)
		p.wait("recording", `"active":false`)
		p.accept(`"do":"quit"`)
	}()
	a.outlet = newOutlet(output)
	a.serve(input)
	a.outlet.close()
	output.Close()
	<-finished
	if a.gpu != nil {
		if messages := a.gpu.messages(); len(messages) > 0 {
			t.Error(messages[0])
		}
	}
	a.recorder.stop()
	a.release()
	close(a.done)
}

// TestProgram starts Prism as a program of its own and lets go of it.
func TestProgram(t *testing.T) {
	engine := exec.Command(os.Args[0], "--serve")
	engine.Env = append(os.Environ(), "PRISM_RUN=1", "LOCALAPPDATA="+t.TempDir())
	orders, _ := engine.StdinPipe()
	answers, _ := engine.StdoutPipe()
	if err := engine.Start(); err != nil {
		t.Fatal(err)
	}
	defer engine.Process.Kill()
	p := newPilot(t, orders, answers)
	p.wait("hello", `"protocol":1`)
	p.accept(`"do":"windows"`)
	orders.Close()
	ended := make(chan error, 1)
	go func() {
		for range p.notices {
		}
		ended <- engine.Wait()
	}()
	select {
	case err := <-ended:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the engine goes on without the program in control")
	}
}
