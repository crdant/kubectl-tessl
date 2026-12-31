package tessl

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func jwtExpiringAt(t *testing.T, exp time.Time) string {
	t.Helper()
	payload, err := json.Marshal(map[string]int64{"exp": exp.Unix()})
	if err != nil {
		t.Fatal(err)
	}
	return "e30." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"
}

func writeLogin(t *testing.T, dir, region, token string) {
	t.Helper()
	body := fmt.Sprintf(`{"kind":"user","region":%q,"accessToken":%q,"refreshToken":"r"}`, region, token)
	if err := os.WriteFile(filepath.Join(dir, "api-credentials.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func isolate(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TESSL_GLOBAL_DIR", dir)
	t.Setenv("TESSL_TOKEN", "")
	t.Setenv("TESSL_API_TOKEN", "")
	t.Setenv("TESSL_API_BASE_URL", "")
	return dir
}

func TestAPIKeyWinsOverStoredLogin(t *testing.T) {
	dir := isolate(t)
	writeLogin(t, dir, "eu", jwtExpiringAt(t, time.Now().Add(time.Hour)))
	t.Setenv("TESSL_TOKEN", "tessl_key")

	creds, err := ResolveCredentials()
	if err != nil {
		t.Fatal(err)
	}
	if creds.Token != "tessl_key" || creds.Source != "TESSL_TOKEN" {
		t.Fatalf("got %+v, want the TESSL_TOKEN key", creds)
	}
}

func TestDeprecatedAliasIsRead(t *testing.T) {
	isolate(t)
	t.Setenv("TESSL_API_TOKEN", "old_key")

	creds, err := ResolveCredentials()
	if err != nil || creds.Token != "old_key" {
		t.Fatalf("got %+v, %v; want the TESSL_API_TOKEN key", creds, err)
	}
}

func TestStoredLoginUsesItsRegion(t *testing.T) {
	dir := isolate(t)
	token := jwtExpiringAt(t, time.Now().Add(time.Hour))
	writeLogin(t, dir, "eu", token)

	creds, err := ResolveCredentials()
	if err != nil {
		t.Fatal(err)
	}
	if creds.Token != token || creds.BaseURL != "https://api.eu.tessl.io" {
		t.Fatalf("got %+v, want the stored token against the EU API", creds)
	}
}

func TestBaseURLOverride(t *testing.T) {
	dir := isolate(t)
	writeLogin(t, dir, "us", jwtExpiringAt(t, time.Now().Add(time.Hour)))
	t.Setenv("TESSL_API_BASE_URL", "http://localhost:4000/")

	creds, err := ResolveCredentials()
	if err != nil || creds.BaseURL != "http://localhost:4000" {
		t.Fatalf("got %+v, %v; want the override without its trailing slash", creds, err)
	}
}

func TestExpiredLoginIsNotRefreshed(t *testing.T) {
	dir := isolate(t)
	// Inside the 30-second margin counts as expired, as in the CLI.
	writeLogin(t, dir, "us", jwtExpiringAt(t, time.Now().Add(10*time.Second)))

	if _, err := ResolveCredentials(); !errors.Is(err, ErrExpired) {
		t.Fatalf("got %v, want ErrExpired", err)
	}
}

func TestNoCredentials(t *testing.T) {
	isolate(t)
	if _, err := ResolveCredentials(); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("got %v, want ErrNotLoggedIn", err)
	}
}

func TestUnreadableTokenCountsAsExpired(t *testing.T) {
	if !expired("not-a-jwt", time.Now()) {
		t.Fatal("a token whose expiry can't be read should count as expired")
	}
}
