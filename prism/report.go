package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// row is one line of a recording. The names match the keys in record.go and
// session.go, which docs/ARCHITECTURE.md explains.
type row struct {
	K, Mode, Frames, GPU, Driver          string
	Presents, FG, AC                      bool
	Schema                                int
	T, B, CPU                             float64
	W, H, OW, OH, DW, DH, SW, SH, HZ      uint32
	Arr, Cap, ST                          float64
	Skip, Made, PC, SC, Behind            uint32
	Motion, Upscale, Make, Scale          float64
	Game, Prism, DWM, Other, Codec, Clock float64
	VRAM, Free                            float64
}

// analysis is what a recording tells about the game with and without Prism.
type analysis struct {
	File     string    `json:"file"`
	Seconds  float64   `json:"seconds"`
	GPU      string    `json:"gpu,omitempty"`
	Driver   string    `json:"driver,omitempty"`
	Presents bool      `json:"presents"` // the frame times of the game are known
	Groups   []summary `json:"groups"`
	Ignored  int       `json:"ignored"` // seconds with the game in the background
	Findings []string  `json:"findings"`
}

// summary covers all the time spent with one setup.
type summary struct {
	Name      string         `json:"name"`
	Upscaling string         `json:"upscaling,omitempty"` // empty without projection
	Frames    string         `json:"frames,omitempty"`
	Size      [2]uint32      `json:"size"`
	Target    [2]uint32      `json:"target,omitzero"`
	Seconds   int            `json:"seconds"`
	Game      *gameSummary   `json:"game,omitempty"`
	System    *systemSummary `json:"system,omitempty"`
	Prism     *prismSummary  `json:"prism,omitempty"`
	Times     []timeSummary  `json:"times"`
}

type gameSummary struct {
	FPS      float64 `json:"fps"`
	Low      float64 `json:"low"` // average of the slowest 1% of frames
	Stutters int     `json:"stutters"`
}

// systemSummary holds averages. Shares are in percent and sizes in megabytes.
type systemSummary struct {
	Game      float64 `json:"game"` // of the graphics card
	Prism     float64 `json:"prism"`
	Desktop   float64 `json:"desktop"`
	Other     float64 `json:"other"`
	Video     float64 `json:"video"`
	Processor float64 `json:"processor"`
	Clock     float64 `json:"clock"` // of the processor, against its base clock
	Memory    float64 `json:"memory"`
	Free      float64 `json:"free"` // of the main memory
}

type prismSummary struct {
	Captured int     `json:"captured"`
	Created  int     `json:"created"`
	Replaced int     `json:"replaced"`        // by newer images before Prism used them
	Shown    float64 `json:"shown,omitempty"` // images per second on screen
}

type timeSummary struct {
	Name string  `json:"name"`
	P50  float64 `json:"p50"` // milliseconds
	P95  float64 `json:"p95"`
	P99  float64 `json:"p99"`
	Max  float64 `json:"max"`
}

// analyze reads a recording, by default the newest. A bare name belongs to the
// folder of automatic recordings.
func analyze(path string) (*analysis, error) {
	if path == "" {
		path = newestRecording()
	}
	if path == "" {
		return nil, errors.New("No recording found. Press Ctrl + Alt + F8 in the game first.")
	}
	if filepath.Base(path) == path {
		if inside := filepath.Join(recordings(), path); fileExists(inside) {
			path = inside
		}
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	rows, err := readRows(file)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || rows[0].K != "start" || rows[0].Schema != schema {
		return nil, errors.New("This is not a recording made by this version of Prism.")
	}
	groups, ignored := split(rows)
	a := &analysis{File: filepath.Base(path), Seconds: rows[len(rows)-1].T / 1000, GPU: rows[0].GPU, Driver: rows[0].Driver,
		Presents: rows[0].Presents, Groups: []summary{}, Ignored: ignored, Findings: findings(groups)}
	for _, g := range groups {
		a.Groups = append(a.Groups, g.summary())
	}
	if len(a.Findings) == 0 {
		a.Findings = []string{"Nothing stands out."}
	}
	return a, nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func printReport(path string, out io.Writer) error {
	a, err := analyze(path)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%s: %.0f s\n", a.File, a.Seconds)
	if card := strings.TrimSpace(a.GPU + "   " + a.Driver); card != "" {
		fmt.Fprintln(out, card)
	}
	if !a.Presents {
		fmt.Fprintln(out, "Game frame times were unavailable during this recording.")
	}
	for _, s := range a.Groups {
		s.print(out)
	}
	fmt.Fprintln(out, "\n== Findings")
	for _, note := range a.Findings {
		fmt.Fprintln(out, "-", note)
	}
	if a.Ignored > 0 {
		fmt.Fprintf(out, "- Ignored %d s with the game in the background.\n", a.Ignored)
	}
	return nil
}

// savedRecording is a file in the folder of automatic recordings.
type savedRecording struct {
	File  string    `json:"file"`
	Bytes int64     `json:"bytes"`
	Time  time.Time `json:"time"`
}

// listRecordings starts with the newest one.
func listRecordings() []savedRecording {
	list := []savedRecording{}
	files, _ := filepath.Glob(filepath.Join(recordings(), "prism-*.jsonl"))
	for _, file := range files {
		if info, err := os.Stat(file); err == nil {
			list = append(list, savedRecording{filepath.Base(file), info.Size(), info.ModTime()})
		}
	}
	slices.SortFunc(list, func(a, b savedRecording) int { return b.Time.Compare(a.Time) })
	return list
}

func newestRecording() string {
	if list := listRecordings(); len(list) > 0 {
		return filepath.Join(recordings(), list[0].File)
	}
	return ""
}

// readRows sorts by time, because trace events reach the file up to a second
// late. GPU times have no time of their own and stay behind their neighbor.
func readRows(source io.Reader) (rows []row, err error) {
	lines := bufio.NewScanner(source)
	last := 0.
	for lines.Scan() {
		r := row{T: last}
		// An interrupted recording can end with a partial line.
		if json.Unmarshal(lines.Bytes(), &r) == nil {
			last = r.T
			rows = append(rows, r)
		}
	}
	slices.SortStableFunc(rows, func(a, b row) int { return cmp.Compare(a.T, b.T) })
	return rows, lines.Err()
}

// setup is what the comparison keeps apart. Without projection, mode is empty.
type setup struct {
	mode, frames  string
	width, height uint32
}

func (s setup) String() string {
	name := "Prism off"
	if s.mode != "" {
		name = s.mode
		if s.frames != "Off" {
			name += " + FG " + s.frames
		}
	}
	return fmt.Sprintf("%s at %d x %d", name, s.width, s.height)
}

type group struct {
	setup
	target                      [2]uint32
	samples, captured, gpu      []row
	intervals, blocked, latency []float64 // milliseconds
	shown, during               float64   // images that reached the screen, and in which time
}

// split sorts everything observed by setup. Seconds with the game in the
// background are left out, unless it never had the focus, as in diagnostics.
func split(rows []row) (groups []*group, ignored int) {
	isSample := func(r row) bool { return r.K == "s" }
	focused := slices.ContainsFunc(rows, func(r row) bool { return isSample(r) && r.FG })
	var (
		state    setup
		target   [2]uint32
		current  *group
		present  float64                // time of the previous Present
		previous *row                   // captured image before this one
		waiting  = map[uint32]float64{} // capture time by number of the shown image
		focus    = true
	)
	if first := slices.IndexFunc(rows, isSample); first >= 0 {
		state.width, state.height, focus = rows[first].W, rows[first].H, rows[first].FG
	}
	for i, r := range rows {
		switch r.K {
		case "start":
			continue
		case "on":
			state, target = setup{r.Mode, r.Frames, r.W, r.H}, [2]uint32{r.OW, r.OH}
			present = 0
			continue
		case "off":
			state.mode, state.frames, target = "", "", [2]uint32{}
			present, previous = 0, nil
			clear(waiting)
			continue
		case "s":
			if r.W != state.width || r.H != state.height || r.FG != focus {
				present = 0
			}
			state.width, state.height, focus = r.W, r.H, r.FG
		}
		if !focus && focused {
			if r.K == "s" {
				ignored++
			}
			present, previous = 0, nil
			continue
		}
		if current == nil || current.setup != state {
			at := slices.IndexFunc(groups, func(g *group) bool { return g.setup == state })
			if at < 0 {
				at = len(groups)
				groups = append(groups, &group{setup: state, target: target})
			}
			current, present, previous = groups[at], 0, nil
		}
		switch r.K {
		case "s":
			current.samples = append(current.samples, r)
		case "p":
			current.blocked = append(current.blocked, r.B)
			if present > 0 {
				current.intervals = append(current.intervals, r.T-present)
			}
			present = r.T
		case "g":
			current.gpu = append(current.gpu, r)
		case "f":
			current.captured = append(current.captured, r)
			waiting[r.PC] = r.Cap
			if previous != nil && r.SC > previous.SC && r.ST-previous.ST < 1000 {
				current.shown += float64(r.SC - previous.SC)
				current.during += r.ST - previous.ST
			}
			if r.SC > 0 {
				previous = &rows[i]
			}
			taken, known := waiting[r.SC]
			delete(waiting, r.SC)
			if known && len(current.samples) > 0 {
				refresh := 1000 / float64(max(current.samples[len(current.samples)-1].HZ, 30))
				// The captured image is composed for the refresh in Cap. A copy of it
				// joins the next one at the earliest, even if the statistics disagree.
				if delay := r.ST - float64(r.Behind)*refresh - taken; delay < 1000 {
					current.latency = append(current.latency, max(delay, refresh))
				}
			}
		}
	}
	return groups, ignored
}

func quantile(values []float64, q float64) float64 {
	if len(values) == 0 {
		return math.NaN()
	}
	sorted := slices.Sorted(slices.Values(values))
	return sorted[int(q*float64(len(sorted)-1)+.5)]
}

func median(values []float64) float64 { return quantile(values, .5) }

func mean(values []float64) (sum float64) {
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

func collect(rows []row, pick func(row) float64) []float64 {
	values := make([]float64, len(rows))
	for i, r := range rows {
		values[i] = pick(r)
	}
	return values
}

// low is the average rate over the slowest 1% of frames.
func low(intervals []float64) float64 {
	sorted := slices.Sorted(slices.Values(intervals))
	return 1000 / mean(sorted[len(sorted)-max(1, len(sorted)/100):])
}

func spread(values []float64) string {
	return fmt.Sprintf("p50 %6.2f   p95 %6.2f   p99 %6.2f   max %7.2f ms",
		median(values), quantile(values, .95), quantile(values, .99), slices.Max(values))
}

func (g *group) use(pick func(row) float64) float64 { return mean(collect(g.samples, pick)) }

// busy is how much of the graphics card everything together used, in percent.
func (g *group) busy() float64 {
	return g.use(func(r row) float64 { return r.Game + r.Prism + r.DWM + r.Other })
}

func (g *group) summary() summary {
	s := summary{Name: g.setup.String(), Upscaling: g.mode, Frames: g.frames, Size: [2]uint32{g.width, g.height},
		Target: g.target, Seconds: len(g.samples), Times: []timeSummary{}}
	add := func(name string, values []float64) {
		if len(values) > 0 && quantile(values, .95) > .01 {
			s.Times = append(s.Times, timeSummary{name, median(values), quantile(values, .95), quantile(values, .99), slices.Max(values)})
		}
	}
	if len(g.intervals) > 0 {
		s.Game = &gameSummary{FPS: 1000 / mean(g.intervals), Low: low(g.intervals)}
		limit := max(2*median(g.intervals), 25)
		for _, v := range g.intervals {
			if v > limit {
				s.Game.Stutters++
			}
		}
		add("frame time", g.intervals)
		add("Present call", g.blocked)
	}
	if len(g.samples) > 0 {
		s.System = &systemSummary{
			Game:      g.use(func(r row) float64 { return r.Game }),
			Prism:     g.use(func(r row) float64 { return r.Prism }),
			Desktop:   g.use(func(r row) float64 { return r.DWM }),
			Other:     g.use(func(r row) float64 { return r.Other }),
			Video:     g.use(func(r row) float64 { return r.Codec }),
			Processor: g.use(func(r row) float64 { return r.CPU }),
			Clock:     g.use(func(r row) float64 { return r.Clock }),
			Memory:    g.use(func(r row) float64 { return r.VRAM }),
			Free:      g.use(func(r row) float64 { return r.Free }),
		}
	}
	if len(g.captured) == 0 {
		return s
	}
	s.Prism = &prismSummary{Captured: len(g.captured)}
	for _, r := range g.captured {
		s.Prism.Replaced += int(r.Skip)
		s.Prism.Created += int(r.Made)
	}
	if g.during > 0 {
		s.Prism.Shown = g.shown * 1000 / g.during
	}
	add("wait before start", collect(g.captured, func(r row) float64 { return max(0, r.T-r.Arr) }))
	add("processor", collect(g.captured, func(r row) float64 { return r.CPU }))
	add("capture to screen", g.latency)
	add("GPU motion", collect(g.gpu, func(r row) float64 { return r.Motion }))
	add("GPU upscaling", collect(g.gpu, func(r row) float64 { return r.Upscale }))
	add("GPU created frame", collect(g.gpu, func(r row) float64 { return r.Make }))
	add("GPU scaling", collect(g.gpu, func(r row) float64 { return r.Scale }))
	return s
}

func (s summary) print(out io.Writer) {
	fmt.Fprintf(out, "\n== %s", s.Name)
	if s.Upscaling != "" {
		fmt.Fprintf(out, " to %d x %d", s.Target[0], s.Target[1])
	}
	fmt.Fprintf(out, " | %d s\n", s.Seconds)
	times := s.Times
	show := func(names ...string) {
		for len(times) > 0 && slices.Contains(names, times[0].Name) {
			t := times[0]
			fmt.Fprintf(out, "  %-18s p50 %6.2f   p95 %6.2f   p99 %6.2f   max %7.2f ms\n", t.Name, t.P50, t.P95, t.P99, t.Max)
			times = times[1:]
		}
	}
	if g := s.Game; g != nil {
		fmt.Fprintf(out, "Game    %.1f fps   1%% low %.1f fps   %d stutters\n", g.FPS, g.Low, g.Stutters)
		show("frame time", "Present call")
	}
	if y := s.System; y != nil {
		fmt.Fprintf(out, "GPU     game %.0f%%   Prism %.0f%%   desktop %.0f%%   other %.0f%%   video %.0f%%\n",
			y.Game, y.Prism, y.Desktop, y.Other, y.Video)
		fmt.Fprintf(out, "System  CPU %.0f%% at %.0f%% of its base clock   video memory %.0f MB   free memory %.0f MB\n",
			y.Processor, y.Clock, y.Memory, y.Free)
	}
	if p := s.Prism; p != nil {
		fmt.Fprintf(out, "Prism   %d captured   %d created   %d replaced by newer ones", p.Captured, p.Created, p.Replaced)
		if p.Shown > 0 {
			fmt.Fprintf(out, "   %.1f per second on screen", p.Shown)
		}
		fmt.Fprintln(out)
		for _, t := range times {
			show(t.Name)
		}
	}
}

// findings points out what limits the frame rate.
func findings(groups []*group) (notes []string) {
	add := func(format string, values ...any) {
		if note := fmt.Sprintf(format, values...); !slices.Contains(notes, note) {
			notes = append(notes, note)
		}
	}
	for _, g := range groups {
		if len(g.samples) == 0 {
			continue
		}
		last := g.samples[len(g.samples)-1]
		if last.SW > last.DW {
			add("The game lowered the display from %d x %d to %d x %d. Choose Windowed so Prism can use every pixel.",
				last.SW, last.SH, last.DW, last.DH)
		} else if g.width == last.DW && g.height == last.DH {
			add("%d x %d already fills the display. Choose a smaller window to gain performance.", g.width, g.height)
		}
		if len(g.intervals) > 0 && g.mode == "" {
			steady := quantile(g.intervals, .95) < 1.15*median(g.intervals)
			switch busy := g.busy(); {
			case busy >= 93:
				add("The graphics card is the limit (%.0f%% busy). A smaller game window should raise the frame rate.", busy)
			case steady:
				add("Even frame times suggest a frame limit or VSync.")
			default:
				add("The graphics card is only %.0f%% busy, so the processor probably limits the game. "+
					"Frame generation helps here. A smaller window alone may not.", busy)
			}
		}
		if len(g.captured) == 0 {
			continue
		}
		if len(g.intervals) > 0 {
			possible := float64(len(g.blocked)) * min(1, float64(last.HZ)*mean(g.intervals)/1000)
			if missed := 1 - float64(len(g.captured))/possible; missed > .1 {
				add("%s: Prism missed %.0f%% of the images the display could show.", g.setup, missed*100)
			}
		}
		if wait := median(collect(g.captured, func(r row) float64 { return r.T - r.Arr })); wait > 2 {
			add("%s: captured images wait %.1f ms before Prism uses them.", g.setup, wait)
		}
		at := slices.IndexFunc(groups, func(o *group) bool {
			return o.mode == "" && o.width == g.width && o.height == g.height
		})
		// A few seconds of each state are too noisy to compare.
		if at >= 0 && len(g.intervals) > 0 && len(groups[at].intervals) > 0 && min(len(groups[at].samples), len(g.samples)) >= 10 {
			before, after := 1000/mean(groups[at].intervals), 1000/mean(g.intervals)
			add("%s: the game goes from %.1f to %.1f fps (%+.0f%%).", g.setup, before, after, (after/before-1)*100)
		}
	}
	return notes
}
