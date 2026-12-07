package main

import (
	"errors"
	"fmt"
	"html/template"
	"math/rand/v2"
	"net/url"
	"slices"
	"time"
)

const talkTime = 3 * time.Minute

// wordPairs are close-but-different words: the villagers get one, the wolf gets the other.
var wordPairs = [][2]string{
	{"Coffee", "Tea"}, {"Cat", "Dog"}, {"Beach", "Pool"}, {"Pizza", "Burger"}, {"Guitar", "Piano"},
	{"Train", "Bus"}, {"Winter", "Summer"}, {"Soccer", "Basketball"}, {"Sushi", "Ramen"}, {"Movie", "Concert"},
	{"Library", "Bookstore"}, {"Rice", "Bread"}, {"Mountain", "Forest"}, {"Apple", "Orange"}, {"Doctor", "Nurse"},
	{"Birthday", "Wedding"}, {"Email", "Letter"}, {"Camping", "Picnic"}, {"Ice cream", "Cake"}, {"Rain", "Snow"},
	{"Bicycle", "Skateboard"}, {"Zoo", "Aquarium"}, {"Chess", "Shogi"}, {"Bath", "Shower"}, {"Moon", "Sun"},
	{"Lion", "Tiger"}, {"Phone", "Tablet"}, {"Breakfast", "Dinner"}, {"Hotel", "Hostel"}, {"Karaoke", "Dance"},
}

type WordWolf struct {
	ID       string
	Order    []PlayerID
	Wolf     PlayerID
	Village  string
	WolfWord string
	VoteAt   time.Time // the discussion ends here; voting starts
	Votes    map[PlayerID]PlayerID
	Finished bool
	Winner   string // "village" or "wolf"; empty if the game was abandoned
	Reason   string
}

func newWordWolf(players []PlayerID) Game {
	pair := wordPairs[rand.IntN(len(wordPairs))]
	if rand.IntN(2) == 0 {
		pair[0], pair[1] = pair[1], pair[0]
	}
	return &WordWolf{
		ID: gameID(), Order: players, Wolf: players[rand.IntN(len(players))],
		Village: pair[0], WolfWord: pair[1],
		VoteAt: time.Now().Add(talkTime), Votes: map[PlayerID]PlayerID{},
	}
}

func (g *WordWolf) Players() []PlayerID { return g.Order }
func (g *WordWolf) Done() bool          { return g.Finished }

func (g *WordWolf) Voting(now time.Time) bool { return !g.Finished && !now.Before(g.VoteAt) }

func (g *WordWolf) Word(p PlayerID) string {
	if p == g.Wolf {
		return g.WolfWord
	}
	return g.Village
}

func (g *WordWolf) Leave(p PlayerID) {
	g.Order = slices.DeleteFunc(g.Order, func(q PlayerID) bool { return q == p })
	delete(g.Votes, p)
	for v, t := range g.Votes {
		if t == p {
			delete(g.Votes, v) // their pick left; let them vote again
		}
	}
	switch {
	case g.Finished:
	case p == g.Wolf:
		g.Finished, g.Winner, g.Reason = true, "village", "The wolf ran away!"
	case len(g.Order) < 2:
		g.Finished, g.Reason = true, "Not enough players left."
	default:
		g.tally()
	}
}

func (g *WordWolf) Act(_ *Room, p PlayerID, f url.Values) error {
	now := time.Now()
	switch f.Get("op") {
	case "endtalk":
		if now.Before(g.VoteAt) {
			g.VoteAt = now
		}
	case "vote":
		t := PlayerID(f.Get("target"))
		if !g.Voting(now) {
			return errors.New("voting hasn't started")
		}
		if t == p || !slices.Contains(g.Order, t) {
			return errors.New("vote for someone else")
		}
		g.Votes[p] = t
		g.tally()
	}
	return nil
}

// tally ends the game once everyone has voted. Only a single most-voted wolf loses; a tie lets the wolf escape.
func (g *WordWolf) tally() {
	if len(g.Votes) < len(g.Order) {
		return
	}
	g.Finished = true
	top, tied := g.Top()
	if !tied && top == g.Wolf {
		g.Winner, g.Reason = "village", "The villagers caught the wolf!"
	} else if tied {
		g.Winner, g.Reason = "wolf", "The vote was tied. The wolf got away!"
	} else {
		g.Winner, g.Reason = "wolf", "The villagers picked the wrong player!"
	}
}

func (g *WordWolf) Count(p PlayerID) (n int) {
	for _, t := range g.Votes {
		if t == p {
			n++
		}
	}
	return n
}

// Top is the most-voted player, and whether others share that count.
func (g *WordWolf) Top() (top PlayerID, tied bool) {
	best := -1
	for _, p := range g.Order {
		switch n := g.Count(p); {
		case n > best:
			top, best, tied = p, n, false
		case n == best:
			tied = true
		}
	}
	return top, tied
}

func (g *WordWolf) Render(r *Room, p PlayerID) template.HTML {
	key, sfx := g.sounds(p, time.Now())
	return render("wordwolf", map[string]any{
		"R": r, "G": g, "Me": p, "Word": g.Word(p), "Voting": g.Voting(time.Now()), "MyVote": g.Votes[p],
		"Key": key, "Sfx": sfx,
	})
}

// sounds names the latest event and the effect player p hears for it.
func (g *WordWolf) sounds(p PlayerID, now time.Time) (key, sfx string) {
	switch {
	case g.Finished:
		if g.Winner == "" {
			return g.ID + ":end", "lose"
		}
		if (g.Winner == "wolf") == (p == g.Wolf) {
			return g.ID + ":end", "win"
		}
		return g.ID + ":end", "lose"
	case !g.Voting(now):
		return g.ID + ":talk", "reveal"
	case len(g.Votes) == 0:
		return g.ID + ":vote", "gong"
	default:
		return fmt.Sprintf("%s:vote:%d", g.ID, len(g.Votes)), "card"
	}
}
