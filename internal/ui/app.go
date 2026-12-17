package ui

import (
	"runtime"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
	"fourpchess/internal/netplay"
	"fourpchess/internal/storage"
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
	screenPuzzles
	screenNetplay
	screenSandbox
	screenStats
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
	team int
}

// App manages the Raylib window, input loop, and rendering for the game.
type App struct {
	width  int32
	height int32

	screen      screenState
	lobby       LobbyConfig
	sprites     PieceSprites
	reviewIcons ReviewIcons
	sounds      Sounds
	boardView   game.Player
	followTurn  bool
	lobbyStatus string

	session *game.Session
	bots    [game.PlayerCount]bot.Bot

	analysis          analysisState
	puzzles           puzzlesState
	sandbox           sandboxState
	tutorial          tutorialState
	gauntlet          gauntletState
	settings          UserSettings
	settingsOpen      bool
	stats             storage.PlayerStats
	statsTab          statsTab
	statsScroll       int
	statsResetConfirm bool
	matchRecorded     bool

	netServer        *netplay.Server
	netClient        *netplay.Client
	netLocalSeat     game.Player
	netUI            netplayUIState
	netRematchVotes  [game.PlayerCount]bool
	netRematchNeeded int
	netSpectators    int
	chatInput        string
	chatFocused      bool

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
	teamMarks      [2]map[game.Coord]bool
	arrows         []boardArrow
	rightDragging  bool
	rightStartSq   game.Coord
	statusMsg      string
	statusMsgTimer float32
	playMoveScroll int

	hasPremove      bool
	premove         game.Move
	hasPremoveSel   bool
	premoveSelSq    game.Coord
	premoveDragging bool
}

// NewApp creates a new desktop UI application instance starting in the lobby.
func NewApp(g *game.Game) *App {
	_ = g
	_ = bot.RegisterCheckpoint("trained-latest", "models/latest.json")
	cfg := loadSettingsFile(settingsFilePath)
	stats := storage.LoadStatsFile(storage.DefaultStatsPath)
	lobby := defaultLobbyConfig()
	lobby.ThemeIdx = cfg.ThemeIdx
	if cfg.HasSavedLobby {
		lobby.Mode = cfg.LobbyMode
		lobby.TimeIndex = cfg.LobbyTimeIndex
		lobby.Seats = cfg.LobbySeats
	}
	return &App{
		width:      defaultWidth,
		height:     defaultHeight,
		screen:     screenLobby,
		lobby:      lobby,
		settings:   cfg,
		stats:      stats,
		followTurn: cfg.FollowTurnDefault,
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
	a.reviewIcons.Load()
	a.sounds.Load()
	loadUIFonts()
	a.applySettings()
	defer a.Unload()

	rl.SetTargetFPS(60)

	for !rl.WindowShouldClose() {
		dt := rl.GetFrameTime()
		if rl.IsKeyPressed(rl.KeyF11) {
			a.settings.Fullscreen = !a.settings.Fullscreen
			a.saveAndApplySettings()
		}
		if a.screen != screenAnalysis && !a.tutorial.open && rl.IsKeyPressed(rl.KeyF1) {
			a.openTutorial()
		}
		if a.tutorial.open {
			a.updateAndDrawTutorial()
		} else if a.screen == screenLobby {
			a.updateAndDrawLobby()
		} else if a.screen == screenAnalysis {
			a.updateAndDrawAnalysis()
		} else if a.screen == screenPuzzles {
			a.updateAndDrawPuzzles()
		} else if a.screen == screenNetplay {
			a.updateAndDrawNetplay()
		} else if a.screen == screenSandbox {
			a.updateAndDrawSandbox()
		} else if a.screen == screenStats {
			a.updateAndDrawStats()
		} else {
			a.updatePlay(dt)
			a.drawPlay()
		}
	}
}

func (a *App) startMatchFromLobby() {
	a.closeNetplay()
	a.gauntlet.active = false
	tc := lobbyTimeControls[a.lobby.TimeIndex].Control
	if a.settings.DisableTimers {
		tc = game.TimeUntimed()
	}
	if err := a.enterMatch(game.NewSession(a.lobby.Mode, tc), a.lobby); err != nil {
		a.lobbyStatus = err.Error()
		return
	}
	a.followTurn = a.settings.FollowTurnDefault
	a.sounds.Play(sndGameStart)
}

func (a *App) enterMatch(session *game.Session, lobby LobbyConfig) error {
	seedBase := time.Now().UnixNano()
	var bots [game.PlayerCount]bot.Bot
	for p, seat := range lobby.Seats {
		if seat.Kind == bot.SeatBot {
			b, err := bot.Create(seat.BotID, seedBase+int64(p)*101)
			if err != nil {
				return err
			}
			applySeatConfig(b, seat)
			bots[p] = b
		}
	}
	a.bots = bots
	a.lobby = lobby
	a.session = session
	a.lobbyStatus = ""
	a.hasSelection = false
	a.legalFromSel = nil
	a.dragging = false
	a.promoPending = false
	a.botThinkTimer = 0
	a.anim = moveAnim{}
	a.lowTimeWarned = [game.PlayerCount]bool{}
	a.markedSquares = make(map[game.Coord]bool)
	a.teamMarks = [2]map[game.Coord]bool{make(map[game.Coord]bool), make(map[game.Coord]bool)}
	a.arrows = nil
	a.rightDragging = false
	a.statusMsg = ""
	a.statusMsgTimer = 0
	a.playMoveScroll = 0
	a.matchRecorded = session != nil && session.Game != nil && session.Game.GameOver
	a.clearPremove()
	a.screen = screenPlay
	return nil
}

// Unload releases any GPU/audio resources loaded by the UI.
func (a *App) Unload() {
	a.closeNetplay()
	a.sprites.Unload()
	a.reviewIcons.Unload()
	a.sounds.Unload()
	unloadUIFonts()
}
