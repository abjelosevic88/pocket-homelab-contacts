<p align="center"><img src="web/public/favicon.svg" width="72" alt=""></p>
<h1 align="center">Pocket Contacts</h1>
<p align="center">Self-hosted contacts for a household: everyone you know in one searchable place, synced to every phone over CardDAV, imported from wherever they live today, and connected to the meetings, notes and to-dos you have with them.<br>One Go binary, one SQLite file, one volume.</p>
<p align="center">
  <a href="https://github.com/abjelosevic88/pocket-homelab-contacts/actions"><img src="https://github.com/abjelosevic88/pocket-homelab-contacts/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="https://github.com/abjelosevic88/pocket-homelab-contacts/pkgs/container/pocket-homelab-contacts"><img src="https://img.shields.io/badge/ghcr.io-amd64%20%7C%20arm64-blue" alt="image"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-green" alt="MIT"></a>
</p>

---

<p align="center"><img src="docs/screenshots/desktop-contact.png" width="900" alt="A contact with quick actions, birthday, labels and the Connected panel"></p>

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/desktop-editor.png" alt="The contact editor"></td>
    <td width="50%"><img src="docs/screenshots/desktop-birthdays.png" alt="Upcoming birthdays and anniversaries"></td>
  </tr>
  <tr>
    <td align="center"><sub>Every vCard field, with labels from iPhone, Android and Nextcloud.</sub></td>
    <td align="center"><sub>Birthdays and anniversaries, reminded on the day.</sub></td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/screenshots/desktop-add-iphone.png" alt="Adding an iPhone with a QR code"></td>
    <td width="50%"><img src="docs/screenshots/desktop-contact-dark.png" alt="Dark mode"></td>
  </tr>
  <tr>
    <td align="center"><sub>Scan a QR code with the iPhone camera: one profile, done.</sub></td>
    <td align="center"><sub>Dark mode.</sub></td>
  </tr>
</table>

<p align="center">
  <img src="docs/screenshots/phone-list.png" width="240" alt="The list on a phone">&nbsp;&nbsp;
  <img src="docs/screenshots/phone-contact-dark.png" width="240" alt="A contact on a phone, dark">
</p>

## What it does

**Contacts that stay yours**
- Every contact is a vCard kept exactly as the phone sent it; editing in the web app rewrites only the part you
  changed, so iPhone labels, Android extras and photos survive every round trip.
- Search as you type across names, nicknames, companies, emails, addresses and notes, folding diacritics and
  Cyrillic (`djordje` finds *Đorđe*, `jelena` finds *Јелена*) and matching any digits of a phone number however it
  was written.
- Favorites, recent, **My Card** + scannable **QR vCard sharing**, **filter chips & saved smart lists**, labels (the groups Nextcloud, Android and Google use), editable **Apple contact groups**, multi-select bulk changes (including **manual merge** with field-level preview), **Companies** directory, Recently deleted for 30 days, a change history per contact, ⌘K and keyboard shortcuts.
- **Tidy Up / Contact Hygiene**: automatic duplicate detection + customizable field-level merge, batch **E.164 phone normalization** & same-card deduplication, and a data-health queue (phone-as-name, empty cards, ambiguous single-word names, businesses saved as people).
- **Personal CRM (Keep in touch)**: set check-in cadences (weekly, monthly, quarterly…), log 1-line calls/messages/meetings directly on each contact, sort by last contacted, and get daily catch-up reminders + Pocket Day/Hub visibility.
- **One-tap messengers** (WhatsApp, Viber, Telegram, Signal) directly on phone numbers using your default country code.

**On every device**
- A CardDAV server for iPhone, iPad, Mac, Android (DAVx5) and Thunderbird. On an iPhone, scan a QR code in
  Settings → Phones and install the profile; the account is set up so it appears under *Default Account*.
- Address books shared with the people on the box (read, write or manage), or with everyone.

**Bring everything in**
- Import `.vcf` (including old vCard 2.1 phone exports in Windows-1250), Google and Outlook CSV, any CSV with a
  header row, or a `.zip` of them — with a preview first and duplicates merged instead of doubled; export as `.vcf` or **`.csv`**.
- **Smart capture**: paste an email signature or scan a business card photo (offline Tesseract OCR) straight into the editor.
- Connect Nextcloud (through Pocket Core, with your own login), **Google Contacts (OAuth)**, iCloud or any CardDAV server: import once, or keep both sides in sync.
- Duplicates found by name, email and phone, merged field by field, never on their own.

**Connected to the other Pocket apps** (through Pocket Core app links, as you)
- **Pocket Calendar**: the meetings you had and have with someone on their page, *New event* with them invited;
  the calendar shows birthdays and suggests guests from your contacts.
- **Pocket Notes**: the notes that mention someone, *New note* about them; in Notes, *Link to something* inserts a
  link to the person.
- **Pocket Tasks**: the to-dos about someone, *Remind me* to call them back.
- **Pocket Forms**: the answers someone sent to your forms (matched by their email).
- **Pocket CRM**: the deals you have with someone or their company — open ones first with their stage, amount and
  next step — and *Start a deal* with them.
- **Pocket Tables**: the rows about someone in your own tables — their email in an email field, their card picked in a
  contact field, or their name — each opening the row.
- **Pocket Rentals**: where someone rents from you — each lease's place, active or ended, the rent and what they owe
  now — each opening the lease, plus their tenant page.
- **Pocket Booking**: the times someone booked with you — the next one first, then the ones before — each opening the
  booking, and *Send a booking link*: a link just for them (it books once, with their name and email filled in) to copy
  or email, for whichever of your booking pages you pick.
- **Pocket Search and Pocket Hub** find Contacts on their own, with nothing to set up in either: your people turn up
  in Search (`!contacts ana`, `!people ana`) with where they work and a way to reach them, and Hub shows a "Birthdays"
  widget with the next 30 days. Whose birthday or anniversary falls on a day is offered the same way (Pocket Day keeps
  its own reading through `contacts:read` for now). The routes are in
  [docs/api.md](docs/api.md#pocket-search-pocket-day-and-pocket-hub).
- Birthday reminders through Apprise, ntfy or a webhook, and a subscribable birthday calendar.

## Run it

```sh
docker run -d --name pocket-contacts -p 8080:8080 -v ./data:/data \
  -e BASE_URL=https://contacts.example.com -e SECURE_COOKIES=true \
  ghcr.io/abjelosevic88/pocket-homelab-contacts:latest
```

Open it, create the first account, then add your phone from Settings → Phones & devices. See
[docs/configuration.md](docs/configuration.md) for every option, [docs/carddav.md](docs/carddav.md) for phones and
other CardDAV clients, [docs/api.md](docs/api.md) for the API and [docs/design.md](docs/design.md) for how it works.

Try it with made-up people: `make web build && DATA_DIR=/tmp/pc DEMO_DATA=true AUTH_MODE=none ./pocket-contacts`.

## Built with

Go, chi, SQLite (modernc, FTS5), React 19, Vite. Part of the Pocket apps; works alone, and with
[Pocket Core](https://github.com/abjelosevic88/pocket-homelab-core) for single sign-on, paired phones and the links
between apps. MIT licensed.
