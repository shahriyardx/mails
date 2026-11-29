package spam

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shahriyardx/mails/internal/db"
)

// Trained counts what Train taught.
type Trained struct {
	Spam, Ham int
}

// Train teaches Rspamd from mail already filed: received messages in Spam
// as spam, received messages in Inbox and Archive as not spam. Up to limit
// of each, newest first, received before cutoff. Safe to repeat: Rspamd
// skips messages it has learned before.
func (c *Client) Train(ctx context.Context, q db.Querier, limit int, cutoff time.Time) (Trained, error) {
	spamKeys, err := rawKeys(ctx, q, "folder = 'spam'", limit, cutoff)
	if err != nil {
		return Trained{}, err
	}
	hamKeys, err := rawKeys(ctx, q, "folder IN ('inbox', 'archive')", limit, cutoff)
	if err != nil {
		return Trained{}, err
	}
	return Trained{Spam: c.LearnStored(ctx, spamKeys, true), Ham: c.LearnStored(ctx, hamKeys, false)}, nil
}

func rawKeys(ctx context.Context, q db.Querier, cond string, limit int, cutoff time.Time) ([]string, error) {
	rows, _ := q.Query(ctx, `SELECT raw_key FROM message
		WHERE NOT is_outbound AND raw_key IS NOT NULL AND received_at < $2 AND `+cond+`
		ORDER BY received_at DESC LIMIT $1`, limit, cutoff)
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("load raw keys: %w", err)
	}
	return keys, nil
}
