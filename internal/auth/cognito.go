// Package auth obtains and caches AWS Cognito tokens for the MLflow server.
package auth

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// refreshMargin is how long before expiry a token is considered stale.
const refreshMargin = 2 * time.Minute

// CognitoConfig describes a Cognito app client with USER_PASSWORD_AUTH enabled.
type CognitoConfig struct {
	Region       string
	ClientID     string
	ClientSecret string // optional; when set SECRET_HASH is sent
	Username     string
	Password     string
	UseAccess    bool // send AccessToken instead of IdToken
	// Endpoint optionally overrides the Cognito IDP endpoint.
	Endpoint string
}

// Cognito is a thread-safe token provider. The first Token call authenticates;
// later calls reuse the cached token and re-authenticate shortly before expiry.
type Cognito struct {
	cfg    CognitoConfig
	http   *http.Client
	mu     sync.Mutex
	token  string
	expiry time.Time
	now    func() time.Time
}

// NewCognito builds a provider. It does not contact Cognito until Token is called.
func NewCognito(cfg CognitoConfig) *Cognito {
	if cfg.Endpoint == "" {
		cfg.Endpoint = fmt.Sprintf("https://cognito-idp.%s.amazonaws.com/", cfg.Region)
	}
	return &Cognito{cfg: cfg, http: &http.Client{Timeout: 20 * time.Second}, now: time.Now}
}

// Token returns a valid bearer token, authenticating if needed.
func (c *Cognito) Token(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && c.now().Add(refreshMargin).Before(c.expiry) {
		return c.token, nil
	}
	token, ttl, err := c.initiateAuth(ctx)
	if err != nil {
		return "", err
	}
	c.token, c.expiry = token, c.now().Add(ttl)
	return c.token, nil
}

type initiateAuthRequest struct {
	AuthFlow       string            `json:"AuthFlow"`
	ClientID       string            `json:"ClientId"`
	AuthParameters map[string]string `json:"AuthParameters"`
}

type initiateAuthResponse struct {
	ChallengeName        string `json:"ChallengeName"`
	AuthenticationResult *struct {
		IDToken     string `json:"IdToken"`
		AccessToken string `json:"AccessToken"`
		ExpiresIn   int    `json:"ExpiresIn"`
	} `json:"AuthenticationResult"`
}

type cognitoError struct {
	Type    string `json:"__type"`
	Message string `json:"message"`
}

func (c *Cognito) initiateAuth(ctx context.Context) (string, time.Duration, error) {
	params := map[string]string{"USERNAME": c.cfg.Username, "PASSWORD": c.cfg.Password}
	if c.cfg.ClientSecret != "" {
		params["SECRET_HASH"] = SecretHash(c.cfg.Username, c.cfg.ClientID, c.cfg.ClientSecret)
	}
	body, err := json.Marshal(initiateAuthRequest{
		AuthFlow:       "USER_PASSWORD_AUTH",
		ClientID:       c.cfg.ClientID,
		AuthParameters: params,
	})
	if err != nil {
		return "", 0, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.Endpoint, bytes.NewReader(body))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "AWSCognitoIdentityProviderService.InitiateAuth")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("cognito: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", 0, fmt.Errorf("cognito: read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		var cerr cognitoError
		_ = json.Unmarshal(raw, &cerr)
		return "", 0, fmt.Errorf("cognito %s: %s %s", resp.Status, cerr.Type, cerr.Message)
	}

	var out initiateAuthResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", 0, fmt.Errorf("cognito: decode response: %w", err)
	}
	if out.ChallengeName != "" {
		return "", 0, fmt.Errorf("cognito: unsupported challenge %q", out.ChallengeName)
	}
	if out.AuthenticationResult == nil {
		return "", 0, fmt.Errorf("cognito: no authentication result")
	}

	token := out.AuthenticationResult.IDToken
	if c.cfg.UseAccess {
		token = out.AuthenticationResult.AccessToken
	}
	return token, time.Duration(out.AuthenticationResult.ExpiresIn) * time.Second, nil
}

// SecretHash computes Cognito's SECRET_HASH: base64(HMAC-SHA256(secret, username+clientID)).
func SecretHash(username, clientID, clientSecret string) string {
	mac := hmac.New(sha256.New, []byte(clientSecret))
	mac.Write([]byte(username + clientID))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}
