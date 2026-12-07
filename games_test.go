package main

import (
	"math/rand/v2"
	"net/url"
	"slices"
	"strconv"
	"testing"
	"time"
)

func act(t *testing.T, g Game, p PlayerID, kv ...string) error {
	t.Helper()
	f := url.Values{}
	for i := 0; i < len(kv); i += 2 {
		f.Set(kv[i], kv[i+1])
	}
	return g.Act(nil, p, f)
}

func TestBingo(t *testing.T) {
	g := newBingo([]PlayerID{"a", "b"}).(*Bingo)
	c := g.Cards["a"]
	for i, n := range c.Nums {
		if i != 12 && (n < (i%5)*15+1 || n > (i%5)*15+15) {
			t.Fatalf("cell %d = %d is outside its column range", i, n)
		}
	}
	// Call numbers until a's card has a line; every call marks every card that has it.
	for !slices.Contains(g.Winners, "a") {
		act(t, g, "b", "op", "draw")
		n := g.Drawn[len(g.Drawn)-1]
		for _, card := range g.Cards {
			if i := slices.Index(card.Nums[:], n); i >= 0 && !card.Marked[i] {
				t.Fatalf("called %d but the cell %d stayed unmarked", n, i)
			}
		}
	}
	if !c.hasLine() || g.WinCall["a"] != len(g.Drawn) {
		t.Fatalf("a was listed as a winner without a line, or on the wrong call: %v", g.WinCall)
	}
	if g.Done() != (len(g.Winners) == 2) {
		t.Fatal("game ends only when everyone has won")
	}
	g.Leave("b")
	if !g.Done() {
		t.Fatal("game ends when every remaining player has won")
	}
}

func TestBingoDiagonalUsesFreeCenter(t *testing.T) {
	c := &bingoCard{}
	c.Marked[12] = true
	for _, i := range []int{0, 6, 18, 24} {
		c.Marked[i] = true
	}
	if !c.hasLine() {
		t.Fatal("diagonal through the free center is a line")
	}
	c.Marked[24] = false
	if c.hasLine() {
		t.Fatal("four of five is not a line")
	}
}

func TestDiscardPairs(t *testing.T) {
	h := discardPairs([]Card{{7, 0}, {3, 1}, {7, 2}, {0, 0}, {7, 3}, {3, 0}, {9, 1}})
	want := []Card{{0, 0}, {7, 3}, {9, 1}}
	if !slices.Equal(h, want) {
		t.Fatalf("got %v, want %v", h, want)
	}
}

func TestOldMaidPlaysToTheEnd(t *testing.T) {
	r := newTestRoom("a", "b", "c", "d")
	for range 50 {
		g := newOldMaid(r.Members).(*OldMaid)
		for steps := 0; !g.Done(); steps++ {
			if steps > 2000 {
				t.Fatal("game never ended")
			}
			from := g.nextWithCards(g.Turn)
			if err := g.Act(r, g.Turn, url.Values{"op": {"draw"}, "card": {strconv.Itoa(rand.IntN(len(g.Hands[from])))}}); err != nil {
				t.Fatal(err)
			}
		}
		if h := g.Hands[g.Loser]; len(h) != 1 || h[0].Rank != 0 {
			t.Fatalf("loser %s should hold only the joker, holds %v", g.Loser, h)
		}
		if len(g.Out) != 3 {
			t.Fatalf("three players should be out, got %v", g.Out)
		}
	}
}

func TestOldMaidLeaveDealsCards(t *testing.T) {
	r := newTestRoom("a", "b", "c")
	g := newOldMaid(r.Members).(*OldMaid)
	total := func() (n int) {
		for _, h := range g.Hands {
			n += len(h)
		}
		return
	}
	before := total()
	g.Leave(g.Turn)
	if !g.Done() && !slices.Contains(g.Order, g.Turn) {
		t.Fatal("turn must pass to a seated player")
	}
	// Only pairs are thrown away, so the parity of the card count holds and the joker stays in play.
	joker := false
	for _, h := range g.Hands {
		joker = joker || slices.Contains(h, Card{})
	}
	if total()%2 != before%2 || !joker {
		t.Fatalf("cards were lost: before %d after %d, joker in play %v", before, total(), joker)
	}
}

func TestWordWolfVote(t *testing.T) {
	start := func() *WordWolf {
		g := newWordWolf([]PlayerID{"a", "b", "c", "d"}).(*WordWolf)
		g.Wolf = "d"
		act(t, g, "a", "op", "endtalk")
		return g
	}
	vote := func(g *WordWolf, votes ...PlayerID) {
		for i, p := range []PlayerID{"a", "b", "c", "d"} {
			if err := act(t, g, p, "op", "vote", "target", string(votes[i])); err != nil {
				t.Fatal(err)
			}
		}
	}

	g := start()
	if act(t, g, "a", "op", "vote", "target", "a") == nil {
		t.Fatal("self-vote must fail")
	}
	vote(g, "d", "d", "d", "a")
	if g.Winner != "village" {
		t.Fatalf("wolf with most votes: got %q", g.Winner)
	}

	g = start()
	vote(g, "d", "d", "a", "a")
	if g.Winner != "wolf" {
		t.Fatalf("a tie lets the wolf escape: got %q", g.Winner)
	}

	g = start()
	vote(g, "b", "c", "b", "b")
	if g.Winner != "wolf" {
		t.Fatalf("wrong player voted out: got %q", g.Winner)
	}

	g = start()
	act(t, g, "a", "op", "vote", "target", "d")
	g.Leave("d")
	if !g.Done() || g.Winner != "village" {
		t.Fatal("the wolf leaving hands the village the win")
	}

	g = newWordWolf([]PlayerID{"a", "b", "c"}).(*WordWolf)
	if act(t, g, "a", "op", "vote", "target", "b") == nil {
		t.Fatal("no voting during the discussion")
	}
}

func TestOldMaidSounds(t *testing.T) {
	r := newTestRoom("a", "b", "c")
	g := newOldMaid(r.Members).(*OldMaid)
	if g.sounds(g.Turn) != "deal turn" || g.sounds(g.nextWithCards(g.Turn)) != "deal" {
		t.Fatalf("deal: first player hears %q", g.sounds(g.Turn))
	}
	// Put the joker first in the neighbor's hand and draw it.
	drawer := g.Turn
	from := g.nextWithCards(drawer)
	g.Hands[from] = []Card{{}, {Rank: 5}}
	g.Hands[drawer] = []Card{{Rank: 9}, {Rank: 8}}
	if err := g.Act(r, drawer, url.Values{"op": {"draw"}, "card": {"0"}}); err != nil {
		t.Fatal(err)
	}
	if s := g.sounds(drawer); s != "card" {
		t.Fatalf("drawing the joker must sound like any draw, so nobody nearby can tell: drawer hears %q", s)
	}
	if s := g.sounds(from); s != "card turn" {
		t.Fatalf("the player drawn from hears %q", s)
	}
	g.Finished, g.Loser = true, drawer
	if g.sounds(drawer) != "lose" || g.sounds(from) != "win" {
		t.Fatal("the loser hears lose, everyone else hears win")
	}
}

func TestWordWolfSounds(t *testing.T) {
	g := newWordWolf([]PlayerID{"a", "b", "c"}).(*WordWolf)
	g.Wolf = "c"
	now := time.Now()
	if _, s := g.sounds("a", now); s != "reveal" {
		t.Fatalf("talk: %q", s)
	}
	k1, s := g.sounds("a", g.VoteAt)
	if s != "gong" {
		t.Fatalf("vote opens: %q", s)
	}
	g.VoteAt = now
	act(t, g, "a", "op", "vote", "target", "c")
	if k2, s := g.sounds("b", now); s != "card" || k2 == k1 {
		t.Fatalf("a vote is a new event with a tick: %q %q", k2, s)
	}
	act(t, g, "b", "op", "vote", "target", "c")
	act(t, g, "c", "op", "vote", "target", "a")
	_, sa := g.sounds("a", now)
	_, sc := g.sounds("c", now)
	if sa != "win" || sc != "lose" {
		t.Fatalf("village wins: villager hears %q, wolf hears %q", sa, sc)
	}
}
