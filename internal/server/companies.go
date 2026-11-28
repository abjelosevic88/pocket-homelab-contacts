package server

import (
	"net/http"
	"sort"
	"strings"

	"github.com/abjelosevic88/pocket-homelab-contacts/internal/vcard"
)

// Companies view & reciprocal relationship linking.

type CompanyGroup struct {
	Name      string    `json:"name"`
	Key       string    `json:"key"`
	Count     int       `json:"count"`
	OrgCardID int64     `json:"org_card_id,omitempty"`
	Contacts  []Summary `json:"contacts"`
}

func (s *Server) handleCompanies(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := me(r)
	books, err := s.store.VisibleBookIDs(ctx, uid)
	if err != nil {
		s.fail(w, err, "companies")
		return
	}
	rows, err := s.store.ContactsInBooks(ctx, books, false)
	if err != nil {
		s.fail(w, err, "companies")
		return
	}
	starred := s.store.Starred(ctx, uid)
	crm := s.store.CRMMap(ctx, uid)
	groups := map[string]*CompanyGroup{}

	for _, e := range rows {
		orgName := strings.TrimSpace(e.Org)
		if orgName == "" && e.Kind == "org" {
			orgName = strings.TrimSpace(e.FN)
		}
		if orgName == "" {
			continue
		}
		key := vcard.Fold(orgName)
		if key == "" {
			continue
		}
		g, ok := groups[key]
		if !ok {
			g = &CompanyGroup{Name: orgName, Key: key, Contacts: []Summary{}}
			groups[key] = g
		}
		if e.Kind == "org" && g.OrgCardID == 0 {
			g.OrgCardID = e.ID
			g.Name = orgName
		}
		g.Contacts = append(g.Contacts, s.summaryWithCRM(e, starred[e.ID], crm[e.ID]))
		g.Count = len(g.Contacts)
	}
	out := make([]CompanyGroup, 0, len(groups))
	for _, g := range groups {
		sort.Slice(g.Contacts, func(i, j int) bool {
			if (g.Contacts[i].Kind == "org") != (g.Contacts[j].Kind == "org") {
				return g.Contacts[i].Kind == "org"
			}
			return nameKey(g.Contacts[i].FN) < nameKey(g.Contacts[j].FN)
		})
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return nameKey(out[i].Name) < nameKey(out[j].Name)
	})
	writeJSON(w, http.StatusOK, out)
}

func reciprocalLabel(label string) string {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "spouse":
		return "spouse"
	case "partner":
		return "partner"
	case "husband":
		return "wife"
	case "wife":
		return "husband"
	case "mother", "father", "parent":
		return "child"
	case "child":
		return "parent"
	case "brother", "sister":
		return "other"
	case "manager":
		return "assistant"
	case "assistant":
		return "manager"
	case "friend":
		return "friend"
	default:
		return "other"
	}
}

// handleLinkRelated adds a reciprocal "related" entry on target_id pointing back to contact id.
func (s *Server) handleLinkRelated(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	a := s.actorOf(r)
	src, _, _, err := s.loadContact(ctx, a.u.ID, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "contact")
		return
	}
	var in struct {
		TargetID int64  `json:"target_id"`
		Label    string `json:"label"`
	}
	if err := decode(r, &in); err != nil || in.TargetID <= 0 || in.TargetID == src.ID {
		writeErr(w, http.StatusBadRequest, "pick another contact to link back to")
		return
	}
	dst, ab, err := s.writableContact(ctx, a, in.TargetID)
	if err != nil {
		s.fail(w, err, "target contact")
		return
	}
	recLabel := reciprocalLabel(in.Label)
	srcFold := vcard.Fold(src.FN)
	saved, changed, err := s.editCard(ctx, a, dst, ab, dst.ETag, func(ct *vcard.Contact) {
		for _, rf := range ct.Related {
			if vcard.Fold(rf.Value) == srcFold {
				return
			}
		}
		ct.Related = append(ct.Related, vcard.Field{Label: recLabel, Value: src.FN})
	})
	if err != nil {
		s.fail(w, err, "link related")
		return
	}
	if changed {
		s.logContact(ctx, a, ab, saved.ID, "updated", saved.FN, "related people")
	}
	s.respondContact(w, r, http.StatusOK, saved.ID)
}
