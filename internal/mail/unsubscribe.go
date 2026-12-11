package mail

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/shahriyardx/mails/internal/httpx"
	"github.com/shahriyardx/mails/internal/safehttp"
)

// Unsubscribe is how a mailing list says to leave it, from its
// List-Unsubscribe header (RFC 2369). OneClick means Mails can do it with one
// request (List-Unsubscribe-Post, RFC 8058); otherwise the dashboard opens
// URL in a tab, or a message to Mailto.
type Unsubscribe struct {
	OneClick       bool       `json:"one_click"`
	URL            *string    `json:"url"`
	Mailto         *string    `json:"mailto"`
	UnsubscribedAt *time.Time `json:"unsubscribed_at"`
}

// oneClickBody is the exact form body RFC 8058 sends (and expects in
// List-Unsubscribe-Post).
const oneClickBody = "List-Unsubscribe=One-Click"

// IsOneClickPost reports whether a List-Unsubscribe-Post header asks for a
// one-click unsubscribe.
func IsOneClickPost(header string) bool {
	return strings.EqualFold(strings.TrimSpace(header), oneClickBody)
}

// ParseListUnsubscribe returns the first web (http or https) and the first
// mailto address in a List-Unsubscribe header: a list of <URI>s, separated
// by commas. A URI may hold commas itself, so it is read bracket to bracket.
func ParseListUnsubscribe(header string) (web, mailto string) {
	rest := header
	for {
		start := strings.IndexByte(rest, '<')
		if start < 0 {
			return web, mailto
		}
		end := strings.IndexByte(rest[start:], '>')
		if end < 0 {
			return web, mailto
		}
		uri := strings.TrimSpace(rest[start+1 : start+end])
		rest = rest[start+end+1:]
		u, err := url.Parse(uri)
		if err != nil {
			continue
		}
		switch strings.ToLower(u.Scheme) {
		case "https", "http":
			if web == "" && u.Host != "" {
				web = uri
			}
		case "mailto":
			if mailto == "" && u.Opaque != "" {
				mailto = uri
			}
		}
	}
}

// unsubscribeOf is what the dashboard can offer for a received message;
// nil when the sender gave no way to unsubscribe.
func unsubscribeOf(m *Message) *Unsubscribe {
	if m.IsOutbound || m.ListUnsub == nil {
		return nil
	}
	web, mailto := ParseListUnsubscribe(*m.ListUnsub)
	if web == "" && mailto == "" {
		return nil
	}
	u := &Unsubscribe{UnsubscribedAt: m.UnsubscribedAt}
	if web != "" {
		u.URL = &web
		// RFC 8058 asks for https: a plain-http POST could be read or
		// changed on the way.
		u.OneClick = m.ListUnsubPost && strings.HasPrefix(strings.ToLower(web), "https://")
	}
	if mailto != "" {
		u.Mailto = &mailto
	}
	return u
}

// Unsubscribe leaves the mailing list a received message came from, with
// the one-click request of RFC 8058, and marks every message from that
// sender in the mailbox as unsubscribed. Senders without one-click are
// handled in the dashboard (a tab or a message), not here.
func (s *Service) Unsubscribe(ctx context.Context, allowed []string, id string) (*Message, error) {
	m, err := s.GetMessage(ctx, allowed, id)
	if err != nil {
		return nil, err
	}
	if m.Unsubscribe == nil || !m.Unsubscribe.OneClick {
		return nil, httpx.Invalid("id", "This sender has no one-click unsubscribe")
	}
	if m.Unsubscribe.UnsubscribedAt == nil {
		if err := s.oneClick(ctx, *m.Unsubscribe.URL); err != nil {
			return nil, err
		}
		if _, err := s.DB.Exec(ctx, `UPDATE message SET unsubscribed_at = now()
			WHERE mailbox_id = $1 AND from_address = $2 AND NOT is_outbound AND unsubscribed_at IS NULL`,
			m.MailboxID, m.FromAddress); err != nil {
			return nil, fmt.Errorf("mark unsubscribed: %w", err)
		}
	}
	return s.GetMessage(ctx, allowed, id)
}

// oneClick sends the RFC 8058 POST. Any answer below 400 counts: senders
// reply 200, 202, 204 or a redirect to a "you are unsubscribed" page.
func (s *Service) oneClick(ctx context.Context, target string) error {
	client := s.HTTP
	if client == nil {
		client = safehttp.Client(15*time.Second, false)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(oneClickBody))
	if err != nil {
		return httpx.Upstream("The sender's unsubscribe address is not valid")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		return httpx.Upstream("Could not reach the sender's unsubscribe page")
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	if res.StatusCode >= 400 {
		return httpx.Upstream(fmt.Sprintf("The sender's unsubscribe page answered %d", res.StatusCode))
	}
	return nil
}
