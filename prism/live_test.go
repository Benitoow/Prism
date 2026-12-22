package main

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// The scene scrolls sideways. A marker on it tells which moment an image shows.
const (
	sceneWidth, sceneHeight = 1280, 800
	scenePeriod             = 640 // the scenery repeats
	sceneStep               = 16  // pixels per frame
	markerWidth             = 8
	markerTop, markerBottom = 380, 420
)

// scenery is wide enough to show any offset below the period.
func scenery() []byte {
	tile := shot{}.draw(scenePeriod, sceneHeight, 0)
	const width = scenePeriod + sceneWidth
	pixels := make([]byte, width*sceneHeight*4)
	for y := range sceneHeight {
		for x := range width {
			from, to := (y*scenePeriod+x%scenePeriod)*4, (y*width+x)*4
			b, g, r := tile[from], tile[from+1], tile[from+2]
			if y >= markerTop-8 && y < markerBottom+8 {
				r, g, b = 0, 96, 0
				if x%scenePeriod < markerWidth && y >= markerTop && y < markerBottom {
					r, g, b = 255, 0, 255
				}
			}
			pixels[to], pixels[to+1], pixels[to+2], pixels[to+3] = r, g, b, 255
		}
	}
	return pixels
}

// TestScene is the animated window that TestLive projects. Like a game, it is a
// program of its own.
func TestScene(t *testing.T) {
	var rate, load float64 // frames per second and milliseconds of GPU work in each
	if n, _ := fmt.Sscan(os.Getenv("PRISM_SCENE"), &rate, &load); n < 2 {
		t.Skip("started by TestLive")
	}
	runtime.LockOSThread()
	setDpiAwareness.Call(^uintptr(3))
	beginPeriod.Call(1)
	g, err := newGPU(0)
	if err != nil {
		t.Fatal(err)
	}
	defer g.close()
	window, err := newOverlay(g, rect{0, 0, sceneWidth, sceneHeight}, false, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer window.close()
	allocator := g.allocator()
	image := g.texture(formatRGBA8, scenePeriod+sceneWidth, sceneHeight, 0, stateCommon)
	g.upload(allocator, image, scenery())
	window.show(true)
	burn := burden(g, load)
	fmt.Println("window", uint64(window.window))
	go func() { // stop with the test
		os.Stdin.Read(make([]byte, 1))
		os.Exit(0)
	}()
	next := time.Now()
	for i := 0; ; i++ {
		pressed()
		next = next.Add(time.Duration(float64(time.Second) / rate))
		time.Sleep(time.Until(next))
		window.drain(1, 100)
		must("Reset", allocator.call(allocatorReset))
		burn(allocator)
		g.begin(allocator)
		target, _ := window.target()
		g.transition(stateCopyDest, target)
		g.transition(stateCopySource, image)
		left := uint32(i * sceneStep % scenePeriod)
		to, from := textureLocation{resource: target.resource}, textureLocation{resource: image.resource}
		g.list.call(listCopyTexture, uintptr(unsafe.Pointer(&to)), 0, 0, 0, uintptr(unsafe.Pointer(&from)),
			uintptr(unsafe.Pointer(&box{left, 0, 0, left + sceneWidth, sceneHeight, 1})))
		g.transition(stateCommon, target, image)
		g.submit()
		tick := g.signal()
		window.present(0)
		g.wait(tick)
	}
}

// burden returns GPU work of some milliseconds, cut into pieces like the work
// of a game.
func burden(g *gpu, milliseconds float64) func(allocator *object) {
	if milliseconds == 0 {
		return func(*object) {}
	}
	p, err := newPipeline(g, nil, fit(1920, 1200, 1920, 1200), formatBGRA8, features{frames: framesPrism})
	check(err)
	allocator := g.allocator()
	piece := func(allocator *object) {
		g.begin(allocator)
		g.bind()
		p.create(&p.slots[0], p.slots[0].input, .5)
		g.submit()
	}
	piece(allocator)
	g.wait(g.signal())
	const probe = 100
	begin := time.Now()
	for range probe {
		piece(allocator)
	}
	g.wait(g.signal())
	count := int(milliseconds/(time.Since(begin).Seconds()*1000/probe) + .5)
	return func(allocator *object) {
		for range count {
			piece(allocator)
		}
	}
}

func startScene(t *testing.T, rate, load float64) hwnd {
	scene := exec.Command(os.Args[0], "-test.run=^TestScene$", "-test.v", "-test.timeout=2m")
	scene.Env = append(os.Environ(), fmt.Sprintf("PRISM_SCENE=%g %g", rate, load))
	stop, _ := scene.StdinPipe()
	output, _ := scene.StdoutPipe()
	if err := scene.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stop.Close()
		scene.Wait()
	})
	for lines := bufio.NewScanner(output); lines.Scan(); {
		if _, id, found := strings.Cut(lines.Text(), "window "); found {
			handle, _ := strconv.ParseUint(id, 10, 64)
			return hwnd(handle)
		}
	}
	t.Fatal("the scene did not start")
	return 0
}

// watcher captures what a window shows and reads the scene's offset from it.
type watcher struct {
	times   []float64 // milliseconds
	offsets []float64 // scene pixels, within one period
	quit    chan struct{}
	done    chan struct{}
}

func watch(window hwnd, scale float64) *watcher {
	w := &watcher{quit: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(w.done)
		runtime.LockOSThread()
		g, err := newGPU(0)
		if err != nil {
			return
		}
		defer g.close()
		c, err := newCapture(g, window)
		if err != nil {
			return
		}
		defer c.close()
		row := uint32((markerTop + markerBottom) / 2 * scale)
		for {
			select {
			case <-w.quit:
				return
			default:
			}
			waitFor(c.arrival.ready, 50)
			f := c.next()
			if f == nil {
				continue
			}
			line := g.readRow(f.image(), row)
			f.release()
			var sum, weight float64
			for x := 0; x < int(scenePeriod*scale); x++ {
				// Magenta against green. The first marker may cross the edge.
				if v := float64(line[x*4+2]) - float64(line[x*4+1]); v > 0 {
					sum += v * (float64(x) + .5)
					weight += v
				}
			}
			center := sum / weight / scale
			if weight > 0 && center > markerWidth && center < scenePeriod-markerWidth {
				w.times = append(w.times, float64(f.time)/10000)
				w.offsets = append(w.offsets, math.Mod(scenePeriod+markerWidth/2-center, scenePeriod))
			} else {
				w.times = append(w.times, float64(f.time)/10000)
				w.offsets = append(w.offsets, math.NaN())
			}
		}
	}()
	return w
}

// readRow downloads one line of a D3D11 texture.
func (g *gpu) readRow(source *object, y uint32) []byte {
	var desc texture11Desc
	const getDesc = 10
	source.call(getDesc, uintptr(unsafe.Pointer(&desc)))
	line := desc
	line.height, line.bind, line.misc = 1, 0, 0
	var strip *object
	must("CreateTexture2D", g.device11.call(d3d11CreateTexture2D, uintptr(unsafe.Pointer(&line)), 0, uintptr(unsafe.Pointer(&strip))))
	defer strip.release()
	g.context11.call(d3d11CopySubresourceRegion, uintptr(unsafe.Pointer(strip)), 0, 0, 0, 0,
		uintptr(unsafe.Pointer(source)), 0, uintptr(unsafe.Pointer(&box{0, y, 0, desc.width, y + 1, 1})))
	return g.read11(strip).data
}

func (w *watcher) stop() {
	close(w.quit)
	<-w.done
}

// delays is how much later than the original window each of its images shows up.
func (w *watcher) delays(original *watcher) (delays []float64) {
	for i, offset := range w.offsets {
		nearest := math.Inf(1)
		for j, other := range original.offsets {
			if delay := w.times[i] - original.times[j]; math.Abs(offset-other) < 1 && math.Abs(delay) < math.Abs(nearest) {
				nearest = delay
			}
		}
		if math.Abs(nearest) < 200 {
			delays = append(delays, nearest)
		}
	}
	return delays
}

// displayOn asks Windows whether the screen is lit. Without it, images are
// composed at random times and no measurement counts.
func displayOn() bool {
	state := make(chan byte, 8)
	receive := struct{ callback, context uintptr }{callback: syscall.NewCallback(func(_, _ uintptr, setting *[24]byte) uintptr {
		state <- setting[20]
		return 0
	})}
	displayStatus := guid{0x2b84c20e, 0xad23, 0x4ddf, [8]byte{0x93, 0xdb, 0x05, 0xff, 0xbd, 0x7e, 0xfc, 0xa5}}
	const callCallback = 2
	power := system("powrprof.dll")
	var handle uintptr
	power.NewProc("PowerSettingRegisterNotification").Call(uintptr(unsafe.Pointer(&displayStatus)), callCallback,
		uintptr(unsafe.Pointer(&receive)), uintptr(unsafe.Pointer(&handle)))
	defer power.NewProc("PowerSettingUnregisterNotification").Call(handle)
	select {
	case value := <-state:
		return value != 0
	case <-time.After(time.Second):
		return true
	}
}

// TestLive projects the scene behind all other windows and looks at the result.
func TestLive(t *testing.T) {
	if os.Getenv("PRISM_LIVE") == "" {
		t.Skip("set PRISM_LIVE=1 to project an animated window for some seconds")
	}
	if !displayOn() {
		t.Skip("the display is off")
	}
	const continuous, system, display = 0x80000000, 1, 2
	stayAwake := kernel32.NewProc("SetThreadExecutionState")
	runtime.LockOSThread()
	stayAwake.Call(continuous | system | display)
	defer stayAwake.Call(continuous)
	setDpiAwareness.Call(^uintptr(3))
	seconds := 4.
	for _, test := range []struct {
		rate, load float64
		frames     string
	}{{60, 0, framesOff}, {120, 0, framesOff}, {144, 0, framesOff}, {60, 0, framesPrism}, {50, 0, framesPrism},
		{40, 0, framesPrism}, {30, 0, framesPrism}, {100, 0, framesPrism},
		// The graphics card is almost busy with the scene alone.
		{60, 14, framesOff}, {60, 14, framesPrism}, {40, 21, framesPrism}} {
		name := fmt.Sprintf("%g fps %s", test.rate, test.frames)
		if test.load > 0 {
			name += " busy"
		}
		t.Run(name, func(t *testing.T) {
			runtime.LockOSThread() // every subtest runs on a goroutine of its own
			source := startScene(t, test.rate, test.load)
			a := newApp()
			a.Frames, a.runtime = test.frames, os.Getenv("PRISM_RUNTIME")
			a.study(source)
			defer a.release()
			if _, err := a.device(); err != nil {
				t.Skip(err)
			}
			log := filepath.Join(t.TempDir(), "live.jsonl")
			if err := a.recorder.start(source, log, a.gpu); err != nil {
				t.Fatal(err)
			}
			s, err := a.open(rect{})
			if err != nil {
				t.Fatal(err)
			}
			if err := s.run(500); err != nil { // settle
				t.Fatal(err)
			}
			scale := float64(s.pipeline.params.target[0]) / sceneWidth
			original, w := watch(source, 1), watch(s.overlay.window, scale)
			if err := s.run(seconds * 1000); err != nil {
				t.Fatal(err)
			}
			original.stop()
			w.stop()
			if !displayOn() {
				t.Skip("the display went off")
			}
			t.Logf("%d captured, %d created", s.count, s.created)
			s.close()
			a.recorder.stop()
			var steps, gaps []float64
			for i := 1; i < len(w.offsets); i++ {
				step := math.Mod(w.offsets[i]-w.offsets[i-1]+scenePeriod*1.5, scenePeriod) - scenePeriod/2
				if !math.IsNaN(step) {
					steps = append(steps, step)
				}
				gaps = append(gaps, w.times[i]-w.times[i-1])
			}
			if len(steps) == 0 {
				t.Fatalf("no marker in %d images", len(w.offsets))
			}
			counts := map[string]int{}
			for _, step := range steps {
				counts[fmt.Sprintf("%.0f", step)]++
			}
			t.Logf("%.1f images per second on screen, steps in pixels %v", 1000/mean(gaps), counts)
			t.Logf("gaps %s", spread(gaps))
			if delays := w.delays(original); len(delays) > 0 {
				t.Logf("later than the original %s", spread(delays))
			}
			if err := printReport(log, os.Stdout); err != nil {
				t.Error(err)
			}
			if messages := a.gpu.messages(); len(messages) > 0 {
				t.Error(messages[0])
			}
		})
	}
}

func spread(values []float64) string {
	return fmt.Sprintf("p50 %6.2f   p95 %6.2f   p99 %6.2f   max %7.2f ms",
		median(values), quantile(values, .95), quantile(values, .99), slices.Max(values))
}
