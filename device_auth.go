package rlapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Persistent Epic Account Device Auth credentials.
type EpicDeviceAuth struct {
	AccountID    string `json:"account_id"`
	DeviceID     string `json:"device_id"`
	DeviceSecret string `json:"device_secret"`
}

// CreateDeviceAuth creates persistent credentials
// using an already authenticated Epic account.
func (e *EGS) CreateDeviceAuth(
	accessToken string,
	accountID string,
) (*EpicDeviceAuth, error) {

	if accessToken == "" || accountID == "" {
		return nil, fmt.Errorf("missing access token or account ID")
	}

	endpoint := fmt.Sprintf(
		"https://%s/account/api/public/account/%s/deviceAuth",
		egsOAuthURL,
		url.PathEscape(accountID),
	)

	req, err := http.NewRequest(
		http.MethodPost,
		endpoint,
		strings.NewReader("{}"),
	)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", egsUserAgent)

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("device auth request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(
			"device auth creation failed: %s", resp.Status,
		)
	}

	var result struct {
		AccountID string `json:"accountId"`
		DeviceID  string `json:"deviceId"`
		Secret    string `json:"secret"`
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}

	if (result.AccountID != "" && result.AccountID != accountID) || result.DeviceID == "" || result.Secret == "" {
		return nil, fmt.Errorf("Epic returned incomplete device credentials")
	}

	return &EpicDeviceAuth{
		AccountID:    accountID,
		DeviceID:     result.DeviceID,
		DeviceSecret: result.Secret,
	}, nil
}

// AuthenticateWithDeviceAuth uses previously authorized device credentials.

func (e *EGS) AuthenticateWithDeviceAuth(
	device *EpicDeviceAuth,
) (*TokenResponse, error) {

	if device == nil ||
		device.AccountID == "" ||
		device.DeviceID == "" ||
		device.DeviceSecret == "" {
		return nil, fmt.Errorf("invalid device auth credentials")
	}

	return e.requestToken(map[string]string{
		"grant_type": "device_auth",
		"account_id": device.AccountID,
		"device_id":  device.DeviceID,
		"secret":     device.DeviceSecret,
		"token_type": "eg1",
	})
}
