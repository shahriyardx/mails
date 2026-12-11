-- Unsubscribe: the sender's List-Unsubscribe header (RFC 2369) and whether
-- it offers one-click (List-Unsubscribe-Post, RFC 8058), read from the raw
-- message at arrival; unsubscribed_at marks the sender's mail once the owner
-- has unsubscribed.
-- Spam reasons: the Rspamd rules that scored the message, strongest first,
-- so the owner can see why it went to Spam.

-- +goose Up
ALTER TABLE message
  ADD COLUMN list_unsubscribe text,
  ADD COLUMN list_unsubscribe_post boolean NOT NULL DEFAULT false,
  ADD COLUMN unsubscribed_at timestamptz,
  ADD COLUMN spam_reasons jsonb;

-- +goose Down
ALTER TABLE message
  DROP COLUMN list_unsubscribe,
  DROP COLUMN list_unsubscribe_post,
  DROP COLUMN unsubscribed_at,
  DROP COLUMN spam_reasons;
