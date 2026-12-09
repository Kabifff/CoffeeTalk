# CoffeeTalk report relay

A tiny Cloudflare Worker that turns crash and bug reports from the CoffeeTalk apps into emails to
the developer. The apps only send a report after the person has said yes (once, or "always").
The Worker keeps nothing: it checks the report, emails it with Cloudflare Email Service, and
forgets it.

- `POST /` with a report (JSON: `app` = `CoffeeTalk`, `kind` = `crash` or `bug`, `id`, `version`,
  `platform`, `os`, `time`, `summary`, `details`, optional `log` and `contact`). At most 200 KB.
  Answers `{"ok":true}`, or an error with 400, 413, 429 or 502.
- `GET /` answers `{"ok":true}`, so the apps can tell whether it's up.

Reports are rate-limited per address. The sender (`FROM_ADDRESS`) must be on a domain with
Cloudflare Email Sending turned on; the recipient is `TO_ADDRESS`. Both are in `wrangler.toml`.

To deploy your own (for a fork): `npx wrangler deploy` in this folder, then point CoffeeTalk at it
with the `COFFEETALK_REPORT_URL` environment variable (Windows and Linux) or by changing
`Reports.RELAY` (Android) and `report.DefaultRelay` (Go).
