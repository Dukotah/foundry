# foundry — architecture & v1 spec

> The open-source operating system for a one-person software business. One
> self-hostable Go binary that runs the tools a solo founder actually needs —
> wired to a single contact/identity core — instead of five disconnected SaaS
> subscriptions.

## Why
Solo founders and indie hackers stitch together a CRM, an outreach tool, an
analytics product, a changelog, and a status page. They cost more than the
business earns early on and none of them talk to each other. The OSS world has
point tools but no integrated, indie-scale "business in a box." foundry is that
box: `./foundry serve` and you have a workspace on a $5 VPS, owning your own data.

## Design principles
1. **Single binary, zero runtime deps.** Pure-Go SQLite (`modernc.org/sqlite`),
   embedded templates + assets (`go:embed`), embedded htmx. No Docker, no
   Postgres, no Node required to run.
2. **Zero-config first run.** Sane defaults; an admin password is generated and
   printed if you don't set one. A stranger is productive in 30 seconds.
3. **One identity core.** Every module references the shared `contacts` table.
   Modules are independent packages that register routes onto a shared app.
4. **Own your data.** SQLite file on your disk. Outreach sends via *your* SMTP.
   Analytics is cookieless — no third party, no PII stored.

## Module boundaries (no import cycles)
```
cmd/foundry            entrypoint; wires config -> store -> server -> modules
internal/config        flags + env, zero-config defaults
internal/store         SQLite, migrations, shared contact/note core
internal/server        HTTP app, router, template engine, auth — imports store, NOT modules
internal/web           embedded templates + static assets (base layout, design CSS, htmx)
internal/crm           [module] contacts, pipeline kanban, notes
internal/analytics     [module] cookieless tracking snippet, ingest, dashboard
```
`server` defines the `App` that modules attach to; `main` calls each module's
`Register(app)`. Because `server` never imports the modules, there is no cycle.

## Public surface
- CLI: `foundry serve [--addr --db --admin-password --base-url]`, `foundry version`.
- Module contract: `func Register(app *server.App)` mounts routes on `app.Mux`;
  pages render via `app.Render(w, r, "<page>", server.View{...})`; htmx fragments
  via `app.Partial(w, "<name>", data)`.

## v1 scope (this release)
- **CRM** — contacts CRUD, a pipeline kanban (lead → contacted → qualified →
  won/lost), per-contact notes timeline.
- **Analytics** — cookieless, privacy-first web analytics: a tiny JS snippet, a
  public ingest endpoint, and a dashboard (unique visitors, pageviews, top
  pages, referrers, 30-day timeseries). Visitor identity = a daily-rotating
  salted hash of IP+UA+site; the IP/UA themselves are never stored.

## Fast-follows (post-v1)
- **Outreach** — sequenced templated email via the user's own SMTP/Resend.
- **Status / changelog** — a public, embeddable status + changelog page.

## Testing strategy
- `store`: migration + CRUD round-trips against a temp SQLite file.
- `crm`/`analytics`: handler tests via `httptest` (auth gate, create/list, stage
  move, event ingest produces rows, cookieless hash is stable within a day).
- A `serve` smoke test: boot, log in, hit each module's index for 200.
