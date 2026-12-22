package main

import "math"

// pace spreads images over the refreshes of the display. Windows composes a
// captured image at one refresh and the next one some refreshes later. Every
// refresh in between gets an image of its own, up to the limit.
type pace struct {
	refresh  float64 // milliseconds
	limit    int     // most images per captured one, itself included
	interval float64 // smoothed time between captured images
	room     bool    // refreshes stay empty without created images
	unused   int     // images since the queue last ran empty
}

// update learns the pace of the game from the time since the previous image.
func (p *pace) update(elapsed float64, reset bool) {
	if reset || p.interval == 0 {
		p.interval = elapsed
	}
	p.interval += (elapsed - p.interval) * .1
	limit := 1.25
	if p.room {
		limit = 1.15 // do not flicker around the limit
	}
	p.room = p.limit > 1 && p.interval >= limit*p.refresh
}

// reserve is how many images may still wait when a new one is taken. One keeps
// uneven games from leaving a refresh empty.
func (p *pace) reserve() int {
	if p.room {
		return 1
	}
	return 0
}

// plan is how one captured image and those created before it share the
// refreshes since the previous one.
type plan struct{ images, refreshes int }

func (p *pace) plan(elapsed float64, waiting int) plan {
	if !p.room {
		return plan{1, 1}
	}
	// A longer pause than usual already passed. Filling it would only add delay.
	usual := int(p.interval/p.refresh + 1.5)
	covered := max(1, min(int(math.Round(elapsed/p.refresh)), usual))
	if p.unused++; waiting == 0 {
		p.unused = 0
	}
	// A reserve nobody needs is only delay. Leave out one refresh to end it.
	const patience = 60
	if p.unused >= patience && covered > 1 {
		p.unused = 0
		covered--
	}
	return plan{min(covered, p.limit), covered}
}

// at is the refresh of an image, counted from the first one.
func (p plan) at(i int) int { return i * p.refreshes / p.images }

// moment is what an image shows: 0 is the previous captured image, 1 the new one.
func (p plan) moment(i int) float32 {
	return 1 - float32(p.at(p.images-1)-p.at(i))/float32(p.refreshes)
}

// hold is how many refreshes the image before this one stays visible.
func (p plan) hold(i int) uint32 {
	if i == 0 {
		return 1
	}
	return uint32(p.at(i) - p.at(i-1))
}
