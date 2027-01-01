# Security and privacy

## Reporting a problem

Please use **[Report a vulnerability](https://github.com/madhuneash/farm-manager/security/advisories/new)** on the Security tab, not
a public issue. Say what you did and what happened, with made-up data. Only the latest release gets fixes.

## Where your data is

On your own computer, in one SQLite file, and on your phone, inside the app. There is no server of ours, no analytics and no ads.
The farm's records in it aren't encrypted: anyone who can open your Windows or phone account can read them, so use a screen lock and
disk encryption. The website shop's customer details are: see [Customers' details](docs/SHOP.md#customers-details).

## What leaves your computer

| To | When | What |
|---|---|---|
| Open-Meteo | Weather is on and the farm has a location (`FARM_WEATHER=off` stops it) | The farm's location, and place names you search for |
| Wikipedia, Wikidata, GBIF | You search for a plant that isn't built in | The name you typed |
| India Post PIN code lookup | You type a PIN code | The PIN code |
| Pl@ntNet | You set its key and send a plant or crop photo | The photo, without its location data |
| Google Maps | You set its key | Searches for places and feed shops near the farm |
| Your AI model, Claude or agent | You connected one, and ask something or leave the nightly check on | Listed for each feature in [AGENT.md](docs/AGENT.md). Not names, emails or the farm's name. What you type in a question or note is sent as it is |
| Web pages the AI names | An AI answer has sources | An ordinary page visit |

With a local model, the AI's part stays on your computer except its web searches.

## How it is protected

- **Only this computer by default.** The web app answers `127.0.0.1`. Opening it to your network is a setting you choose. There is
  no HTTPS built in, so don't put it on the internet without a proxy that adds it, and turn on `-secure-cookies` there.
- **Phone link.** TLS 1.3 with the laptop's certificate pinned by a fingerprint you compare. The pairing code works once, for
  10 minutes, with 5 tries. It answers only home-network and Tailscale addresses.
- **Accounts.** Passwords are hashed with Argon2id (64 MiB, 3 passes), and sign-in attempts are limited. Owners, managers and workers see different things.
- **The shop's customers.** Names, emails, phone numbers and addresses are encrypted with AES-256-GCM, with a key for each customer. The
  master key is kept outside the database and locked to your Windows account (elsewhere, by file permissions). A recovery key opens them on another computer.
- **Web pages.** A strict Content Security Policy, a header check on every change, and text that is never inserted as HTML.
- **AI answers are untrusted input.** They are cut to size and checked field by field. Links they give are opened only at public
  addresses, never at `localhost`, your home network or your Tailscale devices.
- **Assistant tools.** Off until you make a token. They can read, add reminders, add or correct log entries after
  showing you what would be saved, and print address labels. They can't delete anything. Each call is logged without its content.
- **Keys.** Kept in `.env` or, on the phone, encrypted with its keystore. They are never synced and never written to the log.

## Known limits

- The Windows files aren't signed with a paid certificate. Check them against `SHA256SUMS.txt` on the release page.
- A web page the AI reads could try to mislead it. The checks above limit the damage, but can't promise a right answer.
