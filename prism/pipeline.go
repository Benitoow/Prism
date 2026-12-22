package main

import (
	"encoding/binary"
	"unsafe"
)

// params matches the constant buffer in prism.hlsl.
type params struct {
	size, target, padding    [2]uint32
	scale, anchor, sharpness float32
	flag                     uint32
}

// fit centers the largest undistorted image inside the display.
func fit(width, height, displayWidth, displayHeight uint32) params {
	scale := min(float64(displayWidth)/float64(width), float64(displayHeight)/float64(height))
	w := min(displayWidth, uint32(float64(width)*scale+.5))
	h := min(displayHeight, uint32(float64(height)*scale+.5))
	return params{size: [2]uint32{width, height}, target: [2]uint32{w, h},
		padding: [2]uint32{(displayWidth - w) / 2, (displayHeight - h) / 2}}
}

// Steps of one captured frame on the GPU. Created images repeat the last two.
const (
	spanMotion = iota
	spanUpscale
	spanGenerate
	spanEnlarge
	spans
)

type timings [spans]float64

func (t timings) total() (sum float64) {
	for _, v := range t {
		sum += v
	}
	return sum
}

// slot holds a captured image. The other slot keeps the previous one.
type slot struct {
	input11 *object // the same texture as input, for the capture device
	input   *texture
	view    uintptr
	index   int
}

// output receives finished images. Interval counts the display refreshes the
// previous image stays visible.
type output interface {
	target() (*texture, uintptr)
	present(interval uint32)
}

// features are what a pipeline does, in the words of the settings. Without
// any, it scales images and creates none.
type features struct{ upscaling, frames string }

// pipeline turns captured images into displayed ones at fixed sizes.
type pipeline struct {
	scope
	g         *gpu
	params    params
	slots     [2]slot
	current   int
	allocator *object
	queries   *object
	readback  *object
	times     []byte
	laps      []int // the step that began at each timestamp
	tick      uint64
	started   bool
	primed    bool // AMD's generator has seen the previous image
	notes     []string
	failed    error

	motion   *motion
	latest   *track // motion for AMD
	between  *track // motion for Prism's frame generation
	depth    *texture
	velocity *texture
	vectors  uintptr

	upscaler  *upscaler
	upscaled  [2]*texture
	enlarged  [2]uintptr
	generator *generator
	generated *texture // the created image, reused for every moment
	created   uintptr
	blend     [2]uintptr
}

// A captured image can be followed by up to three created ones.
const (
	mostImages = 4
	mostLaps   = 2 + 2*mostImages
)

// newPipeline prepares the requested features. Unavailable AMD features leave a
// note. Spatial scaling and Prism's own frame generation then replace them.
func newPipeline(g *gpu, api *amd, size params, format uint32, want features) (p *pipeline, err error) {
	p = &pipeline{g: g, params: size}
	defer g.lend(&p.scope)()
	err = attempt(func() { p.open(api, format, want) })
	if err != nil {
		p.close()
		return nil, err
	}
	return p, nil
}

func (p *pipeline) open(api *amd, format uint32, want features) {
	g := p.g
	size := p.params.size
	p.allocator = g.allocator()
	desc := queryHeapDesc{kind: 1, count: mostLaps}
	p.queries = g.make("CreateQueryHeap", deviceCreateQueryHeap, &iidQueryHeap, uintptr(unsafe.Pointer(&desc)))
	p.readback, p.times = g.buffer(3, mostLaps*8)
	for i := range p.slots {
		s := &p.slots[i]
		s.index = i
		s.input11, s.input = g.shared(format, size[0], size[1])
		s.view = g.view(s.input)
	}
	if api == nil {
		api = &amd{}
	}
	version, upscale := api.upscaling(want.upscaling)
	if !upscale && want.upscaling != "" && want.upscaling != spatial {
		p.notes = append(p.notes, "AMD upscaling unavailable")
	}
	if want.frames == framesAMD && len(api.generators) == 0 {
		p.notes = append(p.notes, "AMD frame generation unavailable")
		want.frames = framesPrism
	}
	generate := want.frames == framesPrism || want.frames == framesAMD
	if !upscale && !generate {
		return
	}
	p.motion = newMotion(g, &p.slots)
	if upscale || want.frames == framesAMD {
		p.openAMD()
	}
	image := p.slots[0].input
	if upscale {
		image = p.openUpscaler(api, version)
	}
	if want.frames == framesAMD && !p.openGenerator(api, image) {
		want.frames = framesPrism
	}
	if want.frames == framesPrism {
		p.between = p.motion.track()
		images := [2]*texture{p.slots[0].input, p.slots[1].input}
		if p.upscaler != nil {
			images = p.upscaled
		}
		p.generated = g.texture(formatRGBA8, images[0].width, images[0].height, flagUnordered, stateUnordered)
		for i := range images {
			p.blend[i] = g.table([]*texture{images[i], images[i^1], p.between.detail}, []*texture{p.generated})
		}
	}
	if p.generated != nil {
		p.created = g.view(p.generated)
	}
	if p.upscaler == nil && p.generator == nil {
		p.latest = nil
	}
}

// openAMD prepares the motion and depth that AMD's features read.
func (p *pipeline) openAMD() {
	g, size := p.g, p.params.size
	p.latest = p.motion.track()
	p.velocity = g.texture(formatRG16F, size[0], size[1], flagUnordered, stateUnordered)
	p.vectors = g.table([]*texture{p.latest.detail}, []*texture{p.velocity})
	// A flat scene. The value itself carries no information.
	p.depth = g.texture(formatR32F, size[0], size[1], flagUnordered|flagRender, stateRender)
	flat := [4]float32{.5}
	g.begin(p.allocator)
	g.list.call(listClearRenderTarget, g.renderTarget(p.depth), uintptr(unsafe.Pointer(&flat)), 0, 0)
	g.transition(stateComputeRead, p.depth)
	g.submit()
	g.wait(g.signal())
}

// openUpscaler returns an image as the next step gets it.
func (p *pipeline) openUpscaler(api *amd, version provider) *texture {
	g, target := p.g, p.params.target
	u, err := api.upscaler(g.device, version, p.params.size, target)
	if err != nil {
		p.notes = append(p.notes, err.Error())
		return p.slots[0].input
	}
	p.later(u.close)
	p.upscaler = u
	for i := range p.upscaled {
		p.upscaled[i] = g.texture(formatRGBA8, target[0], target[1], flagUnordered, stateUnordered)
		p.enlarged[i] = g.view(p.upscaled[i])
	}
	return p.upscaled[0]
}

func (p *pipeline) openGenerator(api *amd, image *texture) bool {
	generator, err := api.generator(p.g.device, api.generators[0], p.params.size, image)
	if err != nil {
		p.notes = append(p.notes, err.Error())
		return false
	}
	p.later(generator.close)
	p.generator = generator
	p.generated = p.g.texture(formatRGBA8, image.width, image.height, flagUnordered, stateUnordered)
	return true
}

// most is how many images a captured one can add to the display, itself
// included. AMD only creates the image halfway.
func (p *pipeline) most(wanted int) int {
	switch {
	case p.generated == nil:
		return 1
	case p.generator != nil:
		return 2
	}
	return min(wanted, mostImages)
}

// advance waits for the previous frame, which still reads both images, and
// returns the slot for the next one with the previous frame's GPU times.
func (p *pipeline) advance() (s *slot, finished timings) {
	if p.tick != 0 {
		p.g.wait(p.tick)
		var stamps [mostLaps]uint64
		binary.Decode(p.times, binary.LittleEndian, &stamps)
		for i := 1; i < len(p.laps); i++ {
			if stamps[i] > stamps[i-1] {
				finished[p.laps[i-1]] += float64(stamps[i]-stamps[i-1]) * 1000 / float64(p.g.frequency)
			}
		}
	}
	p.laps = p.laps[:0]
	must("Reset", p.allocator.call(allocatorReset))
	p.current ^= 1
	return &p.slots[p.current], finished
}

type request struct {
	elapsed   float32 // milliseconds since the previous captured frame
	sharpness float32
	reset     bool
	generate  bool // created images are due, so AMD's generator has to follow
	plan      plan
}

// process renders one captured frame and the images created before it. It
// returns how many those were.
func (p *pipeline) process(s *slot, r request, out output) (created int, err error) {
	err = attempt(func() { created = p.record(s, r, out) })
	return created, err
}

func (p *pipeline) record(s *slot, r request, out output) (created int) {
	g := p.g
	r.reset = r.reset || !p.started
	p.started = true
	images := min(r.plan.images, p.most(mostImages))
	if r.reset {
		images = 1
	}
	g.begin(p.allocator)
	g.bind()
	p.mark(spanMotion)
	inputs := []*texture{s.input}
	if p.motion != nil {
		inputs = append(inputs, p.slots[s.index^1].input)
	}
	g.transition(stateRead, inputs...)
	image, view, sharpness := s.input, s.view, r.sharpness
	if !r.reset && (p.latest != nil || images > 1) {
		p.motion.read(s.index)
	}
	if p.latest != nil {
		constants := params{}
		if r.reset {
			constants.flag = 1
		} else {
			p.latest.find(s.index, 1)
		}
		g.transition(stateUnordered, p.velocity)
		g.run("vectors", constants, p.vectors, p.velocity.width, p.velocity.height)
		g.transition(stateComputeRead, p.velocity)
	}
	p.mark(spanUpscale)
	if p.upscaler != nil {
		target := p.upscaled[s.index]
		g.transition(stateUnordered, target)
		if err := p.upscaler.record(g.list, s.input, p.depth, p.velocity, target, r.elapsed, r.sharpness, r.reset); err != nil {
			p.fail(err)
			images = 1
		} else {
			g.transition(stateRead, target)
			image, view, sharpness = target, p.enlarged[s.index], 0
		}
		g.bind()
	}
	if p.generator != nil {
		p.mark(spanGenerate)
		if !p.follow(image, r) {
			images = 1
		}
	}
	for i := range images - 1 {
		if p.generator == nil {
			p.mark(spanGenerate)
			p.create(s, image, r.plan.moment(i))
		}
		p.mark(spanEnlarge)
		p.draw(p.created, p.generated, sharpness, out)
		g.submit()
		out.present(r.plan.hold(i))
		must("Reset", g.list.call(listReset, uintptr(unsafe.Pointer(p.allocator)), 0))
		g.bind()
	}
	p.mark(spanEnlarge)
	p.draw(view, image, sharpness, out)
	g.transition(stateCommon, inputs...)
	p.mark(spans)
	g.list.call(listResolveQueries, uintptr(unsafe.Pointer(p.queries)), timestamp, 0, uintptr(len(p.laps)),
		uintptr(unsafe.Pointer(p.readback)), 0)
	g.submit()
	p.tick = g.signal()
	out.present(r.plan.hold(images - 1))
	return images - 1
}

// follow shows AMD's generator every captured image, because it keeps a
// history. It reports whether p.generated holds the image halfway.
func (p *pipeline) follow(image *texture, r request) bool {
	if !r.generate {
		p.primed = false
		return false
	}
	g, known := p.g, p.primed && !r.reset
	g.transition(stateUnordered, p.generated)
	err := p.generator.record(g.list, image, p.depth, p.velocity, p.generated, r.elapsed, !known)
	g.bind()
	if err != nil {
		p.fail(err)
		return false
	}
	p.primed = true
	g.transition(stateRead, p.generated)
	return known
}

// create fills p.generated with the image at a moment between the last two.
func (p *pipeline) create(s *slot, image *texture, moment float32) {
	g := p.g
	p.between.find(s.index, moment)
	grid := p.between.detail
	constants := params{size: [2]uint32{image.width, image.height}, target: [2]uint32{grid.width, grid.height},
		scale: float32(image.width) / float32(p.params.size[0]), anchor: moment}
	g.transition(stateUnordered, p.generated)
	g.run("blend", constants, p.blend[s.index], image.width, image.height)
	g.transition(stateRead, p.generated)
}

// fail drops AMD's features after an error. This image is only scaled, and the
// owner builds another pipeline.
func (p *pipeline) fail(err error) {
	p.failed = err
	p.upscaler, p.generator, p.latest, p.generated = nil, nil, nil, nil
}

// timestamp is D3D12_QUERY_TYPE_TIMESTAMP.
const timestamp = 2

// mark notes the time at which the GPU reaches the next step.
func (p *pipeline) mark(step int) {
	p.g.list.call(listEndQuery, uintptr(unsafe.Pointer(p.queries)), timestamp, uintptr(len(p.laps)))
	p.laps = append(p.laps, step)
}

// draw scales an image into the next output with black borders.
func (p *pipeline) draw(view uintptr, image *texture, sharpness float32, out output) {
	g := p.g
	target, handle := out.target()
	constants := p.params
	constants.size = [2]uint32{image.width, image.height}
	constants.sharpness = sharpness
	x, y, w, h := constants.padding[0], constants.padding[1], constants.target[0], constants.target[1]
	area := viewport{float32(x), float32(y), float32(w), float32(h), 0, 1}
	clip := rect{int32(x), int32(y), int32(x + w), int32(y + h)}
	g.transition(stateRender, target)
	if w != target.width || h != target.height {
		black := [4]float32{0, 0, 0, 1}
		g.list.call(listClearRenderTarget, handle, uintptr(unsafe.Pointer(&black)), 0, 0)
	}
	g.list.call(listPipeline, uintptr(unsafe.Pointer(g.passes["enlarge"])))
	g.list.call(listGraphicsConstants, 0, unsafe.Sizeof(constants)/4, uintptr(unsafe.Pointer(&constants)), 0)
	g.list.call(listGraphicsTable, 1, view)
	g.list.call(listTopology, 4)
	g.list.call(listViewports, 1, uintptr(unsafe.Pointer(&area)))
	g.list.call(listScissors, 1, uintptr(unsafe.Pointer(&clip)))
	g.list.call(listRenderTargets, 1, uintptr(unsafe.Pointer(&handle)), 0, 0)
	g.list.call(listDraw, 3, 1, 0, 0)
	g.transition(stateCommon, target)
}

// upscaling and generation name the active processing for people and logs.
func (p *pipeline) upscaling() string {
	if p.upscaler == nil {
		return "Spatial"
	}
	return "FSR " + p.upscaler.version
}
func (p *pipeline) generation() string {
	switch {
	case p.generator != nil:
		return "AMD " + p.generator.version
	case p.generated != nil:
		return "Prism"
	}
	return "Off"
}
