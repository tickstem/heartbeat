package heartbeat

import "time"

// HeartbeatStatus represents the current state of a heartbeat.
type HeartbeatStatus string

const (
	HeartbeatStatusActive  HeartbeatStatus = "active"
	HeartbeatStatusPaused  HeartbeatStatus = "paused"
	HeartbeatStatusFailing HeartbeatStatus = "failing"
)

// Heartbeat is a registered dead-man's-switch monitor.
type Heartbeat struct {
	ID                string          `json:"id"`
	Name              string          `json:"name"`
	Token             string          `json:"token"`
	IntervalSecs      int             `json:"interval_secs"`
	GraceSecs         int             `json:"grace_secs"`
	Status            HeartbeatStatus `json:"status"`
	ConsecutiveMisses int             `json:"consecutive_misses"`
	LastPingedAt      *time.Time      `json:"last_pinged_at,omitempty"`
	NextExpectedAt    *time.Time      `json:"next_expected_at,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

// HeartbeatPing is a recorded ping event for a heartbeat.
type HeartbeatPing struct {
	ID          string    `json:"id"`
	HeartbeatID string    `json:"heartbeat_id"`
	PingedAt    time.Time `json:"pinged_at"`
}

// CreateParams are the parameters for creating a new heartbeat.
type CreateParams struct {
	Name         string `json:"name"`
	IntervalSecs int    `json:"interval_secs,omitempty"`
	GraceSecs    int    `json:"grace_secs,omitempty"`
}

// UpdateParams are the fields that can be changed on an existing heartbeat.
// Only non-nil fields are sent to the API.
type UpdateParams struct {
	Name         *string          `json:"name,omitempty"`
	IntervalSecs *int             `json:"interval_secs,omitempty"`
	GraceSecs    *int             `json:"grace_secs,omitempty"`
	Status       *HeartbeatStatus `json:"status,omitempty"`
}

// PingsParams configures the Pings request.
type PingsParams struct {
	Limit  int
	Offset int
}

type listHeartbeatsResponse struct {
	Heartbeats []*Heartbeat `json:"heartbeats"`
}

type listPingsResponse struct {
	Pings []*HeartbeatPing `json:"pings"`
}
