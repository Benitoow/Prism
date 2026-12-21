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
)

// row is one line of a recording. The names match the keys in record.go and
// session.go, which docs/ARCHITECTURE.md explains.
type row struct {
	K, Mode, Frames, GPU, Driver          string
	Presents, Made, FG, AC                bool
	T, B, CPU                             float64
	W, H, OW, OH, DW, DH, SW, SH, HZ      uint32
	Arr, Cap, ST                          float64
	Skip, PC, SC, Behind                  uint32
	Motion, Upscale, Make, Scale          float64
	Game, Prism, DWM, Other, Codec, Clock float64
	VRAM, Free                            float64
}

// report compares the game with and without Prism and breaks down the cost.
func report(path string) error {
	if path == "" {
		path = newestRecording()
	}
	if path == "" {
		return errors.New("No recording found. Press Ctrl + Alt + F8 in the game first.")
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	rows, err := readRows(file)
	if err != nil {
		return err
	}
	if len(rows) == 0 || rows[0].K != "start" {
		return errors.New("This is not a recording made by this version of Prism.")
	}
	fmt.Printf("%s: %.0f s\n", filepath.Base(path), rows[len(rows)-1].T/1000)
	summarize(rows, os.Stdout)
	return nil
}

func newestRecording() (newest string) {
	var latest int64
	files, _ := filepath.Glob(filepath.Join(recordings(), "prism-*.jsonl"))
	for _, file := range files {
		if info, err := os.Stat(file); err == nil && info.ModTime().UnixNano() > latest {
			newest, latest = file, info.ModTime().UnixNano()
		}
	}
	return newest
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

func (g *group) describe(out io.Writer) {
	fmt.Fprintf(out, "\n== %s", g.setup)
	if g.mode != "" {
		fmt.Fprintf(out, " to %d x %d", g.target[0], g.target[1])
	}
	fmt.Fprintf(out, " | %d s\n", len(g.samples))
	line := func(name string, values []float64) {
		if len(values) > 0 && quantile(values, .95) > .01 {
			fmt.Fprintf(out, "  %-18s %s\n", name, spread(values))
		}
	}
	if len(g.intervals) > 0 {
		stutters, limit := 0, max(2*median(g.intervals), 25)
		for _, v := range g.intervals {
			if v > limit {
				stutters++
			}
		}
		fmt.Fprintf(out, "Game    %.1f fps   1%% low %.1f fps   %d stutters\n", 1000/mean(g.intervals), low(g.intervals), stutters)
		line("frame time", g.intervals)
		line("Present call", g.blocked)
	}
	if len(g.samples) > 0 {
		fmt.Fprintf(out, "GPU     game %.0f%%   Prism %.0f%%   desktop %.0f%%   other %.0f%%   video %.0f%%\n",
			g.use(func(r row) float64 { return r.Game }), g.use(func(r row) float64 { return r.Prism }),
			g.use(func(r row) float64 { return r.DWM }), g.use(func(r row) float64 { return r.Other }),
			g.use(func(r row) float64 { return r.Codec }))
		fmt.Fprintf(out, "System  CPU %.0f%% at %.0f%% of its base clock   video memory %.0f MB   free memory %.0f MB\n",
			g.use(func(r row) float64 { return r.CPU }), g.use(func(r row) float64 { return r.Clock }),
			g.use(func(r row) float64 { return r.VRAM }), g.use(func(r row) float64 { return r.Free }))
	}
	if len(g.captured) == 0 {
		return
	}
	created, replaced := 0, 0
	for _, r := range g.captured {
		replaced += int(r.Skip)
		if r.Made {
			created++
		}
	}
	fmt.Fprintf(out, "Prism   %d captured   %d created   %d replaced by newer ones", len(g.captured), created, replaced)
	if g.during > 0 {
		fmt.Fprintf(out, "   %.1f per second on screen", g.shown*1000/g.during)
	}
	fmt.Fprintln(out)
	line("wait before start", collect(g.captured, func(r row) float64 { return max(0, r.T-r.Arr) }))
	line("processor", collect(g.captured, func(r row) float64 { return r.CPU }))
	line("capture to screen", g.latency)
	line("GPU motion", collect(g.gpu, func(r row) float64 { return r.Motion }))
	line("GPU upscaling", collect(g.gpu, func(r row) float64 { return r.Upscale }))
	line("GPU created frame", collect(g.gpu, func(r row) float64 { return r.Make }))
	line("GPU scaling", collect(g.gpu, func(r row) float64 { return r.Scale }))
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

func summarize(rows []row, out io.Writer) {
	if card := strings.TrimSpace(rows[0].GPU + "   " + rows[0].Driver); card != "" {
		fmt.Fprintln(out, card)
	}
	if !rows[0].Presents {
		fmt.Fprintln(out, "Game frame times were unavailable during this recording.")
	}
	groups, ignored := split(rows)
	for _, g := range groups {
		g.describe(out)
	}
	fmt.Fprintln(out, "\n== Findings")
	notes := findings(groups)
	if len(notes) == 0 {
		notes = []string{"Nothing stands out."}
	}
	if ignored > 0 {
		notes = append(notes, fmt.Sprintf("Ignored %d s with the game in the background.", ignored))
	}
	for _, note := range notes {
		fmt.Fprintln(out, "-", note)
	}
}
