package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unsafe"
)

var (
	beginPeriod    = system("winmm.dll").NewProc("timeBeginPeriod")
	endPeriod      = system("winmm.dll").NewProc("timeEndPeriod")
	currentThread  = kernel32.NewProc("GetCurrentThread")
	threadPriority = kernel32.NewProc("SetThreadPriority")
)

// settings are what the hotkeys change.
type settings struct {
	upscale  int // 0 is spatial, then AMD's versions
	generate int
	strength int // sharpness in quarters
}

// app owns what survives between two projections.
type app struct {
	settings
	runtime  string // directory with AMD's files
	gpu      *gpu
	api      *amd
	missing  error // why AMD's features are unavailable
	recorder recorder
}

// device opens the graphics card on first use and after a failure.
func (a *app) device() (*gpu, error) {
	if a.gpu != nil {
		return a.gpu, nil
	}
	const high = 100 // Prism's short work goes between the game's long frames
	g, err := newGPU(high)
	if err != nil {
		return nil, err
	}
	a.gpu = g
	a.api, a.missing = loadAMD(a.runtime, g.device)
	return g, nil
}

func (a *app) release() {
	if a.gpu != nil {
		a.gpu.idle()
		a.gpu.close()
		a.gpu = nil
	}
}

type command int

const (
	commandToggle command = iota + 1
	commandQuit
	commandUpscale
	commandSharpen
	commandRecord
	commandGenerate
)

// pressed handles waiting window messages and returns the hotkeys among them.
func pressed() (keys []command) {
	var m message
	for nextMessage(&m) {
		if m.id == wmHotkey {
			keys = append(keys, command(m.wparam))
			continue
		}
		dispatch(&m)
	}
	return keys
}

// change applies a hotkey. It reports whether the pipeline has to be rebuilt.
func (a *app) change(c command, window hwnd) bool {
	switch c {
	case commandUpscale:
		if a.api == nil || len(a.api.upscalers) == 0 {
			fmt.Println("Spatial only:", a.missing)
			return false
		}
		a.upscale = (a.upscale + 1) % (len(a.api.upscalers) + 1)
	case commandGenerate:
		a.generate = (a.generate + 1) % generators
		if a.generate == generateAMD && (a.api == nil || len(a.api.generators) == 0) {
			a.generate = generateOff
		}
	case commandSharpen:
		a.strength = (a.strength + 1) % 4
		return false
	case commandRecord:
		a.record(window)
		return false
	}
	return true
}

func (a *app) record(window hwnd) {
	state := "Recording stopped"
	if a.recorder.active() {
		a.recorder.stop()
	} else if window != console() {
		path := automaticRecording()
		state = "Recording"
		if err := a.recorder.start(window, path, a.gpu); err != nil {
			state = "Recording unavailable"
			fmt.Println(err)
		} else {
			fmt.Println("Recording to", path)
		}
	}
	fmt.Println(state)
	status.show(window, monitorOf(window).bounds, "Prism    /    "+state, "Ctrl + Alt + F8 to toggle")
}

// describe names the settings before a projection starts.
func (a *app) describe() string {
	upscaling := "Spatial"
	if a.upscale > 0 && a.api != nil {
		upscaling = "FSR " + a.api.upscalers[a.upscale-1].name
	}
	return fmt.Sprintf("%s | frame generation %s | sharpness %d%%",
		upscaling, [...]string{"off", "Prism", "AMD"}[a.generate], a.strength*25)
}

// pace decides when created images help. They need room between two captured
// ones, so a game that already fills the display's refresh rate gains nothing.
type pace struct {
	refresh  float64 // milliseconds
	interval float64 // smoothed time between captured images
	room     bool
}

func (p *pace) update(elapsed float64, reset bool) {
	if reset || p.interval == 0 {
		p.interval = elapsed
	}
	p.interval += (elapsed - p.interval) * .1
	limit := 1.9
	if p.room {
		limit = 1.7 // do not flicker around the limit
	}
	p.room = p.interval >= limit*p.refresh
}

// hold is how many refreshes a created image stays, about half the interval.
func (p *pace) hold() uint32 { return uint32(max(1, p.interval/(2*p.refresh)+.1)) }

// reserve keeps one image waiting while captured ones arrive unevenly, so a
// late one leaves no gap. It costs a refresh of delay, so it ends when unused.
type reserve struct{ unused int }

// skip reports whether to leave out a created image to catch up.
func (r *reserve) skip(waiting int) bool {
	r.unused++
	if waiting == 0 {
		r.unused = 0
	}
	if r.unused < 60 {
		return false
	}
	r.unused = 0
	return true
}

type outcome int

const (
	stopped outcome = iota
	restart         // the window changed size or moved to another monitor
	quit
)

// session projects one window until something about it changes.
type session struct {
	*app
	source   hwnd
	client   rect
	crop     box // the client area inside the captured image
	monitor  monitor
	capture  *capture
	overlay  *overlay
	pipeline *pipeline
	pace     pace
	reserve  reserve
	behind   bool  // diagnostics keep the overlay behind other windows
	last     int64 // time of the previous captured image
	count    int
	created  int
	announce bool
}

// open prepares a projection onto bounds, or onto the whole monitor.
func (a *app) open(source hwnd, bounds rect, behind bool) (s *session, err error) {
	if !source.exists() || source.minimized() || source == console() {
		return nil, errors.New("Focus a game window first.")
	}
	g, err := a.device()
	if err != nil {
		return nil, err
	}
	s = &session{app: a, source: source, client: source.client(), monitor: monitorOf(source), behind: behind, announce: true}
	if bounds.width() == 0 {
		bounds = s.monitor.bounds
	}
	defer func() {
		if err != nil {
			s.close()
			s = nil
		}
	}()
	if s.capture, err = newCapture(g, source); err != nil {
		return s, err
	}
	x, y := source.clientOrigin()
	w, h := s.client.width(), s.client.height()
	if w <= 0 || h <= 0 || x < 0 || y < 0 || x+w > s.capture.size.width || y+h > s.capture.size.height {
		return s, errors.New("This window size is unsupported.")
	}
	s.crop = box{uint32(x), uint32(y), 0, uint32(x + w), uint32(y + h), 1}
	if s.overlay, err = newOverlay(g, bounds, !behind); err != nil {
		return s, err
	}
	mode, _ := s.monitor.modes()
	s.pace.refresh = 1000 / float64(max(mode.refresh, 30))
	return s, s.build()
}

// build replaces the pipeline. The last image stays on screen meanwhile.
func (s *session) build() (err error) {
	if s.pipeline != nil {
		s.gpu.idle()
		s.pipeline.close()
		s.pipeline = nil
	}
	size := fit(uint32(s.client.width()), uint32(s.client.height()),
		uint32(s.overlay.bounds.width()), uint32(s.overlay.bounds.height()))
	s.pipeline, err = newPipeline(s.gpu, s.api, size, formatBGRA8, features{s.upscale, s.generate})
	if err == nil {
		s.report()
	}
	s.last, s.announce = 0, true
	return err
}

func (s *session) close() {
	s.gpu.idle()
	if s.pipeline != nil {
		s.pipeline.close()
	}
	if s.overlay != nil {
		s.overlay.close()
	}
	if s.capture != nil {
		s.capture.close()
	}
	s.recorder.line(`{"k":"off","t":%.3f}`, s.recorder.at(ticks()))
}

// report prints problems and tells a running recording about the pipeline.
func (s *session) report() {
	p := s.pipeline
	for _, note := range p.notes {
		fmt.Println(note)
	}
	p.notes = nil
	s.recorder.line(`{"k":"on","t":%.3f,"mode":%q,"frames":%q,"w":%d,"h":%d,"ow":%d,"oh":%d,"sharp":%d}`,
		s.recorder.at(ticks()), p.upscaling(), p.generation(), p.params.size[0], p.params.size[1],
		p.params.target[0], p.params.target[1], s.strength*25)
}

// greet shows the active processing. Exclusive fullscreen lowers the display's
// own resolution, so nothing is left to enlarge.
func (s *session) greet() {
	p := s.pipeline
	title := fmt.Sprintf("Prism    /    %s    /    %d %%", p.upscaling(), s.strength*25)
	details := fmt.Sprintf("%d × %d", p.params.size[0], p.params.size[1])
	if p.params.size == p.params.target {
		details += "    ·    Native size"
	} else {
		details += fmt.Sprintf("   →   %d × %d", p.params.target[0], p.params.target[1])
	}
	if p.generates() {
		details += "    ·    FG " + p.generation()
	}
	mode, saved := s.monitor.modes()
	if saved.width > mode.width && p.params.size == p.params.target {
		details = fmt.Sprintf("Fullscreen lowered the display to %d × %d. Use Windowed.", mode.width, mode.height)
		fmt.Printf("The game changed the display from %d x %d to %d x %d. Choose Windowed in its settings.\n",
			saved.width, saved.height, mode.width, mode.height)
	}
	fmt.Println(strings.Join(strings.Fields(title+"   "+details), " "))
	status.show(s.source, s.monitor.bounds, title, details)
}

// run projects until the user or the window ends it. A positive limit in
// milliseconds serves diagnostics.
func (s *session) run(limit float64) (outcome, error) {
	thread, _, _ := currentThread.Call()
	threadPriority.Call(thread, 2)
	beginPeriod.Call(1)
	defer endPeriod.Call(1)
	defer threadPriority.Call(thread, 0)
	begin, seen := ticks(), ticks()
	for s.source.exists() {
		waitInput(50, s.capture.arrival.ready)
		for _, c := range pressed() {
			switch c {
			case commandQuit:
				return quit, nil
			case commandToggle:
				return stopped, nil
			}
			if s.change(c, s.source) {
				if err := s.build(); err != nil {
					return stopped, err
				}
			}
			s.announce = c != commandRecord
			s.report()
		}
		if s.source.minimized() || (!s.behind && foreground() != s.source) {
			return stopped, nil
		}
		if limit > 0 && milliseconds(ticks()-begin) > limit {
			return stopped, nil
		}
		if monitorOf(s.source).handle != s.monitor.handle || s.source.client() != s.client {
			return restart, nil
		}
		if milliseconds(ticks()-seen) > 5000 {
			return stopped, errors.New("The window stopped sending images.")
		}
		// Waiting images only add delay. Take the newest one when they are gone.
		allowed := 0
		if s.creates() {
			allowed = 1
		}
		if s.overlay.backlog() > allowed {
			if !s.overlay.drain(allowed, 100) {
				continue
			}
			// Windows used an image at this refresh. A game that keeps up with the
			// display delivers a newer one within the first half of the next.
			if s.pace.interval < 1.5*s.pace.refresh {
				waitFor(s.capture.arrival.ready, uint32(s.pace.refresh*.75))
			}
		}
		f := s.capture.next()
		if f == nil {
			continue
		}
		seen = ticks()
		if f.size != s.capture.size {
			f.release()
			return restart, nil
		}
		err := s.step(f)
		f.release()
		if err != nil {
			return stopped, err
		}
	}
	return stopped, nil
}

// creates reports whether created images are due between the captured ones.
func (s *session) creates() bool { return s.pipeline.generates() && s.pace.room }

// step processes and presents one captured image.
func (s *session) step(f *frame) (err error) {
	acquired, arrived := ticks(), s.capture.arrival.at.Load()
	elapsed := float64(f.time-s.last) / 10000
	reset := s.last == 0 || elapsed <= 0 || elapsed > 100
	if reset {
		elapsed = 1000. / 60
	}
	s.last = f.time
	s.pace.update(elapsed/float64(1+f.skipped), reset)
	p, count := s.pipeline, s.count
	s.count++
	var spent timings
	made, hold, waiting := false, s.pace.hold(), s.overlay.backlog()
	err = attempt(func() {
		slot, previous := p.advance()
		spent = previous
		p.take(slot, f.image(), s.crop)
		create := s.creates()
		made, err = p.process(slot, request{elapsed: float32(max(1, elapsed)), sharpness: float32(s.strength) * .25,
			reset: reset, generate: create, show: create && !s.reserve.skip(waiting), hold: hold}, s.overlay)
		check(err)
	})
	if err != nil {
		return err
	}
	if made {
		s.created++
	}
	if len(p.notes) > 0 {
		s.report()
		s.announce = true
	}
	if count == 0 {
		s.overlay.show(s.behind)
	}
	if s.recorder.active() {
		s.row(f, count, made, hold, waiting, arrived, acquired, spent)
	}
	if s.announce && !s.behind {
		s.greet()
	}
	s.announce = false
	return nil
}

func (s *session) row(f *frame, count int, made bool, hold uint32, waiting int, arrived, acquired int64, spent timings) {
	r := &s.recorder
	if count > 0 {
		r.line(`{"k":"g","id":%d,"motion":%.4f,"upscale":%.4f,"make":%.4f,"scale":%.4f}`,
			count-1, spent[spanMotion], spent[spanUpscale], spent[spanGenerate], spent[spanEnlarge])
	}
	// The statistics describe the newest image on screen, usually an older one.
	on, when := s.overlay.statistics(), 0.
	if on.present > 0 {
		when = r.at(on.time)
	}
	r.line(`{"k":"f","id":%d,"t":%.3f,"arr":%.3f,"cap":%.3f,"skip":%d,"cpu":%.3f,"made":%t,"hold":%d,"wait":%d,`+
		`"pc":%d,"sc":%d,"st":%.3f,"behind":%d}`,
		count, r.at(acquired), r.at(arrived), float64(f.time)/10000-r.origin, f.skipped, milliseconds(ticks()-acquired),
		made, hold, waiting, s.overlay.last(), on.present, when, on.behind)
}

// project enlarges a window until the user stops it, leaves it or quits.
func (a *app) project(source hwnd) (end bool) {
	for {
		s, err := a.open(source, rect{}, false)
		if err != nil {
			fmt.Println(err)
			return false
		}
		result, err := s.run(0)
		s.close()
		if err != nil {
			fmt.Println(err)
			a.release() // start over with a fresh device
			return false
		}
		if result != restart {
			return result == quit
		}
		time.Sleep(200 * time.Millisecond)
		if !source.exists() || foreground() != source {
			return false
		}
	}
}

// take copies the visible part of a captured image into a slot. The GPU runs
// the copy before the work that follows, so the processor never waits for it.
func (p *pipeline) take(s *slot, image *object, crop box) {
	g := p.g
	g.context11.call(d3d11CopySubresourceRegion, uintptr(unsafe.Pointer(s.input11)), 0, 0, 0, 0,
		uintptr(unsafe.Pointer(image)), 0, uintptr(unsafe.Pointer(&crop)))
	g.tick++
	must("Signal", g.context4.call(d3d11Signal, uintptr(unsafe.Pointer(g.fence11)), uintptr(g.tick)))
	g.context11.call(d3d11Flush)
	must("Wait", g.queue.call(queueWait, uintptr(unsafe.Pointer(g.fence)), uintptr(g.tick)))
}
