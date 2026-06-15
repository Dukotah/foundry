<div align="center">

# ▰ foundry

### The open-source operating system for a one-person software business.

One self-hosted binary. CRM + cookieless analytics — wired to a single contact core —
instead of five SaaS subscriptions that don't talk to each other.

[![CI](https://github.com/Dukotah/foundry/actions/workflows/ci.yml/badge.svg)](https://github.com/Dukotah/foundry/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/Dukotah/foundry)](https://goreportcard.com/report/github.com/Dukotah/foundry)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go 1.26](https://img.shields.io/badge/go-1.26-00ADD8.svg)](https://go.dev)
![Self-hosted](https://img.shields.io/badge/self--hosted-single%20binary-d9480f.svg)

<br>

<img src="docs/screenshots/dashboard.png" alt="foundry dashboard" width="800">

</div>

---

## Why

You're one person. You don't need an enterprise CRM, a separate outreach tool, a
$14/mo analytics product, and a status-page subscription — each with its own login,
its own bill, and its own silo of your customers. foundry puts the tools a solo
software business actually runs on into **one binary, on one $5 box, owning your own data.**

- **Single binary, zero runtime deps** — embedded SQLite, templates, and assets. No Docker, no Postgres, no Node.
- **Zero-config first run** — `foundry serve` and you're live; the admin password is generated for you.
- **One identity core** — every module shares the same contacts table.
- **Own your data** — a SQLite file on your disk. Analytics is cookieless; no third party, no PII.

## Demo

```
$ foundry serve
foundry 0.1.0 listening on :8080 (db: foundry.db)
┌──────────────────────────────────────────────
│ Admin password (auto-generated): 7f3c9a1b2d4e5f6071
│ Set FOUNDRY_ADMIN_PASSWORD to choose your own.
└──────────────────────────────────────────────
```

Open <http://localhost:8080>, sign in, and you have:

| Module | What it does |
|--------|--------------|
| **CRM** | Contacts, a drag-your-pipeline kanban (lead → won/lost), per-contact notes. |
| **Analytics** | A one-line cookieless tracking snippet, a privacy-first dashboard: unique visitors, pageviews, top pages, referrers. |

### Screenshots

| Pipeline board | Cookieless analytics |
|:---:|:---:|
| <img src="docs/screenshots/pipeline.png" alt="Pipeline kanban" width="420"> | <img src="docs/screenshots/analytics.png" alt="Analytics dashboard" width="420"> |
| Move deals across stages — value rolls up per column. | Visitors, pageviews, top pages & referrers. No cookies, no PII. |

## Install

**Download a release binary** (Linux / macOS / Windows) from
[Releases](https://github.com/Dukotah/foundry/releases), then:

```sh
./foundry serve
```

**Or build from source** (Go 1.26+):

```sh
git clone https://github.com/Dukotah/foundry
cd foundry
make build      # -> bin/foundry
./bin/foundry serve
```

## Usage

```sh
foundry serve \
  --addr :8080 \                 # listen address
  --db /var/lib/foundry/app.db \ # SQLite file (created if absent)
  --base-url https://app.you.com # used to build the analytics snippet
```

Configure via flags or environment variables:

| Flag | Env | Default |
|------|-----|---------|
| `--addr` | `FOUNDRY_ADDR` | `:8080` |
| `--db` | `FOUNDRY_DB` | `foundry.db` |
| `--admin-password` | `FOUNDRY_ADMIN_PASSWORD` | _(generated)_ |
| `--base-url` | `FOUNDRY_BASE_URL` | _(empty)_ |
| — | `FOUNDRY_SESSION_KEY` | _(random per run; set it to keep sessions across restarts)_ |

### Add analytics to your site
Create a site in the Analytics tab, then drop the one-liner it gives you into your `<head>`:

```html
<script defer src="https://app.you.com/a.js?site=YOUR_SITE_KEY"></script>
```

That's it — cookieless, no consent banner required, your data stays on your server.

## How it works

```
cmd/foundry        entrypoint; wires config -> store -> server -> modules
internal/store     embedded SQLite, migrations, the shared contact core
internal/server    HTTP app, router, html/template engine, signed-cookie auth
internal/web       embedded base layout, design CSS, htmx
internal/crm        module: contacts, pipeline, notes
internal/analytics  module: cookieless snippet, ingest, dashboard
```

Each feature is an independent package exposing `Register(app)`. The server never
imports the modules — `main` wires them — so the codebase stays decoupled and new
modules (outreach, status page) drop in without touching the core. See
[`docs/solo-saas-os.md`](docs/solo-saas-os.md) for the full architecture.

## Roadmap

- [x] CRM (contacts, pipeline, notes)
- [x] Cookieless analytics (snippet, ingest, dashboard)
- [ ] Outreach — sequenced email via your own SMTP/Resend
- [ ] Public status + changelog page
- [ ] CSV import/export
- [ ] Multi-user / API tokens

## License

MIT © Copper Bay Labs. Contributions welcome.
