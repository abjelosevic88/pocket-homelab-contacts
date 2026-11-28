package server

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/abjelosevic88/pocket-homelab-contacts/internal/store"
	"github.com/abjelosevic88/pocket-homelab-contacts/internal/vcard"
)

// Apple CardDAV group cards (X-ADDRESSBOOKSERVER-KIND:group): create, rename,
// edit members, and delete right from the web UI and API.

func (s *Server) findGroupByUID(r *http.Request, uid string) (*store.ContactRow, *store.AddressBook, error) {
	ctx := r.Context()
	a := s.actorOf(r)
	for _, bid := range s.writableBookIDs(ctx, a.u.ID) {
		e, err := s.store.GetContactByUID(ctx, bid, uid)
		if err == nil && e.Kind == "group" {
			ab, err := s.writableBook(ctx, a.u, bid)
			if err != nil {
				return nil, nil, err
			}
			return e, ab, nil
		}
	}
	return nil, nil, store.ErrNotFound
}

func (s *Server) handleCreateGroup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	a := s.actorOf(r)
	var in struct {
		AddressBookID int64    `json:"addressbook_id"`
		Name          string   `json:"name"`
		MemberUIDs    []string `json:"member_uids"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		writeErr(w, http.StatusBadRequest, "group name is required")
		return
	}
	ab, err := s.targetBook(ctx, a.u, in.AddressBookID)
	if err != nil {
		s.fail(w, err, "address book")
		return
	}
	ct := vcard.Contact{Kind: "group", FN: name, Members: editLabels(nil, in.MemberUIDs, nil)}
	e, err := s.createCard(ctx, a, ab, vcard.New(newUID(), ct))
	if err != nil {
		s.fail(w, err, "create group")
		return
	}
	s.logContact(ctx, a, ab, e.ID, "created", e.FN, "group in "+ab.Name)
	writeJSON(w, http.StatusCreated, map[string]any{
		"uid": e.UID, "name": e.FN, "count": len(e.Members), "addressbook_id": e.AddressBookID,
	})
}

func (s *Server) handleUpdateGroup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	a := s.actorOf(r)
	uid := chi.URLParam(r, "uid")
	e, ab, err := s.findGroupByUID(r, uid)
	if err != nil {
		s.fail(w, err, "group")
		return
	}
	var in struct {
		Name       *string  `json:"name"`
		AddUIDs    []string `json:"add_uids"`
		RemoveUIDs []string `json:"remove_uids"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	saved, changed, err := s.editCard(ctx, a, e, ab, e.ETag, func(ct *vcard.Contact) {
		ct.Kind = "group"
		if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
			ct.FN = strings.TrimSpace(*in.Name)
		}
		if len(in.AddUIDs) > 0 || len(in.RemoveUIDs) > 0 {
			ct.Members = editMembers(ct.Members, in.AddUIDs, in.RemoveUIDs)
		}
	})
	if err != nil {
		s.fail(w, err, "update group")
		return
	}
	if changed {
		s.logContact(ctx, a, ab, saved.ID, "updated", saved.FN, "group")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"uid": saved.UID, "name": saved.FN, "count": len(saved.Members), "addressbook_id": saved.AddressBookID,
	})
}

func editMembers(have, add, remove []string) []string {
	drop := map[string]bool{}
	for _, u := range remove {
		drop[strings.TrimSpace(u)] = true
	}
	seen := map[string]bool{}
	out := []string{}
	for _, u := range append(append([]string(nil), have...), add...) {
		u = strings.TrimSpace(u)
		if u == "" || drop[u] || seen[u] {
			continue
		}
		seen[u] = true
		out = append(out, u)
	}
	return out
}

func (s *Server) handleDeleteGroup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	a := s.actorOf(r)
	e, ab, err := s.findGroupByUID(r, chi.URLParam(r, "uid"))
	if err != nil {
		s.fail(w, err, "group")
		return
	}
	if err := s.store.DeleteContact(ctx, e, store.DeleteContactOpts{Actor: a.u.ID, KeepCopy: false},
		s.contactHook(ctx, "deleted", ab, e.ID, e.UID, e.FN, a.source)); err != nil {
		s.fail(w, err, "delete group")
		return
	}
	s.touch()
	s.logContact(ctx, a, ab, e.ID, "deleted", e.FN, "group")
	w.WriteHeader(http.StatusNoContent)
}
