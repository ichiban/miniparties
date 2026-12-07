package main

import (
	"net/url"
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
