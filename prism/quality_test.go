package main

import (
	"strings"
	"testing"
)

// Wherever a created image lies between two real ones, it has to beat a plain
// mix of them clearly.
func TestQuality(t *testing.T) {
	g, err := newGPU(0)
	if err != nil {
		t.Skip(err)
	}
	defer g.close()
	// Most games smooth their edges and move by fractions of a pixel.
	soft := shot{name: "soft pan", pan: [2]float64{23, 7}, object: [2]float64{23, 7}, smooth: true}
	for _, s := range append([]shot{soft}, shots...) {
		t.Run(strings.ReplaceAll(s.name, " ", "-"), func(t *testing.T) {
			for _, images := range []int{2, 3, 4} {
				rated, err := quality(g, nil, s, 640, 400, generatePrism, images)
				if err != nil {
					t.Fatal(err)
				}
				for _, r := range rated {
					t.Logf("at %.2f   %.1f dB   plain mix %.1f dB", r.moment, r.score, r.plain)
					if r.score < r.plain+4 {
						t.Errorf("at %.2f: %.1f dB, a plain mix has %.1f dB", r.moment, r.score, r.plain)
					}
				}
			}
			if messages := g.messages(); len(messages) > 0 {
				t.Error(messages[0])
			}
		})
	}
}
