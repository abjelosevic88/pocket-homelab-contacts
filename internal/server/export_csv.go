package server

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"

	"github.com/abjelosevic88/pocket-homelab-contacts/internal/store"
	"github.com/abjelosevic88/pocket-homelab-contacts/internal/vcard"
)

// handleExportCSV downloads contacts as UTF-8 CSV (with BOM for Excel compatibility).
func (s *Server) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := userFrom(ctx)
	bookID := queryInt64(r, "book")
	books, err := s.bookScope(ctx, u.ID, bookID)
	if err != nil {
		s.fail(w, err, "address book")
		return
	}
	var rows []*store.ContactRow
	if ids := r.URL.Query().Get("ids"); ids != "" {
		var list []int64
		for _, p := range strings.Split(ids, ",") {
			if n, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64); err == nil {
				list = append(list, n)
			}
		}
		readable, _ := s.store.ReadableBookIDs(ctx, u.ID)
		rows, err = s.store.ContactsByIDs(ctx, readable, list)
	} else {
		q := store.Query{
			BookIDs:  books,
			UserID:   u.ID,
			Category: r.URL.Query().Get("category"),
			Kind:     r.URL.Query().Get("kind"),
			Has:      r.URL.Query().Get("has"),
			Limit:    5000,
		}
		rows, _, err = s.store.FindContacts(ctx, q)
	}
	if err != nil {
		s.fail(w, err, "export csv")
		return
	}

	name := "contacts"
	if bookID > 0 {
		if _, ab, err := s.store.BookRole(ctx, u.ID, bookID); err == nil {
			name = fileName(ab.Name, "contacts")
		}
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.csv"`)
	// UTF-8 BOM so Excel opens diacritics/Cyrillic cleanly.
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})

	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"Name", "First Name", "Last Name", "Nickname", "Kind",
		"Organization", "Department", "Title",
		"Email 1", "Email 2", "Phone 1", "Phone 2", "Phone 3",
		"Address", "Birthday", "Anniversary", "Website", "Labels", "Notes",
	})
	fieldAt := func(fs []vcard.Field, i int) string {
		if i < len(fs) {
			return fs[i].Value
		}
		return ""
	}
	for _, e := range rows {
		if e.Kind == "group" {
			continue
		}
		card, err := vcard.ParseOne([]byte(e.VCF))
		if err != nil {
			continue
		}
		ct := card.Contact()
		addr := ""
		if len(ct.Addresses) > 0 {
			a := ct.Addresses[0]
			addr = strings.Join(nonBlank(a.Street, a.Ext, a.Postcode, a.City, a.Region, a.Country), ", ")
		}
		_ = cw.Write([]string{
			ct.DisplayName(), ct.Given, ct.Family, ct.Nickname, ct.Kind,
			ct.Org, ct.Department, ct.Title,
			fieldAt(ct.Emails, 0), fieldAt(ct.Emails, 1),
			fieldAt(ct.Phones, 0), fieldAt(ct.Phones, 1), fieldAt(ct.Phones, 2),
			addr, ct.Birthday, ct.Anniversary,
			fieldAt(ct.URLs, 0), strings.Join(ct.Categories, "; "), ct.Note,
		})
	}
	cw.Flush()
}
