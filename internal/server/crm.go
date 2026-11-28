package server

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/abjelosevic88/pocket-homelab-contacts/internal/store"
)

// Personal CRM: keep-in-touch cadences and 1-line interaction logs.

type KeepInTouchItem struct {
	Contact         Summary `json:"contact"`
	CadenceDays     int     `json:"cadence_days"`
	LastContactedAt string  `json:"last_contacted_at"`
	SnoozedUntil    string  `json:"snoozed_until"`
	DaysSince       *int    `json:"days_since"`
	DaysUntilDue    int     `json:"days_until_due"` // <= 0 means due or overdue
	Status          string  `json:"status"`         // overdue | due | soon | ok
}

func computeKeepInTouch(now time.Time, crm store.ContactCRM) (daysSince *int, daysUntilDue int, status string) {
	today := dayOf(now)
	var base time.Time
	if crm.LastContactedAt != "" {
		if t := store.ParseTime(crm.LastContactedAt); !t.IsZero() {
			base = dayOf(t.In(now.Location()))
			ds := int(today.Sub(base).Hours() / 24)
			if ds < 0 {
				ds = 0
			}
			daysSince = &ds
		}
	}
	if base.IsZero() {
		// Never contacted yet: due immediately unless snoozed.
		daysUntilDue = 0
	} else {
		dueAt := base.AddDate(0, 0, crm.CadenceDays)
		daysUntilDue = int(dueAt.Sub(today).Hours() / 24)
	}
	if crm.SnoozedUntil != "" {
		if sn, err := time.Parse("2006-01-02", crm.SnoozedUntil); err == nil {
			snDays := int(dayOf(sn).Sub(today).Hours() / 24)
			if snDays > daysUntilDue {
				daysUntilDue = snDays
			}
		}
	}
	switch {
	case daysUntilDue < 0:
		status = "overdue"
	case daysUntilDue == 0:
		status = "due"
	case daysUntilDue <= 7:
		status = "soon"
	default:
		status = "ok"
	}
	return daysSince, daysUntilDue, status
}

func (s *Server) keepInTouchList(ctx context.Context, uid int64, now time.Time) ([]KeepInTouchItem, error) {
	books, err := s.store.VisibleBookIDs(ctx, uid)
	if err != nil {
		return nil, err
	}
	crmMap := s.store.CRMMap(ctx, uid)
	var ids []int64
	for cid, c := range crmMap {
		if c.CadenceDays > 0 {
			ids = append(ids, cid)
		}
	}
	if len(ids) == 0 {
		return []KeepInTouchItem{}, nil
	}
	rows, err := s.store.ContactsByIDs(ctx, books, ids)
	if err != nil {
		return nil, err
	}
	starred := s.store.Starred(ctx, uid)
	out := make([]KeepInTouchItem, 0, len(rows))
	for _, e := range rows {
		if e.Kind == "group" {
			continue
		}
		c := crmMap[e.ID]
		ds, until, st := computeKeepInTouch(now, c)
		out = append(out, KeepInTouchItem{
			Contact:         s.summaryWithCRM(e, starred[e.ID], c),
			CadenceDays:     c.CadenceDays,
			LastContactedAt: c.LastContactedAt,
			SnoozedUntil:    c.SnoozedUntil,
			DaysSince:       ds,
			DaysUntilDue:    until,
			Status:          st,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].DaysUntilDue != out[j].DaysUntilDue {
			return out[i].DaysUntilDue < out[j].DaysUntilDue
		}
		return nameKey(out[i].Contact.FN) < nameKey(out[j].Contact.FN)
	})
	return out, nil
}

func (s *Server) handleKeepInTouch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := me(r)
	items, err := s.keepInTouchList(ctx, uid, time.Now().In(s.loc(ctx, uid)))
	if err != nil {
		s.fail(w, err, "keep in touch")
		return
	}
	dueCount := 0
	for _, it := range items {
		if it.DaysUntilDue <= 0 {
			dueCount++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "due_count": dueCount})
}

func (s *Server) handleSetCadence(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := me(r)
	e, _, _, err := s.loadContact(ctx, uid, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "contact")
		return
	}
	var in struct {
		CadenceDays  *int    `json:"cadence_days"`
		SnoozedUntil *string `json:"snoozed_until"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	cur := s.store.GetContactCRM(ctx, uid, e.ID)
	days := cur.CadenceDays
	if in.CadenceDays != nil {
		days = *in.CadenceDays
	}
	if in.SnoozedUntil != nil && strings.TrimSpace(*in.SnoozedUntil) != "" {
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(*in.SnoozedUntil)); err != nil {
			writeErr(w, http.StatusBadRequest, "snoozed_until must be YYYY-MM-DD")
			return
		}
	}
	c, err := s.store.SetCadence(ctx, uid, e.ID, days, in.SnoozedUntil)
	if err != nil {
		s.fail(w, err, "set cadence")
		return
	}
	s.touch()
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleListInteractions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := me(r)
	e, _, _, err := s.loadContact(ctx, uid, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "contact")
		return
	}
	list, err := s.store.ListInteractions(ctx, uid, e.ID, queryInt(r, "limit"))
	if err != nil {
		s.fail(w, err, "interactions")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

var validInteractionKinds = map[string]bool{"call": true, "message": true, "meeting": true, "email": true, "note": true}

func (s *Server) handleAddInteraction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := me(r)
	e, _, _, err := s.loadContact(ctx, uid, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "contact")
		return
	}
	var in struct {
		Kind       string `json:"kind"`
		Note       string `json:"note"`
		HappenedAt string `json:"happened_at"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		kind = "call"
	}
	if !validInteractionKinds[kind] {
		writeErr(w, http.StatusBadRequest, "kind must be call, message, meeting, email or note")
		return
	}
	happened := strings.TrimSpace(in.HappenedAt)
	if happened != "" {
		if t := store.ParseTime(happened); !t.IsZero() {
			happened = t.UTC().Format(time.RFC3339)
		} else {
			writeErr(w, http.StatusBadRequest, "happened_at must be a date or RFC 3339 timestamp")
			return
		}
	}
	it, crm, err := s.store.AddInteraction(ctx, uid, e.ID, kind, in.Note, happened)
	if err != nil {
		s.fail(w, err, "add interaction")
		return
	}
	s.touch()
	writeJSON(w, http.StatusCreated, map[string]any{"interaction": it, "crm": crm})
}

func (s *Server) handleDeleteInteraction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := me(r)
	e, _, _, err := s.loadContact(ctx, uid, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "contact")
		return
	}
	crm, err := s.store.DeleteInteraction(ctx, uid, e.ID, idParam(r, "iid"))
	if err != nil {
		s.fail(w, err, "delete interaction")
		return
	}
	s.touch()
	writeJSON(w, http.StatusOK, map[string]any{"crm": crm})
}
