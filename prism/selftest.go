package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"unsafe"
)

// The self-test uses its own small windows and generated images. It never
// touches a game.

const fixtureClass = "PrismFixture"

var createBrush = gdi32.NewProc("CreateSolidBrush")

// newFixture opens a plain window behind every other one.
func newFixture(width, height int32) hwnd {
	brush, _, _ := createBrush.Call(rgb(48, 180, 224))
	newClass(fixtureClass, defaultProcedure.Addr(), brush)
	window := newWindow(fixtureClass, 0, rect{0, 0, width, height}, 0)
	setWindowPos.Call(uintptr(window), windowBottom, 0, 0, 0, 0, placeQuietly|placeVisible)
	updateWindow.Call(uintptr(window))
	return window
}

// inspection is one step of the self-test.
type inspection struct {
	name string
	run  func() (string, error)
}

// inspected is its result for the program in control.
type inspected struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Note   string `json:"note"`
}

// selfTest checks capture, scaling, motion and presentation on this computer,
// and AMD's features when wanted.
func (a *app) selfTest(withAMD bool) error {
	g, err := a.device()
	if err != nil {
		return err
	}
	a.print("%s   %s\n", g.name, g.driver)
	steps := []inspection{
		{"window to screen", a.testProjection},
		{"borders and sharpness", func() (string, error) { return testScaling(g) }},
		{"frame generation", func() (string, error) { return testGeneration(g, a.api, framesPrism, mostImages) }},
	}
	if withAMD {
		if a.missing != nil {
			return a.missing
		}
		upscalings := a.upscalings()[1:]
		if len(upscalings) > 0 {
			steps = append(steps, inspection{"motion for AMD", func() (string, error) { return testVectors(g, a.api, upscalings[0].Name) }})
		}
		for _, c := range upscalings {
			steps = append(steps, inspection{c.Label, func() (string, error) { return testUpscaler(g, a.api, c.Name) }})
		}
		if c := find(a.generators(), framesAMD); c != nil {
			steps = append(steps, inspection{c.Label + " frames", func() (string, error) { return testGeneration(g, a.api, framesAMD, 2) }})
		}
	}
	failed := 0
	for _, step := range steps {
		if a.inbox.interrupted() {
			return errors.New("The checks were interrupted.")
		}
		note, err := step.run()
		if messages := g.messages(); err == nil && len(messages) > 0 {
			err = errors.New(messages[0])
		}
		result := "passed"
		if err != nil {
			failed++
			result, note = "FAILED", err.Error()
		}
		a.say("check", inspected{step.name, err == nil, note}, fmt.Sprintf("%s  %-22s %s", result, step.name, note))
	}
	if failed > 0 {
		return fmt.Errorf("%d checks failed", failed)
	}
	return nil
}

// testProjection captures a window, presents it and captures the result again
// to see what Windows received.
func (a *app) testProjection() (note string, err error) {
	source := newFixture(160, 96)
	defer source.destroy()
	apart := &app{settings: standard, gpu: a.gpu, outlet: newOutlet(io.Discard)}
	defer apart.outlet.close()
	apart.study(source)
	s, err := apart.open(rect{0, 0, 320, 192})
	if err != nil {
		return "", err
	}
	defer s.close()
	if err = s.run(400); err != nil {
		return "", err
	}
	if s.count == 0 {
		return "", errors.New("no image was captured")
	}
	again, err := newCapture(a.gpu, s.overlay.window)
	if err != nil {
		return "", err
	}
	defer again.close()
	for begin := ticks(); milliseconds(ticks()-begin) < 2000; {
		waitInput(50, again.arrival.ready)
		pressed()
		f := again.next()
		if f == nil {
			continue
		}
		pixels := s.gpu.read11(f.image())
		f.release()
		center := pixels.at(int(pixels.width)/2, int(pixels.height)/2)
		if near(center, [3]byte{224, 180, 48}, 24) {
			return fmt.Sprintf("%d images", s.count), nil
		}
		err = fmt.Errorf("the screen shows %v", center)
	}
	return "", err
}

func near(a, b [3]byte, tolerance int) bool {
	for i := range a {
		if d := int(a[i]) - int(b[i]); d > tolerance || d < -tolerance {
			return false
		}
	}
	return true
}

// bitmap holds tightly packed pixels of four bytes.
type bitmap struct {
	width, height uint32
	data          []byte
}

func (b bitmap) at(x, y int) [3]byte { return [3]byte(b.data[(y*int(b.width)+x)*4:]) }

// read11 downloads a D3D11 texture.
func (g *gpu) read11(source *object) (b bitmap) {
	const getDesc, copyResource, mapMethod, unmap, staging, readable = 10, 47, 14, 15, 3, 0x20000
	var desc texture11Desc
	source.call(getDesc, uintptr(unsafe.Pointer(&desc)))
	desc.usage, desc.bind, desc.access, desc.misc = staging, 0, readable, 0
	var copied *object
	must("CreateTexture2D", g.device11.call(d3d11CreateTexture2D, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&copied))))
	defer copied.release()
	g.context11.call(copyResource, uintptr(unsafe.Pointer(copied)), uintptr(unsafe.Pointer(source)))
	var mapped struct {
		data       *byte
		row, depth uint32
	}
	must("Map", g.context11.call(mapMethod, uintptr(unsafe.Pointer(copied)), 0, 1, 0, uintptr(unsafe.Pointer(&mapped))))
	defer g.context11.call(unmap, uintptr(unsafe.Pointer(copied)), 0)
	b = bitmap{width: desc.width, height: desc.height}
	for y := range desc.height {
		b.data = append(b.data, unsafe.Slice((*byte)(unsafe.Add(unsafe.Pointer(mapped.data), y*mapped.row)), desc.width*4)...)
	}
	return b
}

// rig drives a pipeline with generated images instead of a window.
type rig struct {
	scope
	g         *gpu
	p         *pipeline
	out       *offscreen
	allocator *object
}

func newRig(g *gpu, api *amd, size params, canvas [2]uint32, want features) (*rig, error) {
	p, err := newPipeline(g, api, size, formatBGRA8, want)
	if err != nil {
		return nil, err
	}
	r := &rig{g: g, p: p}
	defer g.lend(&r.scope)()
	r.out, r.allocator = newOffscreen(g, canvas[0], canvas[1], mostImages), g.allocator()
	return r, nil
}

func (r *rig) close() {
	r.g.idle()
	r.scope.close()
	r.p.close()
}

// feed processes one image. Reset marks a break in time.
func (r *rig) feed(pixels []byte, sharpness float32, reset bool, spread plan) (created int) {
	s, _ := r.p.advance()
	r.g.upload(r.allocator, s.input, pixels)
	created, err := r.p.process(s, request{elapsed: 1000. / 60, sharpness: sharpness, reset: reset, generate: true, plan: spread}, r.out)
	check(err)
	r.g.idle()
	if len(r.p.notes) > 0 {
		check(errors.New(r.p.notes[0]))
	}
	return created
}

// pattern is gray noise with a plain margin, moved left by offset pixels.
func pattern(width, height, offset int) []byte {
	pixels := make([]byte, width*height*4)
	for y := range height {
		for x := range width {
			shade := byte(32)
			if x > 10 && x < width-10 && y > 10 && y < height-10 {
				shade += byte(noise(x+offset, y) * 190)
			}
			p := pixels[(y*width+x)*4:]
			p[0], p[1], p[2], p[3] = shade, shade, shade, 255
		}
	}
	return pixels
}

// testScaling checks odd letterboxes, cropping and sharpening.
func testScaling(g *gpu) (note string, err error) {
	const w, h, W, H = 160, 96, 320, 195
	r, err := newRig(g, nil, fit(w, h, W, H), [2]uint32{W, H}, features{})
	if err != nil {
		return "", err
	}
	defer r.close()
	err = attempt(func() {
		plain := func(sharpness float32) bitmap {
			r.feed(pattern(w, h, 0), sharpness, false, plan{1, 1})
			return bitmap{W, H, g.download(r.allocator, r.out.shown(0))}
		}
		first := plain(0)
		for x := range W {
			for _, y := range []int{0, H - 2, H - 1} {
				if first.at(x, y) != [3]byte{} {
					check(fmt.Errorf("the border at %d, %d is %v", x, y, first.at(x, y)))
				}
			}
		}
		for y := 1; y < H-2; y++ {
			for _, x := range []int{0, W - 1} {
				if !near(first.at(x, y), [3]byte{32, 32, 32}, 1) {
					check(fmt.Errorf("the edge at %d, %d is %v", x, y, first.at(x, y)))
				}
			}
		}
		sharp, changed := plain(.75), 0
		for i := 0; i < len(sharp.data); i += 4 {
			if sharp.data[i] != first.data[i] {
				changed++
			}
		}
		if changed < 1000 {
			check(fmt.Errorf("sharpening changed %d pixels", changed))
		}
		note = fmt.Sprintf("%d pixels sharpened", changed)
	})
	return note, err
}

// half decodes a 16-bit float.
func half(b []byte) float64 {
	h := binary.LittleEndian.Uint16(b)
	exponent, fraction := int(h>>10&31), float64(h&1023)
	v := math.Ldexp(1+fraction/1024, exponent-15)
	if exponent == 0 {
		v = math.Ldexp(fraction, -24)
	}
	if h>>15 != 0 {
		v = -v
	}
	return v
}

// testVectors checks direction, precision and resets of the motion AMD gets.
func testVectors(g *gpu, api *amd, upscaling string) (note string, err error) {
	const w, h, shift = 320, 192, 4
	r, err := newRig(g, api, fit(w, h, w, h), [2]uint32{w, h}, features{upscaling: upscaling})
	if err != nil {
		return "", err
	}
	defer r.close()
	aligned := func(x, y float64) (share float64) {
		data := g.download(r.allocator, r.p.velocity)
		for j := 24; j < h-24; j++ {
			for i := 24; i < w-24; i++ {
				at := data[(j*w+i)*4:]
				if math.Abs(half(at)-x) < .3 && math.Abs(half(at[2:])-y) < .3 {
					share++
				}
			}
		}
		return share / ((w - 48) * (h - 48))
	}
	err = attempt(func() {
		r.feed(pattern(w, h, 0), 0, false, plan{1, 1})
		if rest := aligned(0, 0); rest < 1 {
			check(fmt.Errorf("the first image already moves (%.0f%%)", 100-rest*100))
		}
		r.feed(pattern(w, h, shift), 0, false, plan{1, 1})
		moved := aligned(shift, 0)
		if moved < .9 {
			check(fmt.Errorf("only %.0f%% of the vectors point back by %d pixels", moved*100, shift))
		}
		r.feed(pattern(w, h, 0), 0, true, plan{1, 1})
		if rest := aligned(0, 0); rest < 1 {
			check(errors.New("motion survives a reset"))
		}
		note = fmt.Sprintf("%.0f%% of vectors exact", moved*100)
	})
	return note, err
}

// testUpscaler checks that a version of FSR reproduces a resting image.
func testUpscaler(g *gpu, api *amd, upscaling string) (note string, err error) {
	const w, h, W, H = 640, 400, 960, 600
	r, err := newRig(g, api, fit(w, h, W, H), [2]uint32{W, H}, features{upscaling: upscaling})
	if err != nil {
		return "", err
	}
	defer r.close()
	err = attempt(func() {
		still := shot{}
		for range 6 {
			r.feed(still.draw(w, h, 0), 0, false, plan{1, 1})
		}
		score := fidelity(g.download(r.allocator, r.out.shown(0)), enlarged(still.draw(w, h, 0), w, h, W, H))
		if score < 25 {
			check(fmt.Errorf("the image differs from its source (%.1f dB)", score))
		}
		note = fmt.Sprintf("%.1f dB against plain scaling", score)
	})
	return note, err
}

// enlarged repeats the nearest pixel, which is enough for a rough comparison.
func enlarged(pixels []byte, w, h, W, H int) []byte {
	result := make([]byte, 0, W*H*4)
	for y := range H {
		for x := range W {
			at := (y*h/H*w + x*w/W) * 4
			result = append(result, pixels[at:at+4]...)
		}
	}
	return result
}

// testGeneration checks created images against the real ones in between and
// names the worst of each shot.
func testGeneration(g *gpu, api *amd, frames string, images int) (note string, err error) {
	const w, h = 960, 600
	for _, s := range shots {
		rated, err := quality(g, api, s, w, h, frames, images)
		if err != nil {
			return "", err
		}
		worst := math.Inf(1)
		for _, r := range rated {
			if r.score < r.plain+2 {
				return "", fmt.Errorf("%s at %.2f: %.1f dB, no better than mixing both images (%.1f dB)", s.name, r.moment, r.score, r.plain)
			}
			worst = min(worst, r.score)
		}
		note += fmt.Sprintf("%s %.0f dB   ", s.name, worst)
	}
	return note, nil
}
