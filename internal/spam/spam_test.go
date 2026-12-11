package spam_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/shahriyardx/mails/internal/spam"
	"github.com/shahriyardx/mails/internal/storage"
)

func TestVerdictSpam(t *testing.T) {
	for action, want := range map[string]bool{
		"no action": false, "greylist": false, "soft reject": false,
		"add header": true, "rewrite subject": true, "reject": true,
	} {
		if got := (spam.Verdict{Action: action}).Spam(); got != want {
			t.Errorf("%q: Spam() = %v, want %v", action, got, want)
		}
	}
	if got := (spam.Verdict{Score: 10.5}).RoundedScore(); got != 11 {
		t.Errorf("RoundedScore = %d", got)
	}
}

// fakeRspamd answers like the real one: /checkv2 on one port, learning
// behind a password on another (one server here, told apart by path).
type fakeRspamd struct {
	mu      sync.Mutex
	learned map[string]string // body -> "spam"/"ham"
	rcpts   []string
}

func (f *fakeRspamd) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	switch r.URL.Path {
	case "/checkv2":
		f.rcpts = r.Header.Values("Rcpt")
		if strings.Contains(string(body), "bitcoin") {
			_, _ = io.WriteString(w, `{"action":"add header","score":10.5,"required_score":15,"symbols":{
				"BAYES_SPAM":{"name":"BAYES_SPAM","score":5.1,"description":"Message probably spam, probability: 97%"},
				"R_DKIM_ALLOW":{"name":"R_DKIM_ALLOW","score":-0.2,"description":"DKIM verification succeed"},
				"MISSING_DATE":{"name":"MISSING_DATE","score":1},
				"FREEMAIL_FROM":{"name":"FREEMAIL_FROM","score":0,"description":"From is a freemail address"},
				"RBL_A":{"name":"RBL_A","score":0.5},"RBL_B":{"name":"RBL_B","score":0.4},
				"RBL_C":{"name":"RBL_C","score":0.3},"RBL_D":{"name":"RBL_D","score":0.25}}}`)
		} else {
			_, _ = io.WriteString(w, `{"action":"no action","score":-0.4,"required_score":15}`)
		}
	case "/learnspam", "/learnham":
		if r.Header.Get("Password") != "pw" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if string(body) == "broken" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"cannot reach redis"}`)
			return
		}
		kind := strings.TrimPrefix(r.URL.Path, "/learn")
		if f.learned[string(body)] == kind {
			w.WriteHeader(http.StatusAlreadyReported) // 208
			return
		}
		f.learned[string(body)] = kind
		_, _ = io.WriteString(w, `{"success":true}`)
	default:
		http.NotFound(w, r)
	}
}

func setup(t *testing.T, password string) (*spam.Client, *fakeRspamd, storage.Store) {
	t.Helper()
	f := &fakeRspamd{learned: map[string]string{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	store := storage.NewMemory()
	ctx := context.Background()
	for key, body := range map[string]string{"raw/spam": "Subject: free bitcoin", "raw/ham": "Subject: lunch?"} {
		if err := store.Put(ctx, key, bytes.NewBufferString(body), "message/rfc822"); err != nil {
			t.Fatal(err)
		}
	}
	return spam.New(srv.URL, srv.URL+"/", password, store), f, store
}

func TestCheckStored(t *testing.T) {
	c, f, _ := setup(t, "pw")
	ctx := context.Background()
	v, err := c.CheckStored(ctx, "raw/spam", []string{"a@x.test", "b@x.test"})
	if err != nil || !v.Spam() || v.Score != 10.5 {
		t.Fatalf("spam: %+v %v", v, err)
	}
	// Only rules that added to the score, strongest first, at most five.
	got := v.Reasons()
	want := []spam.Reason{
		{Name: "BAYES_SPAM", Score: 5.1, Description: "Message probably spam, probability: 97%"},
		{Name: "MISSING_DATE", Score: 1},
		{Name: "RBL_A", Score: 0.5}, {Name: "RBL_B", Score: 0.4}, {Name: "RBL_C", Score: 0.3},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Reasons = %+v", got)
	}
	if strings.Join(f.rcpts, ",") != "a@x.test,b@x.test" {
		t.Errorf("Rcpt headers = %v", f.rcpts)
	}
	if v, err := c.CheckStored(ctx, "raw/ham", nil); err != nil || v.Spam() {
		t.Fatalf("ham: %+v %v", v, err)
	}
	if _, err := c.CheckStored(ctx, "raw/missing", nil); err == nil {
		t.Fatal("missing raw message: no error")
	}
}

func TestLearnStored(t *testing.T) {
	c, f, _ := setup(t, "pw")
	ctx := context.Background()
	// A missing object is skipped, not fatal for the rest.
	if n := c.LearnStored(ctx, []string{"raw/spam", "raw/missing"}, true); n != 1 {
		t.Fatalf("learned %d, want 1", n)
	}
	// Learning the same message the same way again is fine (208).
	if n := c.LearnStored(ctx, []string{"raw/spam"}, true); n != 1 {
		t.Fatalf("relearn: %d", n)
	}
	// Not spam after all.
	if n := c.LearnStored(ctx, []string{"raw/spam"}, false); n != 1 || f.learned["Subject: free bitcoin"] != "ham" {
		t.Fatalf("ham: %d %v", n, f.learned)
	}

	// Rspamd's own reason reaches the log.
	if err := c.Learn(ctx, strings.NewReader("broken"), true); err == nil || !strings.Contains(err.Error(), "cannot reach redis") {
		t.Fatalf("404 reason: %v", err)
	}

	wrong, _, _ := setup(t, "nope")
	if err := wrong.Learn(ctx, strings.NewReader("x"), true); err == nil || !strings.Contains(err.Error(), "RSPAMD_PASSWORD") {
		t.Fatalf("wrong password: %v", err)
	}
}
