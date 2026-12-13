package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/BlockMrTii/rlapi-1"
	"github.com/gorilla/websocket"
)

type fakeLogin struct {
	calls   int
	devices int
	error   error
}

func grant(refresh string) *rlapi.EOSTokenResponse {
	return &rlapi.EOSTokenResponse{AccountID: "test", AccessToken: "access-never-on-disk", RefreshToken: refresh, ExpiresIn: 3600}
}
func (f *fakeLogin) RefreshEOSToken(refresh string) (*rlapi.EOSTokenResponse, error) {
	f.calls++
	if f.error != nil {
		return nil, f.error
	}
	return grant(refresh + "-rotated"), nil
}
func (f *fakeLogin) AuthenticateWithDeviceAuth(d *rlapi.EpicDeviceAuth) (*rlapi.TokenResponse, error) {
	f.devices++
	return &rlapi.TokenResponse{AccountID: d.AccountID, AccessToken: "local"}, nil
}
func (f *fakeLogin) GetExchangeCode(string) (string, error) { return "local", nil }
func (f *fakeLogin) ExchangeEOSToken(string) (*rlapi.EOSTokenResponse, error) {
	return grant("renewed"), nil
}

type fakeSocket struct {
	closed       bool
	rankFailure  bool
	matchFailure bool
}

func (f *fakeSocket) IsConnected() bool { return !f.closed }
func (f *fakeSocket) Close() error      { f.closed = true; return nil }
func (f *fakeSocket) GetPlayerSkill(context.Context, rlapi.PlayerID) (*rlapi.GetPlayerSkillResponse, error) {
	if f.rankFailure {
		return nil, errors.New("sensitive")
	}
	return &rlapi.GetPlayerSkillResponse{Skills: []rlapi.Skill{{Playlist: 11, Tier: 14, MMR: 48}}}, nil
}
func (f *fakeSocket) GetMatchHistory(context.Context) ([]rlapi.MatchEntry, error) {
	if f.matchFailure {
		return nil, errors.New("sensitive")
	}
	return []rlapi.MatchEntry{{
		ReplayUrl: "do-not-retain", Match: rlapi.Match{MatchGUID: "ABC", RecordStartTimestamp: 1770000000, MapName: "test", Playlist: 6, Team0Score: 3, Team1Score: 1,
			Players:  []rlapi.MatchPlayer{{PlayerID: "other", PlayerName: "other-name", Goals: 3}, {PlayerID: "Epic|test|0", LastTeam: 1, Goals: 1, Saves: 2}},
			Mutators: []string{"7Games", "UnlimitedBooster"},
		},
	}}, nil
}

func newTestSession(t *testing.T) *session {
	return &session{path: filepath.Join(t.TempDir(), "session.json"), saved: sessionFile{Account: "test", Refresh: "old"}, auth: &fakeLogin{}, dial: func(string, string) (socket, error) { return &fakeSocket{}, nil }}
}
func TestLocalWebSocket(t *testing.T) {
	var d dashboard
	d.publish(snapshot{Message: "a"})
	srv := httptest.NewServer(d.handler())
	defer srv.Close()
	addr := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	dialer := websocket.Dialer{HandshakeTimeout: 3 * time.Second}
	if conn, resp, err := dialer.Dial(addr, map[string][]string{"Origin": {"https://outside.example"}}); err == nil {
		conn.Close()
		t.Fatal("foreign origin accepted")
	} else if resp == nil || resp.StatusCode != 403 {
		t.Fatalf("expected origin rejection: %v", err)
	}
	c, _, err := dialer.Dial(addr, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	var got snapshot
	if err = c.ReadJSON(&got); err != nil || got.Message != "a" {
		t.Fatal("missing initial state", err)
	}
	d.publish(snapshot{Message: "b"})
	if err = c.ReadJSON(&got); err != nil || got.Message != "b" {
		t.Fatal("update lost", err)
	}
}

func TestLocalReadOnlyDashboard(t *testing.T) {
	var d dashboard
	d.publish(example(time.Now()))
	handler := d.handler()
	for _, tc := range []struct {
		path, host, method string
		status             int
	}{
		{"/", "127.0.0.1:8080", "GET", 200},
		{"/api/state", "localhost:8080", "GET", 200},
		{"/mmr-history", "localhost", "GET", 200},
		{"/api/matches", "[::1]:8080", "GET", 200},
		{"/api/state", "untrusted.example", "GET", 403},
		{"/api/state", "localhost", "POST", 405},
		{"/session.json", "localhost", "GET", 404},
		{"/lib/rl_replay_subtr_actor_bg.wasm", "localhost", "GET", 200},
	} {
		r := httptest.NewRequest(tc.method, "http://"+tc.host+tc.path, nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("%s %s got %d", tc.method, tc.path, w.Code)
		}
		if w.Code == 200 && w.Header().Get("Content-Security-Policy") == "" {
			t.Error("missing resource policy")
		}
		if strings.HasSuffix(tc.path, ".wasm") && w.Header().Get("Content-Type") != "application/wasm" {
			t.Error("WASM MIME")
		}
		if tc.path == "/api/state" && w.Code == 200 {
			var s snapshot
			if json.Unmarshal(w.Body.Bytes(), &s) != nil || !s.Demo || len(s.Games) == 0 || len(s.Peaks) != 3 {
				t.Fatal("demo not populated")
			}
		}
	}
}
func TestRenewalReconnectAndRestart(t *testing.T) {
	s := newTestSession(t)
	f := s.auth.(*fakeLogin)
	now := time.Now()
	if err := s.ensure(now); err != nil {
		t.Fatal(err)
	}
	if f.calls != 1 || s.saved.Refresh != "old-rotated" {
		t.Fatal("did not rotate")
	}
	initial := s.rpc
	if err := s.ensure(now.Add(time.Minute)); err != nil || s.rpc != initial || f.calls != 1 {
		t.Fatal("unexpected reconnect")
	}
	_ = s.rpc.Close()
	if err := s.ensure(now.Add(2 * time.Minute)); err != nil || s.rpc == initial || f.calls != 1 {
		t.Fatal("lost socket should not rotate token")
	}
	previous := s.rpc
	if err := s.ensure(now.Add(56 * time.Minute)); err != nil || f.calls != 2 || previous.IsConnected() {
		t.Fatal("early renewal failed")
	}
	raw, err := os.ReadFile(s.path)
	if err != nil || strings.Contains(string(raw), "access-never-on-disk") {
		t.Fatal("access token persisted")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(s.path)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("session file is not private")
		}
	}
	restarted := newTestSession(t)
	restarted.path = s.path
	if err := readPrivate(s.path, &restarted.saved); err != nil {
		t.Fatal(err)
	}
	if err := restarted.ensure(now.Add(2 * time.Hour)); err != nil || restarted.saved.Refresh != "old-rotated-rotated-rotated" {
		t.Fatal("restart did not use latest token")
	}
	other := grant("wrong")
	other.AccountID = "someone-else"
	if !errors.Is(restarted.install(other, now), errLogin) {
		t.Fatal("accepted different account")
	}
}
func TestFailedDiskWriteNeverRotatesTwice(t *testing.T) {
	s := newTestSession(t)
	s.path = filepath.Join(filepath.Dir(s.path), "missing", "session.json")
	now := time.Now()
	if !errors.Is(s.ensure(now), errPersist) || !s.dirty {
		t.Fatal("expected write error")
	}
	if !errors.Is(s.ensure(now), errPersist) {
		t.Fatal("must retry failed write")
	}
	if err := os.Mkdir(filepath.Dir(s.path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.ensure(now); err != nil || s.auth.(*fakeLogin).calls != 1 || s.dirty {
		t.Fatal("refresh used twice")
	}
}
func TestDeviceFallbackOnlyAfterRejection(t *testing.T) {
	s := newTestSession(t)
	s.saved.Device = &rlapi.EpicDeviceAuth{AccountID: "test", DeviceID: "local", DeviceSecret: "sensitive"}
	f := s.auth.(*fakeLogin)
	f.error = errors.New("outage")
	if !errors.Is(s.ensure(time.Now()), errTemporary) || f.devices > 0 {
		t.Fatal("device used during outage")
	}
	f.error = &rlapi.OAuthError{Status: 400, Code: "invalid_grant"}
	if err := s.ensure(time.Now()); err != nil || f.devices != 1 || s.saved.Refresh != "renewed" {
		t.Fatal("missing device recovery")
	}
	other := newTestSession(t)
	other.auth = f
	if !errors.Is(other.ensure(time.Now()), errLogin) {
		t.Fatal("missing reauthorization status")
	}
}
func TestIndependentCollectionAndSafeHistory(t *testing.T) {
	var h history
	rpc := &fakeSocket{rankFailure: true}
	ctx := context.Background()
	me := rlapi.NewPlayerID(rlapi.PlatformEpic, "test")
	ok, msg := h.collect(ctx, rpc, me, 7_000)
	if !ok || msg == "" || strings.Contains(msg, "sensitive") || len(h.Games) != 1 || len(h.Points) != 0 {
		t.Fatal("partial failure lost games")
	}
	g := h.Games[0]
	if g.Team == nil || *g.Team != 1 || g.Saves != 2 || g.Goals != 1 || len(g.Tags) != 2 {
		t.Fatal("incorrect player or tags")
	}
	rpc.rankFailure = false
	rpc.matchFailure = true
	ok, msg = h.collect(ctx, rpc, me, 7_050)
	if !ok || msg == "" || len(h.Points) != 1 || h.Points[0].MMR != 1060 || len(h.Games) != 1 {
		t.Fatal("partial failure lost ranks")
	}
	rpc.matchFailure = false
	if changed, msg := h.collect(ctx, rpc, me, 7_100); changed || msg != "" || len(h.Games) != 1 {
		t.Fatal("duplicate observation or match")
	}
	h.ranks(7200, []rlapi.Skill{{Playlist: 11, Tier: 14, MMR: 45}, {Playlist: 99, Tier: 1, MMR: 55}})
	if h.Peaks[11].MMR != 1060 || len(h.Points) != 2 {
		t.Fatal("peak lost or invalid playlist")
	}
	dir := t.TempDir()
	path := historyPath(dir, me.String())
	if path == historyPath(dir, "other") {
		t.Fatal("account histories mixed")
	}
	if err := writePrivate(path, h); err != nil {
		t.Fatal(err)
	}
	saved, err := readHistory(path)
	if err != nil || len(saved.Points) != 2 || len(saved.Games) != 1 {
		t.Fatal("restart lost history")
	}
	data, _ := json.Marshal(saved)
	for _, forbidden := range []string{"do-not-retain", "other-name", "Epic|test|0", "ABC"} {
		if strings.Contains(string(data), forbidden) {
			t.Fatal("private metadata in history")
		}
	}

}
