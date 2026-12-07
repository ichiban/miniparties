# miniparties build plan

One Go binary (`package main`, stdlib `net/http` + `html/template`) that serves HTMX pages.
State lives in SQLite3 (`modernc.org/sqlite`, pure Go, so `go install` needs no cgo).
Templates, CSS, htmx and the font are embedded with `go:embed`.
Live updates use one Server-Sent Events stream per browser. Each event makes the page
re-fetch its own view, so every player gets a view rendered for them alone.

Each phase ends at a checkpoint: `go vet`, `go test`, a live run with several players,
then a git commit tagged `phase-N`.

## Core data shape

Tables: `players(id, name)`, `rooms(id, game_kind, game_state JSON, kick_by, kick_target, kick_until)`,
`members(room_id, seq, player_id)`, `queue(room_id, seq, game_kind)`.

```go
type Room struct {
    ID      string
    Members []PlayerID  // join order
    GameKey string
    Game    Game        // nil = lobby; stored as JSON in rooms.game_state
    Queue   []string    // game keys, head starts next
    Kick    *KickVote   // at most one at a time
}

type Game interface {           // Bingo, OldMaid, WordWolf
    Players() []PlayerID        // members not listed here wait for the next game
    Act(r *Room, p PlayerID, f url.Values) error
    Leave(p PlayerID)           // the game continues without p
    Done() bool
    Render(r *Room, p PlayerID) template.HTML
}
```

Every request goes through `withRoom`: take the per-room lock, load the room, settle the clock,
apply the change, save in one transaction, and notify open pages. There are no server timers.
Deadlines (the kick window, the Word Wolf discussion) are stored timestamps resolved on the
next load. A page whose countdown reaches zero re-fetches, which triggers that load. A restart
loses nothing.

## Phases (landing order, each depends on the one before)

### Phase 1: rooms and lobby
Files: `main.go`, `room.go`, `room_test.go`, `web/*`
- [x] Home: enter a name and create a room
- [x] Room page shows a QR code (`rsc.io/qr`) of the join URL. When the host browses via localhost, the URL uses the LAN IP instead
- [x] Join via the URL and live member list over SSE
- [x] Leave at any time. The player is dropped from the running game
- [x] Kick vote: anyone except the kicker and the target can object within 15s. One objection cancels the kick
- [x] Pick and start a game, queue games while one runs, continue to the next game in the queue (code; proven live in Phase 2, the first phase with a game)
- [x] Players who join mid-game wait for the next game (code; proven live in Phase 2)
- [x] SNES window theme
- [x] Verify: unit tests for the kick vote. Live: 3 scripted players join, kick with and without an objection, leave, and the empty room is deleted. Result: 8/8 PASS. Screenshots taken with headless Chrome, because the Chrome extension was not connected

### Phase 2: Bingo
Files: `bingo.go`, `games_test.go`
- [x] 5x5 B-I-N-G-O card per player with a free center. Anyone can draw. Players tap drawn numbers to mark them. BINGO! is checked against the card
- [x] Verify: a test for line detection. Live: start, late joiner waits, queue, draw, mark, claim, restart the server mid-game with state intact, end, then next starts the queued game. Result: 10/10 PASS. The first run caught a crash: the view rendered the game for waiting members. Fixed in `view`

### Phase 3: Old Maid
Files: `oldmaid.go`, `games_test.go`
- [x] 53-card deck (one joker) dealt to all players, with pairs discarded automatically. Each player draws a face-down card from the next player who still has cards. A player can shuffle their own hand. The last player holding the joker loses
- [x] When a player leaves, their hand is dealt to the others
- [x] Verify: tests for pair discard, 50 random 4-player games played to the end, and the card count after a player leaves. Live: 2 players draw until the game ends, and the loser holds the joker. Result: 4/4 PASS. The live run caught a tell: a drawn card always landed at the end of the hand. It now goes to a random slot

### Phase 4: Word Wolf
Files: `wordwolf.go`, `games_test.go`
- [x] Needs at least 3 players. One wolf gets the other word of the pair. The discussion runs 3 minutes, or ends early on demand. Then everyone votes, and a single top-voted wolf means the villagers win. A tie means the wolf wins
- [x] Verify: tests for a majority on the wolf, a tie, the wrong pick, the wolf leaving, and voting during the discussion. Live: 3 players get two distinct words, end the talk early, vote, and the villagers win with both words revealed. Result: 6/6 PASS. Not run live: letting the 3-minute clock expire. Its code path is the same `Voting(now)` check that ending early uses

## Out of scope (noted, not built)
- Cleanup of abandoned rooms. A room is deleted only when its last member leaves.
- Banning kicked players. They can rescan the QR code.
- Translations. The UI is English only.
