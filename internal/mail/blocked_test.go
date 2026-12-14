package mail_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shahriyardx/mails/internal/mail"
)

// folderOf is where the newest message from a sender is.
func (e *env) folderOf(t *testing.T, from string) string {
	t.Helper()
	var folder string
	if err := e.pool.QueryRow(context.Background(), `SELECT folder::text FROM message
		WHERE from_address = $1 ORDER BY received_at DESC, created_at DESC LIMIT 1`, from).Scan(&folder); err != nil {
		t.Fatal(err)
	}
	return folder
}

func blocked(t *testing.T, e *env) []string {
	t.Helper()
	list, err := e.s.ListBlocked(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, b := range list {
		out = append(out, b.Address)
	}
	return out
}

func TestReportSpamBlocksSender(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	spam := ptr("spam")

	thr := e.receive(t, "one@a.test", "pest@x.test", "buy now")
	e.receive(t, "one@a.test", "friend@x.test", "lunch")
	if _, err := e.s.ChangeThreads(ctx, nil, []string{thr}, mail.ThreadChange{Folder: spam}); err != nil {
		t.Fatal(err)
	}
	if got := blocked(t, e); len(got) != 1 || got[0] != "pest@x.test" {
		t.Fatalf("blocked = %v", got)
	}

	// New mail from them goes to Spam, even past a filter that says Inbox,
	// and whatever case the address arrives in.
	if _, err := e.pool.Exec(ctx, `INSERT INTO filter_rule (id, name, match_from, action_folder)
		VALUES ('flt_in', 'keep', 'x.test', 'inbox')`); err != nil {
		t.Fatal(err)
	}
	e.receive(t, "one@a.test", "Pest@X.test", "buy again")
	if f := e.folderOf(t, "pest@x.test"); f != "spam" {
		t.Errorf("blocked sender's new mail in %s", f)
	}
	e.receive(t, "one@a.test", "friend@x.test", "dinner")
	if f := e.folderOf(t, "friend@x.test"); f != "inbox" {
		t.Errorf("other sender's mail in %s", f)
	}

	// Not spam: moving their mail out of Spam unblocks them.
	again := e.receive(t, "one@a.test", "pest@x.test", "sorry, real this time")
	if _, err := e.s.ChangeThreads(ctx, nil, []string{again}, mail.ThreadChange{Folder: ptr("inbox")}); err != nil {
		t.Fatal(err)
	}
	if got := blocked(t, e); len(got) != 0 {
		t.Fatalf("still blocked after Not spam: %v", got)
	}
	e.receive(t, "one@a.test", "pest@x.test", "hello")
	if f := e.folderOf(t, "pest@x.test"); f != "inbox" {
		t.Errorf("unblocked sender's mail in %s", f)
	}

	// Archive or Trash from the Inbox says nothing about the sender.
	other := e.receive(t, "one@a.test", "news@x.test", "weekly")
	for _, f := range []string{"archive", "trash"} {
		if _, err := e.s.ChangeThreads(ctx, nil, []string{other}, mail.ThreadChange{Folder: ptr(f)}); err != nil {
			t.Fatal(err)
		}
	}
	if got := blocked(t, e); len(got) != 0 {
		t.Fatalf("blocked by archive/trash: %v", got)
	}
}

func TestOwnMailboxIsNeverBlocked(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	// Mail one of your mailboxes sent to another, reported by mistake.
	thr := e.receive(t, "one@a.test", "two@a.test", "note to self")
	if _, err := e.s.ChangeThreads(ctx, nil, []string{thr}, mail.ThreadChange{Folder: ptr("spam")}); err != nil {
		t.Fatal(err)
	}
	if got := blocked(t, e); len(got) != 0 {
		t.Fatalf("own mailbox blocked: %v", got)
	}
}

func TestUnblockRoute(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	thr := e.receive(t, "one@a.test", "pest@x.test", "buy now")
	if _, err := e.s.ChangeThreads(ctx, nil, []string{thr}, mail.ThreadChange{Folder: ptr("spam")}); err != nil {
		t.Fatal(err)
	}
	h := mail.Routes(e.s)
	do := func(method, path string) int {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		return w.Code
	}
	if c := do("GET", "/blocked-senders"); c != http.StatusOK {
		t.Fatalf("list: %d", c)
	}
	// The dashboard sends the @ encoded.
	if c := do("DELETE", "/blocked-senders/pest%40x.test"); c != http.StatusNoContent {
		t.Fatalf("unblock: %d", c)
	}
	if c := do("DELETE", "/blocked-senders/pest%40x.test"); c != http.StatusNotFound {
		t.Fatalf("unblock again: %d", c)
	}
	if got := blocked(t, e); len(got) != 0 {
		t.Fatalf("blocked = %v", got)
	}
}

func TestRestrictedCallerCannotChangeBlockList(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	// A key limited to mbx_1 reports spam there: the block list is shared by
	// every mailbox, so it stays as it was.
	thr := e.receive(t, "one@a.test", "pest@x.test", "buy now")
	if _, err := e.s.ChangeThreads(ctx, []string{"mbx_1"}, []string{thr}, mail.ThreadChange{Folder: ptr("spam")}); err != nil {
		t.Fatal(err)
	}
	if got := blocked(t, e); len(got) != 0 {
		t.Fatalf("restricted caller blocked: %v", got)
	}
	e.receive(t, "two@a.test", "pest@x.test", "buy now too")
	if f := e.folderOf(t, "pest@x.test"); f != "inbox" {
		t.Errorf("other mailbox's mail in %s", f)
	}

	// Nor can it unblock what the owner blocked.
	if _, err := e.s.ChangeThreads(ctx, nil, []string{thr}, mail.ThreadChange{Folder: ptr("spam")}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.ChangeThreads(ctx, []string{"mbx_1"}, []string{thr}, mail.ThreadChange{Folder: ptr("inbox")}); err != nil {
		t.Fatal(err)
	}
	if got := blocked(t, e); len(got) != 1 {
		t.Fatalf("restricted caller unblocked: %v", got)
	}
}
