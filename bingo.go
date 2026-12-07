package main

import (
	"errors"
	"html/template"
	"math/rand/v2"
	"net/url"
	"slices"
	"strconv"
)

type bingoCard struct {
	Nums   [25]int // row-major; column c holds 15c+1..15c+15; the center is 0 (free)
	Marked [25]bool
}

type Bingo struct {
	Order   []PlayerID
	Cards   map[PlayerID]*bingoCard
	Bag     []int // undrawn, already shuffled
	Drawn   []int
	Winners []PlayerID
	Ended   bool
}

func newBingo(players []PlayerID) Game {
	g := &Bingo{Order: players, Cards: map[PlayerID]*bingoCard{}, Bag: rand.Perm(75)}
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
}

func (g *Bingo) Act(_ *Room, p PlayerID, f url.Values) error {
	c := g.Cards[p]
	switch f.Get("op") {
	case "draw":
		if len(g.Bag) > 0 {
			g.Drawn = append(g.Drawn, g.Bag[0])
			g.Bag = g.Bag[1:]
		}
	case "mark":
		i, err := strconv.Atoi(f.Get("cell"))
		if err != nil || i < 0 || i >= 25 || i == 12 {
			return nil
		}
		if !slices.Contains(g.Drawn, c.Nums[i]) {
			return errors.New("that number hasn't been called")
		}
		c.Marked[i] = !c.Marked[i]
	case "bingo":
		if slices.Contains(g.Winners, p) {
			return nil
		}
		if !c.hasLine() {
			return errors.New("no line yet")
		}
		g.Winners = append(g.Winners, p)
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
	return render("bingo", map[string]any{
		"R": r, "G": g, "Card": g.Cards[p], "Last": last, "Won": slices.Contains(g.Winners, p),
		"HasLine": g.Cards[p].hasLine(),
	})
}
