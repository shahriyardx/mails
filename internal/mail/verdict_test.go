package mail_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/shahriyardx/mails/internal/mail"
)

// Report spam / Not spam teach the spam filter; other moves say nothing.
func TestMovesTellTheSpamFilter(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	th := e.receive(t, "one@a.test", "ads@spam.test", "Win a prize")
	e.sent(t, th) // our own reply: never learned from
	if _, err := e.pool.Exec(ctx, `UPDATE message SET raw_key = 'raw/' || id WHERE thread_id = $1 AND NOT is_outbound`, th); err != nil {
		t.Fatal(err)
	}

	var calls []string
	e.s.OnVerdict = func(_ context.Context, keys []string, spam bool) {
		calls = append(calls, fmt.Sprintf("%v:%d", spam, len(keys)))
	}
	steps := []struct {
		to   string
		want []string
	}{
		{"spam", []string{"true:1"}},   // Report spam
		{"spam", nil},                  // already there: nothing new
		{"inbox", []string{"false:1"}}, // Not spam
		{"archive", nil},               // inbox to archive: no verdict
		{"trash", nil},                 // deleting is not a verdict
		{"spam", []string{"true:1"}},   // from trash to spam
		{"trash", nil},                 // spam to trash: still no verdict
	}
	for i, step := range steps {
		calls = nil
		if _, err := e.s.ChangeThreads(ctx, nil, []string{th}, mail.ThreadChange{Folder: ptr(step.to)}); err != nil {
			t.Fatalf("step %d (%s): %v", i, step.to, err)
		}
		if fmt.Sprint(calls) != fmt.Sprint(step.want) {
			t.Errorf("step %d to %s: verdicts %v, want %v", i, step.to, calls, step.want)
		}
	}
}
