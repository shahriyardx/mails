# Spam filtering

Mails can ask [Rspamd](https://rspamd.com) about every message it receives.
Rspamd is a free, widely used spam filter. It runs next to Mails in its own
container and gives each message a score. Mail it calls spam goes straight to
**Spam**.

It is off until you set it up. Without it, only mail that fails DMARC goes to
Spam.

## What it checks

- **Content and structure.** Hundreds of rules: phishing wording, hidden
  text, broken headers, HTML-only mail, dates in the future.
- **Links.** The domains in a message against public blocklists.
- **Signatures.** DKIM and DMARC.
- **What you taught it.** A Bayes filter that learns from your own mail (see
  below).

## Turning it on

There are two ways, depending on how you run Mails. Both use the same
Rspamd image, `ghcr.io/shahriyardx/mails:rspamd-<version>` (the `rspamd`
tags of the Mails package), with the settings built in.

### On a platform that runs images

For a panel such as Serve, Coolify or Dokploy, where you deploy images and
set environment variables:

1. Deploy **Redis**: the image `redis:8.2-alpine`, or a Redis your platform
   provides. It stores what the filter learns. A few MB.
2. Deploy **Rspamd**: the image `ghcr.io/shahriyardx/mails:rspamd-<version>`,
   with the same version as Mails (for example `mails:rspamd-0.3.6` next to
   `mails:0.3.6`). Set its port to **11333**: the image also lists 11332,
   which is turned off, and a health check there fails. Do not give it a
   domain. Set:

   | Variable | Value |
   | --- | --- |
   | `RSPAMD_PASSWORD` | A long random value: `openssl rand -hex 24` |
   | `RSPAMD_REDIS` | Redis as `host:port` (`redis:6379`) or a URL (`redis://default:password@redis:6379`) |
   | `RSPAMD_REDIS_PASSWORD` | Only if that Redis has a password |

3. On **Mails**, set these and redeploy it (`rspamd` is the name your
   platform gives the Rspamd service on its private network):

   ```
   RSPAMD_URL="http://rspamd:11333"
   RSPAMD_CONTROLLER_URL="http://rspamd:11334"
   RSPAMD_PASSWORD="…the same value…"
   ```

4. Teach it your mail so far: run `mails spam-train` once in the Mails
   container (see step 4 below).

### With docker compose

1. Pick a password and put it in `.env`:

   ```sh
   openssl rand -hex 24
   ```

   ```
   RSPAMD_URL="http://rspamd:11333"
   RSPAMD_CONTROLLER_URL="http://rspamd:11334"
   RSPAMD_PASSWORD="…the value above…"
   ```

   For `go run` on your machine, use `http://localhost:11333` and
   `http://localhost:11334` instead.

2. Start Rspamd and its Redis with the `spam` profile:

   ```sh
   docker compose --profile app --profile spam up -d
   ```

3. Restart Mails. New mail is scored from then on.

4. Optional, recommended: teach it the mail you already have.

   ```sh
   mails spam-train
   # or, with Docker:
   docker compose --profile app run --rm --no-deps mails spam-train
   ```

   This learns your Spam folder as spam, and Inbox and Archive as not spam,
   up to 300 of each (`--limit=N` to change). Running it again is safe.

The settings are in `deploy/rspamd/local.d`, built into the image. Rspamd uses
about 300 MB of memory, Redis a few MB. In compose, Redis is capped at
64 MB.

## Teaching it

The learning part needs at least 30 spam and 30 good messages before it
starts to count. Until then the other rules still work.

| You do | What happens |
| --- | --- |
| **Report spam** (move to Spam) | Rspamd learns they are spam. The sender is blocked |
| Move out of Spam to Inbox or Archive | Rspamd learns they are not spam. The sender is unblocked |
| Delete, archive from the Inbox, anything else | Nothing |

Filters that move mail to Spam teach nothing. They are your rule, not a
judgement about the content.

## Keep teaching it every day

`spam-train` only adds what it has not learned yet, so it can run on a
schedule. Run it once a day with `--older-than=72h`:

```sh
mails spam-train --older-than=72h
```

The three days give you time to report spam still in the Inbox, or rescue
good mail from Spam, before it is learned the wrong way round.

On a platform with scheduled tasks, add a daily task on the Mails service
with the command `/mails spam-train --older-than=72h`. With compose, a host
cron line works:

```
0 4 * * * docker compose --profile app run --rm --no-deps mails spam-train --older-than=72h
```

## Blocked senders

**Report spam** also blocks the sender. Their new mail goes straight to
Spam, whatever Rspamd or your filters say. It works without Rspamd too.

- **Not spam** unblocks them: move one of their messages out of Spam to
  the Inbox or Archive. **Undo** on the Report spam notice does the same.
- **Settings → Blocked senders** lists everyone blocked, with an Unblock
  button for each.
- Only the exact address is blocked, not the whole domain.
- Your own mailboxes are never blocked, so mail to yourself always arrives.
- A move to Spam through the API (`PATCH /api/v1/threads`) blocks the same
  way, but only with a key that reaches every mailbox. The block list
  covers all mailboxes, so a key limited to some of them cannot change it.

## Why a message is in Spam

Open a message in **Spam**. A box above it shows Rspamd's score and the
rules that pushed it up most, for example *Message probably spam* (the
Bayes filter) or a blocklist hit, each with its points. Rules that lowered
the score are left out.

There is no box when Rspamd did not file it there: mail that failed DMARC
(see the sender check line under it), a filter of yours, or a message you
moved yourself. The score also shows in the message details (the arrow
next to the sender's address).

## When Rspamd is down

Mail still arrives. It goes to the Inbox unscored, and the server log says
`spam check failed`. Nothing is refused or lost.

## Good to know

- **Where it decides.** Rspamd's own actions decide: `add header`,
  `rewrite subject` and `reject` mean Spam; `greylist` and `no action` mean
  Inbox. The rounded score is kept on each message (`spam_score`), with the
  five rules that added most (`spam_reasons`).
- **Blocklists and DNS.** Blocklists such as Spamhaus refuse lookups relayed
  by big public DNS resolvers. The image runs its own small resolver
  (Unbound, about 5 MB) and asks the root servers directly, so they answer.
  Spamhaus is free for low-volume, non-commercial use.
- **Privacy.** Your mail goes only to the Rspamd container on your own
  server. Rspamd does not send it anywhere.
