# miniparties

A collection of party games that friends in the same place play on their phones.
One person creates a room, and everyone else scans its QR code to join.
There is no app to install and no account to create.

![Three phones: Alice creates a room, Bob and Carol join, Bob starts a kick vote against Carol, and Alice objects.](docs/lobby.gif)

## How a party works

Every game uses the same room and lobby.

### Rooms

1. Open miniparties, enter your name, and select **Create room**.
2. Show the room's QR code to your friends.
3. Each friend scans the code, enters a name, and joins.

The member list updates on every screen as people join and leave.
Everyone in a room plays the same game.

If you join while a game is in progress, you wait for the next game.
The member list marks you as **(waiting)**.

You can select **Leave room** at any time.
If a game is in progress, you lose your place in that game, and the game continues without you.
The room closes when its last member leaves.

### Kicking a member

Any member can select **Kick** next to another member's name.
The other members then have 15 seconds to select **Object!**.

- If one member objects, the kick is cancelled and the member stays.
- If nobody objects within 15 seconds, the member is removed.
- If no member other than the kicker and the target is in the room, the kick happens at once.

The kicker and the target cannot object.
Only one kick vote can run at a time.
A removed member can join again by scanning the QR code.

### Choosing games

In the lobby, any member can start a game from **Choose a game**.
A game does not start if the room has fewer members than the game needs.

While a game is in progress, the same menu becomes **Queue a game**.
Queued games appear under **Up next**.
When a game ends, any member can select **Next game** to start the first queued game, or **Back to lobby** if the queue is empty.

## Games

| Game | Players |
| --- | --- |
| Bingo | 1 or more |
| Old Maid | 2 or more |
| Word Wolf | 3 or more |

### Bingo

![Three players' bingo cards mark called numbers until Carol gets BINGO.](docs/bingo.gif)

Each player gets a 5 by 5 card.
The columns are B (1 to 15), I (16 to 30), N (31 to 45), G (46 to 60), and O (61 to 75).
The center square is free.

- Any player can select **Draw a number** to call the next number.
- The called number is marked on every card that has it. The cell pops, and a short sound plays.
- When a call completes a row, a column, or a diagonal on your card, you are listed as a winner. Everyone sees a **BINGO!** banner, and a fanfare plays.
- Winners are ranked by the call that completed their line. Players who win on the same call are ranked in seat order.

The game ends when every player has won, or when a player selects **End game**.

### Old Maid

![Three players take turns drawing face-down cards from each other and throwing away pairs.](docs/oldmaid.gif)

The game uses a 52-card deck plus one joker.
All cards are dealt, and each player's pairs of equal rank are thrown away automatically.

- On your turn, you draw one face-down card from the next player who still holds cards.
- If the drawn card makes a pair, the pair is thrown away. The drawn card goes into a random position in your hand.
- The player you drew from takes the next turn. If that player has no cards left, the next player who still holds cards takes it.
- When you hold two or more cards, you can select **Shuffle my hand**.
- A player whose hand is empty is out. Players are ranked in the order they go out.

The last player who holds the joker is the Old Maid and loses.
If a player leaves, their cards are dealt to the players who still hold cards.

### Word Wolf

![Two players get Apple and the wolf gets Orange. They vote, and the villagers catch the wolf.](docs/wordwolf.gif)

Every player gets a secret word.
One player, the wolf, gets a different but similar word, for example "Coffee" for the villagers and "Tea" for the wolf.
Nobody, including the wolf, is told who has the other word.

1. Talk for up to 3 minutes. Describe your word without saying it, and listen for the player whose word does not match. Any player can select **Start the vote now** to end the talk early.
2. Vote for one other player.
3. When every player has voted, the result shows the votes and both words.

- If the wolf gets the most votes, with no tie, the villagers win.
- If another player gets the most votes, or the vote is tied, the wolf wins.
- If the wolf leaves, the villagers win.
- If fewer than 2 players remain, the game ends with no winner.

The words are in English.

### Sound

Every game plays chiptune sound effects.

| Game | Sounds |
| --- | --- |
| Bingo | A blip when the called number is on your card. A fanfare for everyone when a player gets BINGO. |
| Old Maid | The deal, each draw, each pair thrown away, and a chime when your turn starts. Drawing the joker sounds like any other draw, so the people around you cannot hear who has it. A jingle at the end, sad for the Old Maid. |
| Word Wolf | A tune when the words are handed out. A tick for each of the last 10 seconds of the talk, and a gong when the vote opens. A tick for each vote. A jingle at the end that tells you whether your side won. |

Each sound plays once per event. Reloading the page does not replay a sound.
Browsers play sound only after you interact with the page, so tap anywhere once to turn sound on.

## Installation

You need Go 1.27 or later.

```console
$ go install github.com/ichiban/miniparties@latest
```

The binary includes everything that it needs. SQLite is compiled in, so you do not need cgo or a C compiler.

## Running

```console
$ miniparties -addr 0.0.0.0:8080
```

Open `http://localhost:8080` on the host and create a room.
Phones on the same network join with the QR code.

When you open the page through `localhost`, the QR code uses the host's LAN address instead, because a phone cannot reach `localhost`.
If that address is wrong, for example when the server is behind a proxy, set the public address with `-url`.

| Flag | Default | Description |
| --- | --- | --- |
| `-addr` | `:8080` | The address and port to listen on. |
| `-db` | `miniparties.db` | The SQLite database file. The server creates the file if it does not exist. |
| `-url` | Guessed from the request | The public base URL that the QR code points to, for example `https://party.example.com`. |

All rooms and games are stored in the database file, so a restart does not end a game in progress.

## Development

```console
$ go test ./...
$ go run . -addr 0.0.0.0:8080
```

| Path | Contents |
| --- | --- |
| `main.go` | HTTP routes, player cookies, the live-update stream, and the QR code. |
| `room.go` | Rooms, kick votes, the game queue, and SQLite storage. |
| `bingo.go`, `oldmaid.go`, `wordwolf.go` | One file per game. |
| `web/` | HTML templates, CSS, htmx, and the Press Start 2P font. These files are embedded in the binary. |
| `PLAN.md` | The build plan and the verification result for each phase. |

To add a game, write a type that implements the `Game` interface in `room.go`, and add it to `gameKinds`.
The game state is saved as JSON, so keep it in exported fields.

The Press Start 2P font is licensed under the SIL Open Font License. See `web/OFL.txt`.
