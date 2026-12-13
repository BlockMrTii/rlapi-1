package rlapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestLocalDeviceCredentials(t *testing.T) {
	e := NewEGS()
	calls := 0
	e.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "POST" {
			t.Fatalf("unexpected method %s", r.Method)
		}
		reply := `{"accountId":"test","deviceId":"fake","secret":"local-test"}`
		if calls == 2 {
			if r.FormValue("grant_type") != "device_auth" || r.FormValue("device_id") != "fake" || r.FormValue("secret") != "local-test" {
				t.Error("wrong grant")
			}
			reply = `{"account_id":"test","access_token":"sample"}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})
	if _, err := e.CreateDeviceAuth("", "test"); err == nil {
		t.Fatal("empty access token")
	}
	d, err := e.CreateDeviceAuth("dummy", "test")
	if err != nil {
		t.Fatal(err)
	}
	token, err := e.AuthenticateWithDeviceAuth(d)
	if err != nil || token.AccountID != "test" || calls != 2 {
		t.Fatal("device authorization failed")
	}
}
func TestOAuthErrorsDoNotExposeResponses(t *testing.T) {
	err := oauthError(400, []byte(`{"error":"invalid_grant","error_description":"do not log"}`))
	var failure *OAuthError
	if !errors.As(err, &failure) || failure.Code != "invalid_grant" || strings.Contains(err.Error(), "do not log") {
		t.Fatal("unexpected OAuth error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewEGS().WaitForDeviceAuthorizationContext(ctx, &DeviceAuthResponse{ExpiresIn: 600, DeviceCode: "local-test"}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := NewEGS().WaitForDeviceAuthorization(nil); err == nil {
		t.Fatal("nil device should be rejected")
	}
}
