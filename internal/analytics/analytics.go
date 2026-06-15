// Package analytics is the cookieless, privacy-first web analytics module:
// a tracking snippet, an event ingest endpoint, and a dashboard. It talks to
// the database directly (no contact helpers) and never stores PII: the only
// per-visitor identifier is a daily-rotating, salted SHA-256 hash that cannot
// be reversed back to an IP or user agent.
package analytics

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Dukotah/foundry/internal/server"
)

// windowDays is the trailing reporting window for the dashboard.
const windowDays = 30

// dailySalt holds the per-process secret mixed into every visitor hash. It is
// rotated whenever the UTC date changes, which means yesterday's hashes can
// never be recomputed (the salt is random and never persisted). This makes the
// stored visitor_hash non-reversible: no IP or user agent is recoverable.
type dailySalt struct {
	mu   sync.Mutex
	day  string // UTC date "2006-01-02" the current salt belongs to
	salt []byte
}

// current returns today's salt, generating a fresh random one on date change.
func (d *dailySalt) current() []byte {
	today := time.Now().UTC().Format("2006-01-02")
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.day != today || d.salt == nil {
		buf := make([]byte, 32)
		_, _ = rand.Read(buf)
		d.salt = buf
		d.day = today
	}
	return d.salt
}

type module struct {
	app  *server.App
	salt *dailySalt
}

// Register mounts the analytics routes onto the app's mux.
func Register(app *server.App) {
	m := &module{app: app, salt: &dailySalt{}}

	app.Mux.HandleFunc("GET /analytics", app.RequireAuth(m.dashboard))
	app.Mux.HandleFunc("POST /analytics/sites", app.RequireAuth(m.createSite))

	// Public, unauthenticated tracking endpoints.
	app.Mux.HandleFunc("GET /a.js", m.snippet)
	app.Mux.HandleFunc("POST /api/event", m.ingest)
	app.Mux.HandleFunc("OPTIONS /api/event", m.ingestPreflight)
}

// ---- types passed to templates ---------------------------------------------

type site struct {
	ID        int64
	Name      string
	Domain    string
	PublicKey string
}

type dayBucket struct {
	Day       string // "Jan 02"
	Pageviews int
	WidthPct  int // 0..100 for the inline bar
}

type rowCount struct {
	Label string
	Count int
}

type dashData struct {
	Sites        []site
	Selected     *site
	Uniques      int
	Pageviews    int
	Series       []dayBucket
	TopPages     []rowCount
	TopReferrers []rowCount
	Snippet      string
	WindowDays   int
}

// ---- dashboard --------------------------------------------------------------

func (m *module) dashboard(w http.ResponseWriter, r *http.Request) {
	sites, err := m.listSites()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	data := &dashData{Sites: sites, WindowDays: windowDays}

	if len(sites) > 0 {
		sel := sites[0]
		if want := r.URL.Query().Get("site"); want != "" {
			for _, s := range sites {
				if s.PublicKey == want {
					sel = s
					break
				}
			}
		}
		data.Selected = &sel
		data.Snippet = m.snippetURL(sel.PublicKey)

		if err := m.loadStats(sel.ID, data); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	title := "Analytics"
	if data.Selected != nil {
		title = "Analytics · " + data.Selected.Name
	}
	m.app.Render(w, r, "analytics", server.View{Title: title, Active: "analytics", Data: data})
}

// loadStats fills the aggregate fields for the selected site over the window.
func (m *module) loadStats(siteID int64, data *dashData) error {
	db := m.app.Store.DB
	since := time.Now().UTC().AddDate(0, 0, -(windowDays - 1)).Truncate(24 * time.Hour)
	sinceStr := since.Format("2006-01-02 15:04:05")

	// Stat cards: distinct visitors + total pageviews.
	err := db.QueryRow(
		`SELECT COUNT(DISTINCT visitor_hash), COUNT(*)
		   FROM events
		  WHERE site_id = ? AND name = 'pageview' AND ts >= ?`,
		siteID, sinceStr,
	).Scan(&data.Uniques, &data.Pageviews)
	if err != nil {
		return err
	}

	// Per-day timeseries. Build a zero-filled map then fill from the DB so days
	// with no traffic still render a (zero-width) bar.
	counts := map[string]int{}
	rows, err := db.Query(
		`SELECT date(ts) AS d, COUNT(*)
		   FROM events
		  WHERE site_id = ? AND name = 'pageview' AND ts >= ?
		  GROUP BY d`,
		siteID, sinceStr,
	)
	if err != nil {
		return err
	}
	for rows.Next() {
		var d string
		var n int
		if err := rows.Scan(&d, &n); err != nil {
			rows.Close()
			return err
		}
		counts[d] = n
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	maxN := 0
	for _, n := range counts {
		if n > maxN {
			maxN = n
		}
	}
	for i := 0; i < windowDays; i++ {
		day := since.AddDate(0, 0, i)
		key := day.Format("2006-01-02")
		n := counts[key]
		pct := 0
		if maxN > 0 {
			pct = n * 100 / maxN
		}
		data.Series = append(data.Series, dayBucket{
			Day:       day.Format("Jan 02"),
			Pageviews: n,
			WidthPct:  pct,
		})
	}

	// Top pages.
	if data.TopPages, err = m.topN(siteID, sinceStr, "path"); err != nil {
		return err
	}
	// Top referrers.
	if data.TopReferrers, err = m.topN(siteID, sinceStr, "referrer_host"); err != nil {
		return err
	}
	return nil
}

// topN returns the 10 most common values of a column over the window. column is
// a fixed identifier chosen by the caller (never user input) so interpolating
// it into the query is safe.
func (m *module) topN(siteID int64, since, column string) ([]rowCount, error) {
	q := fmt.Sprintf(
		`SELECT %s AS v, COUNT(*) AS c
		   FROM events
		  WHERE site_id = ? AND name = 'pageview' AND ts >= ?
		  GROUP BY v
		  ORDER BY c DESC
		  LIMIT 10`, column)
	rows, err := m.app.Store.DB.Query(q, siteID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []rowCount
	for rows.Next() {
		var rc rowCount
		if err := rows.Scan(&rc.Label, &rc.Count); err != nil {
			return nil, err
		}
		if rc.Label == "" {
			rc.Label = "(none)"
		}
		out = append(out, rc)
	}
	return out, rows.Err()
}

// ---- site creation ----------------------------------------------------------

func (m *module) createSite(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	domain := strings.TrimSpace(r.FormValue("domain"))
	if name == "" {
		http.Redirect(w, r, "/analytics", http.StatusSeeOther)
		return
	}

	key, err := newPublicKey()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if _, err := m.app.Store.DB.Exec(
		`INSERT INTO sites(name, domain, public_key) VALUES(?, ?, ?)`,
		name, domain, key,
	); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/analytics?site="+url.QueryEscape(key), http.StatusSeeOther)
}

// newPublicKey returns a random url-safe identifier used by the snippet.
func newPublicKey() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (m *module) listSites() ([]site, error) {
	rows, err := m.app.Store.DB.Query(
		`SELECT id, name, domain, public_key FROM sites ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []site
	for rows.Next() {
		var s site
		if err := rows.Scan(&s.ID, &s.Name, &s.Domain, &s.PublicKey); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ---- public tracking snippet ------------------------------------------------

// snippetURL builds the <script src> the install instructions show.
func (m *module) snippetURL(key string) string {
	base := strings.TrimRight(m.app.Cfg.BaseURL, "/")
	return base + "/a.js?site=" + url.QueryEscape(key)
}

// snippet serves the tiny cookieless tracker. It reads the site key from the
// query string but only ever embeds it as a JSON string literal, so it cannot
// break out into executable JS.
func (m *module) snippet(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("site")
	// json.Marshal of a string yields a safe, quoted JS string literal.
	keyLit, _ := json.Marshal(key)

	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	fmt.Fprintf(w, `(function(){
  var K=%s;
  function send(){
    try{
      var d=JSON.stringify({k:K,p:location.pathname,r:document.referrer});
      var u="/api/event";
      if(navigator.sendBeacon){
        navigator.sendBeacon(u,new Blob([d],{type:"application/json"}));
      }else{
        fetch(u,{method:"POST",headers:{"Content-Type":"application/json"},body:d,keepalive:true});
      }
    }catch(e){}
  }
  if(document.readyState!=="loading"){send();}
  else{document.addEventListener("DOMContentLoaded",send);}
})();
`, keyLit)
}

// ---- public event ingest ----------------------------------------------------

type eventPayload struct {
	K string `json:"k"`
	P string `json:"p"`
	R string `json:"r"`
}

func (m *module) ingestPreflight(w http.ResponseWriter, r *http.Request) {
	setCORS(w)
	w.WriteHeader(http.StatusNoContent)
}

func setCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Access-Control-Max-Age", "86400")
}

func (m *module) ingest(w http.ResponseWriter, r *http.Request) {
	setCORS(w)

	var p eventPayload
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
	if err := dec.Decode(&p); err != nil {
		// Malformed body: ignore silently.
		w.WriteHeader(http.StatusNoContent)
		return
	}

	// Resolve the site by public key. Unknown -> ignore.
	var siteID int64
	err := m.app.Store.DB.QueryRow(`SELECT id FROM sites WHERE public_key = ?`, p.K).Scan(&siteID)
	if err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	// Cookieless, non-reversible visitor hash: sha256(dailySalt + ip + ua + siteID).
	// None of the inputs are stored; only the digest is persisted.
	ip := server.ClientIP(r)
	ua := r.UserAgent()
	h := sha256.New()
	h.Write(m.salt.current())
	h.Write([]byte(ip))
	h.Write([]byte("|"))
	h.Write([]byte(ua))
	h.Write([]byte("|"))
	fmt.Fprintf(h, "%d", siteID)
	visitorHash := hex.EncodeToString(h.Sum(nil))

	path := normalizePath(p.P)
	refHost := referrerHost(p.R, r)

	// is_new_visitor: 1 if no rows today for this (site, visitor).
	startOfDay := time.Now().UTC().Truncate(24 * time.Hour).Format("2006-01-02 15:04:05")
	var seen int
	_ = m.app.Store.DB.QueryRow(
		`SELECT 1 FROM events
		  WHERE site_id = ? AND visitor_hash = ? AND ts >= ? LIMIT 1`,
		siteID, visitorHash, startOfDay,
	).Scan(&seen)
	isNew := 0
	if seen == 0 {
		isNew = 1
	}

	if _, err := m.app.Store.DB.Exec(
		`INSERT INTO events(site_id, name, path, referrer_host, visitor_hash, is_new_visitor)
		 VALUES(?, 'pageview', ?, ?, ?, ?)`,
		siteID, path, refHost, visitorHash, isNew,
	); err != nil {
		// Don't leak internals to public callers.
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// normalizePath keeps only the URL path, trims query/fragment, and caps length.
func normalizePath(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "/"
	}
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	if len(raw) > 1024 {
		raw = raw[:1024]
	}
	return raw
}

// referrerHost extracts the host from the referrer URL. Empty referrers, or
// referrers from our own host, are reported as "Direct".
func referrerHost(raw string, r *http.Request) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "Direct"
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "Direct"
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return "Direct"
	}
	if self := strings.ToLower(stripPort(r.Host)); self != "" && host == self {
		return "Direct"
	}
	if len(host) > 255 {
		host = host[:255]
	}
	return host
}

func stripPort(hostport string) string {
	if i := strings.LastIndexByte(hostport, ':'); i >= 0 {
		// Avoid clipping IPv6 without brackets; good enough for host compare.
		if !strings.Contains(hostport[i+1:], "]") {
			return hostport[:i]
		}
	}
	return hostport
}
