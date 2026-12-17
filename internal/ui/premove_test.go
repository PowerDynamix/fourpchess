package ui

import (
	"testing"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
	"fourpchess/internal/netplay"
)

func TestPremovesOnlyAllowedInPureBotOrLAN(t *testing.T) {
	// 2 humans + 2 bots -> hotseat -> premoves disallowed
	hotseat := &App{
		session: game.NewSession(game.ModeFFA, game.TimeUntimed()),
		lobby: LobbyConfig{
			Seats: [game.PlayerCount]seatOption{
				{Kind: bot.SeatHuman},
				{Kind: bot.SeatHuman},
				{Kind: bot.SeatBot, BotID: "random"},
				{Kind: bot.SeatBot, BotID: "random"},
			},
		},
	}
	if _, ok := hotseat.premoveSeat(); ok {
		t.Fatal("expected premoves disallowed in multi-human hotseat game")
	}

	// 1 human + 3 bots -> pure bot game -> premoves allowed
	pureBot := &App{
		session: game.NewSession(game.ModeFFA, game.TimeUntimed()),
		lobby: LobbyConfig{
			Seats: [game.PlayerCount]seatOption{
				{Kind: bot.SeatHuman},
				{Kind: bot.SeatBot, BotID: "random"},
				{Kind: bot.SeatBot, BotID: "random"},
				{Kind: bot.SeatBot, BotID: "random"},
			},
		},
	}
	if seat, ok := pureBot.premoveSeat(); !ok || seat != game.Red {
		t.Fatalf("expected premoves allowed for Red in pure bot game, got seat=%v ok=%v", seat, ok)
	}

	// LAN/Online client -> premoves allowed for netLocalSeat
	lan := &App{
		session:      game.NewSession(game.ModeFFA, game.TimeUntimed()),
		netClient:    &netplay.Client{},
		netLocalSeat: game.Blue,
	}
	if seat, ok := lan.premoveSeat(); !ok || seat != game.Blue {
		t.Fatalf("expected premoves allowed for Blue in LAN game, got seat=%v ok=%v", seat, ok)
	}
}

func TestQueueAndExecutePremoveInPureBotGame(t *testing.T) {
	app := &App{
		session: game.NewSession(game.ModeFFA, game.TimeUntimed()),
		lobby: LobbyConfig{
			Seats: [game.PlayerCount]seatOption{
				{Kind: bot.SeatHuman},
				{Kind: bot.SeatBot, BotID: "random"},
				{Kind: bot.SeatBot, BotID: "random"},
				{Kind: bot.SeatBot, BotID: "random"},
			},
		},
	}
	// Advance to Blue's turn so Red can premove e2-e4
	if err := app.session.PlayMove(game.Move{From: game.Coord{Row: 12, Col: 3}, To: game.Coord{Row: 11, Col: 3}}); err != nil {
		t.Fatalf("Red move 1 failed: %v", err)
	}
	from := game.Coord{Row: 12, Col: 4}
	to := game.Coord{Row: 10, Col: 4}
	if !app.queuePremove(game.Red, from, to) {
		t.Fatal("expected queuePremove(e2-e4) to succeed")
	}
	if !app.hasPremove || app.premove.From != from || app.premove.To != to {
		t.Fatalf("unexpected premove state: has=%v mv=%+v", app.hasPremove, app.premove)
	}

	// While it's Blue's turn, premove should wait
	if app.tryExecutePremove() {
		t.Fatal("expected premove not to execute on Blue's turn")
	}

	// Return turn to Red -> premove executes automatically
	app.session.Game.Turn = game.Red
	if !app.tryExecutePremove() {
		t.Fatal("expected premove to execute on Red's turn")
	}
	if app.hasPremove {
		t.Fatal("expected premove to be cleared after execution")
	}
	if app.session.Game.Board[to.Row][to.Col].Owner != game.Red {
		t.Fatal("expected Red pawn on e4 after premove execution")
	}
}
