package main

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func newTestRoom(members ...PlayerID) *Room {
	r := &Room{ID: "TEST", names: map[PlayerID]string{}}
	for _, p := range members {
		r.join(p, string(p))
	}
	return r
}

func TestKickVote(t *testing.T) {
	now := time.Now()

	r := newTestRoom("a", "b", "c")
	r.kick("a", "b", now)
	if r.CanObject("a") || r.CanObject("b") || !r.CanObject("c") {
		t.Fatal("only bystanders may object")
	}
	r.object("c")
	r.settle(now.Add(kickWindow))
	if !r.IsMember("b") {
		t.Fatal("an objection must keep the target")
	}

	r.kick("a", "b", now)
	if r.settle(now.Add(kickWindow - time.Second)) {
		t.Fatal("kick resolved before its window closed")
	}
	r.settle(now.Add(kickWindow))
	if r.IsMember("b") {
		t.Fatal("unopposed kick must remove the target")
	}

	r = newTestRoom("a", "b")
	r.kick("a", "b", now)
	if r.IsMember("b") {
		t.Fatal("with nobody to object, the kick is immediate")
	}

	r = newTestRoom("a", "b", "c")
	r.kick("a", "b", now)
	r.leave("c")
	if r.IsMember("b") {
		t.Fatal("when the last possible objector leaves, the kick goes through")
	}
}

func TestRoomRoundTrip(t *testing.T) {
	if err := openDB(filepath.Join(t.TempDir(), "t.db")); err != nil {
		t.Fatal(err)
	}
	id, err := createRoom("a", "Alice")
	if err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(time.Hour).Truncate(time.Millisecond)
	withRoom(id, func(r *Room) error {
		r.join("b", "Bob")
		r.join("c", "Cid")
		r.Queue = []string{"x", "y"}
		r.Kick = &KickVote{By: "a", Target: "b", Until: until}
		return nil
	})
	r, err := loadRoom(id)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.Members, []PlayerID{"a", "b", "c"}) || r.Name("b") != "Bob" ||
		!slices.Equal(r.Queue, []string{"x", "y"}) || *r.Kick != (KickVote{"a", "b", until}) {
		t.Fatalf("round trip lost state: %+v kick=%+v", r, r.Kick)
	}
	for _, p := range r.Members {
		withRoom(id, func(r *Room) error { r.leave(p); return nil })
	}
	if _, err := loadRoom(id); err != errNoRoom {
		t.Fatalf("empty room should be deleted, got %v", err)
	}
}
