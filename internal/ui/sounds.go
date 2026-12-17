package ui

import (
	rl "github.com/gen2brain/raylib-go/raylib"
)

type soundKind int

const (
	sndMove soundKind = iota
	sndCapture
	sndCastle
	sndPromote
	sndCheck
	sndCheckmated
	sndGameStart
	sndGameEnd
	sndTenSeconds
	sndPremove
	sndCount
)

var soundFiles = [sndCount]string{
	sndMove:       "assets/sounds/move.mp3",
	sndCapture:    "assets/sounds/capture.mp3",
	sndCastle:     "assets/sounds/castle.mp3",
	sndPromote:    "assets/sounds/promote.mp3",
	sndCheck:      "assets/sounds/move-check.mp3",
	sndCheckmated: "assets/sounds/checkmated.mp3",
	sndGameStart:  "assets/sounds/game-start.mp3",
	sndGameEnd:    "assets/sounds/game-end.mp3",
	sndTenSeconds: "assets/sounds/tenseconds.mp3",
	sndPremove:    "assets/sounds/premove.mp3",
}

// Sounds manages loaded Raylib sound effects from assets/sounds/.
type Sounds struct {
	items  [sndCount]rl.Sound
	loaded [sndCount]bool
	muted  bool
	volume float32
}

// Load loads all sound assets after rl.InitAudioDevice().
func (s *Sounds) Load() {
	if s.volume <= 0 && !s.muted {
		s.volume = 0.85
	}
	for i, path := range soundFiles {
		snd := rl.LoadSound(path)
		if snd.FrameCount > 0 {
			s.items[i] = snd
			s.loaded[i] = true
			rl.SetSoundVolume(s.items[i], s.effectiveVolume())
		}
	}
}

// SetMuted enables or disables sound playback.
func (s *Sounds) SetMuted(m bool) {
	s.muted = m
	s.applyVolume()
}

// SetVolume sets the master sound volume in [0, 1].
func (s *Sounds) SetVolume(v float32) {
	if v < 0 {
		v = 0
	} else if v > 1 {
		v = 1
	}
	s.volume = v
	s.applyVolume()
}

func (s *Sounds) effectiveVolume() float32 {
	if s.muted {
		return 0
	}
	return s.volume
}

func (s *Sounds) applyVolume() {
	vol := s.effectiveVolume()
	for i := range s.items {
		if s.loaded[i] {
			rl.SetSoundVolume(s.items[i], vol)
		}
	}
}

// Unload frees all loaded sound assets before rl.CloseAudioDevice().
func (s *Sounds) Unload() {
	for i := range s.items {
		if s.loaded[i] {
			rl.UnloadSound(s.items[i])
			s.loaded[i] = false
		}
	}
}

// Play plays the given sound effect if loaded and unmuted.
func (s *Sounds) Play(k soundKind) {
	if s.muted || s.volume <= 0 {
		return
	}
	if k >= 0 && k < sndCount && s.loaded[k] {
		rl.PlaySound(s.items[k])
	}
}
