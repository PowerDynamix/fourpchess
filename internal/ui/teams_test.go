package ui

import (
	"testing"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
)

func TestTeamsAnnotationsIsolatedPerTeam(t *testing.T) {
	s := game.NewSession(game.ModeTeams, game.TimeUntimed())
	app := &App{
		session: s,
		lobby: LobbyConfig{
			Mode: game.ModeTeams,
			Seats: [game.PlayerCount]seatOption{
				{Kind: bot.SeatHuman},
				{Kind: bot.SeatHuman},
				{Kind: bot.SeatHuman},
				{Kind: bot.SeatHuman},
			},
		},
	}

	// Turn = Red (Team A): add arrow & mark
	sqA := game.Coord{Row: 6, Col: 6}
	toA := game.Coord{Row: 5, Col: 6}
	app.toggleMarkedSquare(sqA)
	app.toggleArrow(sqA, toA)
	if app.activeAnnotationTeam() != 0 {
		t.Fatalf("expected Team 0 for Red, got %d", app.activeAnnotationTeam())
	}
	if !app.teamMarks[0][sqA] || app.teamMarks[1][sqA] {
		t.Fatalf("expected mark only on Team 0")
	}

	// Advance to Blue (Team B): Team B should not see Team A's marks/arrows, and clearing Team B preserves Team A
	s.Game.Turn = game.Blue
	if app.activeAnnotationTeam() != 1 {
		t.Fatalf("expected Team 1 for Blue, got %d", app.activeAnnotationTeam())
	}
	sqB := game.Coord{Row: 7, Col: 7}
	app.toggleMarkedSquare(sqB)
	app.toggleArrow(sqB, toA)
	app.clearAnnotations()
	if !app.teamMarks[0][sqA] || len(app.arrows) != 1 || app.arrows[0].team != 0 {
		t.Fatalf("clearing Team B annotations should preserve Team A hints: marks=%v arrows=%v", app.teamMarks, app.arrows)
	}
}
