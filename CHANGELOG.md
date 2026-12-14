# Changelog

All notable changes are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- **Report spam blocks the sender.** Their new mail goes straight to Spam,
  past Rspamd and filters. Not spam (or Undo) unblocks them, and
  **Settings → Blocked senders** lists them with an Unblock button. New
  `GET /api/app/blocked-senders` and `DELETE /api/app/blocked-senders/{address}`.

### Fixed

- Settings: opening a page whose name starts like another's (Blocked
  senders, Blocked addresses) no longer highlights both in the sidebar.

## [0.3.13] - 2026-12-13

Upgrading: deploy `mails:0.3.13`. Nothing to configure.

### Fixed

- A conversation with one message in Spam and a reply in the Inbox had no
  **Report spam** or **Move to inbox** in its More menu. A move is now left
  out only when every message is already in that folder.

## [0.3.12] - 2026-12-12

Upgrading: deploy `mails:0.3.12`. Nothing to configure; the database
update runs at start.

### Added

- **Unsubscribe** next to the sender of a mailing-list message. Lists with
  one-click unsubscribe (RFC 8058) are left after a confirm; others open
  their page or a message to their address. Read from the
  `List-Unsubscribe` header when mail arrives, so older mail has no button.
  New `POST /api/app/messages/{id}/unsubscribe`; messages carry
  `unsubscribe` in both APIs.
- **Why this is in Spam**: a message Rspamd filed in Spam shows its score
  and the rules that added most. Messages carry `spam_reasons`; the score
  is also in the message details.

### Changed

- Dependency updates: Go modules, dashboard, extension and worker packages,
  and the CI pnpm action.

## [0.3.11] - 2026-12-04

Upgrading: deploy `mails:0.3.11`. Nothing to configure.

### Changed

- The conversation column grows with the screen: 660px on a laptop, 800px
  from 1536px wide, 1000px from 1920px.

## [0.3.10] - 2026-12-04

Upgrading: deploy `mails:0.3.10`, then install the new extension zip.
Nothing to configure.

### Changed

- The sidebar shows each domain with its own site icon and addresses as
  `@billing`, `@contact`; All mailboxes has an icon. New
  `GET /api/app/avatar?domain=` serves domain icons.
- Mailbox colour squares are gone everywhere (list, sidebar, conversation,
  send log, settings, extension), with the colour picker that set them. The
  colour field stays in the API.
- The conversation toolbar has Delete (Delete forever in Trash) and no
  Archive icon; Archive is in the More menu.
- The Labels heading is sentence case; "Back to mail" keeps its background;
  Mark all read is easier to hit.

### Fixed

- Keyboard focus rings showed on almost nothing: Tailwind 4's `outline-none`
  cancelled them. They draw again on every control.

## [0.3.9] - 2026-11-30

Upgrading: deploy `mails:0.3.9`, then install the new browser extension zip
from this release. To publish DNS from the dashboard, the Cloudflare token
needs DNS -> Edit (the receiving setup already asks for it).

### Added

- **Create it in Cloudflare** opens the Create Token page with all seven of
  Mails' permissions ticked, Email Routing included (all accounts and zones,
  named "Mails").
- **Publish to Cloudflare** on a domain: writes its DKIM, return-path and
  SPF records (and DMARC if there is none) into its Cloudflare zone with the
  connected token, then re-checks it. An existing SPF keeps its own parts
  and `all`; an existing DMARC policy is never changed.
- The browser extension shows sender pictures (Gravatar, brand logos, site
  icons), as the dashboard does. New `GET /api/v1/avatar?address=` (scope
  `mail:read`) serves them to API keys.

## [0.3.8] - 2026-11-30

Upgrading: redeploy the spam filter (`mails:rspamd` or `mails:rspamd-0.3.8`).
Mails itself has no changes.

### Added

- The spam filter image runs its own small DNS resolver (Unbound, about
  5 MB), so DNS blocklists such as Spamhaus and DNSWL answer. Behind a big
  public resolver they refused every lookup and Rspamd switched them off.

### Changed

- The spam filter no longer loads the fasttext language model, saving about
  60 MB; Rspamd's trigram language detection takes over.

### Fixed

- Memory figures in the docs: Rspamd uses about 300 MB once running, not
  90 MB (the earlier figure was measured before it finished starting).

## [0.3.7] - 2026-11-30

Upgrading: deploy `mails:0.3.7` and redeploy the spam filter (`mails:rspamd`).
For daily training, add a scheduled task on Mails running
`/mails spam-train --older-than=72h`.

### Added

- `mails spam-train --older-than=72h`: skips recent mail, for a daily
  scheduled run that keeps teaching the spam filter (Docs → Spam filtering).

### Changed

- The Mails image is based on distroless `static-debian12:debug-nonroot`
  instead of `nonroot`: the same base plus busybox (about 1 MB), so platform
  consoles and scheduled tasks that run commands through `sh -c` work.
- The spam filter image is now a tag of the Mails package:
  `ghcr.io/shahriyardx/mails:rspamd-<version>` (and `mails:rspamd`), instead
  of the separate `mails-rspamd` package. Same image.
- The spam filter image takes `RSPAMD_REDIS` as a `redis://` URL too, waits
  for Redis to resolve before it starts (Rspamd reads the address once, and
  a bad one broke learning until a restart), and stops with a clear message
  if it never does. Mails logs Rspamd's own reason when learning fails.

## [0.3.6] - 2026-11-30

Upgrading: nothing to do for Mails itself. To run the spam filter on a
platform that deploys images, follow **Docs → Spam filtering → On a platform
that runs images**.

### Added

- The release now also publishes `ghcr.io/shahriyardx/mails-rspamd`: Rspamd
  with Mails' settings built in, set up by env vars only (`RSPAMD_PASSWORD`,
  `RSPAMD_REDIS`, `RSPAMD_REDIS_PASSWORD`). For platforms that run images
  and cannot mount a settings folder. Compose uses it too.

## [0.3.5] - 2026-11-30

Upgrading: nothing changes until you set `RSPAMD_URL`. To turn spam
filtering on, follow **Docs → Spam filtering** (password, the `spam`
compose profile, then `mails spam-train`).

### Added

- Spam filtering with Rspamd (opt-in). Every received message is scored;
  what Rspamd calls spam goes to Spam. **Report spam** and moving mail out of
  Spam teach its Bayes filter, and `mails spam-train` teaches it from the
  mail you already have. Compose services behind the `spam` profile (about
  90 MB with Redis), settings `RSPAMD_URL`, `RSPAMD_CONTROLLER_URL`,
  `RSPAMD_PASSWORD`. If Rspamd is down, mail still arrives in the Inbox.

## [0.3.4] - 2026-11-29

Upgrading: install the new extension zip from this release. Click **Reload**
in Mails when it offers the new version.

### Changed

- New browser extension popup: the folder as a title with the mailbox picker
  under it, an always-visible search box (`/` jumps to it), tabs that fit
  (Archive, Spam and Trash are in a menu), square avatars, a bar on unread
  mail, and a footer with the unread count and a **Write** button.
- Avatar colours never come out muddy olive, in the app and the extension.

### Added

- `?compose=1` on a mail page opens a new message. The extension's
  **Write** button uses it.

## [0.3.3] - 2026-11-27

Upgrading: nothing to do. Click **Reload** when Mails offers the new version.

### Fixed

- On screens narrower than 1280px, an open conversation takes the full width
  next to the sidebar instead of a narrow third column. The back arrow returns
  to the list.
- The toolbar above a conversation stays on one row on phones and narrow
  windows. Long mailbox names are shortened; labels show on their own row.

## [0.3.2] - 2026-11-27

Upgrading: no migrations. To fix a domain whose DKIM record was deleted, set
`SES_DKIM_SELECTOR` if you want a selector other than `mail`, deploy, then
click **Generate new DKIM key** on the domain and publish its TXT record at once.

### Added

- **Generate new DKIM key** on an imported domain whose key was set up
  elsewhere. Use it when that DKIM record was lost or deleted.

## [0.3.1] - 2026-11-22

Upgrading: no config or migrations. Your `VAPID_SUBJECT` can stay as it is.
After the deploy, press **Send a test** in Settings → Notifications.

### Fixed

- Web push to iPhone, iPad and Safari on Mac: a `VAPID_SUBJECT` that starts
  with `mailto:` was sent as `mailto:mailto:…`, and Apple rejected every
  notice. Failed sends are now logged with the push service and status.
- The iPhone notice says any browser can add Mails to the Home Screen, not
  only Safari.

## [0.3.0] - 2026-11-22

Upgrading: after the deploy, open Mails once and click **Reload** when it
offers the new version. Nothing else to do; no migrations.

### Added

- Install Mails as an app (PWA) on desktop and phone, with the folded-diamond
  icon. The app opens with no connection.
- Offline reading: lists and conversations you opened, plus the newest 50
  Inbox conversations, are saved on the device (IndexedDB). Sender pictures
  and opened attachments are saved too.
- Archive, Trash, Star, Read, Labels and Snooze work offline. They wait on
  the device, also across a reload, and run when the connection is back.
- An "Offline · showing saved mail" note, and a "New version · Reload"
  message instead of silent updates.
- Docs: Guide → Install and offline use.
- iPhone and iPad: Settings → Notifications says to add Mails to the Home
  Screen first, instead of "This browser cannot show push notifications".

### Changed

- Sign-out, or a 401 from the server, deletes the mail saved on the device.
- The server sends `sw.js` and `manifest.webmanifest` with `no-cache`.
- Sending, search and settings fail at once offline with a clear error;
  nothing is sent later without you.

## [0.2.0] - 2026-11-21

Upgrading: migration 0014 runs `CREATE EXTENSION pg_trgm`. Hosted Postgres
allows it for the database owner; if yours does not, enable it once as a
superuser before starting 0.2.0.

### Added

- Keyboard in the mail list: one Tab stop for the whole list; Up/Down
  (or j/k) move between emails and, side by side, open them; Home/End
  jump; Enter opens; x selects, e archives, s stars, u toggles read, and
  Backspace / Delete / # move to Trash. With emails selected, these keys
  act on all of them.
- Keyboard in an open conversation: r reply, a reply all, f forward,
  j / k the next / previous conversation in the list, Escape back to the
  list, e archive, # / Backspace / Delete move to Trash, s star, u mark
  unread and go back. Works with focus in the mail body too.
- After archiving, deleting, moving or reporting spam from an open
  conversation, the next one in the list opens (the one below, else the
  one above). Settings -> Preferences -> "After archiving or deleting"
  switches to going back to the list instead (saved in this browser).
- The browser tab shows the unread Inbox count and the open view, like
  "(3) Inbox · Mails", with a dot on the tab icon while anything is
  unread. Settings and docs pages show their page title.
- Command menu: Ctrl+K (Cmd+K on a Mac) opens a search box to jump to a
  folder, mailbox, domain, label, settings page or the docs, write a
  message, switch the theme, fold the sidebar, or search mail. Arrow keys
  and Enter pick; letters typed in order match ("strd" finds Starred).
- Docs: Guide -> Keyboard shortcuts lists every key.
- Undo send: a message sent from the dashboard waits a few seconds
  (Settings -> Preferences -> Undo send: off, 5, 10, 20 or 30; 10 by
  default) with a "Sending… Undo" note. Undo brings it back as a draft,
  files and all. API sends still go at once. `POST /emails/:id/cancel`
  inside the window turns the message back into a draft.
- Search filters: `from:`, `to:`, `subject:`, `has:attachment`,
  `is:unread` / `is:read` / `is:starred`, `label:`, `in:<folder>`,
  `before:` / `after:` (YYYY-MM-DD), with "quoted values". They work in the
  dashboard search box (shown as removable chips, with a Filters list) and
  in `q` on `/api/v1/threads`, `/messages` and `/emails`. Free text now
  also matches part of the sender or subject on messages. New indexes
  (migration 0014, enables `pg_trgm`) keep each filter on an index.
- Snooze: put a conversation away until later today, tomorrow, next week
  or a date and time (button next to Archive, on a row's hover actions, or
  `b` in the list and in a conversation). It leaves the Inbox and its
  count, shows under the new Snoozed folder, and comes back to the Inbox
  unread when the time comes (with a push notice), or at once when new
  mail arrives in it. `PATCH /threads/:id` takes `snoozed_until`
  (RFC 3339 or null), threads carry it, and `folder=snoozed` lists them.
- Composer: drag files onto it to attach them ("Drop to attach"), or paste
  files and screenshots from the clipboard. Same upload, limits and errors
  as the paperclip.

## [0.1.8] - 2026-11-21

### Changed

- Conversation header: where you are on the left (back, folder, mailbox,
  labels) and the actions as icons on the right, under one line.
- Settings in the sidebar and account menu opens Domains directly.
- Sidebar: folders (Inbox, Starred, Sent, ...) show their icon next to
  the name.
- Sidebar: mailboxes under a domain show just their name ("billing"),
  without a trailing "@"; the full address is in the tooltip.

## [0.1.7] - 2026-11-21

### Fixed

- "One at a time" reading layout: an open conversation shows a Back
  button at every screen width (it was shown only on small screens).

### Changed

- Folded sidebar: the Mailboxes and Labels groups are hidden (a column of
  coloured squares said nothing); they show again when it is opened.

## [0.1.6] - 2026-11-21

### Changed

- Sidebar: each domain's mailboxes fold away with an arrow. A folded
  domain shows its total unread count and stays open while one of its
  mailboxes is open; the choice is kept per browser.
- Mail list: the filter chips are only All and Unread (the sidebar picks
  the mailbox) and work within the mailbox picked there.
- The source-built image uses Node 26; CI uses current GitHub Actions.

## [0.1.5] - 2026-11-21

### Fixed

- The 0.1.4 image could not start ("exec /mails failed: Permission
  denied"): the binary lost its exec bit between release jobs. The image
  now sets it, and the release starts the image before pushing it.

### Changed

- Releases are built and published from a local machine with
  `make release VERSION=x.y.z`; GitHub Actions only runs CI.

## [0.1.4] - 2026-11-21

### Fixed

- Settings -> Inbound: when Cloudflare refuses a routing step, the error
  names the one permission that step needs.

### Changed

- Releases build every binary once and the image copies them in, so
  publishing takes minutes. Build jobs run read-only; only the publish
  jobs hold write tokens.
- `make push-image` and `make publish-sdk` publish the image and the Node
  SDK from a terminal.

## [0.1.3] - 2026-11-21

### Changed

- The release image builds for arm64 by cross-compiling instead of
  emulation, so releases publish in minutes. Same code as 0.1.2.

## [0.1.2] - 2026-11-21

### Fixed

- Errors from Cloudflare and SES (for example a rejected token) now reach
  the dashboard with their message behind a proxy such as Cloudflare,
  instead of showing "Request failed (502)".

## [0.1.1] - 2026-11-21

### Fixed

- Settings -> Inbound accepts Cloudflare tokens made on the Account API
  tokens page (account-owned tokens), not only user tokens.

## [0.1.0] - 2026-11-21

First release of Mails, the Go rewrite.

### Added

- Single Go binary with the React dashboard built in; Postgres for mail, R2
  for attachments.
- Sending through Amazon SES with a database send queue, drafts, replies and
  forwards; receiving through a Cloudflare Email Worker deployed from the
  dashboard.
- Threads, labels, filters, forwarding, search, image trust and push
  notifications.
- Domains with DKIM, MAIL FROM and DNS checks; delivery tracking for
  bounces, complaints and opens.
- Public REST API with scoped keys, idempotency and rate limits; signed
  webhooks with retries; Node SDK; browser extension for Chrome, Firefox and
  Edge.
- Dark and light themes, sender pictures (Gravatar, brand logos, site icons)
  and a sidebar that folds down to icons.
- Release workflow publishing the image to `ghcr.io`, server binaries and
  extension zips.

### Fixed

- Two rounds of bug review before release: mail that could not be received
  (NUL bytes, a trailing backslash in the subject, an empty From), double
  sends (composer, SDK reply retries, client hang-ups, shutdown), lost
  drafts and composer text, drafts trashed mid-send, shared attachments
  deleted with one copy, reply threading outside us-east-1, API key reach on
  subdomains, live updates that stopped after an error, and more. Every fix
  has a test.

[Unreleased]: https://github.com/shahriyardx/mails/compare/v0.3.13...HEAD
[0.3.13]: https://github.com/shahriyardx/mails/compare/v0.3.12...v0.3.13
[0.3.12]: https://github.com/shahriyardx/mails/compare/v0.3.11...v0.3.12
[0.3.11]: https://github.com/shahriyardx/mails/compare/v0.3.10...v0.3.11
[0.3.10]: https://github.com/shahriyardx/mails/compare/v0.3.9...v0.3.10
[0.3.9]: https://github.com/shahriyardx/mails/compare/v0.3.8...v0.3.9
[0.3.8]: https://github.com/shahriyardx/mails/compare/v0.3.7...v0.3.8
[0.3.7]: https://github.com/shahriyardx/mails/compare/v0.3.6...v0.3.7
[0.3.6]: https://github.com/shahriyardx/mails/compare/v0.3.5...v0.3.6
[0.3.5]: https://github.com/shahriyardx/mails/compare/v0.3.4...v0.3.5
[0.3.4]: https://github.com/shahriyardx/mails/compare/v0.3.3...v0.3.4
[0.3.3]: https://github.com/shahriyardx/mails/compare/v0.3.2...v0.3.3
[0.3.2]: https://github.com/shahriyardx/mails/compare/v0.3.1...v0.3.2
[0.3.1]: https://github.com/shahriyardx/mails/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/shahriyardx/mails/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/shahriyardx/mails/compare/v0.1.8...v0.2.0
[0.1.8]: https://github.com/shahriyardx/mails/compare/v0.1.7...v0.1.8
[0.1.7]: https://github.com/shahriyardx/mails/compare/v0.1.6...v0.1.7
[0.1.6]: https://github.com/shahriyardx/mails/compare/v0.1.5...v0.1.6
[0.1.5]: https://github.com/shahriyardx/mails/compare/v0.1.4...v0.1.5
[0.1.4]: https://github.com/shahriyardx/mails/compare/v0.1.3...v0.1.4
[0.1.3]: https://github.com/shahriyardx/mails/compare/v0.1.2...v0.1.3
[0.1.2]: https://github.com/shahriyardx/mails/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/shahriyardx/mails/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/shahriyardx/mails/releases/tag/v0.1.0
