package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// ContactCRM stores one person's keep-in-touch cadence and last check-in for a contact.
type ContactCRM struct {
	ContactID       int64  `json:"contact_id"`
	CadenceDays     int    `json:"cadence_days"`
	LastContactedAt string `json:"last_contacted_at"`
	SnoozedUntil    string `json:"snoozed_until"`
	UpdatedAt       string `json:"updated_at"`
}

// Interaction is a lightweight 1-line check-in logged against a contact.
type Interaction struct {
	ID         int64  `json:"id"`
	ContactID  int64  `json:"contact_id"`
	Kind       string `json:"kind"` // call | message | meeting | email | note
	Note       string `json:"note"`
	HappenedAt string `json:"happened_at"`
	CreatedAt  string `json:"created_at"`
}

// SavedView is a user's saved smart list filter.
type SavedView struct {
	ID        int64           `json:"id"`
	Name      string          `json:"name"`
	Icon      string          `json:"icon"`
	Filters   json.RawMessage `json:"filters"`
	SortOrder float64         `json:"sort_order"`
	CreatedAt string          `json:"created_at"`
}

// GetContactCRM returns one contact's CRM state for userID (zero value when unset).
func (s *Store) GetContactCRM(ctx context.Context, userID, contactID int64) ContactCRM {
	var c ContactCRM
	c.ContactID = contactID
	_ = s.DB.QueryRowContext(ctx, `SELECT cadence_days, last_contacted_at, snoozed_until, updated_at
		FROM contact_crm WHERE user_id = ? AND contact_id = ?`, userID, contactID).
		Scan(&c.CadenceDays, &c.LastContactedAt, &c.SnoozedUntil, &c.UpdatedAt)
	return c
}

// CRMMap returns every CRM record for userID keyed by contact_id.
func (s *Store) CRMMap(ctx context.Context, userID int64) map[int64]ContactCRM {
	out := map[int64]ContactCRM{}
	rows, err := s.DB.QueryContext(ctx, `SELECT contact_id, cadence_days, last_contacted_at, snoozed_until, updated_at
		FROM contact_crm WHERE user_id = ?`, userID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var c ContactCRM
		if rows.Scan(&c.ContactID, &c.CadenceDays, &c.LastContactedAt, &c.SnoozedUntil, &c.UpdatedAt) == nil {
			out[c.ContactID] = c
		}
	}
	return out
}

// SetCadence updates a contact's keep-in-touch cadence and optional snooze date for userID.
func (s *Store) SetCadence(ctx context.Context, userID, contactID int64, cadenceDays int, snoozedUntil *string) (ContactCRM, error) {
	if cadenceDays < 0 {
		cadenceDays = 0
	}
	if cadenceDays > 730 {
		cadenceDays = 730
	}
	cur := s.GetContactCRM(ctx, userID, contactID)
	snooze := cur.SnoozedUntil
	if snoozedUntil != nil {
		snooze = strings.TrimSpace(*snoozedUntil)
	}
	if cadenceDays == 0 {
		snooze = ""
	}
	now := Now()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO contact_crm (user_id, contact_id, cadence_days, last_contacted_at, snoozed_until, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(user_id, contact_id) DO UPDATE SET cadence_days = excluded.cadence_days, snoozed_until = excluded.snoozed_until, updated_at = excluded.updated_at`,
		userID, contactID, cadenceDays, cur.LastContactedAt, snooze, now)
	if err != nil {
		return ContactCRM{}, err
	}
	return s.GetContactCRM(ctx, userID, contactID), nil
}

// ListInteractions returns the latest interactions logged by userID for contactID.
func (s *Store) ListInteractions(ctx context.Context, userID, contactID int64, limit int) ([]Interaction, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, contact_id, kind, note, happened_at, created_at
		FROM contact_interactions WHERE user_id = ? AND contact_id = ?
		ORDER BY happened_at DESC, id DESC LIMIT ?`, userID, contactID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Interaction{}
	for rows.Next() {
		var it Interaction
		if err := rows.Scan(&it.ID, &it.ContactID, &it.Kind, &it.Note, &it.HappenedAt, &it.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// AddInteraction records a check-in and advances last_contacted_at (clearing any snooze).
func (s *Store) AddInteraction(ctx context.Context, userID, contactID int64, kind, note, happenedAt string) (*Interaction, ContactCRM, error) {
	now := Now()
	if strings.TrimSpace(happenedAt) == "" {
		happenedAt = now
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, ContactCRM{}, err
	}
	defer tx.Rollback() //nolint:errcheck

	res, err := tx.ExecContext(ctx, `INSERT INTO contact_interactions (user_id, contact_id, kind, note, happened_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, userID, contactID, kind, strings.TrimSpace(note), happenedAt, now)
	if err != nil {
		return nil, ContactCRM{}, err
	}
	id, _ := res.LastInsertId()

	var latest string
	_ = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(happened_at), '') FROM contact_interactions WHERE user_id = ? AND contact_id = ?`, userID, contactID).Scan(&latest)
	if latest == "" {
		latest = happenedAt
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO contact_crm (user_id, contact_id, cadence_days, last_contacted_at, snoozed_until, updated_at)
		VALUES (?, ?, 0, ?, '', ?)
		ON CONFLICT(user_id, contact_id) DO UPDATE SET
			last_contacted_at = CASE WHEN excluded.last_contacted_at > contact_crm.last_contacted_at THEN excluded.last_contacted_at ELSE contact_crm.last_contacted_at END,
			snoozed_until = '',
			updated_at = excluded.updated_at`, userID, contactID, latest, now)
	if err != nil {
		return nil, ContactCRM{}, err
	}
	if err := tx.Commit(); err != nil {
		return nil, ContactCRM{}, err
	}
	return &Interaction{ID: id, ContactID: contactID, Kind: kind, Note: strings.TrimSpace(note), HappenedAt: happenedAt, CreatedAt: now}, s.GetContactCRM(ctx, userID, contactID), nil
}

// DeleteInteraction removes one logged check-in and recomputes last_contacted_at.
func (s *Store) DeleteInteraction(ctx context.Context, userID, contactID, id int64) (ContactCRM, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return ContactCRM{}, err
	}
	defer tx.Rollback() //nolint:errcheck
	res, err := tx.ExecContext(ctx, `DELETE FROM contact_interactions WHERE id = ? AND user_id = ? AND contact_id = ?`, id, userID, contactID)
	if err != nil {
		return ContactCRM{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ContactCRM{}, ErrNotFound
	}
	var latest string
	_ = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(happened_at), '') FROM contact_interactions WHERE user_id = ? AND contact_id = ?`, userID, contactID).Scan(&latest)
	_, err = tx.ExecContext(ctx, `UPDATE contact_crm SET last_contacted_at = ?, updated_at = ? WHERE user_id = ? AND contact_id = ?`, latest, Now(), userID, contactID)
	if err != nil {
		return ContactCRM{}, err
	}
	if err := tx.Commit(); err != nil {
		return ContactCRM{}, err
	}
	return s.GetContactCRM(ctx, userID, contactID), nil
}

// CarryCRM moves or merges CRM cadences and interaction logs from oldContactID onto newContactID.
func (s *Store) CarryCRM(ctx context.Context, oldContactID, newContactID int64) {
	if oldContactID == 0 || newContactID == 0 || oldContactID == newContactID {
		return
	}
	_, _ = s.DB.ExecContext(ctx, `UPDATE contact_interactions SET contact_id = ? WHERE contact_id = ?`, newContactID, oldContactID)
	rows, err := s.DB.QueryContext(ctx, `SELECT user_id, cadence_days, last_contacted_at, snoozed_until FROM contact_crm WHERE contact_id = ?`, oldContactID)
	if err != nil {
		return
	}
	type row struct {
		uid     int64
		cadence int
		last    string
		snooze  string
	}
	var list []row
	for rows.Next() {
		var r row
		if rows.Scan(&r.uid, &r.cadence, &r.last, &r.snooze) == nil {
			list = append(list, r)
		}
	}
	rows.Close()
	now := Now()
	for _, r := range list {
		cur := s.GetContactCRM(ctx, r.uid, newContactID)
		cadence := cur.CadenceDays
		if cadence == 0 || (r.cadence > 0 && r.cadence < cadence) {
			cadence = r.cadence
		}
		last := cur.LastContactedAt
		if r.last > last {
			last = r.last
		}
		snooze := cur.SnoozedUntil
		if snooze == "" {
			snooze = r.snooze
		}
		_, _ = s.DB.ExecContext(ctx, `INSERT INTO contact_crm (user_id, contact_id, cadence_days, last_contacted_at, snoozed_until, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(user_id, contact_id) DO UPDATE SET cadence_days = excluded.cadence_days, last_contacted_at = excluded.last_contacted_at, snoozed_until = excluded.snoozed_until, updated_at = excluded.updated_at`,
			r.uid, newContactID, cadence, last, snooze, now)
	}
}

// ---------- Saved smart lists ----------

func (s *Store) ListSavedViews(ctx context.Context, userID int64) ([]SavedView, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, icon, filters, sort_order, created_at
		FROM saved_views WHERE user_id = ? ORDER BY sort_order, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SavedView{}
	for rows.Next() {
		var v SavedView
		var raw string
		if err := rows.Scan(&v.ID, &v.Name, &v.Icon, &raw, &v.SortOrder, &v.CreatedAt); err != nil {
			return nil, err
		}
		if raw == "" {
			raw = "{}"
		}
		v.Filters = json.RawMessage(raw)
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) CreateSavedView(ctx context.Context, userID int64, name, icon string, filters json.RawMessage) (*SavedView, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("name is required")
	}
	if strings.TrimSpace(icon) == "" {
		icon = "sliders"
	}
	if len(filters) == 0 {
		filters = json.RawMessage(`{}`)
	}
	now := Now()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO saved_views (user_id, name, icon, filters, created_at) VALUES (?, ?, ?, ?, ?)`,
		userID, name, icon, string(filters), now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &SavedView{ID: id, Name: name, Icon: icon, Filters: filters, CreatedAt: now}, nil
}

func (s *Store) DeleteSavedView(ctx context.Context, userID, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM saved_views WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Ensure sql.ErrNoRows import stays clean if refactored later.
var _ = sql.ErrNoRows
