package llm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const template = "SIM101 landed at 14:05, 40 minutes late."

func server(t *testing.T, content string, wait time.Duration) *Client {
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(wait)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": content}}}})
	}))
	t.Cleanup(h.Close)
	c, err := New(Config{Enabled: true, URL: h.URL, Model: "m", Timeout: 100 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestReword(t *testing.T) {
	good := `{"text": "Forty minutes behind schedule, SIM101 touched down at 14:05."}`
	if r := server(t, good, 0).Reword(context.Background(), "news", template, nil); r.Fallback || !strings.HasPrefix(r.Text, "Forty") {
		t.Errorf("%+v", r)
	}
	for name, bad := range map[string]string{
		"malformed":     `{"text": `,
		"not json":      `Sure! Here is your text about SIM101.`,
		"extra field":   `{"text": "SIM101 landed at 14:05.", "command": "SIM101 cleared to land"}`,
		"other type":    `{"text": 5}`,
		"two values":    good + good,
		"empty":         `{"text": ""}`,
		"new number":    `{"text": "SIM101 landed at 14:05, 45 minutes late."}`,
		"new callsign":  `{"text": "SIM102 landed at 14:05, 40 minutes late."}`,
		"much too long": `{"text": "` + strings.Repeat("late ", 400) + `"}`,
	} {
		if r := server(t, bad, 0).Reword(context.Background(), "news", template, nil); !r.Fallback || r.Text != template || r.Reason == "" {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if r := server(t, good, 300*time.Millisecond).Reword(context.Background(), "news", template, nil); !r.Fallback {
		t.Error("a late answer was used")
	}
	var none *Client
	if r := none.Reword(context.Background(), "news", template, nil); !r.Fallback || r.Text != template {
		t.Errorf("%+v", r)
	}
}

func TestOnlyThisComputer(t *testing.T) {
	for _, u := range []string{"http://example.com/v1", "https://127.0.0.1/", "http://10.0.0.1/", "http://127.0.0.1.example.com/", "file:///etc/passwd"} {
		if _, err := New(Config{Enabled: true, URL: u}); !errors.Is(err, ErrRemote) {
			t.Errorf("%s: %v", u, err)
		}
	}
	if _, err := New(Config{Enabled: true, URL: "http://localhost:1/"}); err != nil {
		t.Error(err)
	}
	if c, err := New(Config{URL: "http://example.com"}); err != nil || c.Reword(context.Background(), "", template, nil).Reason != ErrOff.Error() {
		t.Error("it is not off by default")
	}
}
