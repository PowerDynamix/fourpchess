package ui

import (
	"fmt"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
)

const defaultGauntletGames = 4

type gauntletState struct {
	active       bool
	totalGames   int
	gameIndex    int
	baseLobby    LobbyConfig
	wins         int
	losses       int
	draws        int
	totalPoints  int
	gameRecorded bool
}

func rotateLobbySeats(base LobbyConfig, offset int) LobbyConfig {
	out := base
	for p := 0; p < game.PlayerCount; p++ {
		dst := (p + offset) % game.PlayerCount
		out.Seats[dst] = base.Seats[p]
	}
	return out
}

func primaryHumanSeat(lobby LobbyConfig) game.Player {
	for p := game.Player(0); p < game.PlayerCount; p++ {
		if lobby.Seats[p].Kind == bot.SeatHuman {
			return p
		}
	}
	return game.Red
}

func (a *App) startGauntletFromLobby() {
	a.gauntlet = gauntletState{
		active:     true,
		totalGames: defaultGauntletGames,
		gameIndex:  0,
		baseLobby:  a.lobby,
	}
	a.launchGauntletGame(0)
}

func (a *App) launchGauntletGame(idx int) {
	a.gauntlet.gameIndex = idx
	a.gauntlet.gameRecorded = false
	rotated := rotateLobbySeats(a.gauntlet.baseLobby, idx)
	tc := lobbyTimeControls[rotated.TimeIndex].Control
	if a.settings.DisableTimers {
		tc = game.TimeUntimed()
	}
	if err := a.enterMatch(game.NewSession(rotated.Mode, tc), rotated); err != nil {
		a.lobbyStatus = err.Error()
		a.gauntlet.active = false
		a.screen = screenLobby
		return
	}
	a.boardView = primaryHumanSeat(rotated)
	a.followTurn = a.settings.FollowTurnDefault
	a.sounds.Play(sndGameStart)
}

func (a *App) recordGauntletGameResult() {
	if !a.gauntlet.active || a.gauntlet.gameRecorded || a.session == nil || a.session.Game == nil || !a.session.Game.GameOver {
		return
	}
	a.gauntlet.gameRecorded = true
	g := a.session.Game
	seat := primaryHumanSeat(a.lobby)
	a.gauntlet.totalPoints += g.Scores[seat]

	if g.IsDraw || !g.HasWinner {
		a.gauntlet.draws++
		return
	}
	if g.Mode == game.ModeTeams {
		myTeam := 1
		if seat == game.Red || seat == game.Yellow {
			myTeam = 0
		}
		if g.WinnerTeam == myTeam {
			a.gauntlet.wins++
		} else {
			a.gauntlet.losses++
		}
		return
	}
	if g.Winner == seat {
		a.gauntlet.wins++
	} else {
		a.gauntlet.losses++
	}
}

func (a *App) gauntletSummaryLine() string {
	return fmt.Sprintf("Gauntlet %d/%d  |  %dW-%dL-%dD  |  %d pts",
		a.gauntlet.gameIndex+1, a.gauntlet.totalGames,
		a.gauntlet.wins, a.gauntlet.losses, a.gauntlet.draws, a.gauntlet.totalPoints)
}
