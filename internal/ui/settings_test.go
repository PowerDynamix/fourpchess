package ui

import (
	"path/filepath"
	"testing"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
)

func TestSettingsSaveAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	in := UserSettings{
		SoundEnabled:      false,
		MasterVolume:      0.42,
		ThemeIdx:          2,
		MoveAnimDuration:  0.08,
		BotThinkDelay:     0.50,
		ShowLegalMoves:    false,
		FollowTurnDefault: true,
		AutoSaveReplays:   true,
		Fullscreen:        true,
		HasSavedLobby:     true,
		LobbyMode:         game.ModeTeams,
		LobbyTimeIndex:    2,
		LobbySeats: [game.PlayerCount]seatOption{
			{Kind: bot.SeatHuman},
			{Kind: bot.SeatBot, BotID: "mcts-tier1", Strength: 2, Personality: 1},
			{Kind: bot.SeatHuman},
			{Kind: bot.SeatBot, BotID: "greedy", Strength: 0, Personality: 2},
		},
	}
	if err := saveSettingsFile(path, in); err != nil {
		t.Fatalf("saveSettingsFile failed: %v", err)
	}
	out := loadSettingsFile(path)
	if out != in {
		t.Fatalf("settings round-trip mismatch: got %+v, want %+v", out, in)
	}
}

func TestLoadSettingsMissingReturnsDefaults(t *testing.T) {
	out := loadSettingsFile(filepath.Join(t.TempDir(), "missing.json"))
	def := defaultUserSettings()
	if out != def {
		t.Fatalf("expected defaults %+v, got %+v", def, out)
	}
}
