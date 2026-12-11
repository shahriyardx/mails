package mail_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/shahriyardx/mails/internal/addr"
	"github.com/shahriyardx/mails/internal/inbound"
	"github.com/shahriyardx/mails/internal/mail"
)

func TestParseListUnsubscribe(t *testing.T) {
	cases := []struct {
		header, web, mailto string
	}{
		{"<https://x.test/u?id=1>", "https://x.test/u?id=1", ""},
		{"<mailto:leave@x.test?subject=unsubscribe>, <https://x.test/u>", "https://x.test/u", "mailto:leave@x.test?subject=unsubscribe"},
		// Commas inside a URI do not split it.
		{"<https://x.test/u?a=1,2>,<mailto:l@x.test>", "https://x.test/u?a=1,2", "mailto:l@x.test"},
		// Folded across lines, the first of each kind wins.
		{"<http://x.test/a>,\r\n <https://x.test/b>", "http://x.test/a", ""},
		{"https://x.test/no-brackets", "", ""},
		{"<javascript:alert(1)>, <ftp://x.test/f>", "", ""},
		{"<https:///no-host>, <mailto:>", "", ""},
		{"<https://x.test/open", "", ""},
		{"", "", ""},
	}
	for _, tc := range cases {
		web, mailto := mail.ParseListUnsubscribe(tc.header)
		if web != tc.web || mailto != tc.mailto {
			t.Errorf("%q: got (%q, %q), want (%q, %q)", tc.header, web, mailto, tc.web, tc.mailto)
		}
	}
}

// receiveRaw stores a raw message (headers only matter here) and ingests it
// the way the worker hands it over, returning the message id.
func (e *env) receiveRaw(t *testing.T, key, from string, headers string) string {
	t.Helper()
	ctx := context.Background()
	raw := headers + "From: " + from + "\r\nSubject: news\r\n\r\nbody\r\n"
	if err := e.store.Put(ctx, key, bytes.NewBufferString(raw), "message/rfc822"); err != nil {
		t.Fatal(err)
	}
	e.n++
	res, err := e.in.Ingest(ctx, &inbound.Payload{
		To: "one@a.test", From: addr.Address{Address: from}, ToAddresses: []addr.Address{{Address: "one@a.test"}},
		Subject: "news " + key, Text: ptr("body"), RawKey: &key,
	}, nil)
	if err != nil || len(res.Stored) != 1 {
		t.Fatalf("receive: %+v %v", res, err)
	}
	return res.Stored[0]
}

func TestUnsubscribe(t *testing.T) {
	e := setup(t)
	e.in.Store = e.store
	ctx := context.Background()

	var mu sync.Mutex
	var posts []string
	status := http.StatusOK
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		posts = append(posts, r.Method+" "+r.URL.Path+" "+r.Header.Get("Content-Type")+" "+string(body))
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	e.s.HTTP = srv.Client()

	oneClick := e.receiveRaw(t, "raw/1", "news@list.test",
		"List-Unsubscribe: <mailto:leave@list.test>,\r\n <"+srv.URL+"/u?id=7>\r\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n")
	older := e.receiveRaw(t, "raw/2", "news@list.test", "List-Unsubscribe: <"+srv.URL+"/u?id=6>\r\n")
	linkOnly := e.receiveRaw(t, "raw/3", "promo@shop.test", "List-Unsubscribe: <http://shop.test/leave>\r\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n")
	mailtoOnly := e.receiveRaw(t, "raw/4", "club@x.test", "List-Unsubscribe: <mailto:leave@x.test?subject=stop>\r\n")
	none := e.receiveRaw(t, "raw/5", "friend@x.test", "")

	m, err := e.s.GetMessage(ctx, nil, oneClick)
	if err != nil {
		t.Fatal(err)
	}
	if u := m.Unsubscribe; u == nil || !u.OneClick || *u.URL != srv.URL+"/u?id=7" || *u.Mailto != "mailto:leave@list.test" || u.UnsubscribedAt != nil {
		t.Fatalf("one-click: %+v", u)
	}
	// Plain http never gets one-click: RFC 8058 asks for https.
	if m, _ := e.s.GetMessage(ctx, nil, linkOnly); m.Unsubscribe == nil || m.Unsubscribe.OneClick || *m.Unsubscribe.URL != "http://shop.test/leave" {
		t.Fatalf("link only: %+v", m.Unsubscribe)
	}
	if m, _ := e.s.GetMessage(ctx, nil, mailtoOnly); m.Unsubscribe == nil || m.Unsubscribe.URL != nil || *m.Unsubscribe.Mailto != "mailto:leave@x.test?subject=stop" {
		t.Fatalf("mailto only: %+v", m.Unsubscribe)
	}
	if m, _ := e.s.GetMessage(ctx, nil, none); m.Unsubscribe != nil {
		t.Fatalf("no header: %+v", m.Unsubscribe)
	}

	// Without one-click there is nothing for the server to do.
	for _, id := range []string{linkOnly, mailtoOnly, none} {
		if _, err := e.s.Unsubscribe(ctx, nil, id); code(err) != 422 {
			t.Errorf("%s: err = %v, want 422", id, err)
		}
	}

	// The sender refusing is reported, and nothing is marked.
	status = http.StatusInternalServerError
	if _, err := e.s.Unsubscribe(ctx, nil, oneClick); code(err) != 424 {
		t.Fatalf("sender error: %v", err)
	}
	status = http.StatusAccepted
	m, err = e.s.Unsubscribe(ctx, nil, oneClick)
	if err != nil || m.Unsubscribe.UnsubscribedAt == nil {
		t.Fatalf("unsubscribe: %+v %v", m, err)
	}
	if want := "POST /u application/x-www-form-urlencoded List-Unsubscribe=One-Click"; len(posts) != 2 || posts[1] != want {
		t.Fatalf("requests = %q", posts)
	}
	// Every message from that sender shows it; others do not.
	if m, _ := e.s.GetMessage(ctx, nil, older); m.Unsubscribe.UnsubscribedAt == nil {
		t.Error("older message from the same sender not marked")
	}
	if m, _ := e.s.GetMessage(ctx, nil, linkOnly); m.Unsubscribe.UnsubscribedAt != nil {
		t.Error("another sender marked")
	}
	// Again: no second request.
	if _, err := e.s.Unsubscribe(ctx, nil, oneClick); err != nil || len(posts) != 2 {
		t.Fatalf("repeat: %v, %d requests", err, len(posts))
	}
}

func TestUnsubscribeRefusesPrivateAddresses(t *testing.T) {
	e := setup(t)
	e.in.Store = e.store
	// The default client is safehttp's: a sender cannot point Mails at the
	// owner's own network.
	id := e.receiveRaw(t, "raw/1", "news@list.test",
		"List-Unsubscribe: <https://127.0.0.1:1/u>\r\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n")
	_, err := e.s.Unsubscribe(context.Background(), nil, id)
	if code(err) != 424 || !strings.Contains(err.Error(), "reach") {
		t.Fatalf("err = %v", err)
	}
}
