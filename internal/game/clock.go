package game

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// TimeControl configures initial time, per-move increment, and simple delay for each player.
type TimeControl struct {
	Initial   time.Duration
	Increment time.Duration
	Delay     time.Duration
	Untimed   bool
}

// Common time control presets.
func TimeUntimed() TimeControl { return TimeControl{Untimed: true} }
func Time1Plus5() TimeControl {
	return TimeControl{Initial: 1 * time.Minute, Increment: 5 * time.Second}
}
func Time5Plus3() TimeControl {
	return TimeControl{Initial: 5 * time.Minute, Increment: 3 * time.Second}
}
func Time10Plus0() TimeControl { return TimeControl{Initial: 10 * time.Minute} }

// String formats the time control (e.g. "1+5d", "5+3", "10+0", "untimed").
func (tc TimeControl) String() string {
	if tc.Untimed {
		return "untimed"
	}
	mins := int(tc.Initial / time.Minute)
	if tc.Delay > 0 {
		del := int(tc.Delay / time.Second)
		return fmt.Sprintf("%d+%dd", mins, del)
	}
	inc := int(tc.Increment / time.Second)
	return fmt.Sprintf("%d+%d", mins, inc)
}

// ParseTimeControl parses strings like "1+5d", "5+3", "10+0", or "untimed".
func ParseTimeControl(s string) (TimeControl, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" || s == "untimed" {
		return TimeUntimed(), nil
	}
	parts := strings.Split(s, "+")
	if len(parts) != 2 {
		return TimeControl{}, fmt.Errorf("invalid time control %q", s)
	}
	mins, err := strconv.Atoi(parts[0])
	if err != nil || mins < 0 {
		return TimeControl{}, fmt.Errorf("invalid minutes in %q", s)
	}
	if strings.HasSuffix(parts[1], "d") {
		delStr := strings.TrimSuffix(parts[1], "d")
		del, err := strconv.Atoi(delStr)
		if err != nil || del < 0 {
			return TimeControl{}, fmt.Errorf("invalid delay in %q", s)
		}
		return TimeControl{
			Initial: time.Duration(mins) * time.Minute,
			Delay:   time.Duration(del) * time.Second,
		}, nil
	}
	inc, err := strconv.Atoi(parts[1])
	if err != nil || inc < 0 {
		return TimeControl{}, fmt.Errorf("invalid increment in %q", s)
	}
	return TimeControl{
		Initial:   time.Duration(mins) * time.Minute,
		Increment: time.Duration(inc) * time.Second,
	}, nil
}

// Clock tracks per-player remaining time and active turn simple delay.
type Clock struct {
	Control        TimeControl
	Remaining      [PlayerCount]time.Duration
	DelayRemaining time.Duration
	Running        bool
}

// NewClock initializes all four player clocks from tc.
func NewClock(tc TimeControl) *Clock {
	c := &Clock{
		Control:        tc,
		DelayRemaining: tc.Delay,
		Running:        !tc.Untimed,
	}
	if !tc.Untimed {
		for p := Player(0); p < PlayerCount; p++ {
			c.Remaining[p] = tc.Initial
		}
	}
	return c
}

// Tick advances the active player's delay (if any) and then their main clock.
func (c *Clock) Tick(dtSeconds float64, g *Game) (flagged Player, didFlag bool) {
	if c == nil || c.Control.Untimed || !c.Running || g == nil || g.GameOver || dtSeconds <= 0 {
		return 0, false
	}
	active := g.Turn
	if g.Eliminated[active] || g.Resigned[active] {
		return 0, false
	}
	dt := time.Duration(dtSeconds * float64(time.Second))
	if c.DelayRemaining > 0 {
		if dt <= c.DelayRemaining {
			c.DelayRemaining -= dt
			return 0, false
		}
		dt -= c.DelayRemaining
		c.DelayRemaining = 0
	}

	c.Remaining[active] -= dt
	if c.Remaining[active] <= 0 {
		c.Remaining[active] = 0
		g.HandleTimeout(active)
		if g.GameOver {
			c.Running = false
		} else {
			c.DelayRemaining = c.Control.Delay
		}
		return active, true
	}
	return 0, false
}

// OnMoveCompleted adds the per-move increment to mover and resets the delay for the next turn.
func (c *Clock) OnMoveCompleted(mover Player) {
	if c == nil || c.Control.Untimed {
		return
	}
	c.Remaining[mover] += c.Control.Increment
	c.DelayRemaining = c.Control.Delay
}
