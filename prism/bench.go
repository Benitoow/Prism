package main

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"sync"
	"unsafe"
)

// offscreen stands in for the display in tests and measurements.
type offscreen struct {
	images  []*texture
	handles []uintptr
	count   int // presented so far
}

func newOffscreen(g *gpu, width, height uint32, images int) *offscreen {
	o := &offscreen{}
	for range images {
		image := g.texture(formatRGBA8, width, height, flagRender, stateCommon)
		o.images, o.handles = append(o.images, image), append(o.handles, g.renderTarget(image))
	}
	return o
}

func (o *offscreen) target() (*texture, uintptr) {
	i := o.count % len(o.images)
	return o.images[i], o.handles[i]
}
func (o *offscreen) present(uint32) { o.count++ }

// shown returns a presented image. Zero is the newest one.
func (o *offscreen) shown(age int) *texture { return o.images[(o.count-1-age)%len(o.images)] }

func location(resource *object, format, width, height uint32) textureLocation {
	const placed, alignment = 1, 256
	pitch := (width*pixelSize(format) + alignment - 1) &^ (alignment - 1)
	return textureLocation{resource: resource, kind: placed, format: format, width: width, height: height, depth: 1, rowLength: pitch}
}

func pixelSize(format uint32) uint32 {
	switch format {
	case formatRGBA16F:
		return 8
	case formatR16F:
		return 2
	}
	return 4
}

// upload fills a texture outside the timed work.
func (g *gpu) upload(allocator *object, t *texture, pixels []byte) {
	place := location(nil, t.format, t.width, t.height)
	buffer, data := g.buffer(2, uint64(place.rowLength*t.height))
	place.resource = buffer
	row := t.width * pixelSize(t.format)
	for y := range t.height {
		copy(data[y*place.rowLength:], pixels[y*row:(y+1)*row])
	}
	g.begin(allocator)
	g.transition(stateCopyDest, t)
	target := textureLocation{resource: t.resource}
	g.list.call(listCopyTexture, uintptr(unsafe.Pointer(&target)), 0, 0, 0, uintptr(unsafe.Pointer(&place)), 0)
	g.transition(stateCommon, t)
	g.submit()
	g.wait(g.signal())
	must("Reset", allocator.call(allocatorReset))
}

// download returns tightly packed pixels.
func (g *gpu) download(allocator *object, t *texture) []byte {
	place := location(nil, t.format, t.width, t.height)
	buffer, data := g.buffer(3, uint64(place.rowLength*t.height))
	place.resource = buffer
	before := t.state
	g.begin(allocator)
	g.transition(stateCopySource, t)
	source := textureLocation{resource: t.resource}
	g.list.call(listCopyTexture, uintptr(unsafe.Pointer(&place)), 0, 0, 0, uintptr(unsafe.Pointer(&source)), 0)
	g.transition(before, t)
	g.submit()
	g.wait(g.signal())
	must("Reset", allocator.call(allocatorReset))
	row := t.width * pixelSize(t.format)
	pixels := make([]byte, 0, row*t.height)
	for y := range t.height {
		pixels = append(pixels, data[y*place.rowLength:y*place.rowLength+row]...)
	}
	return pixels
}

// shot describes movement per captured frame, so any moment has a known image.
type shot struct {
	name   string
	pan    [2]float64 // scenery, in pixels
	object [2]float64 // a box in front of it, in pixels
	zoom   float64    // relative size change
	sky    bool       // the upper half is even, with thin poles in front
	smooth bool       // antialiased, like most games
}

var shots = []shot{
	{name: "camera pan", pan: [2]float64{24, 8}, object: [2]float64{24, 8}},
	{name: "fast turn", pan: [2]float64{88, -12}, object: [2]float64{88, -12}},
	{name: "moving object", pan: [2]float64{4, 0}, object: [2]float64{-36, 12}},
	{name: "driving forward", zoom: .02, object: [2]float64{2, 0}},
	{name: "poles and sky", pan: [2]float64{44, 0}, object: [2]float64{44, 0}, sky: true},
}

func noise(x, y int) float64 {
	n := uint32(x)*1664525 + uint32(y)*1013904223
	n = (n ^ n>>16) * 2246822519
	return float64((n^n>>13)&0xffff) / 0xffff
}

func smoothNoise(x, y, cell float64) float64 {
	x, y = x/cell+4096, y/cell+4096
	cx, cy := int(x), int(y)
	fx, fy := x-float64(cx), y-float64(cy)
	fx, fy = fx*fx*(3-2*fx), fy*fy*(3-2*fy)
	top := noise(cx, cy)*(1-fx) + noise(cx+1, cy)*fx
	bottom := noise(cx, cy+1)*(1-fx) + noise(cx+1, cy+1)*fx
	return top*(1-fy) + bottom*fy
}

// letters draws rows of small random shapes, about as dense as text.
func letters(x, y int) bool {
	const stroke = 2
	column, line := x/(6*stroke), y/(9*stroke)
	i, j := x/stroke%6, y/stroke%9
	return i < 4 && j < 6 && noise(column, line) > .15 && noise(column*4+i, line*6+j+500) > .5
}

// draw renders the shot in BGRA. Scenery and a box move behind resting marks,
// like a game behind the text of its interface, with and without a panel.
func (s shot) draw(width, height int, time float64) []byte {
	pixels := make([]byte, width*height*4)
	w, h := float64(width), float64(height)
	size := h / 4
	left, top := w*.55+s.object[0]*time, h*.4+s.object[1]*time
	scale := math.Pow(1+s.zoom, -time)
	scene := func(x, y float64) [3]float64 {
		if x >= left && x < left+size && y >= top && y < top+size {
			shade := .3 + .7*smoothNoise(x-left, y-top, 6)
			return [3]float64{.2 * shade, .35 * shade, .95 * shade}
		}
		u := (x-w/2)*scale + w/2 - s.pan[0]*time
		v := (y-h/2)*scale + h/2 - s.pan[1]*time
		if s.sky && v < h*.55 {
			const distance = 230
			cell := int(math.Floor(u / distance))
			if at := u - distance*(float64(cell)+.6*noise(cell, 1)); at >= 0 && at < 3+12*noise(cell, 2) {
				return [3]float64{.12, .13, .15}
			}
			return [3]float64{.85 - v/h*.2, .62 - v/h*.1, .45}
		}
		base := .45*smoothNoise(u, v, 128) + .3*smoothNoise(u, v, 32) + .15*smoothNoise(u, v, 8) + .1*smoothNoise(u, v, 2)
		c := [3]float64{.2 + .7*smoothNoise(v, u, 64), .25 + .6*smoothNoise(u, v, 64), base}
		if (int(math.Floor(u/64))+int(math.Floor(v/64)))%5 == 0 { // hard edges, like buildings
			c = [3]float64{c[0] * .45, c[1] * .45, c[2] * .45}
		}
		return c
	}
	row := func(j int) {
		for i := range width {
			x, y := float64(i), float64(j)
			c := scene(x, y)
			if s.smooth {
				c = [3]float64{}
				for k := range 16 { // sixteen samples per pixel
					part := scene(x+float64(k%4)/4-.375, y+float64(k/4)/4-.375)
					for l := range c {
						c[l] += part[l] / 16
					}
				}
			}
			panel := y > h*.8 && y < h*.95
			if x > w/32 && x < w/5 && (panel || y > h*.1 && y < h*.2) {
				if panel {
					c = [3]float64{.12, .09, .08}
				}
				if letters(i, j) {
					c = [3]float64{.95, .95, .95}
				}
			}
			for k := range c {
				pixels[(j*width+i)*4+k] = byte(c[k]*255 + .5)
			}
			pixels[(j*width+i)*4+3] = 255
		}
	}
	var group sync.WaitGroup
	workers := runtime.NumCPU() / 2
	for worker := range workers {
		group.Go(func() {
			for j := worker; j < height; j += workers {
				row(j)
			}
		})
	}
	group.Wait()
	return pixels
}

// fidelity is the peak signal-to-noise ratio of an RGBA image against the BGRA
// truth in decibels. More is better. Above 35 is hard to tell apart in motion.
func fidelity(rgba, bgra []byte) float64 {
	var sum float64
	for i := 0; i < len(rgba); i += 4 {
		for c := range 3 {
			d := float64(rgba[i+c]) - float64(bgra[i+2-c])
			sum += d * d
		}
	}
	if sum == 0 {
		return math.Inf(1)
	}
	return 10 * math.Log10(255*255/(sum/float64(len(rgba)/4*3)))
}

// likeness compares a created image with the real one of the same moment.
type likeness struct {
	moment       float64
	score, plain float64 // in decibels, and for a plain mix of both frames
}

// quality creates images between two frames of a shot and rates each of them.
func quality(g *gpu, api *amd, s shot, width, height int, frames string, images int) (rated []likeness, err error) {
	size := [2]uint32{uint32(width), uint32(height)}
	r, err := newRig(g, api, fit(size[0], size[1], size[0], size[1]), size, features{frames: frames})
	if err != nil {
		return nil, err
	}
	defer r.close()
	err = attempt(func() {
		const count = 5
		spread := plan{images, images}
		var before, after []byte
		for i := range count {
			before, after = after, s.draw(width, height, float64(i))
			r.feed(after, 0, false, spread)
		}
		for i := range images - 1 {
			moment := float64(spread.moment(i))
			truth := s.draw(width, height, count-2+moment)
			mixed := make([]byte, len(truth))
			for i := range mixed {
				from := i - i%4 + [4]int{2, 1, 0, 3}[i%4] // BGRA to RGBA
				mixed[i] = byte(float64(before[from])*(1-moment) + float64(after[from])*moment + .5)
			}
			rated = append(rated, likeness{moment, fidelity(g.download(r.allocator, r.out.shown(images-1-i)), truth), fidelity(mixed, truth)})
		}
	})
	return rated, err
}

// cost is what one captured frame takes on the GPU, in milliseconds.
type cost struct {
	upscaling, generation string
	spans                 timings
	work                  float64 // executed work reported by Windows
	memory                uint64
}

// measure runs a moving scene through the pipeline as fast as it can.
func measure(g *gpu, api *amd, size params, canvas [2]uint32, want features, images []*texture, frames int) (c cost, err error) {
	r, err := newRig(g, api, size, canvas, want)
	if err != nil {
		return c, err
	}
	defer r.close()
	p := r.p
	err = attempt(func() {
		var totals [spans][]float64
		work := newCounters(counterGPU)
		defer work.close()
		begin := ticks()
		for i := range frames {
			s, spent := p.advance()
			if i > 10 {
				for k, v := range spent {
					totals[k] = append(totals[k], v)
				}
			}
			g.begin(r.allocator)
			image := images[[6]int{0, 1, 2, 3, 2, 1}[i%6]]
			g.transition(stateCopyDest, s.input)
			g.transition(stateCopySource, image)
			g.list.call(listCopyResource, uintptr(unsafe.Pointer(s.input.resource)), uintptr(unsafe.Pointer(image.resource)))
			g.transition(stateCommon, s.input, image)
			g.submit()
			_, err := p.process(s, request{elapsed: 1000. / 60, sharpness: .25, generate: true, plan: plan{2, 2}}, r.out)
			check(err)
		}
		g.idle()
		work.collect()
		c.work = work.ownWork() / 100 * milliseconds(ticks()-begin) / float64(frames)
		for i := range c.spans {
			c.spans[i] = median(totals[i])
		}
		c.upscaling, c.generation = p.upscaling(), p.generation()
		if p.generator != nil {
			c.memory = p.generator.memory()
		}
		if len(p.notes) > 0 {
			check(fmt.Errorf("%s", p.notes[0]))
		}
	})
	return c, err
}

// budget is the share of a 60 fps frame Prism may take from the game.
const budget = .2 * 1000 / 60

// result is one measurement for the program in control, in milliseconds of GPU
// time per captured image.
type result struct {
	Size      [2]uint32 `json:"size"`
	Target    [2]uint32 `json:"target"`
	Upscaling string    `json:"upscaling"`
	Frames    string    `json:"frames"`
	Motion    float64   `json:"motion"`
	Upscale   float64   `json:"upscale"`
	Create    float64   `json:"create"`
	Scale     float64   `json:"scale"`
	Total     float64   `json:"total"`
	Fits      bool      `json:"fits"` // within the budget
}

// bench measures every feature on this graphics card and names the best that
// fit. The results feed docs/AMD.md.
func (a *app) bench() error {
	g, err := a.device()
	if err != nil {
		return err
	}
	a.print("%s   %s\n", g.name, g.driver)
	if a.missing != nil {
		a.print("%v\n", a.missing)
	}
	wants := []features{{}, {frames: framesPrism}}
	for _, c := range a.upscalings()[1:] {
		wants = append(wants, features{upscaling: c.Name})
	}
	if find(a.generators(), framesAMD) != nil {
		wants = append(wants, features{frames: framesAMD})
	}
	mode, saved := monitorOf(0).modes()
	native := [4]uint32{max(mode.width, saved.width) * 2 / 3, max(mode.height, saved.height) * 2 / 3,
		max(mode.width, saved.width), max(mode.height, saved.height)}
	sizes := [][4]uint32{{1280, 720, 1920, 1080}, {1706, 960, 2560, 1440}, {2560, 1440, 3840, 2160}}
	if !slices.Contains(sizes, native) {
		sizes = append(sizes, native)
	}
	for _, size := range sizes {
		err := attempt(func() {
			a.print("\n%d x %d to %d x %d, milliseconds of GPU time per captured image\n", size[0], size[1], size[2], size[3])
			a.print("  %-12s %-10s %7s %8s %8s %7s %7s\n", "Upscaling", "Frames", "Motion", "Upscale", "Create", "Scale", "Total")
			var local scope
			defer local.close()
			defer g.idle()
			var images [4]*texture
			func() {
				defer g.lend(&local)()
				setup := g.allocator()
				for i := range images {
					images[i] = g.texture(formatBGRA8, size[0], size[1], 0, stateCommon)
					g.upload(setup, images[i], shots[0].draw(int(size[0]), int(size[1]), float64(i)))
				}
			}()
			best := "Spatial"
			for _, want := range wants {
				if a.inbox.interrupted() {
					return
				}
				c, err := measure(g, a.api, fit(size[0], size[1], size[2], size[3]), [2]uint32{size[2], size[3]}, want, images[:], 100)
				if err != nil {
					a.note(err.Error())
					continue
				}
				total := c.spans.total()
				r := result{[2]uint32{size[0], size[1]}, [2]uint32{size[2], size[3]}, c.upscaling, c.generation, c.spans[spanMotion],
					c.spans[spanUpscale], c.spans[spanGenerate], c.spans[spanEnlarge], total, total < budget}
				a.say("bench", r, fmt.Sprintf("  %-12s %-10s %7.2f %8.2f %8.2f %7.2f %7.2f",
					r.Upscaling, r.Frames, r.Motion, r.Upscale, r.Create, r.Scale, r.Total))
				if want.upscaling != "" && best == "Spatial" && r.Fits {
					best = c.upscaling
				}
			}
			a.print("  Best upscaling within %.1f ms: %s\n", budget, best)
		})
		if err != nil {
			a.note(err.Error())
		}
	}
	return nil
}
