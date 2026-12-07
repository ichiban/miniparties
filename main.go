package main

import (
	"bytes"
	"crypto/rand"
	"embed"
	"errors"
	"flag"
	"html/template"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"rsc.io/qr"
)

//go:embed web
var webFS embed.FS

var tmpl = template.Must(template.New("").Funcs(template.FuncMap{
	"ms":    func(t time.Time) int64 { return t.UnixMilli() },
	"title": func(key string) string { g, _ := findGame(key); return g.Title },
}).ParseFS(webFS, "web/*.html"))

var baseURL = flag.String("url", "", "public base URL for QR codes, e.g. http://192.168.1.5:8080 (default: guessed from the request)")

// actions are the POST /r/{id}/{action} endpoints. Each runs on a loaded room for a member.
var actions = map[string]func(r *Room, p PlayerID, req *http.Request) error{
	"leave": func(r *Room, p PlayerID, _ *http.Request) error { r.leave(p); return nil },
	"kick": func(r *Room, p PlayerID, req *http.Request) error {
		return r.kick(p, PlayerID(req.FormValue("target")), time.Now())
	},
	"object": func(r *Room, p PlayerID, _ *http.Request) error { r.object(p); return nil },
	"start":  func(r *Room, _ PlayerID, req *http.Request) error { return r.start(req.FormValue("game")) },
	"queue":  func(r *Room, _ PlayerID, req *http.Request) error { return r.enqueue(req.FormValue("game")) },
	"next":   func(r *Room, _ PlayerID, _ *http.Request) error { return r.next() },
	"act": func(r *Room, p PlayerID, req *http.Request) error {
		if !r.InGame(p) || r.Game.Done() {
			return nil
		}
		req.ParseForm()
		return r.Game.Act(r, p, req.PostForm)
	},
}

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dbPath := flag.String("db", "miniparties.db", "SQLite database file")
	flag.Parse()
	if err := openDB(*dbPath); err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(must(fs.Sub(webFS, "web")))))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, req *http.Request) {
		page(w, "home", map[string]any{"Name": nameCookie(req)})
	})
	mux.HandleFunc("POST /rooms", func(w http.ResponseWriter, req *http.Request) {
		name, ok := parseName(req)
		if !ok {
			page(w, "home", map[string]any{"Err": "Enter a name (up to 16 letters)."})
			return
		}
		id, err := createRoom(playerID(w, req), name)
		if err != nil {
			serverError(w, err)
			return
		}
		setNameCookie(w, name)
		http.Redirect(w, req, "/r/"+id, http.StatusSeeOther)
	})
	mux.HandleFunc("GET /r/{id}", func(w http.ResponseWriter, req *http.Request) {
		id := req.PathValue("id")
		r, err := withRoom(id, nil)
		switch {
		case errors.Is(err, errNoRoom):
			page(w, "home", map[string]any{"Err": "That room is gone.", "Name": nameCookie(req)})
		case err != nil:
			serverError(w, err)
		case !r.IsMember(playerID(w, req)):
			page(w, "join", map[string]any{"ID": id, "Name": nameCookie(req)})
		default:
			page(w, "room", map[string]any{"ID": id})
		}
	})
	mux.HandleFunc("POST /r/{id}/join", func(w http.ResponseWriter, req *http.Request) {
		id := req.PathValue("id")
		name, ok := parseName(req)
		if !ok {
			page(w, "join", map[string]any{"ID": id, "Err": "Enter a name (up to 16 letters)."})
			return
		}
		p := playerID(w, req)
		if _, err := withRoom(id, func(r *Room) error { r.join(p, name); return nil }); err != nil {
			http.Redirect(w, req, "/", http.StatusSeeOther)
			return
		}
		setNameCookie(w, name)
		http.Redirect(w, req, "/r/"+id, http.StatusSeeOther)
	})
	mux.HandleFunc("GET /r/{id}/qr.png", func(w http.ResponseWriter, req *http.Request) {
		c, err := qr.Encode(joinURL(req, req.PathValue("id")), qr.M)
		if err != nil {
			serverError(w, err)
			return
		}
		c.Scale = 8
		w.Header().Set("Content-Type", "image/png")
		w.Write(c.PNG())
	})
	mux.HandleFunc("GET /r/{id}/events", events)
	mux.HandleFunc("GET /r/{id}/view", func(w http.ResponseWriter, req *http.Request) {
		r, err := withRoom(req.PathValue("id"), nil)
		view(w, r, playerID(w, req), err)
	})
	for name, act := range actions {
		mux.HandleFunc("POST /r/{id}/"+name, func(w http.ResponseWriter, req *http.Request) {
			p := playerID(w, req)
			r, err := withRoom(req.PathValue("id"), func(r *Room) error {
				if !r.IsMember(p) {
					return nil
				}
				return act(r, p, req)
			})
			view(w, r, p, err)
		})
	}

	log.Printf("miniparties listening on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, http.NewCrossOriginProtection().Handler(mux)))
}

// view renders the room fragment for player p, or the "gone" fragment when p is not a member.
func view(w http.ResponseWriter, r *Room, p PlayerID, err error) {
	if r == nil {
		tmpl.ExecuteTemplate(w, "gone", nil)
		return
	}
	if !r.IsMember(p) {
		tmpl.ExecuteTemplate(w, "gone", map[string]any{"ID": r.ID})
		return
	}
	v := map[string]any{"R": r, "Me": p, "Games": gameKinds}
	if err != nil {
		v["Err"] = err.Error()
	}
	if r.Game != nil {
		if r.InGame(p) {
			v["GameHTML"] = r.Game.Render(r, p)
		}
		g, _ := findGame(r.GameKey)
		v["Title"] = g.Title
	}
	if err := tmpl.ExecuteTemplate(w, "view", v); err != nil {
		log.Print(err)
	}
}

// events streams one message per room change; the page re-fetches its view on each.
func events(w http.ResponseWriter, req *http.Request) {
	c, unsubscribe := subscribe(req.PathValue("id"))
	defer unsubscribe()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	rc := http.NewResponseController(w)
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		msg := ": ping\n\n"
		select {
		case <-req.Context().Done():
			return
		case <-c:
			msg = "data: changed\n\n"
		case <-tick.C:
		}
		if _, err := w.Write([]byte(msg)); err != nil {
			return
		}
		rc.Flush()
	}
}

func page(w http.ResponseWriter, name string, data map[string]any) {
	tmpl.ExecuteTemplate(w, "layout", render(name, data))
}

func render(name string, data any) template.HTML {
	var b bytes.Buffer
	if err := tmpl.ExecuteTemplate(&b, name, data); err != nil {
		log.Print(err)
	}
	return template.HTML(b.String())
}

func serverError(w http.ResponseWriter, err error) {
	log.Print(err)
	http.Error(w, "something went wrong", http.StatusInternalServerError)
}

func playerID(w http.ResponseWriter, req *http.Request) PlayerID {
	if c, err := req.Cookie("pid"); err == nil && c.Value != "" {
		return PlayerID(c.Value)
	}
	id := rand.Text()
	http.SetCookie(w, &http.Cookie{Name: "pid", Value: id, Path: "/", MaxAge: 365 * 86400, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	req.AddCookie(&http.Cookie{Name: "pid", Value: id})
	return PlayerID(id)
}

func parseName(req *http.Request) (string, bool) {
	n := strings.TrimSpace(req.FormValue("name"))
	return n, n != "" && utf8.RuneCountInString(n) <= 16
}

func nameCookie(req *http.Request) string {
	if c, err := req.Cookie("name"); err == nil {
		return c.Value
	}
	return ""
}

func setNameCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{Name: "name", Value: name, Path: "/", MaxAge: 365 * 86400, SameSite: http.SameSiteLaxMode})
}

// joinURL is what the QR code encodes. A localhost host is useless to a phone, so it becomes the LAN IP.
func joinURL(req *http.Request, id string) string {
	if *baseURL != "" {
		return strings.TrimSuffix(*baseURL, "/") + "/r/" + id
	}
	scheme := "http"
	if req.TLS != nil || req.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	host := req.Host
	h, port, err := net.SplitHostPort(host)
	if err != nil {
		h, port = host, ""
	}
	if ip := net.ParseIP(h); h == "localhost" || (ip != nil && ip.IsLoopback()) {
		if lan := lanIP(); lan != "" {
			host = lan
			if port != "" {
				host = net.JoinHostPort(lan, port)
			}
		}
	}
	return scheme + "://" + host + "/r/" + id
}

func lanIP() string {
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.IsPrivate() && n.IP.To4() != nil {
			return n.IP.String()
		}
	}
	return ""
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
