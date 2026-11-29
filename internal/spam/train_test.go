package spam_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/shahriyardx/mails/internal/db/dbtest"
)

// Train picks received mail by folder, and only mail older than the cutoff.
func TestTrainRespectsFoldersAndCutoff(t *testing.T) {
	c, f, store := setup(t, "pw")
	pool := dbtest.New(t)
	ctx := context.Background()
	now := time.Now()
	_, err := pool.Exec(ctx, `
		INSERT INTO domain (id, name, region, status, sending_enabled) VALUES ('dom_a', 'a.test', 'us-east-1', 'verified', true);
		INSERT INTO mailbox (id, address, domain, domain_id, display_name) VALUES ('mbx_1', 'one@a.test', 'a.test', 'dom_a', 'One');
		INSERT INTO thread (id, mailbox_id, subject, last_message_at) VALUES ('thr_1', 'mbx_1', 's', now());`)
	if err != nil {
		t.Fatal(err)
	}
	add := func(id, folder string, age time.Duration, outbound bool) {
		key := "raw/" + id
		if err := store.Put(ctx, key, bytes.NewBufferString("Subject: "+id), "message/rfc822"); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO message (id, thread_id, mailbox_id, from_address, subject, folder, is_outbound, raw_key, received_at)
			VALUES ($1, 'thr_1', 'mbx_1', 'x@y.test', $1, $2::folder, $3, $4, $5)`, id, folder, outbound, key, now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	add("old_spam", "spam", 96*time.Hour, false)
	add("new_spam", "spam", time.Hour, false)
	add("old_inbox", "inbox", 96*time.Hour, false)
	add("old_archive", "archive", 96*time.Hour, false)
	add("old_trash", "trash", 96*time.Hour, false)
	add("old_sent", "sent", 96*time.Hour, true)

	got, err := c.Train(ctx, pool, 100, now.Add(-72*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if got.Spam != 1 || got.Ham != 2 {
		t.Fatalf("trained %+v, want 1 spam and 2 ham", got)
	}
	want := map[string]string{"Subject: old_spam": "spam", "Subject: old_inbox": "ham", "Subject: old_archive": "ham"}
	for body, kind := range want {
		if f.learned[body] != kind {
			t.Errorf("%s learned as %q, want %q", body, f.learned[body], kind)
		}
	}
	if len(f.learned) != len(want) {
		t.Errorf("learned %v", f.learned)
	}
}
