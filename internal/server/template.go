package server

import (
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/Dukotah/foundry/internal/web"
)

// View is the envelope every full page receives. Modules put their payload in
// Data; the base layout reads Title/Active/Flash for the chrome.
type View struct {
	Title  string
	Active string // nav key: "crm", "analytics", "home"
	Flash  string
	Data   any
}

type templates struct {
	pages    map[string]*template.Template // each = base layout cloned + one page
	partials *template.Template            // htmx fragments, no layout
}

func funcMap() template.FuncMap {
	return template.FuncMap{
		"money": func(cents int64) string {
			neg := cents < 0
			if neg {
				cents = -cents
			}
			whole := cents / 100
			frac := cents % 100
			// thousands separators
			s := fmt.Sprintf("%d", whole)
			var parts []string
			for len(s) > 3 {
				parts = append([]string{s[len(s)-3:]}, parts...)
				s = s[:len(s)-3]
			}
			parts = append([]string{s}, parts...)
			out := fmt.Sprintf("$%s.%02d", strings.Join(parts, ","), frac)
			if neg {
				return "-" + out
			}
			return out
		},
		"timeago": func(t time.Time) string { return humanizeAgo(t) },
		"stagelabel": func(s string) string {
			if s == "" {
				return ""
			}
			return strings.ToUpper(s[:1]) + s[1:]
		},
		"add": func(a, b int) int { return a + b },
		// dict builds a map for passing multiple args into a partial:
		// {{template "row" (dict "Contact" . "Active" true)}}
		"dict": func(kv ...any) (map[string]any, error) {
			if len(kv)%2 != 0 {
				return nil, fmt.Errorf("dict: odd argument count")
			}
			m := make(map[string]any, len(kv)/2)
			for i := 0; i < len(kv); i += 2 {
				k, ok := kv[i].(string)
				if !ok {
					return nil, fmt.Errorf("dict: key %d not a string", i)
				}
				m[k] = kv[i+1]
			}
			return m, nil
		},
	}
}

func loadTemplates() (*templates, error) {
	funcs := funcMap()
	base, err := template.New("base").Funcs(funcs).ParseFS(web.FS, "templates/base.html")
	if err != nil {
		return nil, fmt.Errorf("parse base: %w", err)
	}

	t := &templates{pages: map[string]*template.Template{}}

	pageFiles, err := fs.Glob(web.FS, "templates/pages/*.html")
	if err != nil {
		return nil, err
	}
	for _, f := range pageFiles {
		name := strings.TrimSuffix(path.Base(f), ".html")
		clone, err := base.Clone()
		if err != nil {
			return nil, err
		}
		if _, err := clone.ParseFS(web.FS, f); err != nil {
			return nil, fmt.Errorf("parse page %s: %w", f, err)
		}
		t.pages[name] = clone
	}

	partialFiles, err := fs.Glob(web.FS, "templates/partials/*.html")
	if err != nil {
		return nil, err
	}
	if len(partialFiles) > 0 {
		p, err := template.New("partials").Funcs(funcs).ParseFS(web.FS, partialFiles...)
		if err != nil {
			return nil, fmt.Errorf("parse partials: %w", err)
		}
		t.partials = p
	}
	return t, nil
}

// Render writes a full page (base layout + the named page template).
func (a *App) Render(w http.ResponseWriter, r *http.Request, page string, v View) {
	t, ok := a.tpl.pages[page]
	if !ok {
		http.Error(w, "template not found: "+page, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := t.ExecuteTemplate(w, "base", v); err != nil {
		http.Error(w, "render: "+err.Error(), http.StatusInternalServerError)
	}
}

// Partial writes a single htmx fragment by its {{define}} name.
func (a *App) Partial(w http.ResponseWriter, name string, data any) {
	if a.tpl.partials == nil {
		http.Error(w, "no partials registered", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := a.tpl.partials.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, "render: "+err.Error(), http.StatusInternalServerError)
	}
}

func humanizeAgo(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}
