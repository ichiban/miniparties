package main

import (
	"errors"
	"fmt"
	"html/template"
	"math/rand/v2"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Card is a playing card. Rank 1-13 is A-K; rank 0 is the joker, which never pairs.
type Card struct{ Rank, Suit int }

func (c Card) RankName() string {
	return [...]string{"JOKER", "A", "2", "3", "4", "5", "6", "7", "8", "9", "10", "J", "Q", "K"}[c.Rank]
}

func (c Card) SuitMark() string {
	if c.Rank == 0 {
		return "☺"
	}
	return [...]string{"♠", "♥", "♦", "♣"}[c.Suit]
}
func (c Card) Red() bool { return c.Rank != 0 && (c.Suit == 1 || c.Suit == 2) }

type OldMaid struct {
	ID       string
	Order    []PlayerID // seats, in drawing order
	Hands    map[PlayerID][]Card
	Turn     PlayerID // who draws next
	Out      []PlayerID
	Loser    PlayerID
	Finished bool
	Log      string
	Moves    int      // counts draws and leaves; each one is a new event for the sounds
	Drawer   PlayerID // who made the last draw, if the last event was a draw
	Pair     bool     // the last draw made a pair
	Joker    bool     // the last draw took the joker
}

func newOldMaid(players []PlayerID) Game {
	g := &OldMaid{ID: gameID(), Order: players, Hands: map[PlayerID][]Card{}}
	deck := []Card{{}}
	for s := range 4 {
		for r := 1; r <= 13; r++ {
			deck = append(deck, Card{r, s})
		}
	}
	rand.Shuffle(len(deck), func(i, j int) { deck[i], deck[j] = deck[j], deck[i] })
	for i, c := range deck {
		p := players[i%len(players)]
		g.Hands[p] = append(g.Hands[p], c)
	}
	for _, p := range players {
		g.Hands[p] = discardPairs(g.Hands[p])
	}
	g.settle(players[0])
	g.Log = "Cards dealt and pairs thrown away."
	return g
}

// discardPairs throws away every pair of equal rank, keeping the rest of the hand in order.
func discardPairs(h []Card) []Card {
	drop := map[int]int{}
	for _, c := range h {
		if c.Rank != 0 {
			drop[c.Rank]++
		}
	}
	for r, n := range drop {
		drop[r] = n - n%2
	}
	return slices.DeleteFunc(h, func(c Card) bool {
		if drop[c.Rank] > 0 {
			drop[c.Rank]--
			return true
		}
		return false
	})
}

// nextWithCards is the first seat after p (cyclically, excluding p) whose hand is not empty.
func (g *OldMaid) nextWithCards(p PlayerID) PlayerID {
	i := slices.Index(g.Order, p)
	for k := 1; k <= len(g.Order); k++ {
		q := g.Order[(i+k)%len(g.Order)]
		if q != p && len(g.Hands[q]) > 0 {
			return q
		}
	}
	return ""
}

// settle moves emptied hands to Out, ends the game when one hand is left, and hands the turn on from `from`.
func (g *OldMaid) settle(from PlayerID) {
	for _, p := range g.Order {
		if len(g.Hands[p]) == 0 && !slices.Contains(g.Out, p) {
			g.Out = append(g.Out, p)
		}
	}
	var holding []PlayerID
	for _, p := range g.Order {
		if len(g.Hands[p]) > 0 {
			holding = append(holding, p)
		}
	}
	if len(holding) <= 1 {
		g.Finished, g.Turn = true, ""
		if len(holding) == 1 {
			g.Loser = holding[0]
		}
		return
	}
	if len(g.Hands[from]) > 0 && slices.Contains(g.Order, from) {
		g.Turn = from
	} else {
		g.Turn = g.nextWithCards(from)
	}
}

func (g *OldMaid) Players() []PlayerID { return g.Order }
func (g *OldMaid) Done() bool          { return g.Finished }

func (g *OldMaid) Leave(p PlayerID) {
	next := g.nextWithCards(p)
	hand := g.Hands[p]
	turn := g.Turn
	g.Order = slices.DeleteFunc(g.Order, func(q PlayerID) bool { return q == p })
	g.Out = slices.DeleteFunc(g.Out, func(q PlayerID) bool { return q == p })
	delete(g.Hands, p)
	if len(g.Order) == 0 {
		g.Finished = true
		return
	}
	// Deal the leaver's cards round the table, starting with the next player who still holds cards.
	var takers []PlayerID
	for _, q := range g.Order {
		if len(g.Hands[q]) > 0 {
			takers = append(takers, q)
		}
	}
	if len(takers) == 0 {
		takers = g.Order
	}
	start := max(slices.Index(takers, next), 0)
	for i, c := range hand {
		q := takers[(start+i)%len(takers)]
		g.Hands[q] = append(g.Hands[q], c)
	}
	for _, q := range takers {
		g.Hands[q] = discardPairs(g.Hands[q])
		rand.Shuffle(len(g.Hands[q]), func(i, j int) { g.Hands[q][i], g.Hands[q][j] = g.Hands[q][j], g.Hands[q][i] })
	}
	if len(hand) > 0 {
		g.Log = "A player left. Their cards were dealt to the table."
	}
	g.Moves++
	g.Drawer, g.Pair, g.Joker = "", false, false
	if turn == p {
		turn = next
	}
	g.settle(turn)
}

func (g *OldMaid) Act(r *Room, p PlayerID, f url.Values) error {
	switch f.Get("op") {
	case "shuffle":
		h := g.Hands[p]
		rand.Shuffle(len(h), func(i, j int) { h[i], h[j] = h[j], h[i] })
	case "draw":
		if p != g.Turn {
			return errors.New("it's not your turn")
		}
		from := g.nextWithCards(p)
		i, err := strconv.Atoi(f.Get("card"))
		if err != nil || i < 0 || i >= len(g.Hands[from]) {
			return errors.New("pick one of the cards")
		}
		c := g.Hands[from][i]
		g.Hands[from] = slices.Delete(g.Hands[from], i, i+1)
		before := len(g.Hands[p])
		g.Hands[p] = discardPairs(slices.Insert(g.Hands[p], rand.IntN(before+1), c)) // a random slot, so the next drawer cannot track it
		g.Log = fmt.Sprintf("%s drew a card from %s.", r.Name(p), r.Name(from))
		if len(g.Hands[p]) < before {
			g.Log = fmt.Sprintf("%s drew from %s and threw away a pair of %ss!", r.Name(p), r.Name(from), c.RankName())
		}
		g.Moves++
		g.Drawer, g.Pair, g.Joker = p, len(g.Hands[p]) < before, c.Rank == 0
		g.settle(from) // the player drawn from draws next, or the next seat with cards
	}
	return nil
}

func (g *OldMaid) Render(r *Room, p PlayerID) template.HTML {
	from := g.nextWithCards(g.Turn)
	return render("oldmaid", map[string]any{
		"R": r, "G": g, "Me": p, "Hand": g.Hands[p], "From": from, "Backs": len(g.Hands[from]),
		"Key": fmt.Sprintf("%s:%d", g.ID, g.Moves), "Sfx": g.sounds(p),
	})
}

// sounds names the effects player p hears for the latest event, in order.
func (g *OldMaid) sounds(p PlayerID) string {
	if g.Finished {
		if p == g.Loser {
			return "lose"
		}
		return "win"
	}
	var s []string
	switch {
	case g.Moves == 0:
		s = append(s, "deal")
	case g.Drawer == p && g.Joker:
		s = append(s, "uhoh")
	case g.Pair:
		s = append(s, "pair")
	case g.Drawer != "":
		s = append(s, "card")
	}
	if g.Turn == p {
		s = append(s, "turn")
	}
	return strings.Join(s, " ")
}
