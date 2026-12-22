package main

// meter sums up a projection for the program in control, about once a second.
type meter struct {
	begin             int64 // QPC
	captured, created int
	spent             timings
	delay             float64
	delays            int
	on, before        shown
	taken             [16]struct { // capture times by number of the shown image
		present uint32
		at      float64 // milliseconds
	}
}

// statistics are average values since the previous ones. Zero is unknown.
type statistics struct {
	Captured float64 `json:"captured"` // images per second
	Created  float64 `json:"created"`
	Shown    float64 `json:"shown"`
	Refresh  uint32  `json:"refresh"`
	Delay    float64 `json:"delay"` // milliseconds from capture to screen
	GPU      struct {
		Motion  float64 `json:"motion"` // milliseconds per captured image
		Upscale float64 `json:"upscale"`
		Create  float64 `json:"create"`
		Scale   float64 `json:"scale"`
	} `json:"gpu"`
}

func (m *meter) add(f *frame, created int, spent timings, o *overlay, refresh float64) {
	m.captured++
	m.created += created
	for i, v := range spent {
		m.spent[i] += v
	}
	last := o.last()
	entry := &m.taken[last%uint32(len(m.taken))]
	entry.present, entry.at = last, float64(f.time)/10000
	on := o.statistics()
	if on.present == 0 || on.present == m.on.present {
		return
	}
	if m.before.present == 0 {
		m.before = on
	}
	m.on = on
	// Only captured images are known. Created ones show an earlier moment.
	if entry = &m.taken[on.present%uint32(len(m.taken))]; entry.present == on.present {
		if delay := milliseconds(on.time) - float64(on.behind)*refresh - entry.at; delay < 1000 {
			m.delay += max(delay, refresh)
			m.delays++
		}
	}
}

// read returns the averages and starts over.
func (m *meter) read(now int64, refresh uint32) (s statistics) {
	seconds := milliseconds(now-m.begin) / 1000
	images := float64(max(m.captured, 1))
	s.Captured, s.Created, s.Refresh = float64(m.captured)/seconds, float64(m.created)/seconds, refresh
	if span := milliseconds(m.on.time - m.before.time); span > 0 && m.on.present > m.before.present {
		s.Shown = float64(m.on.present-m.before.present) * 1000 / span
	}
	if m.delays > 0 {
		s.Delay = m.delay / float64(m.delays)
	}
	s.GPU.Motion, s.GPU.Upscale = m.spent[spanMotion]/images, m.spent[spanUpscale]/images
	s.GPU.Create, s.GPU.Scale = m.spent[spanGenerate]/images, m.spent[spanEnlarge]/images
	*m = meter{begin: now, before: m.on, on: m.on, taken: m.taken}
	return s
}
