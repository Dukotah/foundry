package store

import (
	"database/sql"
	"errors"
	"time"
)

// Contact is foundry's shared identity record. The CRM owns its lifecycle but
// other modules (outreach, analytics attribution) reference it by ID.
type Contact struct {
	ID         int64
	Name       string
	Email      string
	Company    string
	Phone      string
	Stage      string
	ValueCents int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Stages is the fixed v1 pipeline. (A future migration can make these
// user-configurable.)
var Stages = []string{"lead", "contacted", "qualified", "won", "lost"}

var ErrNotFound = errors.New("not found")

func (s *Store) ListContacts() ([]Contact, error) {
	rows, err := s.DB.Query(`SELECT id, name, email, company, phone, stage, value_cents, created_at, updated_at
		FROM contacts ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Contact
	for rows.Next() {
		c, err := scanContact(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) GetContact(id int64) (Contact, error) {
	row := s.DB.QueryRow(`SELECT id, name, email, company, phone, stage, value_cents, created_at, updated_at
		FROM contacts WHERE id = ?`, id)
	c, err := scanContact(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Contact{}, ErrNotFound
	}
	return c, err
}

func (s *Store) CreateContact(c Contact) (int64, error) {
	if c.Stage == "" {
		c.Stage = "lead"
	}
	res, err := s.DB.Exec(`INSERT INTO contacts(name, email, company, phone, stage, value_cents)
		VALUES(?, ?, ?, ?, ?, ?)`, c.Name, c.Email, c.Company, c.Phone, c.Stage, c.ValueCents)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateContact(c Contact) error {
	_, err := s.DB.Exec(`UPDATE contacts
		SET name=?, email=?, company=?, phone=?, stage=?, value_cents=?, updated_at=CURRENT_TIMESTAMP
		WHERE id=?`, c.Name, c.Email, c.Company, c.Phone, c.Stage, c.ValueCents, c.ID)
	return err
}

// SetStage moves a contact to a new pipeline stage (used by the kanban board).
func (s *Store) SetStage(id int64, stage string) error {
	_, err := s.DB.Exec(`UPDATE contacts SET stage=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, stage, id)
	return err
}

func (s *Store) DeleteContact(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM contacts WHERE id = ?`, id)
	return err
}

// Note is a timestamped log entry attached to a contact.
type Note struct {
	ID        int64
	ContactID int64
	Body      string
	CreatedAt time.Time
}

func (s *Store) ListNotes(contactID int64) ([]Note, error) {
	rows, err := s.DB.Query(`SELECT id, contact_id, body, created_at FROM notes
		WHERE contact_id = ? ORDER BY created_at DESC, id DESC`, contactID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Note
	for rows.Next() {
		var n Note
		if err := rows.Scan(&n.ID, &n.ContactID, &n.Body, &n.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) AddNote(contactID int64, body string) (int64, error) {
	res, err := s.DB.Exec(`INSERT INTO notes(contact_id, body) VALUES(?, ?)`, contactID, body)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanContact(s scanner) (Contact, error) {
	var c Contact
	err := s.Scan(&c.ID, &c.Name, &c.Email, &c.Company, &c.Phone, &c.Stage, &c.ValueCents, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}
