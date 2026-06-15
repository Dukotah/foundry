-- foundry v1 schema. One identity core (contacts) shared by every module.

-- ---- CRM / shared contact core --------------------------------------------
CREATE TABLE contacts (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    name        TEXT NOT NULL DEFAULT '',
    email       TEXT NOT NULL DEFAULT '',
    company     TEXT NOT NULL DEFAULT '',
    phone       TEXT NOT NULL DEFAULT '',
    stage       TEXT NOT NULL DEFAULT 'lead',   -- lead|contacted|qualified|won|lost
    value_cents INTEGER NOT NULL DEFAULT 0,      -- estimated deal value
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_contacts_stage ON contacts(stage);
CREATE INDEX idx_contacts_updated ON contacts(updated_at);

CREATE TABLE notes (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    contact_id INTEGER NOT NULL REFERENCES contacts(id) ON DELETE CASCADE,
    body       TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_notes_contact ON notes(contact_id);

-- ---- Analytics (cookieless) ------------------------------------------------
CREATE TABLE sites (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT NOT NULL,
    domain     TEXT NOT NULL DEFAULT '',
    public_key TEXT NOT NULL UNIQUE,             -- used in the JS snippet
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE events (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    site_id        INTEGER NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    ts             DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    name           TEXT NOT NULL DEFAULT 'pageview',
    path           TEXT NOT NULL DEFAULT '',
    referrer_host  TEXT NOT NULL DEFAULT '',
    visitor_hash   TEXT NOT NULL DEFAULT '',     -- daily-rotating salted hash; no PII
    is_new_visitor INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX idx_events_site_ts ON events(site_id, ts);
CREATE INDEX idx_events_visitor ON events(site_id, visitor_hash);
