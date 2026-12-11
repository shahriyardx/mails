// Package spam asks Rspamd whether inbound mail is spam, and teaches its
// Bayes filter from the owner's "Report spam" and "Not spam".
//
// Rspamd runs beside Mails (compose.yaml, deploy/rspamd). Its scanner port
// answers POST /checkv2 with a score and an action; its controller port
// takes POST /learnspam and /learnham behind a password. Both are reached
// over the private compose network, so the plain HTTP client is right here
// (safehttp would refuse the private address on purpose).
package spam

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/shahriyardx/mails/internal/storage"
)

// learnCap bounds one Report spam / Not spam: a bulk move of hundreds of
// threads teaches from the newest messages, not all of them.
const learnCap = 50

// Client talks to one Rspamd.
type Client struct {
	CheckURL string // scanner, e.g. http://rspamd:11333
	LearnURL string // controller, e.g. http://rspamd:11334
	Password string // controller password (RSPAMD_PASSWORD)
	HTTP     *http.Client
	Store    storage.Store // where the worker put each raw message
}

// New returns a client with a timeout suited to one message at a time.
func New(checkURL, learnURL, password string, store storage.Store) *Client {
	return &Client{
		CheckURL: strings.TrimRight(checkURL, "/"),
		LearnURL: strings.TrimRight(learnURL, "/"),
		Password: password,
		HTTP:     &http.Client{Timeout: 20 * time.Second},
		Store:    store,
	}
}

// Verdict is Rspamd's answer for one message.
type Verdict struct {
	Score   float64           `json:"score"`
	Action  string            `json:"action"`
	Symbols map[string]symbol `json:"symbols"`
}

// symbol is one rule Rspamd matched, as /checkv2 reports it.
type symbol struct {
	Score       float64 `json:"score"`
	Description string  `json:"description"`
}

// Reason is one rule that pushed a message toward spam, kept with the
// message (message.spam_reasons) so the owner can see why it was filed there.
type Reason struct {
	Name        string  `json:"name"`
	Score       float64 `json:"score"`
	Description string  `json:"description,omitempty"`
}

// maxReasons is how many rules a message keeps: the strongest few explain
// it; the long tail of tiny scores does not.
const maxReasons = 5

// Reasons are the rules that added to the score, strongest first. Rules
// that lowered it (a valid DKIM signature, say) are left out.
func (v Verdict) Reasons() []Reason {
	var out []Reason
	for name, s := range v.Symbols {
		if s.Score > 0 {
			out = append(out, Reason{Name: name, Score: math.Round(s.Score*10) / 10, Description: s.Description})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > maxReasons {
		out = out[:maxReasons]
	}
	return out
}

// Spam reports whether Rspamd's action means the message belongs in Spam.
// "greylist" and "no action" do not; Mails has no SMTP stage to greylist at.
func (v Verdict) Spam() bool {
	switch v.Action {
	case "add header", "rewrite subject", "reject":
		return true
	}
	return false
}

// RoundedScore is the score as stored in message.spam_score.
func (v Verdict) RoundedScore() int { return int(math.Round(v.Score)) }

// Check scores a raw RFC 5322 message for the given recipients.
func (c *Client) Check(ctx context.Context, raw io.Reader, rcpts []string) (Verdict, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.CheckURL+"/checkv2", raw)
	if err != nil {
		return Verdict{}, fmt.Errorf("rspamd check: %w", err)
	}
	for _, r := range rcpts {
		req.Header.Add("Rcpt", r)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return Verdict{}, fmt.Errorf("rspamd check: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Verdict{}, fmt.Errorf("rspamd check: status %d", res.StatusCode)
	}
	var v Verdict
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&v); err != nil {
		return Verdict{}, fmt.Errorf("rspamd check: decode: %w", err)
	}
	if v.Action == "" {
		return Verdict{}, errors.New("rspamd check: no action in answer")
	}
	return v, nil
}

// Learn teaches Bayes that a raw message is spam (or not). A message
// already learned the same way is not an error.
func (c *Client) Learn(ctx context.Context, raw io.Reader, spam bool) error {
	path := "/learnham"
	if spam {
		path = "/learnspam"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.LearnURL+path, raw)
	if err != nil {
		return fmt.Errorf("rspamd learn: %w", err)
	}
	req.Header.Set("Password", c.Password)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("rspamd learn: %w", err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK, http.StatusAlreadyReported: // 208: learned before
		return nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return errors.New("rspamd learn: wrong RSPAMD_PASSWORD")
	}
	// Rspamd explains in the body. A 404 "already learned" for every message
	// usually means it cannot reach Redis (see deploy/rspamd/entrypoint.sh).
	var answer struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&answer)
	if answer.Error != "" {
		return fmt.Errorf("rspamd learn: status %d: %s", res.StatusCode, answer.Error)
	}
	return fmt.Errorf("rspamd learn: status %d", res.StatusCode)
}

// CheckStored scores the raw message the worker stored under key.
func (c *Client) CheckStored(ctx context.Context, key string, rcpts []string) (Verdict, error) {
	obj, err := c.Store.Get(ctx, key)
	if err != nil {
		return Verdict{}, fmt.Errorf("load raw message: %w", err)
	}
	defer obj.Body.Close()
	return c.Check(ctx, obj.Body, rcpts)
}

// LearnStored teaches from stored raw messages and returns how many were
// learned. Failures are logged and skipped: one missing object must not
// stop the rest.
func (c *Client) LearnStored(ctx context.Context, keys []string, spam bool) int {
	learned := 0
	for _, key := range keys {
		err := func() error {
			obj, err := c.Store.Get(ctx, key)
			if err != nil {
				return fmt.Errorf("load raw message: %w", err)
			}
			defer obj.Body.Close()
			return c.Learn(ctx, obj.Body, spam)
		}()
		if err != nil {
			slog.Warn("spam learn", "spam", spam, "err", err)
			if ctx.Err() != nil {
				break
			}
			continue
		}
		learned++
	}
	return learned
}

// OnVerdict is the mail service's hook for a person's Report spam / Not
// spam. It learns in the background so the move answers at once.
func (c *Client) OnVerdict(_ context.Context, rawKeys []string, spam bool) {
	if len(rawKeys) > learnCap {
		rawKeys = rawKeys[:learnCap]
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		c.LearnStored(ctx, rawKeys, spam)
	}()
}
