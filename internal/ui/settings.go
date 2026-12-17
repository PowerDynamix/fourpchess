package ui

import (
	"encoding/json"
	"fmt"
	"os"

	rl "github.com/gen2brain/raylib-go/raylib"

	"fourpchess/internal/game"
)

const settingsFilePath = "settings.json"

// UserSettings holds persistent audio, visual, and gameplay preferences.
type UserSettings struct {
	SoundEnabled      bool    `json:"sound_enabled"`
	MasterVolume      float32 `json:"master_volume"`
	ThemeIdx          int     `json:"theme_idx"`
	MoveAnimDuration  float32 `json:"move_anim_duration"`
	BotThinkDelay     float32 `json:"bot_think_delay"`
	ShowLegalMoves    bool    `json:"show_legal_moves"`
	FollowTurnDefault bool    `json:"follow_turn_default"`
	DisableTimers     bool    `json:"disable_timers"`
	AutoSaveReplays   bool    `json:"auto_save_replays"`
	Fullscreen        bool    `json:"fullscreen"`

	HasSavedLobby  bool                         `json:"has_saved_lobby,omitempty"`
	LobbyMode      game.Mode                    `json:"lobby_mode,omitempty"`
	LobbyTimeIndex int                          `json:"lobby_time_index,omitempty"`
	LobbySeats     [game.PlayerCount]seatOption `json:"lobby_seats,omitempty"`
}

func defaultUserSettings() UserSettings {
	return UserSettings{
		SoundEnabled:      true,
		MasterVolume:      0.85,
		ThemeIdx:          0,
		MoveAnimDuration:  0.15,
		BotThinkDelay:     0.25,
		ShowLegalMoves:    true,
		FollowTurnDefault: false,
		AutoSaveReplays:   true,
	}
}

func loadSettingsFile(path string) UserSettings {
	cfg := defaultUserSettings()
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return defaultUserSettings()
	}
	if cfg.MasterVolume < 0 {
		cfg.MasterVolume = 0
	} else if cfg.MasterVolume > 1 {
		cfg.MasterVolume = 1
	}
	if cfg.ThemeIdx < 0 || cfg.ThemeIdx >= len(boardThemes) {
		cfg.ThemeIdx = 0
	}
	if cfg.MoveAnimDuration < 0 || cfg.MoveAnimDuration > 0.5 {
		cfg.MoveAnimDuration = 0.15
	}
	if cfg.BotThinkDelay < 0.02 || cfg.BotThinkDelay > 1.5 {
		cfg.BotThinkDelay = 0.25
	}
	if cfg.LobbyTimeIndex < 0 || cfg.LobbyTimeIndex >= len(lobbyTimeControls) {
		cfg.LobbyTimeIndex = 0
	}
	if cfg.LobbyMode != game.ModeFFA && cfg.LobbyMode != game.ModeTeams {
		cfg.LobbyMode = game.ModeFFA
	}
	return cfg
}

func saveSettingsFile(path string, cfg UserSettings) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func (a *App) applySettings() {
	a.sounds.SetMuted(!a.settings.SoundEnabled)
	a.sounds.SetVolume(a.settings.MasterVolume)
	if a.settings.ThemeIdx >= 0 && a.settings.ThemeIdx < len(boardThemes) {
		a.lobby.ThemeIdx = a.settings.ThemeIdx
	}
	a.syncWindowFullscreen()
}

func (a *App) syncWindowFullscreen() {
	if !rl.IsWindowReady() {
		return
	}
	isFS := rl.IsWindowFullscreen()
	if a.settings.Fullscreen && !isFS {
		rl.ToggleFullscreen()
		a.width = int32(rl.GetScreenWidth())
		a.height = int32(rl.GetScreenHeight())
	} else if !a.settings.Fullscreen && isFS {
		rl.ToggleFullscreen()
		rl.SetWindowSize(int(defaultWidth), int(defaultHeight))
		a.width = defaultWidth
		a.height = defaultHeight
	}
}

func (a *App) saveLobbyConfig() {
	a.settings.HasSavedLobby = true
	a.settings.LobbyMode = a.lobby.Mode
	a.settings.LobbyTimeIndex = a.lobby.TimeIndex
	a.settings.LobbySeats = a.lobby.Seats
	_ = saveSettingsFile(settingsFilePath, a.settings)
}

func (a *App) saveAndApplySettings() {
	a.applySettings()
	_ = saveSettingsFile(settingsFilePath, a.settings)
}

func (a *App) drawSettingsModal() {
	if rl.IsKeyPressed(rl.KeyEscape) {
		a.settingsOpen = false
		return
	}

	rl.DrawRectangle(0, 0, a.width, a.height, rl.Color{R: 0, G: 0, B: 0, A: 165})

	mw, mh := float32(560), float32(702)
	mx := float32(a.width)/2 - mw/2
	my := float32(a.height)/2 - mh/2

	rl.DrawRectangleRounded(
		rl.Rectangle{X: mx, Y: my, Width: mw, Height: mh},
		0.04, 8, rl.Color{R: 34, G: 38, B: 48, A: 255},
	)
	rl.DrawRectangleRoundedLinesEx(
		rl.Rectangle{X: mx, Y: my, Width: mw, Height: mh},
		0.04, 8, 1.5, rl.Color{R: 85, G: 98, B: 124, A: 255},
	)

	drawText("Sound & Settings", int32(mx)+26, int32(my)+22, 26, rl.RayWhite)

	btnBg := rl.Color{R: 52, G: 58, B: 70, A: 255}
	btnHv := rl.Color{R: 72, G: 80, B: 96, A: 255}
	activeBg := rl.Color{R: 60, G: 130, B: 210, A: 255}
	activeHv := rl.Color{R: 75, G: 148, B: 230, A: 255}
	labelCol := rl.Color{R: 215, G: 222, B: 235, A: 255}

	y := my + 74
	ctrlX := mx + 220

	// 1. Sound Enabled
	drawText("Sound Effects", int32(mx)+26, int32(y)+8, 18, labelCol)
	onBg, onHv := btnBg, btnHv
	offBg, offHv := btnBg, btnHv
	if a.settings.SoundEnabled {
		onBg, onHv = activeBg, activeHv
	} else {
		offBg, offHv = rl.Color{R: 155, G: 65, B: 68, A: 255}, rl.Color{R: 185, G: 80, B: 84, A: 255}
	}
	if drawButton(rl.Rectangle{X: ctrlX, Y: y, Width: 95, Height: 34}, "On", onBg, onHv, rl.RayWhite, 16) {
		a.settings.SoundEnabled = true
		a.saveAndApplySettings()
		a.sounds.Play(sndMove)
	}
	if drawButton(rl.Rectangle{X: ctrlX + 105, Y: y, Width: 95, Height: 34}, "Muted", offBg, offHv, rl.RayWhite, 16) {
		a.settings.SoundEnabled = false
		a.saveAndApplySettings()
	}
	if drawButton(rl.Rectangle{X: ctrlX + 210, Y: y, Width: 100, Height: 34}, "Test", btnBg, btnHv, rl.RayWhite, 16) {
		a.sounds.Play(sndCheck)
	}
	y += 54

	// 2. Master Volume slider
	drawText("Master Volume", int32(mx)+26, int32(y)+6, 18, labelCol)
	if drawButton(rl.Rectangle{X: ctrlX, Y: y, Width: 34, Height: 32}, "-", btnBg, btnHv, rl.RayWhite, 18) {
		a.settings.MasterVolume -= 0.10
		if a.settings.MasterVolume < 0 {
			a.settings.MasterVolume = 0
		}
		a.saveAndApplySettings()
	}

	barRect := rl.Rectangle{X: ctrlX + 42, Y: y + 8, Width: 170, Height: 16}
	rl.DrawRectangleRounded(barRect, 0.4, 4, rl.Color{R: 22, G: 25, B: 32, A: 255})
	fillW := barRect.Width * a.settings.MasterVolume
	if fillW > 0 {
		fillCol := activeBg
		if !a.settings.SoundEnabled {
			fillCol = rl.Color{R: 110, G: 116, B: 128, A: 255}
		}
		rl.DrawRectangleRounded(rl.Rectangle{X: barRect.X, Y: barRect.Y, Width: fillW, Height: barRect.Height}, 0.4, 4, fillCol)
	}
	mouse := rl.GetMousePosition()
	if rl.CheckCollisionPointRec(mouse, rl.Rectangle{X: barRect.X, Y: barRect.Y - 6, Width: barRect.Width, Height: barRect.Height + 12}) &&
		rl.IsMouseButtonDown(rl.MouseButtonLeft) {
		ratio := (mouse.X - barRect.X) / barRect.Width
		if ratio < 0 {
			ratio = 0
		} else if ratio > 1 {
			ratio = 1
		}
		a.settings.MasterVolume = ratio
		a.saveAndApplySettings()
	}

	if drawButton(rl.Rectangle{X: ctrlX + 220, Y: y, Width: 34, Height: 32}, "+", btnBg, btnHv, rl.RayWhite, 18) {
		a.settings.MasterVolume += 0.10
		if a.settings.MasterVolume > 1 {
			a.settings.MasterVolume = 1
		}
		a.saveAndApplySettings()
	}
	volPct := fmt.Sprintf("%d%%", int(a.settings.MasterVolume*100+0.5))
	drawText(volPct, int32(ctrlX)+264, int32(y)+7, 17, rl.RayWhite)
	y += 54

	// 3. Board Theme
	drawText("Board Theme", int32(mx)+26, int32(y)+8, 18, labelCol)
	themeBtnW := float32(98)
	for i, th := range boardThemes {
		bx := ctrlX + float32(i)*(themeBtnW+8)
		bg, hv := btnBg, btnHv
		if a.settings.ThemeIdx == i {
			bg, hv = activeBg, activeHv
		}
		if drawButton(rl.Rectangle{X: bx, Y: y, Width: themeBtnW, Height: 34}, th.Name, bg, hv, rl.RayWhite, 15) {
			a.settings.ThemeIdx = i
			a.saveAndApplySettings()
		}
	}
	y += 54

	// 4. Move Animation Speed
	drawText("Move Animation", int32(mx)+26, int32(y)+8, 18, labelCol)
	animOpts := []struct {
		label string
		dur   float32
	}{
		{"Instant", 0},
		{"Fast", 0.08},
		{"Normal", 0.15},
		{"Slow", 0.28},
	}
	for i, opt := range animOpts {
		bx := ctrlX + float32(i)*78
		bg, hv := btnBg, btnHv
		if absFloat32(a.settings.MoveAnimDuration-opt.dur) < 0.02 {
			bg, hv = activeBg, activeHv
		}
		if drawButton(rl.Rectangle{X: bx, Y: y, Width: 72, Height: 34}, opt.label, bg, hv, rl.RayWhite, 14) {
			a.settings.MoveAnimDuration = opt.dur
			a.saveAndApplySettings()
		}
	}
	y += 54

	// 5. Bot Move Delay
	drawText("Bot Speed", int32(mx)+26, int32(y)+8, 18, labelCol)
	botOpts := []struct {
		label string
		delay float32
	}{
		{"Fast", 0.06},
		{"Normal", 0.25},
		{"Relaxed", 0.50},
	}
	for i, opt := range botOpts {
		bx := ctrlX + float32(i)*104
		bg, hv := btnBg, btnHv
		if absFloat32(a.settings.BotThinkDelay-opt.delay) < 0.04 {
			bg, hv = activeBg, activeHv
		}
		if drawButton(rl.Rectangle{X: bx, Y: y, Width: 96, Height: 34}, opt.label, bg, hv, rl.RayWhite, 15) {
			a.settings.BotThinkDelay = opt.delay
			a.saveAndApplySettings()
		}
	}
	y += 54

	// 6. Legal Move Hints
	drawText("Legal Move Hints", int32(mx)+26, int32(y)+8, 18, labelCol)
	legalOnBg, legalOnHv := btnBg, btnHv
	legalOffBg, legalOffHv := btnBg, btnHv
	if a.settings.ShowLegalMoves {
		legalOnBg, legalOnHv = activeBg, activeHv
	} else {
		legalOffBg, legalOffHv = activeBg, activeHv
	}
	if drawButton(rl.Rectangle{X: ctrlX, Y: y, Width: 95, Height: 34}, "Show", legalOnBg, legalOnHv, rl.RayWhite, 15) {
		a.settings.ShowLegalMoves = true
		a.saveAndApplySettings()
	}
	if drawButton(rl.Rectangle{X: ctrlX + 105, Y: y, Width: 95, Height: 34}, "Hide", legalOffBg, legalOffHv, rl.RayWhite, 15) {
		a.settings.ShowLegalMoves = false
		a.saveAndApplySettings()
	}
	y += 54

	// 7. Auto Follow Turn
	drawText("Auto Follow Turn", int32(mx)+26, int32(y)+8, 18, labelCol)
	folOnBg, folOnHv := btnBg, btnHv
	folOffBg, folOffHv := btnBg, btnHv
	if a.settings.FollowTurnDefault {
		folOnBg, folOnHv = activeBg, activeHv
	} else {
		folOffBg, folOffHv = activeBg, activeHv
	}
	if drawButton(rl.Rectangle{X: ctrlX, Y: y, Width: 95, Height: 34}, "On", folOnBg, folOnHv, rl.RayWhite, 15) {
		a.settings.FollowTurnDefault = true
		a.followTurn = true
		a.saveAndApplySettings()
	}
	if drawButton(rl.Rectangle{X: ctrlX + 105, Y: y, Width: 95, Height: 34}, "Off", folOffBg, folOffHv, rl.RayWhite, 15) {
		a.settings.FollowTurnDefault = false
		a.followTurn = false
		a.saveAndApplySettings()
	}
	y += 54

	// 8. Timed Clocks
	drawText("Timed Clocks", int32(mx)+26, int32(y)+8, 18, labelCol)
	tmOnBg, tmOnHv := btnBg, btnHv
	tmOffBg, tmOffHv := btnBg, btnHv
	if !a.settings.DisableTimers {
		tmOnBg, tmOnHv = activeBg, activeHv
	} else {
		tmOffBg, tmOffHv = rl.Color{R: 155, G: 65, B: 68, A: 255}, rl.Color{R: 185, G: 80, B: 84, A: 255}
	}
	if drawButton(rl.Rectangle{X: ctrlX, Y: y, Width: 95, Height: 34}, "Enabled", tmOnBg, tmOnHv, rl.RayWhite, 15) {
		a.settings.DisableTimers = false
		a.saveAndApplySettings()
	}
	if drawButton(rl.Rectangle{X: ctrlX + 105, Y: y, Width: 95, Height: 34}, "Disabled", tmOffBg, tmOffHv, rl.RayWhite, 15) {
		a.settings.DisableTimers = true
		a.saveAndApplySettings()
	}
	y += 54

	// 9. Auto-Save Replays
	drawText("Auto-Save Replays", int32(mx)+26, int32(y)+8, 18, labelCol)
	asOnBg, asOnHv := btnBg, btnHv
	asOffBg, asOffHv := btnBg, btnHv
	if a.settings.AutoSaveReplays {
		asOnBg, asOnHv = activeBg, activeHv
	} else {
		asOffBg, asOffHv = activeBg, activeHv
	}
	if drawButton(rl.Rectangle{X: ctrlX, Y: y, Width: 95, Height: 34}, "On", asOnBg, asOnHv, rl.RayWhite, 15) {
		a.settings.AutoSaveReplays = true
		a.saveAndApplySettings()
	}
	if drawButton(rl.Rectangle{X: ctrlX + 105, Y: y, Width: 95, Height: 34}, "Off", asOffBg, asOffHv, rl.RayWhite, 15) {
		a.settings.AutoSaveReplays = false
		a.saveAndApplySettings()
	}
	y += 54

	// 10. Fullscreen (F11)
	drawText("Fullscreen (F11)", int32(mx)+26, int32(y)+8, 18, labelCol)
	fsOnBg, fsOnHv := btnBg, btnHv
	fsOffBg, fsOffHv := btnBg, btnHv
	if a.settings.Fullscreen {
		fsOnBg, fsOnHv = activeBg, activeHv
	} else {
		fsOffBg, fsOffHv = activeBg, activeHv
	}
	if drawButton(rl.Rectangle{X: ctrlX, Y: y, Width: 95, Height: 34}, "On", fsOnBg, fsOnHv, rl.RayWhite, 15) {
		a.settings.Fullscreen = true
		a.saveAndApplySettings()
	}
	if drawButton(rl.Rectangle{X: ctrlX + 105, Y: y, Width: 95, Height: 34}, "Off", fsOffBg, fsOffHv, rl.RayWhite, 15) {
		a.settings.Fullscreen = false
		a.saveAndApplySettings()
	}

	// Footer buttons
	btnY := my + mh - 58
	if drawButton(rl.Rectangle{X: mx + 26, Y: btnY, Width: 150, Height: 38}, "Reset Defaults", btnBg, btnHv, rl.RayWhite, 15) {
		a.settings = defaultUserSettings()
		a.saveAndApplySettings()
	}
	if drawButton(rl.Rectangle{X: mx + mw - 146, Y: btnY, Width: 120, Height: 38}, "Close", rl.Color{R: 46, G: 145, B: 86, A: 255}, rl.Color{R: 62, G: 172, B: 104, A: 255}, rl.RayWhite, 17) {
		a.settingsOpen = false
	}
}

func absFloat32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
