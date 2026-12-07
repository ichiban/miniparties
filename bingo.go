package main

import (
	"fmt"
	"html/template"
	"math/rand/v2"
	"net/url"
	"slices"
)

type bingoCard struct {
	Nums   [25]int // row-major; column c holds 15c+1..15c+15; the center is 0 (free)
	Marked [25]bool
}

type Bingo struct {
	ID      string
	Order   []PlayerID
	Cards   map[PlayerID]*bingoCard
	Bag     []int // undrawn, already shuffled
	Drawn   []int
	Winners []PlayerID       // in the order their lines completed
	WinCall map[PlayerID]int // how many numbers had been called when each winner's line completed
	Ended   bool
}

func newBingo(players []PlayerID) Game {
	g := &Bingo{ID: gameID(), Order: players, Cards: map[PlayerID]*bingoCard{}, Bag: rand.Perm(75)}
	for i := range g.Bag {
		g.Bag[i]++
	}
	for _, p := range players {
		c := &bingoCard{}
		for col := range 5 {
			for row, n := range rand.Perm(15)[:5] {
				c.Nums[row*5+col] = col*15 + n + 1
			}
		}
		c.Nums[12], c.Marked[12] = 0, true
		g.Cards[p] = c
	}
	return g
}

func (g *Bingo) Players() []PlayerID { return g.Order }

func (g *Bingo) Done() bool { return g.Ended || len(g.Order) == 0 || len(g.Winners) == len(g.Order) }

func (g *Bingo) Leave(p PlayerID) {
	g.Order = slices.DeleteFunc(g.Order, func(q PlayerID) bool { return q == p })
	g.Winners = slices.DeleteFunc(g.Winners, func(q PlayerID) bool { return q == p })
	delete(g.Cards, p)
	delete(g.WinCall, p)
}

func (g *Bingo) Act(_ *Room, _ PlayerID, f url.Values) error {
	switch f.Get("op") {
	case "draw":
		if len(g.Bag) == 0 {
			return nil
		}
		n := g.Bag[0]
		g.Drawn = append(g.Drawn, n)
		g.Bag = g.Bag[1:]
		if g.WinCall == nil {
			g.WinCall = map[PlayerID]int{}
		}
		for _, p := range g.Order {
			c := g.Cards[p]
			if i := slices.Index(c.Nums[:], n); i >= 0 {
				c.Marked[i] = true
				if !slices.Contains(g.Winners, p) && c.hasLine() {
					g.Winners = append(g.Winners, p)
					g.WinCall[p] = len(g.Drawn)
				}
			}
		}
	case "end":
		g.Ended = true
	}
	return nil
}

var bingoLines = func() (lines [12][5]int) {
	for i := range 5 {
		for j := range 5 {
			lines[i][j] = i*5 + j   // rows
			lines[5+i][j] = j*5 + i // columns
		}
		lines[10][i] = i*5 + i     // diagonal
		lines[11][i] = i*5 + 4 - i // anti-diagonal
	}
	return
}()

func (c *bingoCard) hasLine() bool {
	for _, l := range bingoLines {
		if c.Marked[l[0]] && c.Marked[l[1]] && c.Marked[l[2]] && c.Marked[l[3]] && c.Marked[l[4]] {
			return true
		}
	}
	return false
}

func (g *Bingo) Render(r *Room, p PlayerID) template.HTML {
	var last int
	if len(g.Drawn) > 0 {
		last = g.Drawn[len(g.Drawn)-1]
	}
	var fresh []PlayerID // winners on the latest call
	for _, w := range g.Winners {
		if g.WinCall[w] == len(g.Drawn) {
			fresh = append(fresh, w)
		}
	}
	c := g.Cards[p]
	hit := last != 0 && slices.Contains(c.Nums[:], last)
	sfx := ""
	switch {
	case len(fresh) > 0:
		sfx = "fanfare"
	case hit:
		sfx = "blip"
	}
	return render("bingo", map[string]any{
		"R": r, "G": g, "Card": c, "Last": last, "Hit": hit,
		"Fresh": fresh, "YouWon": slices.Contains(fresh, p),
		"Key": fmt.Sprintf("%s:%d", g.ID, len(g.Drawn)), "Sfx": sfx,
	})
}
