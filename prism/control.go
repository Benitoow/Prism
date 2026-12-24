package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"sync"
	"time"
)

// Hotkeys and another program, such as a settings window, give Prism the same
// orders. docs/PROTOCOL.md describes the messages.

const protocol = 1

// order is one thing to do.
type order struct {
	ID       int64           `json:"id"`
	Do       string          `json:"do"`
	Window   hwnd            `json:"window"`
	Settings json.RawMessage `json:"settings"`
	File     string          `json:"file"`
	Native   bool            `json:"native,omitempty"`
	Adaptive bool            `json:"adaptive,omitempty"`
	local    bool            // from a hotkey or Prism itself, so nobody waits for an answer
}

// notice is one line for the program in control.
type notice struct {
	Event string `json:"event"`
	ID    int64  `json:"id,omitempty"`
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}

// hotkeys work while Ctrl and Alt are held.
var hotkeys = []struct {
	do   string
	key  uintptr
	name string
	help string
}{
	{"toggle", 0x7a, "F11", "Start or stop"},
	{"frames", 0x76, "F7", "Frame generation: off, Prism, AMD"},
	{"upscaling", 0x79, "F10", "Upscaling: spatial or AMD FSR"},
	{"sharpness", 0x78, "F9", "Sharpness"},
	{"record", 0x77, "F8", "Record performance"},
	{"quit", 0x7b, "F12", "Quit"},
}

type hotkeyState struct {
	Do   string `json:"do"`
	Keys string `json:"keys"`
	Free bool   `json:"free"` // not taken by another program
}

func registerHotkeys() (list []hotkeyState) {
	const control, alt, noRepeat = 2, 1, 0x4000
	for i, k := range hotkeys {
		free := isTrue(registerHotKey, 0, uintptr(i), control|alt|noRepeat, k.key)
		list = append(list, hotkeyState{k.do, "Ctrl+Alt+" + k.name, free})
	}
	return list
}

// pressed handles waiting window messages and returns the hotkeys among them.
func pressed() (keys []int) {
	var m message
	for nextMessage(&m) {
		if m.id == wmHotkey && int(m.wparam) < len(hotkeys) {
			keys = append(keys, int(m.wparam))
			continue
		}
		dispatch(&m)
	}
	return keys
}

// inbox passes orders to the main thread, the only one that may touch the
// graphics card and Prism's windows.
type inbox struct {
	mutex  sync.Mutex
	orders []order
	thread uint32
}

func (b *inbox) add(o order) {
	b.mutex.Lock()
	b.orders = append(b.orders, o)
	b.mutex.Unlock()
	const wake = 0x8000
	postThreadMessage.Call(uintptr(b.thread), wake, 0, 0)
}

func (b *inbox) take() []order {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	orders := b.orders
	b.orders = nil
	return orders
}

// interrupted tells long work to end early.
func (b *inbox) interrupted() bool {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return slices.ContainsFunc(b.orders, func(o order) bool { return o.Do == "stop" || o.Do == "quit" })
}

// pending returns the orders given since the last call.
func (a *app) pending() (orders []order) {
	for _, i := range pressed() {
		orders = append(orders, order{Do: hotkeys[i].do, local: true})
	}
	return append(orders, a.inbox.take()...)
}

// outlet sends notices to the program in control. It never waits, so a program
// that stops reading misses events instead of stopping the projection.
type outlet struct {
	lines chan []byte
	done  chan struct{}
}

func newOutlet(to io.Writer) *outlet {
	o := &outlet{make(chan []byte, 256), make(chan struct{})}
	go func() {
		defer close(o.done)
		for line := range o.lines {
			if line == nil {
				return
			}
			to.Write(line)
		}
	}()
	return o
}

func (o *outlet) send(n notice) {
	line, err := json.Marshal(n)
	if err != nil {
		line, _ = json.Marshal(notice{Event: n.Event, ID: n.ID, Error: err.Error()})
	}
	select {
	case o.lines <- append(line, '\n'):
	default:
	}
}

// close delivers what is left, unless nobody reads it any more.
func (o *outlet) close() {
	const patience = time.Second
	select {
	case o.lines <- nil:
	case <-time.After(patience):
		return
	}
	select {
	case <-o.done:
	case <-time.After(patience):
	}
}

// say reports an event: a text for people in the console, or data for the
// program in control.
func (a *app) say(event string, data any, text string) {
	switch {
	case a.outlet != nil:
		a.outlet.send(notice{Event: event, Data: data})
	case text != "":
		fmt.Println(text)
	}
}

func (a *app) note(text string) { a.say("note", text, text) }

// print writes text that only the console needs.
func (a *app) print(format string, values ...any) {
	if a.outlet == nil {
		fmt.Printf(format, values...)
	}
}

func (a *app) answer(o order, data any, err error) {
	switch {
	case a.outlet != nil && !o.local:
		n := notice{Event: "reply", ID: o.ID, Data: data}
		if err != nil {
			n.Error = err.Error()
		}
		a.outlet.send(n)
	case err != nil:
		a.note(err.Error())
	}
}

// condition is what Prism does at the moment.
type condition struct {
	State     string    `json:"state"` // idle, waiting, projecting, bench or test
	Window    hwnd      `json:"window,omitempty"`
	Size      [2]uint32 `json:"size,omitzero"`   // of the captured image
	Target    [2]uint32 `json:"target,omitzero"` // on the display
	Refresh   uint32    `json:"refresh,omitempty"`
	Upscaling string    `json:"upscaling,omitempty"`
	Frames    string    `json:"frames,omitempty"`
	Sharpness int       `json:"sharpness,omitempty"`
}

// tell reports a change of the condition once.
func (a *app) tell(c condition, text string) {
	if a.condition != c {
		a.condition = c
		a.say("state", c, text)
	}
}

// introduction is what a program in control needs to know first.
type introduction struct {
	Version   string        `json:"version"`
	Protocol  int           `json:"protocol"`
	GPU       string        `json:"gpu"`
	Driver    string        `json:"driver"`
	Upscaling []choice      `json:"upscaling"`
	Frames    []choice      `json:"frames"`
	Images    [2]int        `json:"images"`        // fewest and most
	AMD       string        `json:"amd,omitempty"` // why AMD's features are missing
	Hotkeys   []hotkeyState `json:"hotkeys"`
	Settings  settings      `json:"settings"`
}

// serve obeys another program until it quits or its connection ends.
func (a *app) serve(orders io.Reader) {
	hello := introduction{Version: version, Protocol: protocol, GPU: a.gpu.name, Driver: a.gpu.driver,
		Upscaling: a.upscalings(), Frames: a.generators(), Images: [2]int{fewestImages, mostImages},
		Hotkeys: registerHotkeys(), Settings: a.settings}
	if a.missing != nil {
		hello.AMD = a.missing.Error()
	}
	a.say("hello", hello, "")
	go a.listen(orders)
	a.follow()
}

// listen passes on orders, one JSON object per line. Those that only read files
// or the list of windows do not disturb the main thread.
func (a *app) listen(orders io.Reader) {
	for lines := bufio.NewScanner(orders); lines.Scan(); {
		var o order
		if err := json.Unmarshal(lines.Bytes(), &o); err != nil {
			a.answer(o, nil, fmt.Errorf("not an order: %w", err))
			continue
		}
		read := map[string]func() (any, error){
			"windows":    func() (any, error) { return a.windows(), nil },
			"recordings": func() (any, error) { return listRecordings(), nil },
			"report":     func() (any, error) { return analyze(o.File) },
		}[o.Do]
		if read == nil {
			a.inbox.add(o)
			continue
		}
		go func() {
			data, err := read()
			a.answer(o, data, err)
		}()
	}
	a.abandon()
}

// abandon ends Prism when nobody controls it any more. The main thread gets a
// moment to clean up.
func (a *app) abandon() {
	a.inbox.add(order{Do: "quit", local: true})
	select {
	case <-a.done:
	case <-time.After(3 * time.Second):
		stopTrace() // Windows would keep tracing
		os.Exit(1)
	}
}

// interact obeys the hotkeys and explains them in the console.
func (a *app) interact() error {
	fmt.Printf("PRISM %s   Hold Ctrl + Alt and press:\n", version)
	for i, state := range registerHotkeys() {
		k := hotkeys[i]
		if state.Free {
			fmt.Printf("  %-4s %s\n", k.name, k.help)
			continue
		}
		if k.do == "toggle" {
			return fmt.Errorf("%s is taken by another program. Close other copies of Prism.", k.name)
		}
		fmt.Printf("  %-4s is taken by another program\n", k.name)
	}
	fmt.Printf("%s   %s\n", a.gpu.name, a.describe())
	a.follow()
	return nil
}

// follow projects the chosen window whenever it has the focus.
func (a *app) follow() {
	for !a.quitting {
		if a.recorder.active() && !a.recorder.target.exists() {
			a.record(0) // ends with the game
		}
		switch {
		case !a.chosen.exists():
			a.chosen = 0
			a.tell(condition{State: "idle"}, "Ready. Focus the game and press Ctrl + Alt + F11.")
			waitInput(1000)
		case !a.reachable():
			a.tell(condition{State: "waiting", Window: a.chosen}, "Paused. Return to the game to continue.")
			waitInput(100)
		default:
			a.project()
			continue
		}
		for _, o := range a.pending() {
			a.obey(o)
		}
	}
}

// reachable reports whether the chosen window can be projected now.
func (a *app) reachable() bool {
	return !a.chosen.minimized() && a.focused() == a.chosen && a.chosen.client().width() > 0
}

func (a *app) focused() hwnd {
	if a.focus != nil {
		return a.focus()
	}
	return foreground()
}

// study chooses a window whatever has the focus and keeps the projection behind
// all others. Diagnostics use it.
func (a *app) study(window hwnd) {
	a.chosen, a.behind, a.focus = window, true, func() hwnd { return window }
}

// obey carries out an order and answers it. It reports whether a running
// pipeline has to be rebuilt.
func (a *app) obey(o order) (rebuild bool) {
	var err error
	switch o.Do {
	case "quit":
		a.chosen, a.quitting = 0, true
	case "stop":
		a.chosen = 0
	case "start":
		err = a.choose(o.Window)
		if err == nil {
			a.native, a.adaptive = o.Native, o.Adaptive
		}
	case "toggle":
		if window := a.focused(); window != a.chosen {
			err = a.choose(window)
		} else {
			a.chosen = 0
		}
	case "set":
		if rebuild, err = a.set(o.Settings); err == nil {
			a.changed(o)
		}
	case "upscaling", "frames", "sharpness":
		if o.Do == "upscaling" && a.missing != nil {
			a.note("Spatial only: " + a.missing.Error())
		}
		rebuild = a.apply(a.next(o.Do))
		a.changed(o)
	case "record":
		err = a.record(o.Window)
	case "bench", "test":
		if a.chosen != 0 {
			err = errors.New("Stop the projection first.")
			break
		}
		a.tell(condition{State: o.Do}, "")
		if o.Do == "bench" {
			err = a.bench()
		} else {
			err = a.selfTest(a.api != nil)
		}
	default:
		err = fmt.Errorf("unknown order %q", o.Do)
	}
	a.answer(o, nil, err)
	return rebuild
}

// changed reports new settings. A running projection shows them itself.
func (a *app) changed(o order) {
	a.announce = true
	text := a.describe()
	if a.condition.State == "projecting" {
		text = ""
	}
	a.say("settings", a.settings, text)
	if window := a.focused(); o.local && text != "" && !a.behind {
		status.show(window, monitorOf(window).bounds, "Prism    /    Ready", text)
	}
}

// choose follows a window from now on, or the focused one without a handle.
func (a *app) choose(window hwnd) error {
	if window == 0 {
		window = a.focused()
	} else if !window.exists() {
		return errors.New("This window no longer exists.")
	}
	if !window.exists() || a.own(window) {
		return errors.New("Focus a game window first.")
	}
	a.chosen, a.announce = window, true
	return nil
}
