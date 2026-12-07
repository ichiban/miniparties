# miniparties

A collection of online mini party games.

## Basics

Each game shares the basic structure.

### Room

The first thing you do is to create a *room*.

A room has a QR code.
If your friend reads the QR code on their phone, they'll join the room.

Everyone in the same room will be playing the same game.

Once a game is started, a newly-joined member has to wait for the next game.

You can leave the room at any time. You'll lose the ongoing game and the next game will begin without you.

You can kick anyone in the room but if someone other than you and the member you kicked objected in a certain period of time, they'll stay.

### Game Selection

Once everyone is in the room, you can select and start a game.
While a game is going on, you can queue the next game.

## Games

### Bingo

### Old Maid

### Word Wolf

## Installation

```console
$ go install github.com/ichiban/miniparties@latest
```

## Running

```console
$ miniparties -addr :8080 -db miniparties.db
```

Open `http://localhost:8080` and create a room. Phones on the same network can scan the QR code.
If the guessed address is wrong, for example behind a proxy, set it with `-url https://party.example.com`.
