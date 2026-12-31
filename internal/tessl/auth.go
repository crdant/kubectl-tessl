// Package tessl reads the caller's Tessl credentials and calls the Tessl API.
package tessl

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Credentials are what a request to the Tessl API needs.
type Credentials struct {
	Token   string
	BaseURL string
	// Source says where the token came from, for error messages.
	Source string
}

// ErrNotLoggedIn means no API key is set and no CLI login is stored.
var ErrNotLoggedIn = errors.New("not logged in to Tessl: set TESSL_TOKEN or run `tessl login`")

// ErrExpired means the stored CLI login's access token has expired. The CLI
// refreshes it on its next command.
var ErrExpired = errors.New("your Tessl login has expired: run `tessl whoami` to refresh it, then try again")

// expiryMargin matches the CLI's: a token this close to expiry counts as expired.
const expiryMargin = 30 * time.Second

var regionBaseURLs = map[string]string{
	"us": "https://api.tessl.io",
	"eu": "https://api.eu.tessl.io",
}

// apiKeyEnvVars are read in the CLI's order: the canonical name, then its
// deprecated alias.
var apiKeyEnvVars = []string{"TESSL_TOKEN", "TESSL_API_TOKEN"}

type storedLogin struct {
	Kind        string `json:"kind"`
	Region      string `json:"region"`
	AccessToken string `json:"accessToken"`
}

// ResolveCredentials finds credentials the way the Tessl CLI does: an API key
// in the environment wins over the stored login. The stored login's token is
// used as it is; an expired one is an error rather than refreshed here.
func ResolveCredentials() (Credentials, error) {
	for _, name := range apiKeyEnvVars {
		if token := strings.TrimSpace(os.Getenv(name)); token != "" {
			return Credentials{Token: token, BaseURL: baseURL(""), Source: name}, nil
		}
	}

	path := filepath.Join(tesslHomeDir(), "api-credentials.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Credentials{}, ErrNotLoggedIn
	}
	if err != nil {
		return Credentials{}, fmt.Errorf("reading %s: %w", path, err)
	}
	var login storedLogin
	if err := json.Unmarshal(data, &login); err != nil {
		return Credentials{}, fmt.Errorf("reading %s: %w", path, err)
	}
	if login.AccessToken == "" {
		return Credentials{}, ErrNotLoggedIn
	}
	if expired(login.AccessToken, time.Now()) {
		return Credentials{}, ErrExpired
	}
	return Credentials{Token: login.AccessToken, BaseURL: baseURL(login.Region), Source: path}, nil
}

// baseURL is TESSL_API_BASE_URL when set, otherwise the region's API host,
// defaulting to the US instance.
func baseURL(region string) string {
	if override := strings.TrimSpace(os.Getenv("TESSL_API_BASE_URL")); override != "" {
		return strings.TrimRight(override, "/")
	}
	if url, ok := regionBaseURLs[region]; ok {
		return url
	}
	return regionBaseURLs["us"]
}

// tesslHomeDir is the CLI's home: TESSL_GLOBAL_DIR, else ~/.tessl in
// production and ~/.tessl_<TESSL_ENV> elsewhere.
func tesslHomeDir() string {
	if dir := strings.TrimSpace(os.Getenv("TESSL_GLOBAL_DIR")); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	if env := strings.TrimSpace(os.Getenv("TESSL_ENV")); env != "" && env != "production" {
		return filepath.Join(home, ".tessl_"+env)
	}
	return filepath.Join(home, ".tessl")
}

// expired reads a JWT's exp claim without verifying it. A token whose expiry
// can't be read counts as expired, as in the CLI.
func expired(token string, now time.Time) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return true
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return true
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Exp == 0 {
		return true
	}
	return !now.Add(expiryMargin).Before(time.Unix(claims.Exp, 0))
}
