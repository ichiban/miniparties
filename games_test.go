package main

import (
	"math/rand/v2"
	"net/url"
	"slices"
	"strconv"
	"testing"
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
	if act(t, g, "a", "op", "mark", "cell", "0") == nil {
		t.Fatal("marking an uncalled number must fail")
	}
	if act(t, g, "a", "op", "bingo") == nil {
		t.Fatal("bingo without a line must fail")
	}
	// Call every number, then mark the top row.
	for len(g.Bag) > 0 {
		act(t, g, "a", "op", "draw")
	}
	for i := range 5 {
		if err := act(t, g, "a", "op", "mark", "cell", string(rune('0'+i))); err != nil {
			t.Fatal(err)
		}
	}
	if err := act(t, g, "a", "op", "bingo"); err != nil || g.Winners[0] != "a" || g.Done() {
		t.Fatalf("row bingo: err=%v winners=%v done=%v", err, g.Winners, g.Done())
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
