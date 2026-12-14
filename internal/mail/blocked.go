package mail

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shahriyardx/mails/internal/db"
	"github.com/shahriyardx/mails/internal/httpx"
)

// BlockedSender is an address whose new mail always goes to Spam.
type BlockedSender struct {
	Address   string    `json:"address" db:"address"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

// blockSenders follows a person's move, before it happens. Report spam
// blocks the senders of the received messages in the threads; moving out of
// Spam to the Inbox or Archive (Not spam) unblocks the senders of the
// messages leaving Spam. The owner's own mailboxes are never blocked: mail
// to yourself would vanish into Spam.
func blockSenders(ctx context.Context, tx pgx.Tx, threadIDs []string, folder string) error {
	switch folder {
	case "spam":
		_, err := tx.Exec(ctx, `INSERT INTO blocked_sender (address)
			SELECT DISTINCT lower(m.from_address) FROM message m
			WHERE m.thread_id = ANY($1) AND NOT m.is_outbound AND m.folder <> 'drafts' AND m.from_address <> ''
				AND NOT EXISTS (SELECT 1 FROM mailbox mb WHERE mb.address = lower(m.from_address))
			ON CONFLICT DO NOTHING`, threadIDs)
		if err != nil {
			return fmt.Errorf("block senders: %w", err)
		}
	case "inbox", "archive":
		_, err := tx.Exec(ctx, `DELETE FROM blocked_sender WHERE address IN (
			SELECT lower(from_address) FROM message
			WHERE thread_id = ANY($1) AND NOT is_outbound AND folder = 'spam')`, threadIDs)
		if err != nil {
			return fmt.Errorf("unblock senders: %w", err)
		}
	}
	return nil
}

// IsBlocked reports whether new mail from address goes straight to Spam.
func IsBlocked(ctx context.Context, q db.Querier, address string) (bool, error) {
	var blocked bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM blocked_sender WHERE address = $1)`,
		strings.ToLower(strings.TrimSpace(address))).Scan(&blocked)
	if err != nil {
		return false, fmt.Errorf("blocked sender: %w", err)
	}
	return blocked, nil
}

// ListBlocked returns every blocked sender, newest first.
func (s *Service) ListBlocked(ctx context.Context) ([]BlockedSender, error) {
	rows, _ := s.DB.Query(ctx, `SELECT address, created_at FROM blocked_sender ORDER BY created_at DESC, address`)
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[BlockedSender])
	if err != nil {
		return nil, fmt.Errorf("list blocked senders: %w", err)
	}
	return list, nil
}

// Unblock lets a sender's new mail reach the Inbox again. Mail already in
// Spam stays there.
func (s *Service) Unblock(ctx context.Context, address string) error {
	tag, err := s.DB.Exec(ctx, `DELETE FROM blocked_sender WHERE address = $1`, strings.ToLower(strings.TrimSpace(address)))
	if err != nil {
		return fmt.Errorf("unblock sender: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("That sender is not blocked")
	}
	return nil
}
