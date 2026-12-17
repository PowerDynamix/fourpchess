package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
	"fourpchess/internal/storage"
)

func matchSavePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "fourpchess", "match.json"), nil
}

func (a *App) saveMatch() {
	path, err := matchSavePath()
	if err == nil {
		err = storage.SaveMatch(path, storage.MatchSave{
			Session:    a.session,
			Seats:      a.replaySeats(),
			View:       a.boardView,
			FollowTurn: a.followTurn,
			Theme:      boardThemes[a.lobby.ThemeIdx].Name,
		})
	}
	a.statusMsg = "Match saved"
	if err != nil {
		a.statusMsg = "Could not save match"
	}
	a.statusMsgTimer = 3
}

func (a *App) resumeMatch() {
	path, err := matchSavePath()
	if err != nil {
		a.lobbyStatus = "Could not locate saved matches."
		return
	}
	match, err := storage.LoadMatch(path)
	if errors.Is(err, os.ErrNotExist) {
		a.lobbyStatus = "Use Save Match during play to continue it later."
		return
	}
	if err != nil {
		a.lobbyStatus = "Could not load the saved match."
		return
	}

	lobby := defaultLobbyConfig()
	lobby.Mode = match.Session.Game.Mode
	for index, theme := range boardThemes {
		if theme.Name == match.Theme {
			lobby.ThemeIdx = index
			break
		}
	}
	for index, preset := range lobbyTimeControls {
		if preset.Control == match.Session.Clock.Control {
			lobby.TimeIndex = index
			break
		}
	}
	for p, seat := range match.Seats {
		if id, ok := strings.CutPrefix(seat, "bot:"); ok {
			lobby.Seats[p] = seatOption{Kind: bot.SeatBot, BotID: id}
		} else {
			lobby.Seats[p] = seatOption{Kind: bot.SeatHuman}
		}
	}
	if err := a.enterMatch(match.Session, lobby); err != nil {
		a.lobbyStatus = "Could not resume. " + err.Error()
		return
	}
	a.boardView = match.View
	a.followTurn = match.FollowTurn
}

func (a *App) soloSeat() (game.Player, bool) {
	var human game.Player
	count := 0
	for p, seat := range a.lobby.Seats {
		if seat.Kind == bot.SeatHuman {
			human = game.Player(p)
			count++
		}
	}
	return human, count == 1
}

func (a *App) undoMatchMove() {
	p, solo := a.soloSeat()
	var undone bool
	if solo {
		undone = a.session.UndoTurn(p)
	} else {
		undone = a.session.Undo()
	}
	if !undone {
		a.statusMsg = "No move to undo"
		a.statusMsgTimer = 3
		return
	}
	a.hasSelection = false
	a.legalFromSel = nil
	a.promoPending = false
	a.dragging = false
	a.rightDragging = false
	a.anim = moveAnim{}
	a.botThinkTimer = 0
	a.lowTimeWarned = [game.PlayerCount]bool{}
}
