package netplay

import (
	"testing"
	"time"

	"fourpchess/internal/game"
)

func TestNetplayHostAndTwoClientsPlayMove(t *testing.T) {
	srv, err := StartServer("127.0.0.1:0", game.ModeFFA, game.TimeUntimed(), "Untimed", true)
	if err != nil {
		t.Fatalf("StartServer failed: %v", err)
	}
	defer srv.Close()

	c1, err := Dial(srv.Addr(), "Alice")
	if err != nil {
		t.Fatalf("Dial c1 failed: %v", err)
	}
	defer c1.Close()

	c2, err := Dial(srv.Addr(), "Bob")
	if err != nil {
		t.Fatalf("Dial c2 failed: %v", err)
	}
	defer c2.Close()

	// Wait for both clients to be seated
	deadline := time.Now().Add(2 * time.Second)
	var seat1, seat2 game.Player = game.Player(game.PlayerCount), game.Player(game.PlayerCount)
	for time.Now().Before(deadline) {
		_, _, s1, _ := c1.Lobby()
		_, _, s2, _ := c2.Lobby()
		if s1 < game.PlayerCount && s2 < game.PlayerCount {
			seat1, seat2 = s1, s2
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if seat1 != game.Red || seat2 != game.Blue {
		t.Fatalf("expected seats Red and Blue, got %v and %v", seat1, seat2)
	}

	if err := srv.StartMatch(); err != nil {
		t.Fatalf("StartMatch failed: %v", err)
	}

	// Drain initial state_sync
	time.Sleep(50 * time.Millisecond)
	c1.PollStates()
	c2.PollStates()

	// Red (c1) plays e2-e4
	mv := game.Move{From: game.Coord{Row: 12, Col: 4}, To: game.Coord{Row: 10, Col: 4}}
	if err := c1.SendMove(mv); err != nil {
		t.Fatalf("SendMove failed: %v", err)
	}

	// Both clients should receive the updated state with Blue's turn
	var gotBlueTurn bool
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, st := range c2.PollStates() {
			if st.Game.Turn == game.Blue && st.Game.Ply == 1 {
				gotBlueTurn = true
			}
		}
		if gotBlueTurn {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !gotBlueTurn {
		t.Fatal("expected c2 to receive state_sync with Blue turn after c1 moved")
	}

	// Test chat & quick ping broadcast
	if err := c1.SendChat("Help!", true); err != nil {
		t.Fatalf("SendChat ping failed: %v", err)
	}
	var gotPing bool
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, ch := range c2.Chats() {
			if ch.Sender == "Alice" && ch.Text == "Help!" && ch.IsPing && ch.Seat == game.Red {
				gotPing = true
			}
		}
		if gotPing {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !gotPing {
		t.Fatal("expected c2 to receive quick ping from Alice")
	}
}

func TestNetplaySpectatorAndRematchVote(t *testing.T) {
	srv, err := StartServer("127.0.0.1:0", game.ModeTeams, game.TimeUntimed(), "Untimed", true)
	if err != nil {
		t.Fatalf("StartServer: %v", err)
	}
	defer srv.Close()

	c1, err := Dial(srv.Addr(), "Host")
	if err != nil {
		t.Fatalf("Dial c1: %v", err)
	}
	defer c1.Close()

	c2, err := Dial(srv.Addr(), "Guest")
	if err != nil {
		t.Fatalf("Dial c2: %v", err)
	}
	defer c2.Close()

	// Wait for both clients to be seated.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_, _, s1, _ := c1.Lobby()
		_, _, s2, _ := c2.Lobby()
		if s1 < game.PlayerCount && s2 < game.PlayerCount {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	if err := srv.StartMatch(); err != nil {
		t.Fatalf("StartMatch: %v", err)
	}

	// Late joiner enters as a spectator.
	spec, err := Dial(srv.Addr(), "Watcher")
	if err != nil {
		t.Fatalf("Dial spec: %v", err)
	}
	defer spec.Close()

	var specState *StateSync
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if sts := spec.PollStates(); len(sts) > 0 {
			specState = sts[len(sts)-1]
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if specState == nil || specState.Spectators < 1 {
		t.Fatalf("expected spectator to receive StateSync with Spectators>=1, got %+v", specState)
	}

	// End match via resignation (Teams mode ends immediately).
	if err := c1.SendResign(); err != nil {
		t.Fatalf("SendResign: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	over := false
	for time.Now().Before(deadline) {
		for _, st := range c2.PollStates() {
			if st.Game != nil && st.Game.GameOver {
				over = true
			}
		}
		if over {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !over {
		t.Fatal("expected GameOver after c1 resigned")
	}

	// Both human seats vote for rematch -> server restarts fresh match.
	_ = c1.SendRematchVote()
	_ = c2.SendRematchVote()
	deadline = time.Now().Add(2 * time.Second)
	restarted := false
	for time.Now().Before(deadline) {
		for _, st := range c1.PollStates() {
			if st.Game != nil && !st.Game.GameOver && st.Game.Ply == 0 {
				restarted = true
			}
		}
		if restarted {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !restarted {
		t.Fatal("expected match to restart after all human seats voted for rematch")
	}
}
