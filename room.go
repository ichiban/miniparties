package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"slices"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

type PlayerID string

// Game is one round of a party game. It is stored as JSON, so its state lives in exported fields.
// Anything time-based is derived from stored timestamps on read, so no timer has to survive a restart.
type Game interface {
	Players() []PlayerID
	Act(r *Room, p PlayerID, f url.Values) error
	Leave(p PlayerID)
	Done() bool
	Render(r *Room, p PlayerID) template.HTML
}

type gameKind struct {
	Key, Title, Blurb string
	Min               int
	New               func(players []PlayerID) Game
	Load              func([]byte) (Game, error)
}

// gameID tells one game apart from the next, so a page knows when a new game's sounds are due.
func gameID() string { return rand.Text()[:8] }

// loader decodes the stored JSON of game type T.
func loader[T any, PT interface {
	*T
	Game
}]() func([]byte) (Game, error) {
	return func(b []byte) (Game, error) {
		var g T
		err := json.Unmarshal(b, &g)
		return PT(&g), err
	}
}

var gameKinds = []gameKind{
	{Key: "bingo", Title: "Bingo", Blurb: "Called numbers mark themselves. Five in a row wins.", Min: 1, New: newBingo, Load: loader[Bingo]()},
	{Key: "oldmaid", Title: "Old Maid", Blurb: "Draw, pair, and don't get stuck with the joker.", Min: 2, New: newOldMaid, Load: loader[OldMaid]()},
	{Key: "wordwolf", Title: "Word Wolf", Blurb: "One of you has a different word. Talk, then vote out the wolf.", Min: 3, New: newWordWolf, Load: loader[WordWolf]()},
}

func findGame(key string) (gameKind, bool) {
	for _, g := range gameKinds {
		if g.Key == key {
			return g, true
		}
	}
	return gameKind{}, false
}

const kickWindow = 15 * time.Second

type KickVote struct {
	By, Target PlayerID
	Until      time.Time
}

type Room struct {
	ID      string
	Members []PlayerID // join order
	GameKey string
	Game    Game // nil = lobby
	Queue   []string
	Kick    *KickVote
	names   map[PlayerID]string
}

func (r *Room) Name(p PlayerID) string {
	if n, ok := r.names[p]; ok {
		return n
	}
	var n string
	db.QueryRow(`SELECT name FROM players WHERE id = ?`, p).Scan(&n)
	r.names[p] = n
	return n
}

func (r *Room) IsMember(p PlayerID) bool { return slices.Contains(r.Members, p) }

func (r *Room) InGame(p PlayerID) bool {
	return r.Game != nil && slices.Contains(r.Game.Players(), p)
}

func (r *Room) join(p PlayerID, name string) {
	r.names[p] = name
	if !r.IsMember(p) {
		r.Members = append(r.Members, p)
	}
}

func (r *Room) leave(p PlayerID) {
	i := slices.Index(r.Members, p)
	if i < 0 {
		return
	}
	r.Members = slices.Delete(r.Members, i, i+1)
	if r.InGame(p) {
		r.Game.Leave(p)
	}
	if r.Kick != nil && (r.Kick.Target == p || r.Kick.By == p) {
		r.Kick = nil
	}
	if r.Kick != nil && len(r.objectors()) == 0 {
		target := r.Kick.Target
		r.Kick = nil
		r.leave(target)
	}
}

// objectors are the members who may veto the current kick.
func (r *Room) objectors() []PlayerID {
	var o []PlayerID
	for _, p := range r.Members {
		if p != r.Kick.By && p != r.Kick.Target {
			o = append(o, p)
		}
	}
	return o
}

func (r *Room) CanObject(p PlayerID) bool {
	return r.Kick != nil && slices.Contains(r.objectors(), p)
}

func (r *Room) kick(by, target PlayerID, now time.Time) error {
	switch {
	case r.Kick != nil:
		return errors.New("a kick vote is already running")
	case by == target || !r.IsMember(target):
		return errors.New("can't kick that player")
	}
	r.Kick = &KickVote{By: by, Target: target, Until: now.Add(kickWindow)}
	if len(r.objectors()) == 0 {
		r.Kick = nil
		r.leave(target)
	}
	return nil
}

func (r *Room) object(p PlayerID) {
	if r.CanObject(p) {
		r.Kick = nil
	}
}

// settle applies whatever the clock decided since the room was saved. It reports whether anything changed.
func (r *Room) settle(now time.Time) bool {
	if r.Kick == nil || now.Before(r.Kick.Until) {
		return false
	}
	target := r.Kick.Target
	r.Kick = nil
	r.leave(target)
	return true
}

func (r *Room) start(key string) error {
	if r.Game != nil && !r.Game.Done() {
		return errors.New("a game is in progress")
	}
	g, ok := findGame(key)
	if !ok {
		return errors.New("unknown game")
	}
	if len(r.Members) < g.Min {
		return fmt.Errorf("%s needs at least %d players", g.Title, g.Min)
	}
	r.GameKey = key
	r.Game = g.New(slices.Clone(r.Members))
	return nil
}

func (r *Room) enqueue(key string) error {
	if _, ok := findGame(key); !ok {
		return errors.New("unknown game")
	}
	r.Queue = append(r.Queue, key)
	return nil
}

// next ends a finished game and starts the head of the queue, if any.
func (r *Room) next() error {
	if r.Game == nil || !r.Game.Done() {
		return nil
	}
	r.Game, r.GameKey = nil, ""
	if len(r.Queue) == 0 {
		return nil
	}
	key := r.Queue[0]
	r.Queue = r.Queue[1:]
	return r.start(key)
}

// Storage. SQLite is the source of truth; a room lives in memory only while one request holds its lock.

var db *sql.DB

const schema = `
CREATE TABLE IF NOT EXISTS players (
	id   TEXT PRIMARY KEY,
	name TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS rooms (
	id          TEXT PRIMARY KEY,
	game_kind   TEXT NOT NULL DEFAULT '',
	game_state  BLOB,
	kick_by     TEXT,
	kick_target TEXT,
	kick_until  INTEGER,
	created_at  INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS members (
	room_id   TEXT NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
	seq       INTEGER NOT NULL,
	player_id TEXT NOT NULL REFERENCES players(id),
	PRIMARY KEY (room_id, seq)
);
CREATE TABLE IF NOT EXISTS queue (
	room_id   TEXT NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
	seq       INTEGER NOT NULL,
	game_kind TEXT NOT NULL,
	PRIMARY KEY (room_id, seq)
);`

func openDB(path string) error {
	var err error
	db, err = sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1) // ponytail: one connection serializes all queries; use a read pool if this ever bottlenecks
	_, err = db.Exec(schema)
	return err
}

// roomLocks serializes requests per room so load-modify-save never races.
var (
	roomLocksMu sync.Mutex
	roomLocks   = map[string]*sync.Mutex{}
)

func lockRoom(id string) func() {
	roomLocksMu.Lock()
	m := roomLocks[id]
	if m == nil {
		m = &sync.Mutex{}
		roomLocks[id] = m
	}
	roomLocksMu.Unlock()
	m.Lock()
	return m.Unlock
}

func createRoom(p PlayerID, name string) (string, error) {
	for {
		id := rand.Text()[:5]
		res, err := db.Exec(`INSERT INTO rooms (id, created_at) VALUES (?, ?) ON CONFLICT DO NOTHING`, id, time.Now().Unix())
		if err != nil {
			return "", err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue // id taken
		}
		_, err = withRoom(id, func(r *Room) error { r.join(p, name); return nil })
		return id, err
	}
}

var errNoRoom = errors.New("that room is gone")

// withRoom loads room id, settles the clock, runs fn, saves, and tells every open page to refresh.
// fn may be nil for a read; a read saves and notifies only when settling changed the room.
func withRoom(id string, fn func(*Room) error) (*Room, error) {
	unlock := lockRoom(id)
	defer unlock()
	r, err := loadRoom(id)
	if err != nil {
		return nil, err
	}
	changed := r.settle(time.Now())
	var fnErr error
	if fn != nil {
		fnErr = fn(r)
		changed = true
	}
	if changed {
		if err := saveRoom(r); err != nil {
			return nil, err
		}
		notify(id)
	}
	return r, fnErr
}

func loadRoom(id string) (*Room, error) {
	r := &Room{ID: id, names: map[PlayerID]string{}}
	var state []byte
	var kickBy, kickTarget sql.NullString
	var kickUntil sql.NullInt64
	err := db.QueryRow(`SELECT game_kind, game_state, kick_by, kick_target, kick_until FROM rooms WHERE id = ?`, id).
		Scan(&r.GameKey, &state, &kickBy, &kickTarget, &kickUntil)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNoRoom
	}
	if err != nil {
		return nil, err
	}
	if r.GameKey != "" {
		g, ok := findGame(r.GameKey)
		if !ok {
			return nil, fmt.Errorf("unknown game %q in room %s", r.GameKey, id)
		}
		if r.Game, err = g.Load(state); err != nil {
			return nil, err
		}
	}
	if kickBy.Valid {
		r.Kick = &KickVote{By: PlayerID(kickBy.String), Target: PlayerID(kickTarget.String), Until: time.UnixMilli(kickUntil.Int64)}
	}
	rows, err := db.Query(`SELECT p.id, p.name FROM members m JOIN players p ON p.id = m.player_id WHERE m.room_id = ? ORDER BY m.seq`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p PlayerID
		var name string
		if err := rows.Scan(&p, &name); err != nil {
			rows.Close()
			return nil, err
		}
		r.Members = append(r.Members, p)
		r.names[p] = name
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	qrows, err := db.Query(`SELECT game_kind FROM queue WHERE room_id = ? ORDER BY seq`, id)
	if err != nil {
		return nil, err
	}
	defer qrows.Close()
	for qrows.Next() {
		var k string
		if err := qrows.Scan(&k); err != nil {
			return nil, err
		}
		r.Queue = append(r.Queue, k)
	}
	return r, qrows.Err()
}

// saveRoom writes the whole room back. A room with no members is deleted.
func saveRoom(r *Room) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if len(r.Members) == 0 {
		if _, err := tx.Exec(`DELETE FROM rooms WHERE id = ?`, r.ID); err != nil {
			return err
		}
		return tx.Commit()
	}
	var state []byte
	if r.Game != nil {
		if state, err = json.Marshal(r.Game); err != nil {
			return err
		}
	}
	var kickBy, kickTarget, kickUntil any
	if k := r.Kick; k != nil {
		kickBy, kickTarget, kickUntil = string(k.By), string(k.Target), k.Until.UnixMilli()
	}
	if _, err := tx.Exec(`UPDATE rooms SET game_kind = ?, game_state = ?, kick_by = ?, kick_target = ?, kick_until = ? WHERE id = ?`,
		r.GameKey, state, kickBy, kickTarget, kickUntil, r.ID); err != nil {
		return err
	}
	for _, p := range r.Members {
		if _, err := tx.Exec(`INSERT INTO players (id, name) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET name = excluded.name`, p, r.names[p]); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM members WHERE room_id = ?`, r.ID); err != nil {
		return err
	}
	for i, p := range r.Members {
		if _, err := tx.Exec(`INSERT INTO members (room_id, seq, player_id) VALUES (?, ?, ?)`, r.ID, i, p); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM queue WHERE room_id = ?`, r.ID); err != nil {
		return err
	}
	for i, k := range r.Queue {
		if _, err := tx.Exec(`INSERT INTO queue (room_id, seq, game_kind) VALUES (?, ?, ?)`, r.ID, i, k); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Live updates: each open page holds one channel; any change pings every channel of the room.

var (
	subsMu sync.Mutex
	subs   = map[string]map[chan struct{}]bool{}
)

func subscribe(id string) (chan struct{}, func()) {
	c := make(chan struct{}, 1)
	subsMu.Lock()
	if subs[id] == nil {
		subs[id] = map[chan struct{}]bool{}
	}
	subs[id][c] = true
	subsMu.Unlock()
	return c, func() {
		subsMu.Lock()
		delete(subs[id], c)
		if len(subs[id]) == 0 {
			delete(subs, id)
		}
		subsMu.Unlock()
	}
}

func notify(id string) {
	subsMu.Lock()
	defer subsMu.Unlock()
	for c := range subs[id] {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}
