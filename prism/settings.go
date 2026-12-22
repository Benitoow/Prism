package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// settings are the user's choices. The settings file and other programs use
// these names, so they stay the same between versions.
type settings struct {
	Upscaling string `json:"upscaling"` // spatial, or a generation of FSR such as fsr4
	Frames    string `json:"frames"`    // off, prism or amd
	Images    int    `json:"images"`    // most images for each captured one, with Prism's frame generation
	Sharpness int    `json:"sharpness"` // percent
}

const (
	spatial     = "spatial"
	framesOff   = "off"
	framesPrism = "prism"
	framesAMD   = "amd"
)

const fewestImages = 2

var standard = settings{spatial, framesOff, mostImages, 25}

// choice is one value of a setting and what people call it.
type choice struct {
	Name  string `json:"name"`
	Label string `json:"label"`
}

// upscalings lists what this graphics card offers.
func (a *app) upscalings() []choice {
	list := []choice{{spatial, "Spatial"}}
	if a.api != nil {
		for _, v := range a.api.upscalers {
			if find(list, v.generation()) == nil {
				list = append(list, choice{v.generation(), "FSR " + v.name})
			}
		}
	}
	return list
}

func (a *app) generators() []choice {
	list := []choice{{framesOff, "Off"}, {framesPrism, "Prism"}}
	if a.api != nil && len(a.api.generators) > 0 {
		list = append(list, choice{framesAMD, "AMD " + a.api.generators[0].name})
	}
	return list
}

func find(list []choice, name string) *choice {
	if i := slices.IndexFunc(list, func(c choice) bool { return c.Name == name }); i >= 0 {
		return &list[i]
	}
	return nil
}

func (a *app) check(s settings) error {
	for _, c := range []struct {
		setting, value string
		offered        []choice
	}{{"upscaling", s.Upscaling, a.upscalings()}, {"frames", s.Frames, a.generators()}} {
		if find(c.offered, c.value) != nil {
			continue
		}
		var names []string
		for _, o := range c.offered {
			names = append(names, o.Name)
		}
		return fmt.Errorf("%s has to be one of %s here", c.setting, strings.Join(names, ", "))
	}
	if s.Images < fewestImages || s.Images > mostImages {
		return fmt.Errorf("images has to be from %d to %d", fewestImages, mostImages)
	}
	if s.Sharpness < 0 || s.Sharpness > 100 {
		return fmt.Errorf("sharpness has to be from 0 to 100")
	}
	return nil
}

// set changes the settings named in a JSON object. It reports whether the
// pipeline has to be rebuilt.
func (a *app) set(part json.RawMessage) (rebuild bool, err error) {
	s := a.settings
	reader := json.NewDecoder(bytes.NewReader(part))
	reader.DisallowUnknownFields()
	if err := reader.Decode(&s); err != nil {
		return false, fmt.Errorf("settings: %w", err)
	}
	if err := a.check(s); err != nil {
		return false, err
	}
	return a.apply(s), nil
}

// apply uses and saves settings that passed check.
func (a *app) apply(s settings) (rebuild bool) {
	rebuild = s.Upscaling != a.Upscaling || s.Frames != a.Frames
	a.settings = s
	saveSettings(s)
	return rebuild
}

// next moves one setting to its following value, as the hotkeys do.
func (a *app) next(setting string) settings {
	s := a.settings
	following := func(list []choice, name string) string {
		i := slices.IndexFunc(list, func(c choice) bool { return c.Name == name })
		return list[(i+1)%len(list)].Name
	}
	switch setting {
	case "upscaling":
		s.Upscaling = following(a.upscalings(), s.Upscaling)
	case "frames":
		s.Frames = following(a.generators(), s.Frames)
	case "sharpness":
		const step = 25
		if s.Sharpness += step - s.Sharpness%step; s.Sharpness > 100 {
			s.Sharpness = 0
		}
	}
	return s
}

// fitting replaces choices that this graphics card does not offer.
func (a *app) fitting(s settings) settings {
	if find(a.upscalings(), s.Upscaling) == nil {
		s.Upscaling = spatial
	}
	if find(a.generators(), s.Frames) == nil {
		if s.Frames == framesAMD {
			s.Frames = framesPrism
		} else {
			s.Frames = framesOff
		}
	}
	return s
}

// describe names the settings in one line.
func (a *app) describe() string {
	return fmt.Sprintf("%s | frame generation %s | sharpness %d%%",
		find(a.upscalings(), a.Upscaling).Label, find(a.generators(), a.Frames).Label, a.Sharpness)
}

func settingsFile() string { return filepath.Join(os.Getenv("LOCALAPPDATA"), "Prism", "settings.json") }

// loadSettings reads the saved settings. A missing or damaged file counts as
// none, and numbers out of range move to the nearest valid one.
func loadSettings() settings {
	s := standard
	data, err := os.ReadFile(settingsFile())
	if err != nil || json.Unmarshal(data, &s) != nil {
		return standard
	}
	s.Images = min(max(s.Images, fewestImages), mostImages)
	s.Sharpness = min(max(s.Sharpness, 0), 100)
	return s
}

// saveSettings replaces the file in one step, so a crash cannot damage it.
// Prism works without the file, so problems are ignored.
func saveSettings(s settings) {
	data, _ := json.MarshalIndent(s, "", "  ")
	path := settingsFile()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if os.WriteFile(path+".new", append(data, '\n'), 0o644) == nil {
		os.Rename(path+".new", path)
	}
}
