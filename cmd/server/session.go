package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BlockMrTii/rlapi-1"
)

// Access tokens, short-lived device codes and signed replay URLs never enter this file.
type sessionFile struct {
	Account string                `json:"account"`
	Refresh string                `json:"refresh,omitempty"`
	Device  *rlapi.EpicDeviceAuth `json:"device,omitempty"`
}

// Same-directory rename keeps the previous copy intact until the new one is written.
func writePrivate(path string, value any) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".rlapi-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = json.NewEncoder(f).Encode(value); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readPrivate(path string, v any) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("expected a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewDecoder(f).Decode(v)
}

type renewer interface {
	RefreshEOSToken(string) (*rlapi.EOSTokenResponse, error)
	AuthenticateWithDeviceAuth(*rlapi.EpicDeviceAuth) (*rlapi.TokenResponse, error)
	GetExchangeCode(string) (string, error)
	ExchangeEOSToken(string) (*rlapi.EOSTokenResponse, error)
}
type socket interface {
	IsConnected() bool
	Close() error
	GetPlayerSkill(context.Context, rlapi.PlayerID) (*rlapi.GetPlayerSkillResponse, error)
	GetMatchHistory(context.Context) ([]rlapi.MatchEntry, error)
}
type connector func(string, string) (socket, error)

// All mutations happen on one collector goroutine. HTTP only reads snapshots.
type session struct {
	path                 string
	saved                sessionFile
	auth                 renewer
	dial                 connector
	rpc                  socket
	access               string
	refreshAt, expiresAt time.Time
	dirty                bool
}

var (
	errLogin     = errors.New("Epic-Anmeldung erforderlich")
	errPersist   = errors.New("Anmeldedaten konnten nicht gespeichert werden")
	errTemporary = errors.New("Dienst vorübergehend nicht erreichbar")
)

func (s *session) close() {
	if s.rpc != nil {
		_ = s.rpc.Close()
		s.rpc = nil
	}
}
func (s *session) persist() error {
	if !s.dirty {
		return nil
	}
	if writePrivate(s.path, s.saved) != nil {
		return errPersist
	}
	s.dirty = false
	return nil
}
func (s *session) install(t *rlapi.EOSTokenResponse, now time.Time) error {
	if t == nil || t.AccessToken == "" || t.AccountID == "" || (s.saved.Account != "" && s.saved.Account != t.AccountID) {
		return errLogin
	}
	expires := now.Add(time.Duration(t.ExpiresIn) * time.Second)
	if d, e := time.Parse(time.RFC3339, t.ExpiresAt); e == nil {
		expires = d
	}
	if !expires.After(now) {
		return errLogin
	}
	if t.RefreshToken == "" && s.saved.Refresh == "" && s.saved.Device == nil {
		return errLogin
	}
	s.close()
	s.saved.Account = t.AccountID
	if t.RefreshToken != "" {
		s.saved.Refresh = t.RefreshToken
	}
	s.access = t.AccessToken
	s.expiresAt = expires
	s.refreshAt = expires.Add(-min(5*time.Minute, expires.Sub(now)/5))
	s.dirty = true
	return s.persist()
}
func rejected(err error) bool {
	var e *rlapi.OAuthError
	return errors.As(err, &e) && (e.Code == "invalid_grant" || e.Code == "invalid_refresh_token" || e.Code == "invalid_device_auth" || e.Code == "invalid_token" || e.Code == "expired_token" || e.Code == "access_denied")
}
func exchange(a renewer, t *rlapi.TokenResponse, account string) (*rlapi.EOSTokenResponse, error) {
	if t == nil || t.AccessToken == "" || t.AccountID == "" || t.AccountID != account {
		return nil, errLogin
	}
	code, err := a.GetExchangeCode(t.AccessToken)
	if err != nil {
		return nil, err
	}
	return a.ExchangeEOSToken(code)
}
func (s *session) renew(now time.Time) error {
	var token *rlapi.EOSTokenResponse
	var err error
	if s.saved.Refresh != "" {
		token, err = s.auth.RefreshEOSToken(s.saved.Refresh)
		if err == nil {
			return s.install(token, now)
		}
		if !rejected(err) {
			return errTemporary
		}
	}
	if s.saved.Device == nil || s.saved.Device.AccountID != s.saved.Account {
		return errLogin
	}
	eg, err := s.auth.AuthenticateWithDeviceAuth(s.saved.Device)
	if err == nil {
		token, err = exchange(s.auth, eg, s.saved.Account)
	}
	if rejected(err) || errors.Is(err, errLogin) {
		return errLogin
	}
	if err != nil {
		return errTemporary
	}
	return s.install(token, now)
}
func (s *session) ensure(now time.Time) error {
	// Never rotate again while the new refresh token still needs saving.
	if err := s.persist(); err != nil {
		return err
	}
	if s.access == "" || !now.Before(s.refreshAt) {
		if err := s.renew(now); err != nil {
			if !now.Before(s.expiresAt) || errors.Is(err, errLogin) {
				s.close()
			}
			return err
		}
	}
	if s.rpc != nil && s.rpc.IsConnected() {
		return nil
	}
	s.close()
	c, err := s.dial(s.access, s.saved.Account)
	if err != nil {
		return errTemporary
	}
	s.rpc = c
	return nil
}

// The default login is the EOS browser grant. Creating a long-lived Epic
// device credential is a separate, explicit opt-in via -register-device.
func login(ctx context.Context, s *session, e *rlapi.EGS, register bool, in io.Reader, out io.Writer) error {
	var token *rlapi.EOSTokenResponse
	var err error
	if register {
		fmt.Fprintln(out, "Einmalige Epic-Autorisierung im Browser öffnen und den Autorisierungscode hier im Terminal eingeben.")
		fmt.Fprintln(out, e.GetAuthURL())
		line, readErr := bufio.NewReader(in).ReadString('\n')
		if readErr != nil && line == "" {
			return errLogin
		}
		eg, err := e.AuthenticateWithCode(strings.TrimSpace(line))
		if err != nil || eg == nil || eg.AccountID == "" {
			return errLogin
		}
		token, err = exchange(e, eg, eg.AccountID)
		if err != nil || token == nil || token.AccountID != eg.AccountID {
			return errLogin
		}
		dev, err := e.CreateDeviceAuth(eg.AccessToken, eg.AccountID)
		if err != nil {
			return errors.New("Geräteregistrierung nicht verfügbar. Verwende -login für die normale Browseranmeldung")
		}
		s.saved = sessionFile{Account: eg.AccountID, Device: dev}
	} else {
		d, openErr := e.AuthenticateWithDevice()
		if openErr != nil {
			return errTemporary
		}
		fmt.Fprintln(out, "Öffne im Browser", d.VerificationURI, "und bestätige den einmaligen Code", d.UserCode)
		token, err = e.WaitForDeviceAuthorizationContext(ctx, d)
		if err != nil {
			return errLogin
		}
		s.saved = sessionFile{}
	}
	return s.install(token, time.Now())
}
