package ui

import (
	"runtime"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
)

const (
	defaultWidth  int32 = 1280
	defaultHeight int32 = 960
	windowTitle         = "Four Player Chess"
)

type screenState uint8

const (
	screenLobby screenState = iota
	screenPlay
	screenAnalysis
)

type moveAnim struct {
	active   bool
	piece    game.Piece
	from     game.Coord
	to       game.Coord
	elapsed  float32
	duration float32
}

type boardArrow struct {
	from game.Coord
	to   game.Coord
}

// App manages the Raylib window, input loop, and rendering for the game.
type App struct {
	width  int32
	height int32

	screen    screenState
	lobby     LobbyConfig
	sprites   PieceSprites
	sounds    Sounds
	boardView game.Player

	session *game.Session
	bots    [game.PlayerCount]bot.Bot

	analysis analysisState
	tutorial tutorialState

	hasSelection   bool
	selectedSq     game.Coord
	legalFromSel   []game.Move
	dragging       bool
	promoPending   bool
	promoFrom      game.Coord
	promoTo        game.Coord
	botThinkTimer  float32
	anim           moveAnim
	lowTimeWarned  [game.PlayerCount]bool
	markedSquares  map[game.Coord]bool
	arrows         []boardArrow
	rightDragging  bool
	rightStartSq   game.Coord
	statusMsg      string
	statusMsgTimer float32
}

// NewApp creates a new desktop UI application instance starting in the lobby.
func NewApp(g *game.Game) *App {
	_ = g
	_ = bot.RegisterCheckpoint("trained-latest", "models/latest.json")
	return &App{
		width:  defaultWidth,
		height: defaultHeight,
		screen: screenLobby,
		lobby:  defaultLobbyConfig(),
	}
}

// Run initializes the window on the main OS thread and runs the frame loop.
func (a *App) Run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	rl.InitWindow(a.width, a.height, windowTitle)
	defer rl.CloseWindow()

	rl.InitAudioDevice()
	defer rl.CloseAudioDevice()

	a.sprites.Load()
	a.sounds.Load()
	defer a.Unload()

	rl.SetTargetFPS(60)

	for !rl.WindowShouldClose() {
		dt := rl.GetFrameTime()
		if a.screen != screenAnalysis && !a.tutorial.open && rl.IsKeyPressed(rl.KeyF1) {
			a.openTutorial()
		}
		if a.tutorial.open {
			a.updateAndDrawTutorial()
		} else if a.screen == screenLobby {
			a.updateAndDrawLobby()
		} else if a.screen == screenAnalysis {
			a.updateAndDrawAnalysis()
		} else {
			a.updatePlay(dt)
			a.drawPlay()
		}
	}
}

func (a *App) startMatchFromLobby() {
	tc := lobbyTimeControls[a.lobby.TimeIndex].Control
	a.session = game.NewSession(a.lobby.Mode, tc)
	seedBase := time.Now().UnixNano()
	for p := game.Player(0); p < game.PlayerCount; p++ {
		if a.lobby.Seats[p].Kind == bot.SeatBot {
			b, err := bot.Create(a.lobby.Seats[p].BotID, seedBase+int64(p)*101)
			if err != nil {
				b = bot.NewRandomBot(seedBase + int64(p)*101)
			}
			a.bots[p] = b
		} else {
			a.bots[p] = nil
		}
	}
	a.hasSelection = false
	a.legalFromSel = nil
	a.dragging = false
	a.promoPending = false
	a.botThinkTimer = 0
	a.anim = moveAnim{}
	a.lowTimeWarned = [game.PlayerCount]bool{}
	a.markedSquares = make(map[game.Coord]bool)
	a.arrows = nil
	a.rightDragging = false
	a.statusMsg = ""
	a.statusMsgTimer = 0
	a.screen = screenPlay
	a.sounds.Play(sndGameStart)
}

// Unload releases any GPU/audio resources loaded by the UI.
func (a *App) Unload() {
	a.sprites.Unload()
	a.sounds.Unload()
}
