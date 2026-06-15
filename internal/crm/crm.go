// Package crm is the CRM module: contacts, a pipeline kanban, and notes.
package crm

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Dukotah/foundry/internal/server"
	"github.com/Dukotah/foundry/internal/store"
)

// Register mounts the CRM routes onto the app's mux.
func Register(app *server.App) {
	h := &handler{app: app}
	app.Mux.HandleFunc("GET /crm", app.RequireAuth(h.list))
	app.Mux.HandleFunc("GET /crm/board", app.RequireAuth(h.board))
	app.Mux.HandleFunc("GET /crm/new", app.RequireAuth(h.newForm))
	app.Mux.HandleFunc("POST /crm/new", app.RequireAuth(h.create))
	app.Mux.HandleFunc("GET /crm/{id}", app.RequireAuth(h.detail))
	app.Mux.HandleFunc("POST /crm/{id}", app.RequireAuth(h.save))
	app.Mux.HandleFunc("POST /crm/{id}/stage", app.RequireAuth(h.setStage))
	app.Mux.HandleFunc("POST /crm/{id}/notes", app.RequireAuth(h.addNote))
	app.Mux.HandleFunc("POST /crm/{id}/delete", app.RequireAuth(h.delete))
}

type handler struct {
	app *server.App
}

// --- list -----------------------------------------------------------------

func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	contacts, err := h.app.Store.ListContacts()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h.app.Render(w, r, "crm_list", server.View{
		Title:  "Contacts",
		Active: "crm",
		Data:   map[string]any{"Contacts": contacts},
	})
}

// --- board (kanban) -------------------------------------------------------

type boardColumn struct {
	Stage    string
	Count    int
	Value    int64
	Contacts []store.Contact
}

func (h *handler) boardData() ([]boardColumn, error) {
	contacts, err := h.app.Store.ListContacts()
	if err != nil {
		return nil, err
	}
	cols := make([]boardColumn, len(store.Stages))
	idx := map[string]int{}
	for i, s := range store.Stages {
		cols[i] = boardColumn{Stage: s}
		idx[s] = i
	}
	for _, c := range contacts {
		i, ok := idx[c.Stage]
		if !ok {
			continue
		}
		cols[i].Count++
		cols[i].Value += c.ValueCents
		cols[i].Contacts = append(cols[i].Contacts, c)
	}
	return cols, nil
}

func (h *handler) board(w http.ResponseWriter, r *http.Request) {
	cols, err := h.boardData()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h.app.Render(w, r, "crm_board", server.View{
		Title:  "Pipeline board",
		Active: "crm",
		Data:   map[string]any{"Columns": cols, "Stages": store.Stages},
	})
}

// --- new / create ---------------------------------------------------------

func (h *handler) newForm(w http.ResponseWriter, r *http.Request) {
	h.app.Render(w, r, "crm_new", server.View{
		Title:  "Add contact",
		Active: "crm",
		Data: map[string]any{
			"Stages":       store.Stages,
			"Contact":      store.Contact{Stage: "lead"},
			"ValueDollars": "",
		},
	})
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	c := store.Contact{
		Name:       strings.TrimSpace(r.FormValue("name")),
		Email:      strings.TrimSpace(r.FormValue("email")),
		Company:    strings.TrimSpace(r.FormValue("company")),
		Phone:      strings.TrimSpace(r.FormValue("phone")),
		Stage:      normalizeStage(r.FormValue("stage")),
		ValueCents: dollarsToCents(r.FormValue("value")),
	}
	if c.Name == "" {
		h.app.Render(w, r, "crm_new", server.View{
			Title:  "Add contact",
			Active: "crm",
			Flash:  "Name is required.",
			Data:   map[string]any{"Stages": store.Stages, "Contact": c, "ValueDollars": centsToDollars(c.ValueCents)},
		})
		return
	}
	id, err := h.app.Store.CreateContact(c)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/crm/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

// --- detail ---------------------------------------------------------------

func (h *handler) detail(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	c, err := h.app.Store.GetContact(id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	notes, err := h.app.Store.ListNotes(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h.app.Render(w, r, "crm_detail", server.View{
		Title:  c.Name,
		Active: "crm",
		Data: map[string]any{
			"Contact":      c,
			"Notes":        notes,
			"Stages":       store.Stages,
			"ValueDollars": centsToDollars(c.ValueCents),
		},
	})
}

func (h *handler) save(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	c, err := h.app.Store.GetContact(id)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	c.Name = strings.TrimSpace(r.FormValue("name"))
	c.Email = strings.TrimSpace(r.FormValue("email"))
	c.Company = strings.TrimSpace(r.FormValue("company"))
	c.Phone = strings.TrimSpace(r.FormValue("phone"))
	c.Stage = normalizeStage(r.FormValue("stage"))
	c.ValueCents = dollarsToCents(r.FormValue("value"))
	if err := h.app.Store.UpdateContact(c); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/crm/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (h *handler) setStage(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	stage := normalizeStage(r.FormValue("stage"))
	if err := h.app.Store.SetStage(id, stage); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	cols, err := h.boardData()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h.app.Partial(w, "crm_board_inner", map[string]any{"Columns": cols, "Stages": store.Stages})
}

func (h *handler) addNote(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	if _, err := h.app.Store.GetContact(id); errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	} else if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	body := strings.TrimSpace(r.FormValue("body"))
	if body == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	noteID, err := h.app.Store.AddNote(id, body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	notes, err := h.app.Store.ListNotes(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var note store.Note
	for _, n := range notes {
		if n.ID == noteID {
			note = n
			break
		}
	}
	h.app.Partial(w, "crm_note", note)
}

func (h *handler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	if err := h.app.Store.DeleteContact(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/crm", http.StatusSeeOther)
}

// --- helpers --------------------------------------------------------------

func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return 0, false
	}
	return id, true
}

func normalizeStage(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	for _, valid := range store.Stages {
		if s == valid {
			return s
		}
	}
	return "lead"
}

// dollarsToCents parses a human-entered dollar amount into integer cents.
// It tolerates empty input, thousands separators, a leading "$", surrounding
// whitespace, and at most two decimal places. Anything unparseable yields 0.
func dollarsToCents(in string) int64 {
	s := strings.TrimSpace(in)
	if s == "" {
		return 0
	}
	neg := false
	s = strings.ReplaceAll(s, ",", "")
	s = strings.TrimPrefix(s, "$")
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "-") {
		neg = true
		s = strings.TrimPrefix(s, "-")
	}
	if s == "" {
		return 0
	}
	parts := strings.SplitN(s, ".", 2)
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil && parts[0] != "" {
		return 0
	}
	var cents int64
	if len(parts) == 2 {
		frac := parts[1]
		if len(frac) > 2 {
			frac = frac[:2]
		}
		for len(frac) < 2 {
			frac += "0"
		}
		c, err := strconv.ParseInt(frac, 10, 64)
		if err != nil {
			return 0
		}
		cents = c
	}
	total := whole*100 + cents
	if neg {
		return -total
	}
	return total
}

// centsToDollars renders cents as a plain decimal string suitable for an
// <input> value (no "$" or thousands separators), e.g. 120050 -> "1200.50".
func centsToDollars(cents int64) string {
	if cents == 0 {
		return ""
	}
	neg := cents < 0
	if neg {
		cents = -cents
	}
	out := strconv.FormatInt(cents/100, 10) + "." + leftPad(strconv.FormatInt(cents%100, 10))
	if neg {
		return "-" + out
	}
	return out
}

func leftPad(s string) string {
	if len(s) >= 2 {
		return s
	}
	return strings.Repeat("0", 2-len(s)) + s
}
