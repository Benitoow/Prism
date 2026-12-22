package main

// levels are both images at 1/2, 1/4, 1/8 and 1/16 of the captured size.
const levels = 4

// motion compares the last two captured images. AMD's features and Prism's own
// frame generation both build on it.
type motion struct {
	g       *gpu
	size    [2]uint32
	both    [levels]*texture
	pyramid [2]uintptr // by slot of the newer image
}

func newMotion(g *gpu, slots *[2]slot) *motion {
	m := &motion{g: g, size: [2]uint32{slots[0].input.width, slots[0].input.height}}
	// Textures start readable. The first passes bind some before writing them.
	for level := range levels {
		w, h := m.grid(level)
		m.both[level] = g.texture(formatRGB10, w, h, flagUnordered, stateComputeRead)
	}
	for i := range slots {
		m.pyramid[i] = g.table([]*texture{slots[i].input, slots[i^1].input}, m.both[:])
	}
	return m
}

// grid returns the size of a level. Odd sizes round up.
func (m *motion) grid(level int) (w, h uint32) {
	round := uint32(2)<<level - 1
	return (m.size[0] + round) >> (level + 1), (m.size[1] + round) >> (level + 1)
}

// read prepares both images. The slot holds the newer one.
func (m *motion) read(slot int) {
	w, h := m.grid(0)
	m.g.transition(stateUnordered, m.both[:]...)
	m.g.run("pyramid", params{size: m.size}, m.pyramid[slot], w, h)
	m.g.transition(stateComputeRead, m.both[:]...)
}

// track holds the motion as seen from one moment between the two images.
type track struct {
	*motion
	anchor float32 // the moment: 0 is the older image, 1 the newer one
	blocks [levels]*texture
	filled [2]*texture // the previous motion starts the next search
	detail *texture    // motion at half size
	search [2][levels]uintptr
	fill   [2]uintptr
	refine [2]uintptr
}

func (m *motion) track() *track {
	g, t := m.g, &track{motion: m}
	for level := range levels {
		w, h := m.grid(level)
		t.blocks[level] = g.texture(formatRGBA16F, (w+3)/4, (h+3)/4, flagUnordered, stateComputeRead)
	}
	for i := range t.filled {
		t.filled[i] = g.texture(formatRGBA16F, t.blocks[0].width, t.blocks[0].height, flagUnordered, stateComputeRead)
	}
	w, h := m.grid(0)
	t.detail = g.texture(formatRGBA16F, w, h, flagUnordered, stateComputeRead)
	for i := range t.filled {
		last := t.filled[i^1]
		for level := range levels {
			coarse := last // unused by the coarsest level
			if level < levels-1 {
				coarse = t.blocks[level+1]
			}
			t.search[i][level] = g.table([]*texture{m.both[level], coarse, last}, []*texture{t.blocks[level]})
		}
		t.fill[i] = g.table([]*texture{m.both[0], t.blocks[0]}, []*texture{t.filled[i]})
		t.refine[i] = g.table([]*texture{m.both[0], t.filled[i]}, []*texture{t.detail})
	}
	return t
}

// find follows the content from the other slot's image to this one, as seen
// from a moment between them.
func (t *track) find(slot int, moment float32) {
	t.anchor = moment
	t.pass("explore", levels-1, t.search[slot][levels-1], t.blocks[levels-1])
	for level := levels - 2; level >= 0; level-- {
		t.pass("search", level, t.search[slot][level], t.blocks[level])
	}
	t.pass("fill", 0, t.fill[slot], t.filled[slot])
	t.pass("refine", 0, t.refine[slot], t.detail)
}

func (t *track) pass(name string, level int, table uintptr, out *texture) {
	g := t.g
	p := params{target: [2]uint32{out.width, out.height}, scale: float32(int(2) << level), anchor: t.anchor}
	p.size[0], p.size[1] = t.grid(level)
	g.transition(stateUnordered, out)
	if name == "explore" { // one group per block
		g.runGroups(name, p, table, out.width, out.height)
	} else {
		g.run(name, p, table, out.width, out.height)
	}
	g.transition(stateComputeRead, out)
}
