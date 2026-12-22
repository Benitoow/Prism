package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// journal imitates 12 seconds of a game at 40 fps without Prism and 12 more
// with it, on a 120 Hz display. One second in the background separates them.
func journal(t *testing.T, form int) string {
	var b strings.Builder
	line := func(format string, values ...any) { fmt.Fprintf(&b, format+"\n", values...) }
	line(`{"k":"start","t":0,"schema":%d,"presents":true,"gpu":"Card","driver":"1.2"}`, form)
	sample := func(second int, focus bool, game, prism int) {
		line(`{"k":"s","t":%d,"w":1920,"h":1200,"fg":%t,"hz":120,"dw":2880,"dh":1800,"sw":2880,"sh":1800,`+
			`"game":%d,"prism":%d,"dwm":2,"other":0}`, second*1000, focus, game, prism)
	}
	sample(0, true, 60, 0)
	image := 0
	for second := range 25 {
		on := second > 12
		if second == 13 {
			line(`{"k":"on","t":13000,"mode":"Spatial","frames":"Prism","w":1920,"h":1200,"ow":2880,"oh":1800,"sharp":25}`)
		}
		for i := range 40 {
			at := second*1000 + i*25
			line(`{"k":"p","t":%d,"b":0.5,"v":0}`, at)
			if !on {
				continue
			}
			// Three refreshes per game frame, two of them with created images.
			// The statistics tell of the image captured one frame earlier.
			shown := 0
			if image > 0 {
				shown = image*3 - 2
			}
			line(`{"k":"f","id":%d,"t":%d,"arr":%d,"cap":%d,"skip":0,"cpu":1.5,"made":2,"span":3,"wait":1,"pc":%d,"sc":%d,"st":%d,"behind":0}`,
				image, at+1, at, at-5, image*3+1, shown, at+10)
			image++
		}
		if on {
			sample(second+1, true, 62, 11)
		} else {
			sample(second+1, second != 11, 60, 0)
		}
	}
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	if err := os.WriteFile(path, []byte(b.String()+`{"k":"p","t":99`), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReport(t *testing.T) {
	path := journal(t, schema)
	a, err := analyze(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Groups) != 2 || a.Ignored != 1 || a.GPU != "Card" || !a.Presents {
		t.Fatalf("read as %+v", a)
	}
	plain, prism := a.Groups[0], a.Groups[1]
	near := func(name string, got, want float64) {
		if math.Abs(got-want) > .01*want {
			t.Errorf("%s: %.2f, want %.2f", name, got, want)
		}
	}
	near("game without Prism", plain.Game.FPS, 40)
	near("game with Prism", prism.Game.FPS, 40)
	near("images on screen", prism.Prism.Shown, 120)
	near("load of Prism", prism.System.Prism, 11)
	if plain.Upscaling != "" || plain.Prism != nil {
		t.Errorf("the first part used %q", plain.Upscaling)
	}
	if prism.Target != [2]uint32{2880, 1800} || prism.Prism.Created != 2*prism.Prism.Captured {
		t.Errorf("the second part: %+v, %+v", prism, prism.Prism)
	}
	for _, v := range prism.Times {
		if v.Name == "capture to screen" {
			near("delay", v.P50, 40) // captured 5 ms before a frame, shown 10 ms after the next
		}
	}
	if !strings.Contains(strings.Join(a.Findings, " "), "from 40.0 to 40.0 fps") {
		t.Errorf("findings: %q", a.Findings)
	}
	// Programs get the same values as people.
	if _, err := json.Marshal(a); err != nil {
		t.Error(err)
	}
	var text strings.Builder
	if err := printReport(path, &text); err != nil {
		t.Error(err)
	}
	for _, part := range []string{"Spatial + FG Prism at 1920 x 1200 to 2880 x 1800", "40.0 fps", "120.0 per second on screen", "Ignored 1 s"} {
		if !strings.Contains(text.String(), part) {
			t.Errorf("%q is missing in\n%s", part, text.String())
		}
	}
}

func TestReportRefusesOldRecordings(t *testing.T) {
	for _, form := range []int{0, schema - 1, schema + 1} {
		if _, err := analyze(journal(t, form)); err == nil || !strings.Contains(err.Error(), "version") {
			t.Errorf("schema %d: %v", form, err)
		}
	}
}

func TestFit(t *testing.T) {
	for _, test := range []struct{ game, display, target, padding [2]uint32 }{
		{[2]uint32{1920, 1200}, [2]uint32{2880, 1800}, [2]uint32{2880, 1800}, [2]uint32{0, 0}},
		{[2]uint32{1920, 1080}, [2]uint32{2880, 1800}, [2]uint32{2880, 1620}, [2]uint32{0, 90}},
		{[2]uint32{1024, 768}, [2]uint32{1920, 1080}, [2]uint32{1440, 1080}, [2]uint32{240, 0}},
		{[2]uint32{2560, 1440}, [2]uint32{2560, 1440}, [2]uint32{2560, 1440}, [2]uint32{0, 0}},
		{[2]uint32{1366, 768}, [2]uint32{1920, 1080}, [2]uint32{1920, 1079}, [2]uint32{0, 0}},
		{[2]uint32{801, 601}, [2]uint32{1920, 1080}, [2]uint32{1439, 1080}, [2]uint32{240, 0}},
		{[2]uint32{3440, 1440}, [2]uint32{1920, 1080}, [2]uint32{1920, 804}, [2]uint32{0, 138}},
	} {
		p := fit(test.game[0], test.game[1], test.display[0], test.display[1])
		if p.size != test.game || p.target != test.target || p.padding != test.padding {
			t.Errorf("%v on %v: %v with padding %v, want %v with %v", test.game, test.display, p.target, p.padding, test.target, test.padding)
		}
	}
}
