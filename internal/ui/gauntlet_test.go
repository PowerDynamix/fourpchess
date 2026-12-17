package ui

import (
	"testing"

	"fourpchess/internal/game"
)

func TestGauntletSeatRotationAndRecording(t *testing.T) {
	base := defaultLobbyConfig()
	for k := 0; k < game.PlayerCount; k++ {
		rot := rotateLobbySeats(base, k)
		gotHuman := primaryHumanSeat(rot)
		if gotHuman != game.Player(k) {
			t.Fatalf("game %d: expected human at %s, got %s", k, game.Player(k), gotHuman)
		}
	}

	g := game.NewGame(game.ModeFFA)
	g.GameOver = true
	g.HasWinner = true
	g.Winner = game.Blue
	g.Scores[game.Blue] = 35

	rot1 := rotateLobbySeats(base, 1) // Human is Blue
	app := &App{
		lobby:   rot1,
		session: &game.Session{Game: g},
		gauntlet: gauntletState{
			active:     true,
			totalGames: 4,
			gameIndex:  1,
			baseLobby:  base,
		},
	}
	app.recordGauntletGameResult()
	// Calling twice should be idempotent.
	app.recordGauntletGameResult()
	if app.gauntlet.wins != 1 || app.gauntlet.totalPoints != 35 {
		t.Fatalf("expected 1 win and 35 pts, got %+v", app.gauntlet)
	}
}
