// Command server collects a single user's Rocket League statistics.
// All control operations run in the terminal. The loopback UI is read-only.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/BlockMrTii/rlapi-1"
)

//go:embed web
var assets embed.FS

type snapshot struct {
	history
	Demo    bool   `json:"demo"`
	Online  bool   `json:"online"`
	Message string `json:"message"`
}
type dashboard struct {
	mu      sync.Mutex
	latest  *snapshot
	changed chan struct{}
}

func (d *dashboard) current() (*snapshot, <-chan struct{}) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.latest, d.changed
}

func (d *dashboard) publish(v snapshot) {
	// The collector may mutate slices and maps during the next cycle.
	v.Points = append([]rankPoint{}, v.Points...)
	v.Games = append([]game{}, v.Games...)
	peaks := make(map[int]rankPoint, len(v.Peaks))
	for id, p := range v.Peaks {
		peaks[id] = p
	}
	v.Peaks = peaks
	d.mu.Lock()
	defer d.mu.Unlock()
	d.latest = &v
	if d.changed != nil {
		close(d.changed)
	}
	d.changed = make(chan struct{})
}

func localHost(host string) bool {
	if h, _, e := net.SplitHostPort(host); e == nil {
		host = h
	}
	return strings.EqualFold(host, "localhost") || net.ParseIP(strings.Trim(host, "[]")).IsLoopback()
}
func (d *dashboard) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws", d.stream)
	static, _ := fs.Sub(assets, "web")
	mux.Handle("GET /", http.FileServerFS(static))
	send := func(route string, value func(*snapshot) any) {
		mux.HandleFunc("GET "+route, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			current, _ := d.current()
			_ = json.NewEncoder(w).Encode(value(current))
		})
	}
	send("/api/state", func(s *snapshot) any { return s })
	send("/api/matches", func(s *snapshot) any { return s.Games })
	send("/mmr-history", func(s *snapshot) any { return s.Points })
	send("/health", func(s *snapshot) any { return map[string]bool{"online": s.Online, "demo": s.Demo} })
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !localHost(r.Host) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "local access only", 403)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self'; img-src 'self' data:; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasSuffix(r.URL.Path, ".wasm") {
			w.Header().Set("Content-Type", "application/wasm")
		}
		mux.ServeHTTP(w, r)
	})
}

func dialer() (connector, error) {
	version, feature, secret := os.Getenv("RL_GAME_VERSION"), os.Getenv("RL_FEATURE_SET"), os.Getenv("RL_BUILD_SECRET")
	if version+feature+secret != "" && (version == "" || feature == "" || secret == "") {
		return nil, errors.New("RL_GAME_VERSION, RL_FEATURE_SET und RL_BUILD_SECRET nur gemeinsam setzen")
	}
	return func(access, account string) (socket, error) {
		p := rlapi.NewPsyNet()
		if version != "" {
			p.SetVersion(version, feature)
			p.SetBuildSecret(secret)
		}
		return p.AuthPlayer(access, account, "")
	}, nil
}

func (d *dashboard) run(ctx context.Context, s *session, h history, path string, period time.Duration) {
	defer s.close()
	retry := 5 * time.Second
	var next time.Time
	var message string
	dirty := false
	for ctx.Err() == nil {
		now := time.Now()
		wait := 5 * time.Second
		offline := s.rpc == nil || !s.rpc.IsConnected() || !now.Before(s.refreshAt)
		err := s.ensure(now)
		if err != nil {
			d.publish(snapshot{history: h, Message: err.Error()})
			if errors.Is(err, errLogin) {
				return
			}
			wait = retry
			retry = min(3*time.Minute, 2*retry)
		} else {
			if offline || !now.Before(next) {
				player := rlapi.NewPlayerID(rlapi.PlatformEpic, s.saved.Account)
				firstRead := h.RanksAt == 0 && h.MatchesAt == 0
				changed, msg := h.collect(ctx, s.rpc, player, now.Unix())
				message = msg
				if changed || (firstRead && (h.RanksAt > 0 || h.MatchesAt > 0)) {
					dirty = true
				}
				next = now.Add(period)
				if dirty {
					if writePrivate(path, h) == nil {
						dirty = false
					} else {
						message = "Verlauf konnte nicht gespeichert werden."
					}
				}
				if msg != "" && s.rpc.IsConnected() && h.RanksAt != now.Unix() && h.MatchesAt != now.Unix() {
					// Retry a stale session without polling the service in a tight loop.
					s.close()
				}
				if s.rpc == nil || !s.rpc.IsConnected() {
					wait = retry
					retry = min(3*time.Minute, retry*2)
				} else {
					retry = 5 * time.Second
				}
				d.publish(snapshot{history: h, Online: s.rpc != nil && s.rpc.IsConnected(), Message: message})
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func execute(ctx context.Context) error {
	dir := os.Getenv("RL_DATA_DIR")
	if dir == "" {
		cfg, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		dir = filepath.Join(cfg, "rlapi-tracker")
	}
	addr := flag.String("listen", "127.0.0.1:8080", "Lokale Adresse")
	every := flag.Duration("interval", 2*time.Minute, "Intervall für Rang und Matches, mindestens 30s")
	loginNow := flag.Bool("login", false, "Einmalig über den Epic-Gerätecode anmelden und starten")
	register := flag.Bool("register-device", false, "Optional ein dauerhaftes Epic-Gerät registrieren und starten")
	demo := flag.Bool("demo", false, "Nur Beispieldaten, ohne Konto und Netzwerkzugriff auf Epic")
	flag.StringVar(&dir, "data", dir, "Privates Datenverzeichnis")
	flag.Parse()
	if flag.NArg() != 0 || (*demo && (*register || *loginNow)) || (*register && *loginNow) || *every < 30*time.Second {
		return errors.New("ungültige Kombination von Optionen, siehe -help")
	}
	host, _, err := net.SplitHostPort(*addr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return errors.New("verwende eine Loopback-IP, z. B. 127.0.0.1:8080")
	}
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	view := &dashboard{}
	var done chan struct{}
	if *demo {
		view.publish(example(time.Now()))
	} else {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		dial, err := dialer()
		if err != nil {
			return err
		}
		e := rlapi.NewEGS()
		sessionPath := filepath.Join(dir, "session.json")
		s := &session{path: sessionPath, auth: e, dial: dial}
		if *loginNow || *register {
			if err := login(ctx, s, e, *register, os.Stdin, os.Stdout); err != nil {
				return err
			}
		} else {
			if err := readPrivate(sessionPath, &s.saved); err != nil || s.saved.Account == "" {
				return errors.New("keine lesbare Sitzung. Mit -login anmelden oder -demo ausprobieren")
			}
		}
		historyFile := historyPath(dir, s.saved.Account)
		h, err := readHistory(historyFile)
		if err != nil {
			return errors.New("Verlauf unlesbar. Die vorhandene Datei bleibt erhalten")
		}
		view.publish(snapshot{history: h, Message: "Verbindung wird aufgebaut …"})
		done = make(chan struct{})
		go func() { defer close(done); view.run(ctx, s, h, historyFile, *every) }()
	}
	server := &http.Server{Handler: view.handler(), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 45 * time.Second, IdleTimeout: 60 * time.Second}
	fmt.Printf("RLAPI läuft auf http://%s\n", listener.Addr())
	go func() { <-ctx.Done(); _ = server.Close() }()
	err = server.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		if done != nil {
			select {
			case <-done:
			case <-time.After(32 * time.Second):
			}
		}
		return nil
	}
	return err
}
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := execute(ctx); err != nil {
		log.Fatal(err)
	}
}
