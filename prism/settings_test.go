package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// offering is an app whose graphics card supports these versions of FSR.
func offering(upscalers, generators string) *app {
	list := func(names string) (offered []provider) {
		for _, name := range strings.Fields(names) {
			offered = append(offered, provider{name: name})
		}
		return offered
	}
	return &app{settings: standard, api: &amd{upscalers: list(upscalers), generators: list(generators)}}
}

func TestSettingsChange(t *testing.T) {
	for _, test := range []struct {
		part    string
		want    settings
		rebuild bool
		problem string
	}{
		{`{"sharpness":60}`, settings{"spatial", "off", 4, 60}, false, ""},
		{`{"images":2}`, settings{"spatial", "off", 2, 25}, false, ""},
		{`{"upscaling":"fsr3","frames":"amd","images":3}`, settings{"fsr3", "amd", 3, 25}, true, ""},
		{`{"upscaling":"fsr9"}`, standard, false, "spatial, fsr4, fsr3"},
		{`{"frames":"more"}`, standard, false, "off, prism, amd"},
		{`{"images":5}`, standard, false, "2 to 4"},
		{`{"sharpness":-1}`, standard, false, "0 to 100"},
		{`{"sharpness":101}`, standard, false, "0 to 100"},
		{`{"sharpnes":50}`, standard, false, "sharpnes"},
		{`{"sharpness":"high"}`, standard, false, "sharpness"},
		{`[]`, standard, false, "settings"},
		{``, standard, false, "settings"},
	} {
		t.Setenv("LOCALAPPDATA", t.TempDir())
		a := offering("4.1.2 3.1.6 3.0.4", "3.1.6")
		rebuild, err := a.set(json.RawMessage(test.part))
		if a.settings != test.want || rebuild != test.rebuild {
			t.Errorf("%s: %+v, rebuild %t", test.part, a.settings, rebuild)
		}
		switch {
		case test.problem == "" && err != nil:
			t.Errorf("%s: %v", test.part, err)
		case test.problem != "" && (err == nil || !strings.Contains(err.Error(), test.problem)):
			t.Errorf("%s: the error is %v, without %q", test.part, err, test.problem)
		}
	}
}

func TestSettingsLast(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	if s := loadSettings(); s != standard {
		t.Errorf("without a file: %+v", s)
	}
	a := offering("4.1.2", "3.1.6")
	if _, err := a.set(json.RawMessage(`{"upscaling":"fsr4","frames":"amd","images":3,"sharpness":80}`)); err != nil {
		t.Fatal(err)
	}
	if s := loadSettings(); s != a.settings {
		t.Errorf("read %+v, saved %+v", s, a.settings)
	}
	for text, want := range map[string]settings{
		`{"sharpness":50,"future":true}`:    {"spatial", "off", 4, 50}, // from a later version
		`{"sharpness":`:                     standard,
		`{"images":9,"sharpness":-7}`:       {"spatial", "off", 4, 0},
		`{"images":0,"sharpness":1000}`:     {"spatial", "off", 2, 100},
		`{"upscaling":"fsr4","images":"x"}`: standard,
	} {
		if err := os.WriteFile(settingsFile(), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if s := loadSettings(); s != want {
			t.Errorf("%s: %+v, want %+v", text, s, want)
		}
	}
}

// A saved choice can be missing on another card or without AMD's files.
func TestSettingsFitTheCard(t *testing.T) {
	saved := settings{"fsr4", "amd", 3, 50}
	for _, test := range []struct {
		a    *app
		want settings
	}{
		{offering("4.1.2", "3.1.6"), saved},
		{offering("3.1.6", ""), settings{"spatial", "prism", 3, 50}},
		{&app{}, settings{"spatial", "prism", 3, 50}},
	} {
		if s := test.a.fitting(saved); s != test.want {
			t.Errorf("%+v, want %+v", s, test.want)
		}
	}
	if s := (&app{}).fitting(settings{"cubic", "all", 4, 25}); s != standard {
		t.Errorf("unknown names became %+v", s)
	}
}

func TestSettingsCycle(t *testing.T) {
	cycle := func(a *app, name string, pick func(settings) any, want ...any) {
		t.Helper()
		for i, w := range want {
			a.settings = a.next(name)
			if got := pick(a.settings); got != w {
				t.Errorf("%s, step %d: %v, want %v", name, i+1, got, w)
			}
		}
	}
	upscaling := func(s settings) any { return s.Upscaling }
	frames := func(s settings) any { return s.Frames }
	sharpness := func(s settings) any { return s.Sharpness }
	cycle(offering("4.1.2 3.1.6 2.3.4", ""), "upscaling", upscaling, "fsr4", "fsr3", "fsr2", "spatial")
	cycle(&app{settings: standard}, "upscaling", upscaling, "spatial")
	cycle(offering("", "3.1.6"), "frames", frames, "prism", "amd", "off")
	cycle(&app{settings: standard}, "frames", frames, "prism", "off", "prism")
	cycle(&app{settings: standard}, "sharpness", sharpness, 50, 75, 100, 0, 25)
	cycle(&app{settings: settings{"spatial", "off", 4, 60}}, "sharpness", sharpness, 75)
}
