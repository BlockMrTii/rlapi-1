package rlapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// OAuthError reports a normalized outcome. Raw reply bodies can contain secrets.
type OAuthError struct {
	Status int
	Code   string
}

func (e *OAuthError) Error() string { return fmt.Sprintf("OAuth: HTTP %d (%s)", e.Status, e.Code) }

func oauthError(status int, body []byte) error {
	var reply struct {
		Error     string `json:"error"`
		ErrorCode string `json:"errorCode"`
	}
	_ = json.Unmarshal(body, &reply)
	code := "request_failed"
	for _, k := range []string{"authorization_pending", "slow_down", "access_denied", "expired_token", "invalid_grant", "invalid_refresh_token", "invalid_device_auth", "invalid_client", "invalid_token"} {
		if reply.Error == k || reply.ErrorCode == k || strings.HasSuffix(reply.ErrorCode, "."+k) {
			code = k
			break
		}
	}
	return &OAuthError{status, code}
}

// WaitForDeviceAuthorizationContext observes the poll interval, slow-down and
// expiry from RFC 8628. Each network request also has the EGS client's timeout.
func (e *EGS) WaitForDeviceAuthorizationContext(ctx context.Context, d *DeviceAuthResponse) (*EOSTokenResponse, error) {
	if d == nil || d.DeviceCode == "" || d.ExpiresIn <= 0 {
		return nil, errors.New("invalid device authorization response")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(d.ExpiresIn)*time.Second)
	defer cancel()
	interval := time.Duration(d.Interval) * time.Second
	if interval <= 0 {
		interval = 5 * time.Second
	}
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(interval):
		}
		token, err := e.requestEOSToken(map[string]string{"grant_type": "device_code", "device_code": d.DeviceCode})
		if err == nil {
			return token, nil
		}
		var auth *OAuthError
		if !errors.As(err, &auth) {
			return nil, err
		}
		switch auth.Code {
		case "authorization_pending":
		case "slow_down":
			interval += 5 * time.Second
		default:
			return nil, err
		}
	}
}
