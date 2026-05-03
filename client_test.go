package heartbeat_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tickstem/heartbeat"
)

func serverFunc(fn func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(fn))
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body) //nolint:errcheck
}

var fixtureHeartbeat = &heartbeat.Heartbeat{
	ID:           "hb-1",
	Name:         "daily backup",
	Token:        "abc123",
	IntervalSecs: 86400,
	GraceSecs:    3600,
	Status:       heartbeat.HeartbeatStatusActive,
	CreatedAt:    time.Now(),
	UpdatedAt:    time.Now(),
}

func TestList(t *testing.T) {
	t.Run("given heartbeats exist when listing then returns slice", func(t *testing.T) {
		srv := serverFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "/v1/heartbeats", r.URL.Path)
			writeJSON(w, http.StatusOK, map[string]any{"heartbeats": []*heartbeat.Heartbeat{fixtureHeartbeat}})
		})
		defer srv.Close()

		client := heartbeat.New("key", heartbeat.WithBaseURL(srv.URL+"/v1"))
		got, err := client.List(context.Background())

		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, "hb-1", got[0].ID)
	})

	t.Run("given null heartbeats when listing then returns empty slice", func(t *testing.T) {
		srv := serverFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, map[string]any{"heartbeats": nil})
		})
		defer srv.Close()

		client := heartbeat.New("key", heartbeat.WithBaseURL(srv.URL+"/v1"))
		got, err := client.List(context.Background())

		require.NoError(t, err)
		assert.Empty(t, got)
	})
}

func TestGet(t *testing.T) {
	t.Run("given valid id when getting then returns heartbeat", func(t *testing.T) {
		srv := serverFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "/v1/heartbeats/hb-1", r.URL.Path)
			writeJSON(w, http.StatusOK, fixtureHeartbeat)
		})
		defer srv.Close()

		client := heartbeat.New("key", heartbeat.WithBaseURL(srv.URL+"/v1"))
		got, err := client.Get(context.Background(), "hb-1")

		require.NoError(t, err)
		assert.Equal(t, "hb-1", got.ID)
		assert.Equal(t, "daily backup", got.Name)
		assert.Equal(t, "abc123", got.Token)
	})

	t.Run("given unknown id when getting then returns not found error", func(t *testing.T) {
		srv := serverFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "heartbeat not found"})
		})
		defer srv.Close()

		client := heartbeat.New("key", heartbeat.WithBaseURL(srv.URL+"/v1"))
		_, err := client.Get(context.Background(), "missing")

		require.Error(t, err)
		assert.True(t, heartbeat.IsNotFound(err))
	})
}

func TestCreate(t *testing.T) {
	t.Run("given valid params when creating then returns heartbeat with token", func(t *testing.T) {
		srv := serverFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/v1/heartbeats", r.URL.Path)
			assert.Equal(t, "Bearer key", r.Header.Get("Authorization"))

			var body map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			assert.Equal(t, "daily backup", body["name"])

			writeJSON(w, http.StatusCreated, fixtureHeartbeat)
		})
		defer srv.Close()

		client := heartbeat.New("key", heartbeat.WithBaseURL(srv.URL+"/v1"))
		got, err := client.Create(context.Background(), heartbeat.CreateParams{
			Name:         "daily backup",
			IntervalSecs: 86400,
			GraceSecs:    3600,
		})

		require.NoError(t, err)
		assert.Equal(t, "hb-1", got.ID)
		assert.Equal(t, "abc123", got.Token)
	})

	t.Run("given quota reached when creating then returns quota exceeded error", func(t *testing.T) {
		srv := serverFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusPaymentRequired, map[string]string{"error": "heartbeat quota reached for your plan"})
		})
		defer srv.Close()

		client := heartbeat.New("key", heartbeat.WithBaseURL(srv.URL+"/v1"))
		_, err := client.Create(context.Background(), heartbeat.CreateParams{Name: "x"})

		require.Error(t, err)
		assert.True(t, heartbeat.IsQuotaExceeded(err))
	})
}

func TestUpdate(t *testing.T) {
	t.Run("given valid params when updating then returns updated heartbeat", func(t *testing.T) {
		newName := "renamed"
		updated := *fixtureHeartbeat
		updated.Name = newName

		srv := serverFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPatch, r.Method)
			assert.Equal(t, "/v1/heartbeats/hb-1", r.URL.Path)
			writeJSON(w, http.StatusOK, &updated)
		})
		defer srv.Close()

		client := heartbeat.New("key", heartbeat.WithBaseURL(srv.URL+"/v1"))
		got, err := client.Update(context.Background(), "hb-1", heartbeat.UpdateParams{Name: &newName})

		require.NoError(t, err)
		assert.Equal(t, "renamed", got.Name)
	})
}

func TestPause(t *testing.T) {
	t.Run("given active heartbeat when pausing then sends paused status", func(t *testing.T) {
		paused := *fixtureHeartbeat
		paused.Status = heartbeat.HeartbeatStatusPaused

		srv := serverFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPatch, r.Method)
			assert.Equal(t, "/v1/heartbeats/hb-1", r.URL.Path)

			var body map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			assert.Equal(t, "paused", body["status"])

			writeJSON(w, http.StatusOK, &paused)
		})
		defer srv.Close()

		client := heartbeat.New("key", heartbeat.WithBaseURL(srv.URL+"/v1"))
		got, err := client.Pause(context.Background(), "hb-1")

		require.NoError(t, err)
		assert.Equal(t, heartbeat.HeartbeatStatusPaused, got.Status)
	})
}

func TestResume(t *testing.T) {
	t.Run("given paused heartbeat when resuming then sends active status", func(t *testing.T) {
		srv := serverFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			assert.Equal(t, "active", body["status"])
			writeJSON(w, http.StatusOK, fixtureHeartbeat)
		})
		defer srv.Close()

		client := heartbeat.New("key", heartbeat.WithBaseURL(srv.URL+"/v1"))
		got, err := client.Resume(context.Background(), "hb-1")

		require.NoError(t, err)
		assert.Equal(t, heartbeat.HeartbeatStatusActive, got.Status)
	})
}

func TestDelete(t *testing.T) {
	t.Run("given existing heartbeat when deleting then resolves without error", func(t *testing.T) {
		srv := serverFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodDelete, r.Method)
			assert.Equal(t, "/v1/heartbeats/hb-1", r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		})
		defer srv.Close()

		client := heartbeat.New("key", heartbeat.WithBaseURL(srv.URL+"/v1"))
		err := client.Delete(context.Background(), "hb-1")

		require.NoError(t, err)
	})
}

func TestPings(t *testing.T) {
	fixturePing := &heartbeat.HeartbeatPing{
		ID:          "p1",
		HeartbeatID: "hb-1",
		PingedAt:    time.Now(),
	}

	t.Run("given pings exist when listing then returns slice", func(t *testing.T) {
		srv := serverFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "/v1/heartbeats/hb-1/pings", r.URL.Path)
			assert.Equal(t, "50", r.URL.Query().Get("limit"))
			writeJSON(w, http.StatusOK, map[string]any{"pings": []*heartbeat.HeartbeatPing{fixturePing}})
		})
		defer srv.Close()

		client := heartbeat.New("key", heartbeat.WithBaseURL(srv.URL+"/v1"))
		got, err := client.Pings(context.Background(), "hb-1", heartbeat.PingsParams{})

		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, "p1", got[0].ID)
	})

	t.Run("given null pings when listing then returns empty slice", func(t *testing.T) {
		srv := serverFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, map[string]any{"pings": nil})
		})
		defer srv.Close()

		client := heartbeat.New("key", heartbeat.WithBaseURL(srv.URL+"/v1"))
		got, err := client.Pings(context.Background(), "hb-1", heartbeat.PingsParams{})

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("given explicit limit when listing then sends limit param", func(t *testing.T) {
		srv := serverFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "25", r.URL.Query().Get("limit"))
			writeJSON(w, http.StatusOK, map[string]any{"pings": []*heartbeat.HeartbeatPing{}})
		})
		defer srv.Close()

		client := heartbeat.New("key", heartbeat.WithBaseURL(srv.URL+"/v1"))
		_, err := client.Pings(context.Background(), "hb-1", heartbeat.PingsParams{Limit: 25})
		require.NoError(t, err)
	})
}

func TestPing(t *testing.T) {
	t.Run("given valid token when pinging then sends POST without auth header", func(t *testing.T) {
		srv := serverFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/v1/heartbeats/abc123/ping", r.URL.Path)
			assert.Empty(t, r.Header.Get("Authorization"))
			writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		})
		defer srv.Close()

		client := heartbeat.New("key", heartbeat.WithBaseURL(srv.URL+"/v1"))
		err := client.Ping(context.Background(), "abc123")

		require.NoError(t, err)
	})

	t.Run("given invalid token when pinging then returns not found error", func(t *testing.T) {
		srv := serverFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "heartbeat not found"})
		})
		defer srv.Close()

		client := heartbeat.New("key", heartbeat.WithBaseURL(srv.URL+"/v1"))
		err := client.Ping(context.Background(), "bad-token")

		require.Error(t, err)
		assert.True(t, heartbeat.IsNotFound(err))
	})
}

func TestErrorHelpers(t *testing.T) {
	t.Run("given 401 response when requesting then IsUnauthorized returns true", func(t *testing.T) {
		srv := serverFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		})
		defer srv.Close()

		client := heartbeat.New("bad-key", heartbeat.WithBaseURL(srv.URL+"/v1"))
		_, err := client.List(context.Background())

		require.Error(t, err)
		assert.True(t, heartbeat.IsUnauthorized(err))
		assert.False(t, heartbeat.IsQuotaExceeded(err))
		assert.False(t, heartbeat.IsNotFound(err))
	})

	t.Run("given API error when formatting then includes status and message", func(t *testing.T) {
		err := &heartbeat.APIError{StatusCode: 500, Message: "internal error"}
		assert.Equal(t, "tickstem/heartbeat: API error 500: internal error", err.Error())
	})

	t.Run("given non-JSON error body when parsing then uses raw body as message", func(t *testing.T) {
		srv := serverFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte("service unavailable")) //nolint:errcheck
		})
		defer srv.Close()

		client := heartbeat.New("key", heartbeat.WithBaseURL(srv.URL+"/v1"))
		_, err := client.List(context.Background())

		require.Error(t, err)
		var apiErr *heartbeat.APIError
		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, 503, apiErr.StatusCode)
		assert.Equal(t, "service unavailable", apiErr.Message)
	})
}

func TestWithHTTPClient(t *testing.T) {
	t.Run("given custom http client when requesting then uses it", func(t *testing.T) {
		called := false
		transport := &recordingTransport{called: &called, inner: http.DefaultTransport}

		srv := serverFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, map[string]any{"heartbeats": nil})
		})
		defer srv.Close()

		client := heartbeat.New("key",
			heartbeat.WithBaseURL(srv.URL+"/v1"),
			heartbeat.WithHTTPClient(&http.Client{Transport: transport}),
		)
		_, err := client.List(context.Background())

		require.NoError(t, err)
		assert.True(t, called)
	})
}

type recordingTransport struct {
	called *bool
	inner  http.RoundTripper
}

func (rt *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	*rt.called = true
	return rt.inner.RoundTrip(req)
}
