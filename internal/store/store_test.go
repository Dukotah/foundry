package store

import (
	"path/filepath"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestMigrateAndContactCRUD(t *testing.T) {
	st := newTestStore(t)

	id, err := st.CreateContact(Contact{Name: "Acme Co", Email: "a@acme.test", Stage: "lead", ValueCents: 150000})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := st.GetContact(id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Name != "Acme Co" || got.ValueCents != 150000 || got.Stage != "lead" {
		t.Fatalf("unexpected contact: %+v", got)
	}

	got.Company = "Acme LLC"
	if err := st.UpdateContact(got); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := st.SetStage(id, "won"); err != nil {
		t.Fatalf("setstage: %v", err)
	}

	got, _ = st.GetContact(id)
	if got.Company != "Acme LLC" || got.Stage != "won" {
		t.Fatalf("update not persisted: %+v", got)
	}

	all, err := st.ListContacts()
	if err != nil || len(all) != 1 {
		t.Fatalf("list: len=%d err=%v", len(all), err)
	}

	if err := st.DeleteContact(id); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := st.GetContact(id); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestNotesCascadeAndOrder(t *testing.T) {
	st := newTestStore(t)
	cid, _ := st.CreateContact(Contact{Name: "X"})

	if _, err := st.AddNote(cid, "first"); err != nil {
		t.Fatalf("addnote: %v", err)
	}
	if _, err := st.AddNote(cid, "second"); err != nil {
		t.Fatalf("addnote: %v", err)
	}
	notes, err := st.ListNotes(cid)
	if err != nil || len(notes) != 2 {
		t.Fatalf("listnotes: len=%d err=%v", len(notes), err)
	}
	// newest first
	if notes[0].Body != "second" {
		t.Fatalf("expected newest-first order, got %q first", notes[0].Body)
	}

	// deleting the contact should cascade-delete notes (FK ON)
	if err := st.DeleteContact(cid); err != nil {
		t.Fatalf("delete: %v", err)
	}
	notes, _ = st.ListNotes(cid)
	if len(notes) != 0 {
		t.Fatalf("expected notes cascade-deleted, got %d", len(notes))
	}
}
