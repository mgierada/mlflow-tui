package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSecretHashKnownValue(t *testing.T) {
	// echo -n "userclient" | openssl dgst -sha256 -hmac secret -binary | base64
	got := SecretHash("user", "client", "secret")
	want := "wvW87lzZoI+qQCVGmWVBJLlucdJ65huAVP1z+0MgA6E="
	if got != want {
		t.Fatalf("SecretHash = %q, want %q", got, want)
	}
}

func TestTokenCachesAndRefreshes(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("X-Amz-Target") != "AWSCognitoIdentityProviderService.InitiateAuth" {
			t.Errorf("bad target header %q", r.Header.Get("X-Amz-Target"))
		}
		var req initiateAuthRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.AuthParameters["SECRET_HASH"] == "" {
			t.Error("missing SECRET_HASH")
		}
		_, _ = w.Write([]byte(`{"AuthenticationResult":{"IdToken":"id-tok","AccessToken":"acc-tok","ExpiresIn":3600}}`))
	}))
	defer srv.Close()

	c := NewCognito(CognitoConfig{
		ClientID: "c", ClientSecret: "s", Username: "u", Password: "p", Endpoint: srv.URL,
	})
	now := time.Unix(0, 0)
	c.now = func() time.Time { return now }

	for range 3 {
		tok, err := c.Token(context.Background())
		if err != nil || tok != "id-tok" {
			t.Fatalf("Token = %q, %v", tok, err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 auth call, got %d", calls.Load())
	}

	now = now.Add(59 * time.Minute) // inside refresh margin
	if _, err := c.Token(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected refresh, got %d calls", calls.Load())
	}
}

func TestTokenErrorSurfacesCognitoMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"__type":"NotAuthorizedException","message":"Incorrect username or password."}`))
	}))
	defer srv.Close()

	c := NewCognito(CognitoConfig{ClientID: "c", Username: "u", Password: "p", Endpoint: srv.URL})
	_, err := c.Token(context.Background())
	if err == nil || !strings.Contains(err.Error(), "NotAuthorizedException") {
		t.Fatalf("expected NotAuthorizedException, got %v", err)
	}
}
