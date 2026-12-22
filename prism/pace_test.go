package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
)

// screening is what a virtual display showed, one entry per refresh.
type screening struct {
	hz       float64
	content  []float64 // game time of the image on screen, in milliseconds
	fresh    []bool    // the image appeared at this refresh
	at       []float64 // when captured images appeared
	delay    []float64 // and the time since the game had drawn them
	replaced int       // captured images nobody saw
}

// play imitates Windows. At every refresh it shows the next waiting image and
// composes the newest one of the game. Prism then takes the composed image,
// like session.run and session.step do.
func play(frames []float64, hz float64, limit int) screening {
	type image struct {
		content  float64
		drawn    float64 // zero for created images
		interval int
	}
	type composed struct{ content, at float64 }
	const held = 2 // images the capture keeps, see capture.go
	refresh := 1000 / hz
	s, p := screening{hz: hz}, pace{refresh: refresh, limit: limit}
	var (
		queue   []image
		pool    []composed
		current image
		last    composed // processed before
		shownAt = -1
		next    int // first game image not composed yet
	)
	for j := 0; next < len(frames); j++ {
		now := float64(j) * refresh
		appeared := len(queue) > 0 && j-shownAt >= queue[0].interval
		if appeared {
			current, queue, shownAt = queue[0], queue[1:], j
			if current.drawn > 0 {
				s.at, s.delay = append(s.at, now), append(s.delay, now-current.drawn)
			}
		}
		s.content, s.fresh = append(s.content, current.content), append(s.fresh, appeared)
		newest := next
		for newest < len(frames) && frames[newest] <= now {
			newest++
		}
		if newest > next {
			if len(pool) < held {
				pool = append(pool, composed{frames[newest-1], now})
			}
			next = newest
		}
		if len(pool) == 0 || len(queue) > p.reserve() {
			continue
		}
		taken, skipped := pool[len(pool)-1], len(pool)-1
		pool = nil
		s.replaced += skipped
		elapsed := taken.at - last.at
		reset := last.at == 0 || elapsed > 100
		if reset {
			elapsed = 1000. / 60
		}
		p.update(elapsed/float64(1+skipped), reset)
		plan := p.plan(elapsed, len(queue))
		if reset {
			plan.images = 1
		}
		for i := range plan.images {
			made := image{interval: int(plan.hold(i)),
				content: last.content + float64(plan.moment(i))*(taken.content-last.content)}
			if i == plan.images-1 {
				made.drawn = taken.content
			}
			queue = append(queue, made)
		}
		last = taken
	}
	return s
}

// settled leaves out the first second.
func (s screening) settled() screening {
	first := 0
	for s.at[first] < 1000 {
		first++
	}
	s.content, s.fresh = s.content[int(s.hz):], s.fresh[int(s.hz):]
	s.at, s.delay = s.at[first:], s.delay[first:]
	return s
}

// rate is how many different images appeared per second.
func (s screening) rate() float64 {
	count := 0.
	for _, fresh := range s.fresh {
		if fresh {
			count++
		}
	}
	return count / float64(len(s.fresh)) * s.hz
}

// judder is how far motion per refresh strays from an even pace, in
// milliseconds of game time.
func (s screening) judder() float64 {
	sum := 0.
	for i := 1; i < len(s.content); i++ {
		d := s.content[i] - s.content[i-1] - 1000/s.hz
		sum += d * d
	}
	return math.Sqrt(sum / float64(len(s.content)-1))
}

func (s screening) String() string {
	return fmt.Sprintf("%.1f per second, judder %.2f ms, delay %.1f ms, %d replaced", s.rate(), s.judder(), mean(s.delay), s.replaced)
}

// game returns when a game draws its images. Noise is a share of the interval.
func game(fps, seconds, noise float64) (times []float64) {
	random := rand.New(rand.NewPCG(1, 2))
	for i := range int(fps * seconds) {
		times = append(times, 1000/fps*(float64(i)+1.3+noise*(random.Float64()-.5)))
	}
	return times
}

func TestPaceFillsEveryRefresh(t *testing.T) {
	for _, test := range []struct {
		fps, hz float64
		limit   int
		rate    float64 // images per second on screen
	}{
		{30, 120, 4, 120}, {40, 120, 4, 120}, {40, 120, 3, 120}, {50, 120, 3, 120}, {60, 120, 2, 120},
		{70, 120, 3, 120}, {80, 120, 3, 120}, {90, 120, 3, 120}, {55, 165, 4, 165}, {60, 240, 4, 240}, {48, 144, 4, 144},
		{40, 60, 4, 60}, {30, 60, 4, 60}, {72, 144, 2, 144},
		{30, 120, 2, 60}, {30, 120, 3, 90}, {60, 240, 2, 120}, // the limit leaves refreshes empty
		{120, 120, 4, 120}, {144, 120, 4, 120}, {60, 60, 4, 60}, {200, 120, 4, 120}, // nothing to fill
		{40, 120, 1, 40}, {60, 120, 1, 60}, // frame generation is off
	} {
		t.Run(fmt.Sprintf("%g fps at %g Hz up to %d", test.fps, test.hz, test.limit), func(t *testing.T) {
			s := play(game(test.fps, 12, 0), test.hz, test.limit).settled()
			t.Log(s)
			if s.rate() < test.rate*.985 {
				t.Errorf("%.1f images per second, want %.0f", s.rate(), test.rate)
			}
			if test.fps < test.hz && s.replaced > 2 {
				t.Errorf("%d captured images were replaced", s.replaced)
			}
			// One interval between images, one refresh each for the composition,
			// the reserve and the display.
			if most := 1000/test.fps + 3000/test.hz; mean(s.delay) > most {
				t.Errorf("images appear after %.1f ms, want at most %.1f", mean(s.delay), most)
			}
		})
	}
}

// Real games draw unevenly.
func TestPaceBridgesNoise(t *testing.T) {
	for _, fps := range []float64{35, 45, 55, 65} {
		t.Run(fmt.Sprintf("%g fps", fps), func(t *testing.T) {
			const hz = 120
			s := play(game(fps, 20, .4), hz, 4).settled()
			plain := play(game(fps, 20, .4), hz, 1).settled()
			t.Log(s, "| without created images", plain)
			if s.rate() < .93*hz {
				t.Errorf("%.1f images per second, want almost %d", s.rate(), hz)
			}
			if s.judder() > .6*plain.judder() {
				t.Errorf("judder %.2f ms, without created images %.2f", s.judder(), plain.judder())
			}
		})
	}
}

// After a stutter the delay has to return to what it was.
func TestPaceRecovers(t *testing.T) {
	for _, gap := range []float64{50, 90, 300} {
		t.Run(fmt.Sprintf("%g ms", gap), func(t *testing.T) {
			frames := game(50, 12, 0)
			for i := range frames[300:] {
				frames[300+i] += gap
			}
			s := play(frames, 120, 4).settled()
			var before, after []float64
			for i, at := range s.at {
				switch {
				case at < frames[299]:
					before = append(before, s.delay[i])
				case at > frames[300]+1000:
					after = append(after, s.delay[i])
				}
			}
			t.Logf("delay %.1f ms before, %.1f ms after", mean(before), mean(after))
			if mean(after) > mean(before)+1 {
				t.Errorf("the delay grew from %.1f to %.1f ms", mean(before), mean(after))
			}
		})
	}
}
