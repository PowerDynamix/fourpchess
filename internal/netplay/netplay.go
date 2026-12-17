package netplay

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"fourpchess/internal/bot"
	"fourpchess/internal/game"
)

// SeatKind describes how a seat in an online lobby is filled.
type SeatKind string

const (
	SeatOpen  SeatKind = "open"
	SeatHuman SeatKind = "human"
	SeatBot   SeatKind = "bot"
)

// SeatInfo describes one of the 4 seats in a networked lobby.
type SeatInfo struct {
	Kind     SeatKind `json:"kind"`
	Name     string   `json:"name"`
	BotID    string   `json:"bot_id,omitempty"`
	ClientID string   `json:"client_id,omitempty"`
}

// LobbyState is broadcast to all connected clients while in the lobby.
type LobbyState struct {
	Mode          game.Mode                  `json:"mode"`
	TimeLabel     string                     `json:"time_label"`
	DisableTimers bool                       `json:"disable_timers"`
	Started       bool                       `json:"started"`
	Seats         [game.PlayerCount]SeatInfo `json:"seats"`
	Spectators    int                        `json:"spectators,omitempty"`
}

// StateSync carries the authoritative game state from host to all clients.
type StateSync struct {
	Game          *game.Game                 `json:"game"`
	History       []game.HistoryEntry        `json:"history"`
	RemainingNs   [game.PlayerCount]int64    `json:"remaining_ns"`
	Untimed       bool                       `json:"untimed"`
	LastMove      *game.Move                 `json:"last_move,omitempty"`
	Seats         [game.PlayerCount]SeatInfo `json:"seats"`
	Spectators    int                        `json:"spectators,omitempty"`
	RematchVotes  [game.PlayerCount]bool     `json:"rematch_votes,omitempty"`
	RematchNeeded int                        `json:"rematch_needed,omitempty"`
}

// ChatMessage represents a chat line or quick ping broadcast in an online match.
type ChatMessage struct {
	Sender string      `json:"sender"`
	Seat   game.Player `json:"seat"`
	Text   string      `json:"text"`
	IsPing bool        `json:"is_ping,omitempty"`
}

type envelope struct {
	Type     string          `json:"type"`
	ClientID string          `json:"client_id,omitempty"`
	Seat     game.Player     `json:"seat,omitempty"`
	Name     string          `json:"name,omitempty"`
	Move     game.Move       `json:"move,omitempty"`
	Lobby    *LobbyState     `json:"lobby,omitempty"`
	State    *StateSync      `json:"state,omitempty"`
	Chat     *ChatMessage    `json:"chat,omitempty"`
	Error    string          `json:"error,omitempty"`
	Payload  json.RawMessage `json:"payload,omitempty"`
}

type clientConn struct {
	id   string
	name string
	conn net.Conn
	enc  *json.Encoder
	mu   sync.Mutex
}

func (c *clientConn) send(env envelope) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.enc.Encode(env)
}

// Server is an authoritative TCP host for 2-4 player online/LAN matches.
type Server struct {
	ln           net.Listener
	mu           sync.Mutex
	clients      map[string]*clientConn
	lobby        LobbyState
	tc           game.TimeControl
	session      *game.Session
	bots         [game.PlayerCount]bot.Bot
	rematchVotes [game.PlayerCount]bool
	stopCh       chan struct{}
	closed       bool
	nextID       int
}

// StartServer listens on addr (e.g. ":4444") with the given initial lobby settings.
func StartServer(addr string, mode game.Mode, tc game.TimeControl, timeLabel string, disableTimers bool) (*Server, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	s := &Server{
		ln:      ln,
		clients: make(map[string]*clientConn),
		tc:      tc,
		stopCh:  make(chan struct{}),
		lobby: LobbyState{
			Mode:          mode,
			TimeLabel:     timeLabel,
			DisableTimers: disableTimers,
			Seats: [game.PlayerCount]SeatInfo{
				{Kind: SeatOpen, Name: "Open"},
				{Kind: SeatOpen, Name: "Open"},
				{Kind: SeatOpen, Name: "Open"},
				{Kind: SeatOpen, Name: "Open"},
			},
		},
	}
	go s.acceptLoop()
	return s, nil
}

// Addr returns the listener's network address.
func (s *Server) Addr() string {
	return s.ln.Addr().String()
}

// Close shuts down the server and disconnects all clients.
func (s *Server) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	close(s.stopCh)
	_ = s.ln.Close()
	for _, cl := range s.clients {
		_ = cl.conn.Close()
	}
	s.clients = map[string]*clientConn{}
	s.mu.Unlock()
}

// SetSeatBot configures a seat as an AI bot (used by host in lobby).
func (s *Server) SetSeatBot(p game.Player, botID string) {
	s.mu.Lock()
	if !s.lobby.Started && p >= 0 && p < game.PlayerCount {
		s.lobby.Seats[p] = SeatInfo{Kind: SeatBot, Name: "Bot (" + botID + ")", BotID: botID}
	}
	s.mu.Unlock()
	s.broadcastLobby()
}

// SetSeatOpen marks a seat as open for a remote human player.
func (s *Server) SetSeatOpen(p game.Player) {
	s.mu.Lock()
	if !s.lobby.Started && p >= 0 && p < game.PlayerCount {
		s.lobby.Seats[p] = SeatInfo{Kind: SeatOpen, Name: "Open"}
	}
	s.mu.Unlock()
	s.broadcastLobby()
}

// SetLobbyConfig updates mode/time control before match start.
func (s *Server) SetLobbyConfig(mode game.Mode, tc game.TimeControl, timeLabel string, disableTimers bool) {
	s.mu.Lock()
	if !s.lobby.Started {
		s.lobby.Mode = mode
		s.tc = tc
		s.lobby.TimeLabel = timeLabel
		s.lobby.DisableTimers = disableTimers
	}
	s.mu.Unlock()
	s.broadcastLobby()
}

// StartMatch transitions the lobby into an active match and starts the host tick/bot loop.
func (s *Server) StartMatch() error {
	s.mu.Lock()
	if s.lobby.Started {
		s.mu.Unlock()
		return nil
	}
	tc := s.tc
	if s.lobby.DisableTimers {
		tc = game.TimeUntimed()
	}
	sess := game.NewSession(s.lobby.Mode, tc)
	seedBase := time.Now().UnixNano()
	for p := game.Player(0); p < game.PlayerCount; p++ {
		st := s.lobby.Seats[p]
		if st.Kind == SeatBot || st.Kind == SeatOpen {
			// Unclaimed open seats default to greedy bot when starting.
			botID := st.BotID
			if botID == "" {
				botID = "greedy"
			}
			b, err := bot.Create(botID, seedBase+int64(p)*101)
			if err != nil {
				b = bot.NewRandomBot(seedBase + int64(p)*101)
			}
			s.bots[p] = b
			if st.Kind == SeatOpen {
				s.lobby.Seats[p] = SeatInfo{Kind: SeatBot, Name: "Bot (" + botID + ")", BotID: botID}
			}
		} else {
			s.bots[p] = nil
		}
	}
	s.session = sess
	s.lobby.Started = true
	s.mu.Unlock()

	s.broadcastLobby()
	s.broadcastState(nil)
	go s.hostLoop()
	return nil
}

func (s *Server) acceptLoop() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			_ = conn.Close()
			return
		}
		s.nextID++
		id := fmt.Sprintf("c%d", s.nextID)
		cl := &clientConn{
			id:   id,
			name: "Player " + id,
			conn: conn,
			enc:  json.NewEncoder(conn),
		}
		s.clients[id] = cl
		s.mu.Unlock()

		go s.readClient(cl)
	}
}

func (s *Server) readClient(cl *clientConn) {
	defer func() {
		_ = cl.conn.Close()
		s.mu.Lock()
		delete(s.clients, cl.id)
		// If still in lobby, free any seat held by this client
		if !s.lobby.Started {
			for p := game.Player(0); p < game.PlayerCount; p++ {
				if s.lobby.Seats[p].ClientID == cl.id {
					s.lobby.Seats[p] = SeatInfo{Kind: SeatOpen, Name: "Open"}
				}
			}
		}
		started := s.lobby.Started
		s.mu.Unlock()
		if !started {
			s.broadcastLobby()
		}
	}()

	scanner := bufio.NewScanner(cl.conn)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var env envelope
		if err := json.Unmarshal([]byte(line), &env); err != nil {
			continue
		}
		s.handleClientMsg(cl, env)
	}
}

func (s *Server) handleClientMsg(cl *clientConn, env envelope) {
	switch env.Type {
	case "join":
		name := strings.TrimSpace(env.Name)
		if name == "" {
			name = cl.name
		}
		cl.name = name
		s.mu.Lock()
		// Auto-claim first open seat if not already seated
		assigned := game.Player(game.PlayerCount)
		for p := game.Player(0); p < game.PlayerCount; p++ {
			if s.lobby.Seats[p].ClientID == cl.id {
				assigned = p
				break
			}
		}
		if assigned >= game.PlayerCount && !s.lobby.Started {
			for p := game.Player(0); p < game.PlayerCount; p++ {
				if s.lobby.Seats[p].Kind == SeatOpen {
					s.lobby.Seats[p] = SeatInfo{Kind: SeatHuman, Name: name, ClientID: cl.id}
					assigned = p
					break
				}
			}
		}
		lobbyCopy := s.lobby
		var stateCopy *StateSync
		if s.lobby.Started && s.session != nil {
			stateCopy = s.buildStateSyncLocked(nil)
		}
		s.mu.Unlock()

		_ = cl.send(envelope{Type: "welcome", ClientID: cl.id, Seat: assigned, Lobby: &lobbyCopy})
		if stateCopy != nil {
			_ = cl.send(envelope{Type: "state_sync", State: stateCopy})
		}
		s.broadcastLobby()

	case "claim_seat":
		s.mu.Lock()
		if !s.lobby.Started && env.Seat >= 0 && env.Seat < game.PlayerCount {
			target := s.lobby.Seats[env.Seat]
			if target.Kind == SeatOpen || target.ClientID == cl.id {
				for p := game.Player(0); p < game.PlayerCount; p++ {
					if s.lobby.Seats[p].ClientID == cl.id {
						s.lobby.Seats[p] = SeatInfo{Kind: SeatOpen, Name: "Open"}
					}
				}
				s.lobby.Seats[env.Seat] = SeatInfo{Kind: SeatHuman, Name: cl.name, ClientID: cl.id}
			}
		}
		s.mu.Unlock()
		s.broadcastLobby()

	case "play_move":
		s.mu.Lock()
		if !s.lobby.Started || s.session == nil || s.session.Game.GameOver {
			s.mu.Unlock()
			return
		}
		turn := s.session.Game.Turn
		if s.lobby.Seats[turn].ClientID != cl.id {
			s.mu.Unlock()
			_ = cl.send(envelope{Type: "error", Error: "not your turn"})
			return
		}
		if err := s.session.PlayMove(env.Move); err != nil {
			s.mu.Unlock()
			_ = cl.send(envelope{Type: "error", Error: err.Error()})
			return
		}
		mvCopy := env.Move
		stateCopy := s.buildStateSyncLocked(&mvCopy)
		s.mu.Unlock()
		s.broadcastStateSync(stateCopy)

	case "resign":
		s.mu.Lock()
		if !s.lobby.Started || s.session == nil || s.session.Game.GameOver {
			s.mu.Unlock()
			return
		}
		seat := game.Player(game.PlayerCount)
		for p := game.Player(0); p < game.PlayerCount; p++ {
			if s.lobby.Seats[p].ClientID == cl.id && !s.session.Game.Eliminated[p] && !s.session.Game.Resigned[p] {
				seat = p
				break
			}
		}
		if seat >= game.PlayerCount {
			s.mu.Unlock()
			return
		}
		s.session.Resign(seat)
		stateCopy := s.buildStateSyncLocked(nil)
		s.mu.Unlock()
		s.broadcastStateSync(stateCopy)

	case "spectate":
		s.mu.Lock()
		if !s.lobby.Started {
			for p := game.Player(0); p < game.PlayerCount; p++ {
				if s.lobby.Seats[p].ClientID == cl.id {
					s.lobby.Seats[p] = SeatInfo{Kind: SeatOpen, Name: "Open"}
				}
			}
		}
		s.mu.Unlock()
		s.broadcastLobby()

	case "rematch_vote":
		s.mu.Lock()
		if s.lobby.Started && s.session != nil && s.session.Game.GameOver {
			seat := game.Player(game.PlayerCount)
			for p := game.Player(0); p < game.PlayerCount; p++ {
				if s.lobby.Seats[p].Kind == SeatHuman && s.lobby.Seats[p].ClientID == cl.id {
					seat = p
					break
				}
			}
			if seat < game.PlayerCount {
				s.rematchVotes[seat] = true
				needed, voted := s.rematchCountsLocked()
				if needed > 0 && voted >= needed {
					s.restartMatchLocked()
					syncMsg := s.buildStateSyncLocked(nil)
					s.mu.Unlock()
					s.broadcastStateSync(syncMsg)
					return
				}
				syncMsg := s.buildStateSyncLocked(nil)
				s.mu.Unlock()
				s.broadcastStateSync(syncMsg)
				return
			}
		}
		s.mu.Unlock()

	case "chat":
		if env.Chat == nil {
			return
		}
		text := strings.TrimSpace(env.Chat.Text)
		if text == "" {
			return
		}
		if len(text) > 140 {
			text = text[:140]
		}
		s.mu.Lock()
		seat := game.Player(game.PlayerCount)
		for p := game.Player(0); p < game.PlayerCount; p++ {
			if s.lobby.Seats[p].ClientID == cl.id {
				seat = p
				break
			}
		}
		msg := ChatMessage{
			Sender: cl.name,
			Seat:   seat,
			Text:   text,
			IsPing: env.Chat.IsPing,
		}
		clients := make([]*clientConn, 0, len(s.clients))
		for _, c := range s.clients {
			clients = append(clients, c)
		}
		s.mu.Unlock()
		out := envelope{Type: "chat", Chat: &msg}
		for _, c := range clients {
			_ = c.send(out)
		}
	}
}

func (s *Server) hostLoop() {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	lastTick := time.Now()
	botWait := time.Duration(0)

	for {
		select {
		case <-s.stopCh:
			return
		case now := <-ticker.C:
			dt := now.Sub(lastTick)
			lastTick = now

			s.mu.Lock()
			if !s.lobby.Started || s.session == nil || s.session.Game.GameOver {
				s.mu.Unlock()
				continue
			}
			g := s.session.Game
			changed := false
			var moved *game.Move

			if s.session.Clock != nil && !s.lobby.DisableTimers {
				if _, flagged := s.session.Clock.Tick(dt.Seconds(), g); flagged {
					changed = true
				}
			}

			if !g.GameOver && (s.lobby.Seats[g.Turn].Kind == SeatBot || g.Resigned[g.Turn]) {
				botWait += dt
				if botWait >= 250*time.Millisecond {
					botWait = 0
					b := s.bots[g.Turn]
					if b == nil {
						b = bot.NewRandomBot(time.Now().UnixNano())
						s.bots[g.Turn] = b
					}
					if mv, err := b.ChooseMove(g); err == nil {
						if err := s.session.PlayMove(mv); err == nil {
							mvCopy := mv
							moved = &mvCopy
							changed = true
						}
					} else if g.Resigned[g.Turn] {
						g.HandleTimeout(g.Turn)
						changed = true
					}
				}
			} else {
				botWait = 0
			}

			var syncMsg *StateSync
			if changed {
				syncMsg = s.buildStateSyncLocked(moved)
			}
			s.mu.Unlock()

			if syncMsg != nil {
				s.broadcastStateSync(syncMsg)
			}
		}
	}
}

func (s *Server) spectatorCountLocked() int {
	seated := make(map[string]bool, game.PlayerCount)
	for p := game.Player(0); p < game.PlayerCount; p++ {
		if s.lobby.Seats[p].Kind == SeatHuman && s.lobby.Seats[p].ClientID != "" {
			seated[s.lobby.Seats[p].ClientID] = true
		}
	}
	count := 0
	for id := range s.clients {
		if !seated[id] {
			count++
		}
	}
	return count
}

func (s *Server) rematchCountsLocked() (needed, voted int) {
	for p := game.Player(0); p < game.PlayerCount; p++ {
		if s.lobby.Seats[p].Kind == SeatHuman && s.lobby.Seats[p].ClientID != "" {
			needed++
			if s.rematchVotes[p] {
				voted++
			}
		}
	}
	return needed, voted
}

func (s *Server) restartMatchLocked() {
	tc := s.tc
	if s.lobby.DisableTimers {
		tc = game.TimeUntimed()
	}
	s.session = game.NewSession(s.lobby.Mode, tc)
	s.rematchVotes = [game.PlayerCount]bool{}
	seedBase := time.Now().UnixNano()
	for p := game.Player(0); p < game.PlayerCount; p++ {
		if s.lobby.Seats[p].Kind == SeatBot {
			b, err := bot.Create(s.lobby.Seats[p].BotID, seedBase+int64(p)*101)
			if err != nil {
				b = bot.NewRandomBot(seedBase + int64(p)*101)
			}
			s.bots[p] = b
		} else {
			s.bots[p] = nil
		}
	}
}

func (s *Server) buildStateSyncLocked(lastMove *game.Move) *StateSync {
	var rem [game.PlayerCount]int64
	untimed := true
	if s.session.Clock != nil && !s.session.Clock.Control.Untimed && !s.lobby.DisableTimers {
		untimed = false
		for p := game.Player(0); p < game.PlayerCount; p++ {
			rem[p] = int64(s.session.Clock.Remaining[p])
		}
	}
	needed := 0
	if s.session.Game.GameOver {
		needed, _ = s.rematchCountsLocked()
	}
	hist := append([]game.HistoryEntry(nil), s.session.History...)
	return &StateSync{
		Game:          s.session.Game.Clone(),
		History:       hist,
		RemainingNs:   rem,
		Untimed:       untimed,
		LastMove:      lastMove,
		Seats:         s.lobby.Seats,
		Spectators:    s.spectatorCountLocked(),
		RematchVotes:  s.rematchVotes,
		RematchNeeded: needed,
	}
}

func (s *Server) broadcastLobby() {
	s.mu.Lock()
	s.lobby.Spectators = s.spectatorCountLocked()
	lobbyCopy := s.lobby
	clients := make([]*clientConn, 0, len(s.clients))
	for _, cl := range s.clients {
		clients = append(clients, cl)
	}
	s.mu.Unlock()

	env := envelope{Type: "lobby_state", Lobby: &lobbyCopy}
	for _, cl := range clients {
		_ = cl.send(env)
	}
}

func (s *Server) broadcastState(lastMove *game.Move) {
	s.mu.Lock()
	syncMsg := s.buildStateSyncLocked(lastMove)
	s.mu.Unlock()
	s.broadcastStateSync(syncMsg)
}

func (s *Server) broadcastStateSync(syncMsg *StateSync) {
	s.mu.Lock()
	clients := make([]*clientConn, 0, len(s.clients))
	for _, cl := range s.clients {
		clients = append(clients, cl)
	}
	s.mu.Unlock()

	env := envelope{Type: "state_sync", State: syncMsg}
	for _, cl := range clients {
		_ = cl.send(env)
	}
}

// Client connects to a netplay Server over TCP.
type Client struct {
	conn     net.Conn
	enc      *json.Encoder
	sendMu   sync.Mutex
	mu       sync.Mutex
	clientID string
	lobby    *LobbyState
	pending  []*StateSync
	chats    []ChatMessage
	lastErr  string
	closed   bool
}

// Dial connects to a netplay host at addr and sends an initial join message.
func Dial(addr, name string) (*Client, error) {
	conn, err := net.DialTimeout("tcp", addr, 4*time.Second)
	if err != nil {
		return nil, err
	}
	c := &Client{
		conn: conn,
		enc:  json.NewEncoder(conn),
	}
	go c.readLoop()
	if err := c.send(envelope{Type: "join", Name: name}); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return c, nil
}

// Close disconnects from the host.
func (c *Client) Close() {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	_ = c.conn.Close()
}

func (c *Client) send(env envelope) error {
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	return c.enc.Encode(env)
}

func (c *Client) readLoop() {
	scanner := bufio.NewScanner(c.conn)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var env envelope
		if err := json.Unmarshal([]byte(line), &env); err != nil {
			continue
		}
		c.mu.Lock()
		switch env.Type {
		case "welcome":
			c.clientID = env.ClientID
			if env.Lobby != nil {
				cp := *env.Lobby
				c.lobby = &cp
			}
		case "lobby_state":
			if env.Lobby != nil {
				cp := *env.Lobby
				c.lobby = &cp
			}
		case "state_sync":
			if env.State != nil {
				c.pending = append(c.pending, env.State)
			}
		case "chat":
			if env.Chat != nil {
				c.chats = append(c.chats, *env.Chat)
				if len(c.chats) > 50 {
					c.chats = c.chats[len(c.chats)-50:]
				}
			}
		case "error":
			c.lastErr = env.Error
		}
		c.mu.Unlock()
	}
	c.mu.Lock()
	if !c.closed {
		c.lastErr = "disconnected from host"
	}
	c.mu.Unlock()
}

// Lobby returns the latest lobby state, client ID, and local assigned seat (or -1).
func (c *Client) Lobby() (*LobbyState, string, game.Player, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var cp *LobbyState
	seat := game.Player(game.PlayerCount)
	if c.lobby != nil {
		l := *c.lobby
		cp = &l
		for p := game.Player(0); p < game.PlayerCount; p++ {
			if c.lobby.Seats[p].ClientID == c.clientID && c.clientID != "" {
				seat = p
				break
			}
		}
	}
	return cp, c.clientID, seat, c.lastErr
}

// PollStates drains any queued StateSync updates from the host.
func (c *Client) PollStates() []*StateSync {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.pending) == 0 {
		return nil
	}
	out := c.pending
	c.pending = nil
	return out
}

// ClaimSeat requests to switch to seat p in the lobby.
func (c *Client) ClaimSeat(p game.Player) error {
	return c.send(envelope{Type: "claim_seat", Seat: p})
}

// Spectate releases any claimed seat in the lobby so the client enters as a spectator.
func (c *Client) Spectate() error {
	return c.send(envelope{Type: "spectate"})
}

// SendRematchVote signals that this client votes for a rematch after GameOver.
func (c *Client) SendRematchVote() error {
	return c.send(envelope{Type: "rematch_vote"})
}

// SendMove submits a move to the authoritative host.
func (c *Client) SendMove(mv game.Move) error {
	return c.send(envelope{Type: "play_move", Move: mv})
}

// SendResign submits a resignation to the authoritative host.
func (c *Client) SendResign() error {
	return c.send(envelope{Type: "resign"})
}

// SendChat sends a chat message or quick ping to all players in the match.
func (c *Client) SendChat(text string, isPing bool) error {
	return c.send(envelope{
		Type: "chat",
		Chat: &ChatMessage{Text: text, IsPing: isPing},
	})
}

// Chats returns a snapshot of received chat messages and pings.
func (c *Client) Chats() []ChatMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.chats) == 0 {
		return nil
	}
	out := make([]ChatMessage, len(c.chats))
	copy(out, c.chats)
	return out
}

// LocalIPHint returns a non-loopback LAN IPv4 address if available, else 127.0.0.1.
func LocalIPHint() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "127.0.0.1"
	}
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if v4 := ipnet.IP.To4(); v4 != nil {
				return v4.String()
			}
		}
	}
	return "127.0.0.1"
}
