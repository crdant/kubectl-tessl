package tessl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Client calls the Tessl API with one set of credentials.
type Client struct {
	creds Credentials
	http  *http.Client
}

// NewClient returns a client for the given credentials.
func NewClient(creds Credentials) *Client {
	return &Client{creds: creds, http: &http.Client{Timeout: 30 * time.Second}}
}

// ErrNotFound means the run doesn't exist or the caller can't see it; the API
// doesn't tell the two apart.
var ErrNotFound = errors.New("not found, or not visible to your Tessl account")

// Named is an id with its display name, as the API nests a project or an
// environment in a run.
type Named struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Requester is who asked for a run.
type Requester struct {
	Kind     string `json:"kind"`
	Provider string `json:"provider,omitempty"`
	Login    string `json:"login,omitempty"`
	Bot      bool   `json:"bot,omitempty"`
}

// LaunchRun is the part of a launch run this plugin shows.
type LaunchRun struct {
	ID                         string     `json:"id"`
	Status                     string     `json:"status"`
	Phase                      *string    `json:"phase"`
	Label                      string     `json:"label"`
	Controller                 string     `json:"controller"`
	Project                    *Named     `json:"project"`
	Environment                *Named     `json:"environment"`
	RequestedBy                *Requester `json:"requestedBy"`
	CreatedByProjectAutomation *Named     `json:"createdByProjectAutomation"`
	WorkspaceID                string     `json:"workspaceId"`
	ScheduledRunID             *string    `json:"scheduledRunId"`
	CreatedAt                  time.Time  `json:"createdAt"`
	UpdatedAt                  time.Time  `json:"updatedAt"`
	Self                       string     `json:"self"`
}

// LaunchRun reads one launch run.
func (c *Client) LaunchRun(ctx context.Context, id string) (*LaunchRun, error) {
	var doc struct {
		Links struct {
			Self string `json:"self"`
		} `json:"links"`
		Data struct {
			ID         string    `json:"id"`
			Attributes LaunchRun `json:"attributes"`
		} `json:"data"`
	}
	if err := c.get(ctx, "/experimental/launch-runs/"+url.PathEscape(id), &doc); err != nil {
		return nil, err
	}
	run := doc.Data.Attributes
	run.ID = doc.Data.ID
	run.Self = doc.Links.Self
	return &run, nil
}

func (c *Client) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.creds.BaseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.creds.Token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "kubectl-tessl")

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case resp.StatusCode == http.StatusUnauthorized:
		if c.creds.Source == "TESSL_TOKEN" || c.creds.Source == "TESSL_API_TOKEN" {
			return fmt.Errorf("Tessl rejected the API key in %s", c.creds.Source)
		}
		return ErrExpired
	case resp.StatusCode >= 300:
		return fmt.Errorf("GET %s: %s: %s", path, resp.Status, apiMessage(body))
	}
	return json.Unmarshal(body, out)
}

// apiMessage pulls the message out of a Tessl error body, or returns the body.
func apiMessage(body []byte) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil && e.Error.Message != "" {
		return e.Error.Message
	}
	if len(body) > 200 {
		body = body[:200]
	}
	return string(body)
}
