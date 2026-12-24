package main

import (
	"errors"
	"fmt"
	"time"
	"unsafe"
)

var (
	beginPeriod    = system("winmm.dll").NewProc("timeBeginPeriod")
	endPeriod      = system("winmm.dll").NewProc("timeEndPeriod")
	currentThread  = kernel32.NewProc("GetCurrentThread")
	threadPriority = kernel32.NewProc("SetThreadPriority")
)

// app owns what survives between two projections.
type app struct {
	settings
	runtime  string // directory with AMD's files
	gpu      *gpu
	api      *amd
	missing  error // why AMD's features are unavailable
	recorder recorder

	native, adaptive bool
	chosen           hwnd // the window to project, once there is one
	behind           bool // diagnostics keep the overlay behind other windows
	focus            func() hwnd
	announce         bool // a projection still has to show what it does
	failed           int64
	quitting         bool

	inbox     inbox
	outlet    *outlet // to a program in control
	condition condition
	done      chan struct{} // closed when Prism has cleaned up
}

// newApp prepares this thread to take orders.
func newApp() *app {
	pressed() // from now on, Windows keeps messages for it
	return &app{settings: standard, inbox: inbox{thread: currentThreadID()}, done: make(chan struct{})}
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
	a.settings = a.fitting(a.settings)
	return g, nil
}

func (a *app) release() {
	if a.gpu != nil {
		a.gpu.idle()
		a.gpu.close()
		a.gpu = nil
	}
}

// record starts or stops a recording of a window, by default the projected or
// the focused one.
func (a *app) record(window hwnd) error {
	state := "Recording stopped"
	if a.recorder.active() {
		path := a.recorder.path
		a.recorder.stop()
		a.say("recording", recording{false, path}, state)
	} else {
		if window == 0 {
			window = a.chosen
		}
		if window == 0 {
			window = a.focused()
		}
		if a.own(window) {
			return errors.New("Focus a game window first.")
		}
		if err := a.startRecording(window, automaticRecording()); err != nil {
			return err
		}
		state = "Recording"
	}
	if window := a.focused(); !a.behind {
		status.show(window, monitorOf(window).bounds, "Prism    /    "+state, "Ctrl + Alt + F8 to toggle")
	}
	return nil
}

type recording struct {
	Active bool   `json:"active"`
	File   string `json:"file"`
}

func (a *app) startRecording(window hwnd, path string) error {
	if err := a.recorder.start(window, path, a.gpu); err != nil {
		return fmt.Errorf("recording unavailable: %w", err)
	}
	a.say("recording", recording{true, path}, "Recording to "+path)
	if a.recorder.trace == nil {
		a.note("Game frame times unavailable. Add this account to Performance Log Users.")
	}
	return nil
}

// session projects one window until something about it changes.
type session struct {
	*app
	source   hwnd
	client   rect
	crop     box // the client area inside the captured image
	monitor  monitor
	refresh  uint32
	capture  *capture
	overlay  *overlay
	pipeline *pipeline
	pace     pace
	budget   frameBudget
	native   bool
	meter    meter
	hidden   bool  // no image arrived for a while
	last     int64 // time of the previous captured image
	count    int
	created  int
}

// open prepares a projection of the chosen window onto bounds, or onto its
// whole monitor.
func (a *app) open(bounds rect) (s *session, err error) {
	g, err := a.device()
	if err != nil {
		return nil, err
	}
	source := a.chosen
	s = &session{app: a, source: source, client: source.client(), monitor: monitorOf(source), hidden: true}
	if a.native && !a.behind {
		s.native = true
		bounds = source.screenClient()
		if bounds.width() <= 0 || bounds.height() <= 0 {
			return nil, errors.New("Window has no visible client area.")
		}
	} else if bounds.width() == 0 {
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
	if s.overlay, err = newOverlay(g, bounds, !a.behind, mostImages); err != nil {
		return s, err
	}
	mode, _ := s.monitor.modes()
	s.refresh = max(mode.refresh, 30)
	s.pace.refresh = 1000 / float64(s.refresh)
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
	s.pipeline, err = newPipeline(s.gpu, s.api, size, formatBGRA8, features{s.Upscaling, s.Frames})
	if err != nil {
		return err
	}
	s.last = 0
	for _, note := range s.pipeline.notes {
		s.note(note)
	}
	s.pipeline.notes = nil
	s.log()
	s.report()
	return nil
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
	// Direct3D 11 frees its textures only once it has something else to do.
	s.gpu.context11.call(d3d11Flush)
	s.recorder.line(`{"k":"off","t":%.3f}`, s.recorder.at(ticks()))
}

// log tells a running recording what the pipeline does.
func (s *session) log() {
	p := s.pipeline
	s.recorder.line(`{"k":"on","t":%.3f,"mode":%q,"frames":%q,"w":%d,"h":%d,"ow":%d,"oh":%d,"sharp":%d}`,
		s.recorder.at(ticks()), p.upscaling(), p.generation(), p.params.size[0], p.params.size[1],
		p.params.target[0], p.params.target[1], s.Sharpness)
}

// report tells people and programs what the pipeline does.
func (s *session) report() {
	p := s.pipeline
	details := fmt.Sprintf("%d x %d", p.params.size[0], p.params.size[1])
	if p.params.size == p.params.target {
		details += ", native size"
	} else {
		details += fmt.Sprintf(" to %d x %d", p.params.target[0], p.params.target[1])
	}
	s.tell(condition{State: "projecting", Window: s.source, Size: p.params.size, Target: p.params.target,
		Refresh: s.refresh, Upscaling: p.upscaling(), Frames: p.generation(), Sharpness: s.Sharpness},
		fmt.Sprintf("%s | frame generation %s | sharpness %d%% | %s", p.upscaling(), p.generation(), s.Sharpness, details))
}

// greet shows the active processing above the game. Exclusive fullscreen
// lowers the display's own resolution, so nothing is left to enlarge.
func (s *session) greet() {
	p := s.pipeline
	title := fmt.Sprintf("Prism    /    %s    /    %d %%", p.upscaling(), s.Sharpness)
	details := fmt.Sprintf("%d × %d", p.params.size[0], p.params.size[1])
	if p.params.size == p.params.target {
		details += "    ·    Native size"
	} else {
		details += fmt.Sprintf("   →   %d × %d", p.params.target[0], p.params.target[1])
	}
	if p.generated != nil {
		details += "    ·    FG " + p.generation()
	}
	mode, saved := s.monitor.modes()
	if saved.width > mode.width && p.params.size == p.params.target {
		details = fmt.Sprintf("Fullscreen lowered the display to %d × %d. Use Windowed.", mode.width, mode.height)
		s.note(fmt.Sprintf("The game changed the display from %d x %d to %d x %d. Choose Windowed in its settings.",
			saved.width, saved.height, mode.width, mode.height))
	}
	status.show(s.source, s.monitor.bounds, title, details)
}

// run projects until an order, the focus or a change of the window ends it.
// The chosen window tells what comes next. A positive limit in milliseconds
// serves diagnostics.
func (s *session) run(limit float64) error {
	thread, _, _ := currentThread.Call()
	threadPriority.Call(thread, 2)
	beginPeriod.Call(1)
	defer endPeriod.Call(1)
	defer threadPriority.Call(thread, 0)
	begin, seen := ticks(), ticks()
	s.meter.begin = begin
	for s.source.exists() {
		waitInput(50, s.capture.arrival.ready)
		rebuild := false
		for _, o := range s.pending() {
			wasRecording := s.recorder.active()
			rebuild = s.obey(o) || rebuild
			if !wasRecording && s.recorder.active() && s.recorder.target == s.source {
				s.log()
			}
		}
		if s.chosen != s.source || !s.reachable() || (!s.behind && s.native != s.app.native) {
			return nil
		}
		if rebuild {
			if err := s.build(); err != nil {
				return err
			}
		}
		if s.announce && !s.hidden {
			s.report()
			if !s.behind {
				s.greet()
			}
			s.announce = false
		}
		now := ticks()
		if limit > 0 && milliseconds(now-begin) > limit {
			return nil
		}
		if monitorOf(s.source) != s.monitor || s.source.client() != s.client {
			s.announce = true
			return nil
		}
		if s.native {
			if err := s.align(); err != nil {
				return err
			}
		}
		if milliseconds(now-s.meter.begin) >= 1000 {
			mode, _ := s.monitor.modes()
			if max(mode.refresh, 30) != s.refresh {
				s.announce = true
				return nil // on battery, laptops may lower the refresh rate
			}
			s.say("stats", s.meter.read(now, s.refresh), "")
		}
		// A game that loads for long stops drawing. Show its real window then.
		if milliseconds(now-seen) > 5000 && !s.hidden {
			if s.gpu.lost() {
				return errors.New("The graphics driver restarted.")
			}
			s.overlay.hide()
			s.hidden = true
		}
		// Waiting images only add delay. Take the newest one when they are gone.
		allowed := s.pace.reserve()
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
			return nil
		}
		err := s.step(f)
		f.release()
		if err != nil {
			return err
		}
	}
	return nil
}

// step processes and presents one captured image.
func (s *session) step(f *frame) (err error) {
	acquired, arrived := ticks(), s.capture.arrival.at.Load()
	elapsed := float64(f.time-s.last) / 10000
	reset := s.last == 0 || elapsed <= 0 || elapsed > 100
	if reset {
		elapsed = 1000. / 60
	}
	s.last = f.time
	p, count, waiting := s.pipeline, s.count, s.overlay.backlog()
	s.count++
	s.pace.limit = p.most(s.Images)
	if s.adaptive {
		s.pace.limit = s.budget.cap(0, s.pace.limit, reset)
	}
	s.pace.update(elapsed/float64(1+f.skipped), reset)
	plan := s.pace.plan(elapsed, waiting)
	var spent timings
	created := 0
	err = attempt(func() {
		slot, previous := p.advance()
		spent = previous
		p.take(slot, f.image(), s.crop)
		created, err = p.process(slot, request{elapsed: float32(max(1, elapsed)), sharpness: float32(s.Sharpness) / 100,
			reset: reset, generate: s.pace.room, plan: plan}, s.overlay)
		check(err)
	})
	if err != nil {
		return err
	}
	s.created += created
	if s.adaptive {
		s.budget.sample(spent.total(), s.pace.interval, f.skipped > 0)
	}
	if s.hidden {
		s.overlay.show(s.behind)
		s.hidden = false
	}
	if s.outlet != nil {
		s.meter.add(f, created, spent, s.overlay, s.pace.refresh)
	}
	if s.recorder.active() {
		s.row(f, count, created, plan, waiting, arrived, acquired, spent)
	}
	if p.failed != nil {
		// Something in AMD's part broke. Prism's own replaces it until the user
		// chooses again, so the saved settings stay.
		s.note(p.failed.Error())
		s.Upscaling = spatial
		if s.Frames == framesAMD {
			s.Frames = framesPrism
		}
		s.changed(order{local: true})
		return s.build()
	}
	return nil
}

func (s *session) row(f *frame, count, created int, plan plan, waiting int, arrived, acquired int64, spent timings) {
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
	r.line(`{"k":"f","id":%d,"t":%.3f,"arr":%.3f,"cap":%.3f,"skip":%d,"cpu":%.3f,"made":%d,"span":%d,"wait":%d,`+
		`"pc":%d,"sc":%d,"st":%.3f,"behind":%d}`,
		count, r.at(acquired), r.at(arrived), float64(f.time)/10000-r.origin, f.skipped, milliseconds(ticks()-acquired),
		created, plan.refreshes, waiting, s.overlay.last(), on.present, when, on.behind)
}

// project enlarges the chosen window until something about it changes.
func (a *app) project() {
	s, err := a.open(rect{})
	if err != nil {
		a.chosen = 0
	} else {
		if err = s.run(0); err != nil {
			// Start over with a fresh device, but give up when that does not last.
			if a.failed != 0 && milliseconds(ticks()-a.failed) < 10000 {
				a.chosen = 0
			}
			a.failed = ticks()
		}
		s.close()
	}
	if err != nil {
		a.note(err.Error())
		a.release()
	}
	if a.chosen.exists() && a.reachable() {
		time.Sleep(200 * time.Millisecond) // a resize goes on for a while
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
