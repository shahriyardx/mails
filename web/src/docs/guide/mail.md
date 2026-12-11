# Reading and writing mail

A few things the dashboard does that are easy to miss.

## Attaching files

Besides the paperclip, you can drag files onto the composer ("Drop to
attach" shows while you hold them over it) or paste them: a screenshot
copied to the clipboard goes in as a file. Either way the same limits
apply, and a file that is refused says why.

## Undo send

After **Send** the composer closes and a "Sending… Undo" note shows at the
bottom. Until it goes away the message has not left: **Undo** opens it
again in the composer, as a draft, with its files.

How long it waits is up to you, on **Settings -> Preferences -> Undo send**:
off, 5, 10 (the default), 20 or 30 seconds. Off sends at once, as before.

Only the dashboard waits. Mail sent through the API, the SDK or the
extension goes to SES straight away.

While it waits, the message sits in Sent marked `queued`. When the time is
up the [send queue](/docs/guide/queue) sends it like any other queued mail.

## Search filters

The search box (press `/`) takes plain words and filters, like Gmail:

- `from:ada`, `to:bob`, `subject:"q3 plan"`: part of a name, address or subject
- `has:attachment`, `is:unread`, `is:read`, `is:starred`
- `label:work`, `in:archive` (or any folder, or `in:all`)
- `after:2026-01-31`, `before:2026-02-01`: days, in UTC

Quotes keep spaces in a value. Each filter shows as a chip under the box;
its cross takes it out. **Filters** in the box lists them all.
`in:` searches that folder whatever folder is open.

## Snooze

Snooze puts a conversation away until a time you pick: **Later today**
(18:00, or three hours from now in the evening), **Tomorrow** 08:00, **Next
week** (Monday 08:00), or any date and time. Times are your browser's.
Use the snooze button next to Archive, the one on a row when you point at
it, or `b`.

Until then it is out of the Inbox and its count, and listed under
**Snoozed**. When the time comes it is back in the Inbox, unread, with a
notification if they are on. A reply arriving earlier brings it back at
once. **Unsnooze** in the same menu brings it back now.

## Unsubscribe

Newsletters and other mailing lists say how to leave them in a hidden
header (`List-Unsubscribe`). When a message has one, **Unsubscribe** shows
next to the sender's address. What it does depends on what the list offers:

| The list offers | Unsubscribe |
| --- | --- |
| One-click (most big senders) | Asks you to confirm, then Mails tells the list to stop. Done |
| A web page | Opens the list's page in a new tab |
| Only an address | Opens a new message to that address. You send it |

After a one-click unsubscribe, every message from that sender in the
mailbox shows **Unsubscribed**. Mail you already have stays where it is.

Mails reads the header when a message arrives, so mail that arrived before
this feature has no Unsubscribe button.
