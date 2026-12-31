package tessl

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
)

// MaxEventPage is the most events the API returns in one page.
const MaxEventPage = 500

// EventPage is one page of a launch run's event feed: the events the run
// page in Tessl shows, the recipe's task events and the agent's own stream.
type EventPage struct {
	// State is available, or gap or unavailable when Tessl can't serve events.
	State string `json:"state"`
	// Events are kept raw: their shape depends on their type, and a renderer
	// that doesn't know one can still print it.
	Events     []json.RawMessage `json:"events"`
	NextCursor *string           `json:"nextCursor"`
	// Complete is true once the run has finished and every event is read.
	Complete bool `json:"complete"`
	// HasMore means more events are already stored: read again at once.
	HasMore bool `json:"hasMore"`
	// MissedEvents counts events live storage dropped before this read.
	MissedEvents int `json:"missedEvents"`
}

// LaunchRunEvents reads the page of a launch run's events after cursor, or
// the first page when cursor is empty.
func (c *Client) LaunchRunEvents(ctx context.Context, id, cursor string, limit int) (*EventPage, error) {
	q := url.Values{}
	if cursor != "" {
		q.Set("after", cursor)
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	path := "/experimental/launch-runs/" + url.PathEscape(id) + "/events"
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	var doc struct {
		Data EventPage `json:"data"`
	}
	if err := c.get(ctx, path, &doc); err != nil {
		return nil, err
	}
	return &doc.Data, nil
}
