package server

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/abjelosevic88/pocket-homelab-contacts/internal/store"
	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
)

// Listed fields only (docs/records.md in pocket-homelab-core): a reader that
// analyses, such as Pocket Insights, reads GET /api/v1/pocket/records under
// its own scope, pocket:records. It gets every contact and Apple group of
// the person's own address books (the ones Pocket Move would copy), cut down
// to the fields listed here: names, e-mail addresses (to know the same
// person in Calendar and Mail), company, labels, groups, the birthday's
// month and day, and dates. Never phones, addresses, notes, photos,
// messengers, interactions, the year of birth or the vCard itself.

// recordsSchema is the contract version: raise it when a listed field
// changes its meaning or shape.
const recordsSchema = "1"

// recordsRoute is the route's contract, for linkAllows and the manifest's
// offer (the listing itself needs the server: Server.records).
var recordsRoute = &core.Records{Schema: recordsSchema}

var (
	contactFields = []string{"id", "kind", "name", "emails[]", "org", "labels[]", "groups[]", "birthday", "address_book", "created_at", "updated_at"}
	groupFields   = []string{"id", "name", "members", "address_book", "created_at", "updated_at"}
)

// contactRecord is one contact as the records route lists it.
type contactRecord struct {
	ID          int64    `json:"id"`
	Kind        string   `json:"kind"` // individual | org
	Name        string   `json:"name"`
	Emails      []string `json:"emails"`
	Org         string   `json:"org"`
	Labels      []string `json:"labels"`
	Groups      []string `json:"groups"`
	Birthday    string   `json:"birthday,omitempty"` // MM-DD, never the year
	AddressBook string   `json:"address_book"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

type groupRecord struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Members     int    `json:"members"`
	AddressBook string `json:"address_book"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// records lists the person's own address books for pocket:records.
func (s *Server) records() *core.Records {
	return &core.Records{
		Schema: recordsSchema,
		Meta: func(r *http.Request) (map[string]any, error) {
			return map[string]any{"app": "pocket-contacts", "version": Version}, nil
		},
		Kinds: []core.RecordKind{
			{Kind: "contact", Fields: contactFields, List: func(r *http.Request) (map[string]any, error) {
				contacts, _, err := s.recordsList(r)
				return contacts, err
			}},
			{Kind: "group", Fields: groupFields, List: func(r *http.Request) (map[string]any, error) {
				_, groups, err := s.recordsList(r)
				return groups, err
			}},
		},
	}
}

var monthDay = regexp.MustCompile(`(\d{2})-(\d{2})$`)

// birthdayMonthDay keeps only the month and day of a birthday
// (YYYY-MM-DD or --MM-DD).
func birthdayMonthDay(b string) string {
	m := monthDay.FindStringSubmatch(strings.TrimSpace(b))
	if m == nil {
		return ""
	}
	return m[1] + "-" + m[2]
}

func bareUID(uid string) string {
	for _, p := range []string{"urn:uuid:", "uuid:"} {
		if len(uid) > len(p) && strings.EqualFold(uid[:len(p)], p) {
			return uid[len(p):]
		}
	}
	return uid
}

// recordsList reads the person's own address books once and returns their
// contacts and groups by id.
func (s *Server) recordsList(r *http.Request) (map[string]any, map[string]any, error) {
	ctx := r.Context()
	u := userFrom(ctx)
	if u == nil {
		return nil, nil, store.ErrNotFound
	}
	books, err := s.store.OwnAddressBooks(ctx, u.ID)
	if err != nil {
		return nil, nil, err
	}
	names := map[int64]string{}
	ids := []int64{}
	for _, b := range books {
		names[b.ID] = b.Name
		ids = append(ids, b.ID)
	}
	rows, err := s.store.ContactsInBooks(ctx, ids, true)
	if err != nil {
		return nil, nil, err
	}
	// which groups each contact is in (group cards list their members' UIDs)
	inGroups := map[string][]string{}
	for _, e := range rows {
		if e.Kind != "group" {
			continue
		}
		for _, m := range e.Members {
			k := strconv.FormatInt(e.AddressBookID, 10) + " " + bareUID(m)
			inGroups[k] = append(inGroups[k], e.FN)
		}
	}
	contacts, groups := map[string]any{}, map[string]any{}
	for _, e := range rows {
		id := strconv.FormatInt(e.ID, 10)
		if e.Kind == "group" {
			groups[id] = groupRecord{ID: e.ID, Name: e.FN, Members: len(e.Members), AddressBook: names[e.AddressBookID],
				CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt}
			continue
		}
		labels := append([]string{}, e.Categories...)
		gs := append([]string{}, inGroups[strconv.FormatInt(e.AddressBookID, 10)+" "+bareUID(e.UID)]...)
		contacts[id] = contactRecord{ID: e.ID, Kind: e.Kind, Name: e.FN, Emails: append([]string{}, strings.Fields(e.Emails)...),
			Org: e.Org, Labels: labels, Groups: gs, Birthday: birthdayMonthDay(e.Bday), AddressBook: names[e.AddressBookID],
			CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt}
	}
	return contacts, groups, nil
}
