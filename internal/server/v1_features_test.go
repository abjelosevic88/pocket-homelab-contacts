package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abjelosevic88/pocket-homelab-contacts/internal/vcard"
)

func TestCleanupPhonesAndHealth(t *testing.T) {
	s, h := apiServer(t)
	alice := apiPerson(t, s, h, "alice@example.com", "Alice")

	// Local number + duplicate on same card
	c1 := alice.create(vcard.Contact{
		Given: "Marko", Family: "Test",
		Phones: []vcard.Field{
			{Label: "mobile", Value: "065 333 733"},
			{Label: "work", Value: "+38765333733"},
		},
	})
	// Phone-as-name + empty card + duplicate single-word names + business
	alice.create(vcard.Contact{FN: "+38765111222", Phones: []vcard.Field{{Label: "mobile", Value: "+38765111222"}}})
	alice.create(vcard.Contact{Given: "Empty", Family: "Card"})
	alice.create(vcard.Contact{Given: "Zoran", Phones: []vcard.Field{{Label: "mobile", Value: "+38765999001"}}})
	alice.create(vcard.Contact{Given: "Zoran", Phones: []vcard.Field{{Label: "mobile", Value: "+38765999002"}}})
	alice.create(vcard.Contact{FN: "Acme d.o.o.", Phones: []vcard.Field{{Label: "work", Value: "+38751222333"}}})

	var plan struct {
		Region string `json:"region"`
		Items  []struct {
			Contact Summary `json:"contact"`
			Deduped int     `json:"deduped"`
		} `json:"items"`
	}
	alice.json("GET", "/api/v1/cleanup/phones?region=BA", nil, 200, &plan)
	if len(plan.Items) == 0 {
		t.Fatalf("expected phone cleanup candidates, got none")
	}

	var applied struct {
		Updated       int `json:"updated"`
		PhonesChanged int `json:"phones_changed"`
		Deduped       int `json:"deduped"`
	}
	alice.json("POST", "/api/v1/cleanup/phones", map[string]any{"ids": []int64{c1.ID}, "region": "BA"}, 200, &applied)
	if applied.Updated != 1 || applied.Deduped != 1 {
		t.Fatalf("apply phones = %+v", applied)
	}
	var got ContactView
	alice.json("GET", "/api/v1/contacts/"+itoa64(c1.ID), nil, 200, &got)
	if len(got.Card.Phones) != 1 || got.Card.Phones[0].Value != "+387 65 333 733" {
		t.Fatalf("normalized phones = %+v", got.Card.Phones)
	}

	var health struct {
		PhoneAsName          []Summary         `json:"phone_as_name"`
		Empty                []Summary         `json:"empty"`
		DuplicateSingleNames []singleNameGroup `json:"duplicate_single_names"`
		LikelyCompanies      []Summary         `json:"likely_companies"`
	}
	alice.json("GET", "/api/v1/cleanup/health", nil, 200, &health)
	if len(health.PhoneAsName) != 1 || len(health.Empty) != 1 || len(health.DuplicateSingleNames) != 1 || len(health.LikelyCompanies) != 1 {
		t.Fatalf("health = %+v", health)
	}
}

func TestKeepInTouchAndInteractionsAndMerge(t *testing.T) {
	s, h := apiServer(t)
	alice := apiPerson(t, s, h, "alice@example.com", "Alice")
	c1 := alice.create(vcard.Contact{Given: "Ana", Family: "Babic", Phones: []vcard.Field{{Label: "mobile", Value: "+387 65 111 222"}}})
	c2 := alice.create(vcard.Contact{Given: "Ana", Family: "Babic", Emails: []vcard.Field{{Label: "home", Value: "ana@example.com"}}})

	// Set cadence on c2 and log an interaction
	alice.json("PUT", "/api/v1/contacts/"+itoa64(c2.ID)+"/cadence", map[string]any{"cadence_days": 30}, 200, nil)
	var kit struct {
		DueCount int               `json:"due_count"`
		Items    []KeepInTouchItem `json:"items"`
	}
	alice.json("GET", "/api/v1/keep-in-touch", nil, 200, &kit)
	if kit.DueCount != 1 || len(kit.Items) != 1 {
		t.Fatalf("expected 1 due contact, got %+v", kit)
	}

	var logged struct {
		Interaction struct {
			ID int64 `json:"id"`
		} `json:"interaction"`
	}
	alice.json("POST", "/api/v1/contacts/"+itoa64(c2.ID)+"/interactions", map[string]any{"kind": "call", "note": "Caught up over coffee"}, 201, &logged)
	alice.json("GET", "/api/v1/keep-in-touch", nil, 200, &kit)
	if kit.DueCount != 0 {
		t.Fatalf("expected 0 due after logging check-in, got %+v", kit)
	}

	// Merge preview + merge c2 into c1; CRM cadence and interaction must carry over!
	var prev map[string]any
	alice.json("POST", "/api/v1/duplicates/preview", map[string]any{"ids": []int64{c1.ID, c2.ID}, "primary_id": c1.ID}, 200, &prev)
	var merged ContactView
	alice.json("POST", "/api/v1/duplicates/merge", map[string]any{"ids": []int64{c1.ID, c2.ID}, "primary_id": c1.ID}, 200, &merged)
	if merged.CadenceDays != 30 || merged.LastContactedAt == "" {
		t.Fatalf("CRM state did not carry over on merge: %+v", merged)
	}
	var ints []map[string]any
	alice.json("GET", "/api/v1/contacts/"+itoa64(c1.ID)+"/interactions", nil, 200, &ints)
	if len(ints) != 1 {
		t.Fatalf("expected 1 carried interaction, got %d", len(ints))
	}
}

func TestCompaniesReciprocalViewsCSVGroupsAndParseText(t *testing.T) {
	s, h := apiServer(t)
	alice := apiPerson(t, s, h, "alice@example.com", "Alice")
	c1 := alice.create(vcard.Contact{Given: "Ivan", Family: "Horvat", Org: "WiseStack", Title: "CTO", Related: []vcard.Field{{Label: "spouse", Value: "Maja Horvat"}}})
	c2 := alice.create(vcard.Contact{Given: "Maja", Family: "Horvat", Org: "WiseStack", Title: "Designer"})

	// Companies
	var comps []CompanyGroup
	alice.json("GET", "/api/v1/companies", nil, 200, &comps)
	if len(comps) != 1 || comps[0].Count != 2 {
		t.Fatalf("companies = %+v", comps)
	}

	// Reciprocal link
	var updated ContactView
	alice.json("POST", "/api/v1/contacts/"+itoa64(c1.ID)+"/link-related", map[string]any{"target_id": c2.ID, "label": "spouse"}, 200, &updated)
	if len(updated.Card.Related) != 1 || updated.Card.Related[0].Value != "Ivan Horvat" {
		t.Fatalf("reciprocal related = %+v", updated.Card.Related)
	}

	// Saved smart lists
	var view struct {
		ID int64 `json:"id"`
	}
	alice.json("POST", "/api/v1/views", map[string]any{"name": "WiseStack team", "filters": json.RawMessage(`{"org":"WiseStack"}`)}, 201, &view)
	var views []map[string]any
	alice.json("GET", "/api/v1/views", nil, 200, &views)
	if len(views) != 1 {
		t.Fatalf("views = %+v", views)
	}
	alice.json("DELETE", "/api/v1/views/"+itoa64(view.ID), nil, 204, nil)

	// CSV export
	req := httptest.NewRequest("GET", "/api/v1/export.csv", nil)
	req.Header.Set("Authorization", "Bearer "+alice.token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Ivan Horvat") || !strings.Contains(rec.Body.String(), "WiseStack") {
		t.Fatalf("csv export status=%d body=%q", rec.Code, rec.Body.String())
	}

	// Apple Groups CRUD
	var grp struct {
		UID   string `json:"uid"`
		Count int    `json:"count"`
	}
	alice.json("POST", "/api/v1/groups", map[string]any{"name": "Family", "member_uids": []string{c1.UID}}, 201, &grp)
	if grp.UID == "" || grp.Count != 1 {
		t.Fatalf("create group = %+v", grp)
	}
	alice.json("PUT", "/api/v1/groups/"+grp.UID, map[string]any{"name": "Close Family", "add_uids": []string{c2.UID}}, 200, &grp)
	if grp.Count != 2 {
		t.Fatalf("update group = %+v", grp)
	}
	alice.json("DELETE", "/api/v1/groups/"+grp.UID, nil, 204, nil)

	// Parse signature text
	var parsed struct {
		Card vcard.Contact `json:"card"`
	}
	alice.json("POST", "/api/v1/import/parse-text", map[string]any{"text": "Petar Petrovic\nCEO | Studio Plus d.o.o.\npetar@studio.ba\n+387 65 222 333"}, 200, &parsed)
	if parsed.Card.Given != "Petar" || len(parsed.Card.Emails) != 1 || len(parsed.Card.Phones) != 1 {
		t.Fatalf("parsed = %+v", parsed.Card)
	}

	// Settings: my_card_id & messengers
	alice.json("PUT", "/api/v1/settings", map[string]any{"my_card_id": c1.ID, "messengers": []string{"whatsapp", "telegram"}}, 200, nil)
	var sr struct {
		Settings struct {
			MyCardID   int64    `json:"my_card_id"`
			Messengers []string `json:"messengers"`
		} `json:"settings"`
	}
	alice.json("GET", "/api/v1/settings", nil, 200, &sr)
	if sr.Settings.MyCardID != c1.ID || len(sr.Settings.Messengers) != 2 {
		t.Fatalf("settings = %+v", sr.Settings)
	}
}

func itoa64(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
