// Package heartbeat provides a Go client for the Tickstem heartbeat monitoring API.
//
// A heartbeat is a dead-man's switch: your job pings Tickstem's URL after each
// successful run. If the ping stops arriving within the expected interval plus
// grace period, Tickstem sends an alert.
//
// Usage:
//
//	client := heartbeat.New(os.Getenv("TICKSTEM_API_KEY"))
//
//	hb, err := client.Create(ctx, heartbeat.CreateParams{
//	    Name:         "daily backup",
//	    IntervalSecs: 86400,
//	    GraceSecs:    3600,
//	})
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// In your job, after each successful run:
//	if err := heartbeat.Ping(ctx, hb.Token); err != nil {
//	    log.Println("heartbeat ping failed:", err)
//	}
package heartbeat

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const defaultBaseURL = "https://api.tickstem.dev/v1"

// Client is a Tickstem heartbeat monitoring API client. Create one with New.
type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
}

// Option configures the Client.
type Option func(*Client)

// WithBaseURL overrides the API base URL. Useful for local testing.
func WithBaseURL(url string) Option {
	return func(c *Client) { c.baseURL = url }
}

// WithHTTPClient replaces the default HTTP client.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) { c.httpClient = hc }
}

// New creates a Tickstem heartbeat monitoring client. The client is safe for
// concurrent use and should be created once and reused.
func New(apiKey string, opts ...Option) *Client {
	c := &Client{
		apiKey:  apiKey,
		baseURL: defaultBaseURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// List returns all heartbeats for the authenticated account.
func (c *Client) List(ctx context.Context) ([]*Heartbeat, error) {
	var resp listHeartbeatsResponse
	if err := c.do(ctx, http.MethodGet, "/heartbeats", nil, &resp); err != nil {
		return nil, err
	}
	if resp.Heartbeats == nil {
		return []*Heartbeat{}, nil
	}
	return resp.Heartbeats, nil
}

// Get returns a single heartbeat by ID.
func (c *Client) Get(ctx context.Context, id string) (*Heartbeat, error) {
	var hb Heartbeat
	if err := c.do(ctx, http.MethodGet, "/heartbeats/"+id, nil, &hb); err != nil {
		return nil, err
	}
	return &hb, nil
}

// Create registers a new heartbeat monitor.
func (c *Client) Create(ctx context.Context, params CreateParams) (*Heartbeat, error) {
	var hb Heartbeat
	if err := c.do(ctx, http.MethodPost, "/heartbeats", params, &hb); err != nil {
		return nil, err
	}
	return &hb, nil
}

// Update changes one or more fields on an existing heartbeat.
func (c *Client) Update(ctx context.Context, id string, params UpdateParams) (*Heartbeat, error) {
	var hb Heartbeat
	if err := c.do(ctx, http.MethodPatch, "/heartbeats/"+id, params, &hb); err != nil {
		return nil, err
	}
	return &hb, nil
}

// Pause suspends miss detection for a heartbeat without deleting it.
func (c *Client) Pause(ctx context.Context, id string) (*Heartbeat, error) {
	paused := HeartbeatStatusPaused
	return c.Update(ctx, id, UpdateParams{Status: &paused})
}

// Resume re-enables miss detection for a paused heartbeat.
func (c *Client) Resume(ctx context.Context, id string) (*Heartbeat, error) {
	active := HeartbeatStatusActive
	return c.Update(ctx, id, UpdateParams{Status: &active})
}

// Delete permanently removes a heartbeat and all its ping history.
func (c *Client) Delete(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/heartbeats/"+id, nil, nil)
}

// Pings returns recent ping events for a heartbeat in reverse chronological order.
func (c *Client) Pings(ctx context.Context, heartbeatID string, params PingsParams) ([]*HeartbeatPing, error) {
	path := fmt.Sprintf("/heartbeats/%s/pings?limit=%d&offset=%d",
		heartbeatID,
		pingsLimitOrDefault(params.Limit),
		params.Offset,
	)
	var resp listPingsResponse
	if err := c.do(ctx, http.MethodGet, path, nil, &resp); err != nil {
		return nil, err
	}
	if resp.Pings == nil {
		return []*HeartbeatPing{}, nil
	}
	return resp.Pings, nil
}

// Ping records a successful run for the heartbeat identified by token.
// The token is the value returned in Heartbeat.Token when the heartbeat was created.
// No API key is required — the token itself is the credential.
func (c *Client) Ping(ctx context.Context, token string) error {
	path := "/heartbeats/" + token + "/ping"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("tickstem/heartbeat: build ping request: %w", err)
	}
	req.Header.Set("User-Agent", "tickstem-go/"+Version)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("tickstem/heartbeat: ping request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return parseAPIError(resp.StatusCode, body)
	}
	return nil
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	req, err := c.buildRequest(ctx, method, path, body)
	if err != nil {
		return err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("tickstem/heartbeat: request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("tickstem/heartbeat: read response: %w", err)
	}

	if resp.StatusCode >= 400 {
		return parseAPIError(resp.StatusCode, respBody)
	}

	if out != nil && len(respBody) > 0 {
		if err := json.Unmarshal(respBody, out); err != nil {
			return fmt.Errorf("tickstem/heartbeat: decode response: %w", err)
		}
	}
	return nil
}

func (c *Client) buildRequest(ctx context.Context, method, path string, body any) (*http.Request, error) {
	var bodyReader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("tickstem/heartbeat: encode request body: %w", err)
		}
		bodyReader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("tickstem/heartbeat: build request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("User-Agent", "tickstem-go/"+Version)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	return req, nil
}

func pingsLimitOrDefault(limit int) int {
	if limit <= 0 || limit > 100 {
		return 50
	}
	return limit
}
