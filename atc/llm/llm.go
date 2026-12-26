// Package llm lets a language model on the player's own computer reword
// texts and answer a student's questions as an instructor would. It is off
// unless the player sets it up, and nothing depends on it. A server elsewhere
// is used only if the player asks for that in so many words.
//
// A model gets facts and a text made from a template, and may only return
// another wording. The answer is thrown away, and the template used, when it
// is late, malformed or says anything with a number or callsign that is not
// among the facts. The package has no access to sessions, so no answer can
// lead to an instruction to an aircraft.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
)

// Config sets up a server that speaks the common chat completions protocol.
type Config struct {
	Enabled bool          `json:"enabled"`
	URL     string        `json:"url"` // for example http://127.0.0.1:8080/v1/chat/completions
	Model   string        `json:"model"`
	Timeout time.Duration `json:"timeout"`
	// Cloud allows an address that is not on this computer. What a student
	// asks the instructor, and what is on the screen then, goes there. Key is
	// sent along; it is never shown, saved or logged.
	Cloud bool   `json:"cloud"`
	Key   string `json:"-"`
}

var (
	ErrOff     = errors.New("no language model is set up")
	ErrRemote  = errors.New("the language model has to run on this computer")
	ErrInvalid = errors.New("the answer was not usable")
)

// Client rewords texts. A nil client, or one that is off, returns them as
// they are.
type Client struct {
	cfg      Config
	http     *http.Client
	formless atomic.Bool // the server does not know forms
}

// New checks a configuration. Only addresses of this computer are allowed.
func New(c Config) (*Client, error) {
	if !c.Enabled {
		return &Client{}, nil
	}
	u, err := url.Parse(c.URL)
	if err != nil {
		return nil, err
	}
	ip := net.ParseIP(u.Hostname())
	here := u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
	if c.Timeout <= 0 {
		c.Timeout = 4 * time.Second
	}
	c.Timeout = min(c.Timeout, 60*time.Second)
	if c.Cloud && !here {
		if u.Scheme != "https" {
			return nil, fmt.Errorf("a language model elsewhere needs https: %s", u.Hostname())
		}
		return &Client{cfg: c, http: &http.Client{Timeout: c.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return ErrRemote }}}, nil
	}
	c.Cloud, c.Key = false, ""
	if u.Scheme != "http" || !here {
		return nil, fmt.Errorf("%w: %s", ErrRemote, u.Hostname())
	}
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		if a, ok := conn.RemoteAddr().(*net.TCPAddr); !ok || !a.IP.IsLoopback() {
			conn.Close()
			return nil, ErrRemote
		}
		return conn, nil
	}
	return &Client{cfg: c, http: &http.Client{Timeout: c.Timeout, Transport: &http.Transport{DialContext: dial},
		CheckRedirect: func(*http.Request, []*http.Request) error { return ErrRemote }}}, nil
}

// Text is a result. Fallback is set when it is the template.
type Text struct {
	Text     string `json:"text"`
	Fallback bool   `json:"fallback"`
	Reason   string `json:"reason,omitempty"`
}

// Reword asks for another wording of a template. It always returns a text
// that can be used.
func (c *Client) Reword(ctx context.Context, purpose, template string, facts []string) Text {
	if c == nil || !c.cfg.Enabled {
		return Text{template, true, ErrOff.Error()}
	}
	raw, err := c.ask(ctx, purpose, template, facts)
	if err == nil {
		var t string
		if t, err = Validate(raw, template, facts); err == nil {
			return Text{Text: t}
		}
	}
	return Text{template, true, err.Error()}
}

type msg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (c *Client) ask(ctx context.Context, purpose, template string, facts []string) ([]byte, error) {
	if c.cfg.Cloud {
		return nil, ErrRemote // only the instructor's answers may go there
	}
	return c.chat(ctx, []msg{
		{"system", "You reword a text of an aviation simulation game for " + purpose + `. Answer with JSON of the form {"text": "..."} and nothing else. ` +
			"Use only the facts given. Add no numbers, names, rules or instructions."},
		{"user", "Text:\n" + limit(template, 2000) + "\n\nFacts:\n- " + limit(strings.Join(facts, "\n- "), 3000)}}, 400, 0.4, nil)
}

// errRefused is a server that does not take a request as it is.
var errRefused = errors.New("the language model refused the request")

// chat asks for an answer. If there is a form for it, and the server does not
// know how to hold the model to one, it is asked again without.
func (c *Client) chat(ctx context.Context, ms []msg, tokens int, temperature float64, form any) ([]byte, error) {
	if form == nil || c.formless.Load() {
		return c.send(ctx, ms, tokens, temperature, map[string]string{"type": "json_object"})
	}
	b, err := c.send(ctx, ms, tokens, temperature, map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "answer", "schema": form}})
	if errors.Is(err, errRefused) {
		c.formless.Store(true)
		return c.send(ctx, ms, tokens, temperature, map[string]string{"type": "json_object"})
	}
	return b, err
}

func (c *Client) send(ctx context.Context, ms []msg, tokens int, temperature float64, format any) ([]byte, error) {
	body, err := json.Marshal(map[string]any{
		"model": c.cfg.Model, "temperature": temperature, "max_tokens": tokens,
		"response_format": format, "messages": ms})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.URL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.cfg.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.Key)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnprocessableEntity {
		return nil, errRefused
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the language model answered %s", resp.Status)
	}
	var out struct {
		Choices []struct {
			Message msg `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil || len(out.Choices) == 0 {
		return nil, fmt.Errorf("%w: no choices", ErrInvalid)
	}
	return []byte(out.Choices[0].Message.Content), nil
}

func limit(s string, n int) string {
	if len(s) > n {
		return strings.ToValidUTF8(s[:n], "")
	}
	return s
}

// token matches what has to come from the facts: anything with a digit.
var token = regexp.MustCompile(`[A-Za-z]*\d[\w.:/%-]*`)

// Validate checks an answer: it has the one field it should, a sensible
// length, and no number, code or callsign that the facts or the template do
// not have.
func Validate(raw []byte, template string, facts []string) (string, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	var v struct {
		Text *string `json:"text"`
	}
	if err := d.Decode(&v); err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if d.More() || v.Text == nil {
		return "", fmt.Errorf("%w: not the agreed form", ErrInvalid)
	}
	t := strings.TrimSpace(*v.Text)
	if len(t) < 10 || len(t) > 3*len(template)+300 {
		return "", fmt.Errorf("%w: %d characters", ErrInvalid, len(t))
	}
	if strings.ContainsFunc(t, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }) {
		return "", fmt.Errorf("%w: control characters", ErrInvalid)
	}
	known := map[string]bool{}
	for _, s := range append([]string{template}, facts...) {
		for _, k := range token.FindAllString(s, -1) {
			known[strings.ToLower(strings.TrimRight(k, ".:-/"))] = true
		}
	}
	for _, k := range token.FindAllString(t, -1) {
		if !known[strings.ToLower(strings.TrimRight(k, ".:-/"))] {
			return "", fmt.Errorf("%w: %q is not among the facts", ErrInvalid, k)
		}
	}
	return t, nil
}
