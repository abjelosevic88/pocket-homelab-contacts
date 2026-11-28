package server

import (
	"net/http"
	"sort"
	"strings"

	"github.com/abjelosevic88/pocket-homelab-contacts/internal/store"
	"github.com/abjelosevic88/pocket-homelab-contacts/internal/vcard"
)

// Contact hygiene & cleanup ("Tidy up"): phone E.164 normalization, same-card
// duplicate removal, data-health queue (phone-as-name, empty cards, duplicate
// single-word names, likely companies) and merge preview.

type phoneChange struct {
	Label  string `json:"label"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type phonePlanItem struct {
	Contact Summary       `json:"contact"`
	Changes []phoneChange `json:"changes"`
	Deduped int           `json:"deduped"`
}

func (s *Server) resolveRegion(r *http.Request, uid int64, explicit string) string {
	reg := strings.ToUpper(strings.TrimSpace(explicit))
	if reg != "" {
		return reg
	}
	if q := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("region"))); q != "" {
		return q
	}
	st, _ := s.store.GetSettings(r.Context(), uid)
	return strings.ToUpper(strings.TrimSpace(st.PhoneRegion))
}

func planPhoneCleanup(ct vcard.Contact, region string) (updated []vcard.Field, changes []phoneChange, deduped int) {
	if len(ct.Phones) == 0 {
		return nil, nil, 0
	}
	next := make([]vcard.Field, len(ct.Phones))
	for i, f := range ct.Phones {
		nv := vcard.NormalizePhone(f.Value, region)
		if nv != "" && nv != f.Value {
			changes = append(changes, phoneChange{Label: f.Label, Before: f.Value, After: nv})
			f.Value = nv
		}
		next[i] = f
	}
	dedupList, dropped := vcard.DedupePhones(next)
	if dropped {
		deduped = len(next) - len(dedupList)
		next = dedupList
	}
	if len(changes) == 0 && deduped == 0 {
		return nil, nil, 0
	}
	return next, changes, deduped
}

func (s *Server) handleCleanupPhonesPreview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := me(r)
	region := s.resolveRegion(r, uid, "")
	rows, err := s.store.ContactsInBooks(ctx, s.writableBookIDs(ctx, uid), false)
	if err != nil {
		s.fail(w, err, "cleanup phones")
		return
	}
	starred := s.store.Starred(ctx, uid)
	crm := s.store.CRMMap(ctx, uid)
	items := []phonePlanItem{}
	for _, e := range rows {
		card, err := vcard.ParseOne([]byte(e.VCF))
		if err != nil {
			continue
		}
		_, changes, deduped := planPhoneCleanup(card.Contact(), region)
		if len(changes) == 0 && deduped == 0 {
			continue
		}
		if changes == nil {
			changes = []phoneChange{}
		}
		items = append(items, phonePlanItem{
			Contact: s.summaryWithCRM(e, starred[e.ID], crm[e.ID]),
			Changes: changes,
			Deduped: deduped,
		})
	}
	sort.Slice(items, func(i, j int) bool { return nameKey(items[i].Contact.FN) < nameKey(items[j].Contact.FN) })
	writeJSON(w, http.StatusOK, map[string]any{"region": region, "items": items})
}

func (s *Server) handleCleanupPhonesApply(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	a := s.actorOf(r)
	var in struct {
		IDs    []int64 `json:"ids"`
		Region string  `json:"region"`
	}
	_ = decode(r, &in)
	region := s.resolveRegion(r, a.u.ID, in.Region)
	rows, err := s.store.ContactsInBooks(ctx, s.writableBookIDs(ctx, a.u.ID), false)
	if err != nil {
		s.fail(w, err, "cleanup phones")
		return
	}
	want := map[int64]bool{}
	for _, id := range in.IDs {
		want[id] = true
	}
	updated, phonesChanged, dedupedTotal := 0, 0, 0
	for _, e := range rows {
		if len(want) > 0 && !want[e.ID] {
			continue
		}
		if err := linkMayChange(a.app, e.Source); err != nil {
			continue
		}
		card, err := vcard.ParseOne([]byte(e.VCF))
		if err != nil {
			continue
		}
		prev := card.Contact()
		prev.Clean()
		nextPhones, changes, deduped := planPhoneCleanup(prev, region)
		if len(changes) == 0 && deduped == 0 {
			continue
		}
		_, ab, err := s.writableContact(ctx, a, e.ID)
		if err != nil {
			continue
		}
		next := prev
		next.Phones = nextPhones
		card.Apply(prev, next)
		if _, err := s.saveCard(ctx, a, e, ab, card, e.ETag); err != nil {
			continue
		}
		updated++
		phonesChanged += len(changes)
		dedupedTotal += deduped
		s.logContact(ctx, a, ab, e.ID, "updated", e.FN, "normalized phones")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"region":         region,
		"updated":        updated,
		"phones_changed": phonesChanged,
		"deduped":        dedupedTotal,
	})
}

type singleNameGroup struct {
	Name     string    `json:"name"`
	Contacts []Summary `json:"contacts"`
}

func (s *Server) handleCleanupHealth(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := me(r)
	rows, err := s.store.ContactsInBooks(ctx, s.writableBookIDs(ctx, uid), false)
	if err != nil {
		s.fail(w, err, "cleanup health")
		return
	}
	starred := s.store.Starred(ctx, uid)
	crm := s.store.CRMMap(ctx, uid)

	phoneAsName := []Summary{}
	emptyCards := []Summary{}
	sameCardDupes := []Summary{}
	likelyCompanies := []Summary{}
	singles := map[string][]Summary{}

	for _, e := range rows {
		sm := s.summaryWithCRM(e, starred[e.ID], crm[e.ID])
		if vcard.IsPhoneOnlyName(e.FN) {
			phoneAsName = append(phoneAsName, sm)
		}
		if len(sm.Phones) == 0 && len(sm.Emails) == 0 {
			emptyCards = append(emptyCards, sm)
		}
		if e.Kind != "org" && vcard.LikelyCompany(e.FN, e.Org) {
			likelyCompanies = append(likelyCompanies, sm)
		}
		if card, err := vcard.ParseOne([]byte(e.VCF)); err == nil {
			ct := card.Contact()
			_, dp := vcard.DedupePhones(ct.Phones)
			_, de := vcard.DedupeEmails(ct.Emails)
			if dp || de {
				sameCardDupes = append(sameCardDupes, sm)
			}
		}
		words := strings.Fields(vcard.Fold(e.FN))
		if len(words) == 1 && !vcard.IsPhoneOnlyName(e.FN) && e.Kind != "org" {
			singles[words[0]] = append(singles[words[0]], sm)
		}
	}

	dupSingles := []singleNameGroup{}
	for _, list := range singles {
		if len(list) < 2 {
			continue
		}
		sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
		dupSingles = append(dupSingles, singleNameGroup{Name: list[0].FN, Contacts: list})
	}
	sort.Slice(dupSingles, func(i, j int) bool { return nameKey(dupSingles[i].Name) < nameKey(dupSingles[j].Name) })

	total := len(phoneAsName) + len(emptyCards) + len(sameCardDupes) + len(dupSingles)
	writeJSON(w, http.StatusOK, map[string]any{
		"phone_as_name":          phoneAsName,
		"empty":                  emptyCards,
		"same_card_dupes":        sameCardDupes,
		"duplicate_single_names": dupSingles,
		"likely_companies":       likelyCompanies,
		"total_issues":           total,
	})
}

// handleMergePreview builds the merged Card for a set of contact IDs without saving.
func (s *Server) handleMergePreview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := me(r)
	var in struct {
		IDs         []int64 `json:"ids"`
		PrimaryID   int64   `json:"primary_id"`
		PhotoFromID int64   `json:"photo_from_id"`
	}
	if err := decode(r, &in); err != nil || len(in.IDs) < 2 {
		writeErr(w, http.StatusBadRequest, "pick at least two contacts to merge")
		return
	}
	primaryID := in.PrimaryID
	if primaryID == 0 {
		primaryID = in.IDs[0]
	}
	starred := s.store.Starred(ctx, uid)
	crm := s.store.CRMMap(ctx, uid)

	var pRow *store.ContactRow
	var others []*store.ContactRow
	seen := map[int64]bool{}
	summaries := []Summary{}

	for _, id := range in.IDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		e, _, _, err := s.loadContact(ctx, uid, id)
		if err != nil {
			s.fail(w, err, "contact")
			return
		}
		summaries = append(summaries, s.summaryWithCRM(e, starred[e.ID], crm[e.ID]))
		if id == primaryID {
			pRow = e
		} else {
			others = append(others, e)
		}
	}
	if pRow == nil {
		pRow = others[0]
		others = others[1:]
		primaryID = pRow.ID
	}
	card, err := vcard.ParseOne([]byte(pRow.VCF))
	if err != nil {
		s.fail(w, err, "merge preview")
		return
	}
	merged := card.Contact()
	merged.Clean()
	photoID := int64(0)
	if pRow.HasPhoto {
		photoID = pRow.ID
	}
	for _, o := range others {
		oc, err := vcard.ParseOne([]byte(o.VCF))
		if err != nil {
			continue
		}
		merged = vcard.Merge(merged, oc.Contact())
		if photoID == 0 && o.HasPhoto {
			photoID = o.ID
		}
	}
	if in.PhotoFromID > 0 {
		for _, sm := range summaries {
			if sm.ID == in.PhotoFromID && sm.HasPhoto {
				photoID = in.PhotoFromID
				break
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"primary_id":       primaryID,
		"photo_contact_id": photoID,
		"card":             cardJSON(merged),
		"contacts":         summaries,
	})
}
