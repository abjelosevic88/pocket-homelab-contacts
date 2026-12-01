package server

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/abjelosevic88/pocket-homelab-contacts/internal/vcard"
	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
)

// The pocket:records contract (docs/records.md in pocket-homelab-core): a
// reader gets the person's own contacts and groups cut down to the listed
// fields, never a phone, an address, a note, a photo or the year of birth.
//
// RECORDS_FIXTURE=<file> writes the answer over this test data (Pocket
// Insights' fixture).
func TestRecordsContract(t *testing.T) {
	s, h := linkServer(t, map[string]string{"pcx_records": core.ScopeRecords, "pcx_export": core.ScopeMoveExport})
	alice := apiPerson(t, s, h, "alice@example.com", "Alice")
	bob := apiPerson(t, s, h, "bob@example.com", "Bob")

	ana := alice.create(vcard.Contact{Given: "Ana", Family: "Example", Org: "Example Studio", Title: "Designer",
		Emails:     []vcard.Field{{Label: "work", Value: "Ana@Example.com"}, {Label: "home", Value: "ana.home@example.org"}},
		Phones:     []vcard.Field{{Label: "mobile", Value: "+387 65 000 111"}},
		Addresses:  []vcard.Address{{Label: "home", Street: "Secret Street 7", City: "Hiddenville", Country: "Nowhere"}},
		IMs:        []vcard.Field{{Label: "telegram", Value: "@ana_secret_handle"}},
		Birthday:   "1990-04-12",
		Note:       "PRIVATE-NOTE met at the clinic",
		Categories: []string{"Friends", "Work"}})
	alice.create(vcard.Contact{Kind: "org", FN: "Example Bakery", Org: "Example Bakery",
		Emails: []vcard.Field{{Label: "work", Value: "orders@bakery.example.com"}}, Birthday: "--06-30"})
	alice.create(vcard.Contact{Given: "Marko", Family: "Sample", Emails: []vcard.Field{{Label: "home", Value: "marko@example.com"}}})
	alice.json("POST", "/api/v1/groups", map[string]any{"name": "Book club", "member_uids": []string{ana.UID}}, 201, nil)
	alice.json("POST", fmt.Sprintf("/api/v1/contacts/%d/interactions", ana.ID), map[string]any{"kind": "call", "note": "PRIVATE-INTERACTION talked about money"}, 201, nil)
	// bob's own contact, in a book he shares with alice: not hers to list
	bob.create(vcard.Contact{Given: "Bobs", Family: "Friend", Emails: []vcard.Field{{Label: "home", Value: "bobs.friend@example.com"}}})
	bob.json("POST", fmt.Sprintf("/api/v1/addressbooks/%d/shares", firstBook(bob).ID), map[string]any{"user_id": alice.user.ID, "role": "read"}, 200, nil)

	rec := &apiClient{t: t, h: h, token: "pcx_records"}
	code, body, _ := rec.raw("GET", core.RecordsPath, "", nil)
	if code != 200 {
		t.Fatalf("records: %d %s", code, body)
	}
	if f := os.Getenv("RECORDS_FIXTURE"); f != "" {
		if err := os.WriteFile(f, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out core.RecordList
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	if out.Format != "pocket-records/1" || !out.Filtered || !out.Full || out.Meta["schema_version"] != "1" || out.Meta["app"] != "pocket-contacts" {
		t.Fatalf("answer: %+v", out)
	}
	// every listed field is in the test data
	seen := map[string]map[string]bool{}
	n := map[string]int{}
	for _, c := range out.Changes {
		if seen[c.Kind] == nil {
			seen[c.Kind] = map[string]bool{}
		}
		n[c.Kind]++
		for _, p := range core.RecordPaths(c.Record) {
			seen[c.Kind][p] = true
		}
	}
	if n["contact"] != 3 || n["group"] != 1 {
		t.Fatalf("listed %v", n)
	}
	for kind, fields := range s.records().Contract() {
		for _, f := range fields {
			if !seen[kind][f] {
				t.Errorf("%s: listed field %s is in no record", kind, f)
			}
		}
		for p := range seen[kind] {
			if !strings.Contains(" "+strings.Join(fields, " ")+" ", " "+p+" ") {
				t.Errorf("%s: %s is sent but not listed", kind, p)
			}
		}
	}
	text := string(body)
	for _, want := range []string{`"ana@example.com"`, `"ana.home@example.org"`, `"Example Studio"`, `"04-12"`, `"06-30"`, `"Book club"`, `"Friends"`} {
		if !strings.Contains(text, want) {
			t.Errorf("records miss %s: %s", want, text)
		}
	}
	// nothing private, nothing of bob's
	for _, never := range []string{"PRIVATE-NOTE", "PRIVATE-INTERACTION", "000 111", "000111", "Secret Street", "Hiddenville", "ana_secret_handle",
		"1990", "Designer", "BEGIN:VCARD", "Bobs", "bobs.friend", "phones", "note"} {
		if strings.Contains(text, never) {
			t.Errorf("records send %q: %s", never, text)
		}
	}

	// pocket:records reaches the route and nothing else; move:export does not reach it
	for _, c := range []struct {
		tok, method, path string
		want              int
	}{
		{"pcx_records", "GET", core.RecordsPath, 200},
		{"pcx_records", "POST", core.RecordsPath, 405}, // GET only
		{"pcx_records", "GET", "/api/v1/export.vcf", 403},
		{"pcx_records", "GET", "/api/v1/export.csv", 403},
		{"pcx_records", "GET", core.PortablePath, 403},
		{"pcx_records", "GET", "/api/v1/contacts", 403},
		{"pcx_records", "GET", fmt.Sprintf("/api/v1/contacts/%d", ana.ID), 403},
		{"pcx_records", "GET", "/api/v1/pocket/search?q=ana", 403},
		{"pcx_export", "GET", core.RecordsPath, 403},
		{"pcx_export", "GET", "/api/v1/export.vcf", 200},
	} {
		cl := &apiClient{t: t, h: h, token: c.tok}
		if code, b := cl.call(c.method, c.path, nil); code != c.want {
			t.Errorf("%s %s %s → %d, want %d (%s)", c.tok, c.method, c.path, code, c.want, b)
		}
	}
	// the person's own session reads it too, and bob sees only his
	code, b := bob.call("GET", core.RecordsPath, nil)
	if code != 200 || !strings.Contains(string(b), "bobs.friend@example.com") || strings.Contains(string(b), "ana@example.com") {
		t.Errorf("bob's records: %d %s", code, b)
	}
}

func TestBirthdayMonthDay(t *testing.T) {
	for in, want := range map[string]string{"1990-04-12": "04-12", "--06-30": "06-30", "": "", "1990": ""} {
		if got := birthdayMonthDay(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}
