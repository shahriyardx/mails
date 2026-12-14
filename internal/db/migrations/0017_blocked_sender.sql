-- Blocked senders: Report spam adds the sender of each received message;
-- new mail from them goes to Spam whatever the filters say. Not spam (a
-- move out of Spam) or Settings -> Blocked senders takes them off.

-- +goose Up
CREATE TABLE blocked_sender (
  address    text PRIMARY KEY,
  created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE blocked_sender;
