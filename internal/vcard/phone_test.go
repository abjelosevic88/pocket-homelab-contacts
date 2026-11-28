package vcard

import "testing"

func TestNormalizePhone(t *testing.T) {
	cases := []struct {
		raw, region, want string
	}{
		{"065 333 733", "BA", "+387 65 333 733"},
		{"065333733", "BA", "+387 65 333 733"},
		{"051 379-910", "BA", "+387 51 379 910"},
		{"65 828 163", "BA", "+387 65 828 163"},
		{"00 387 65 529 502", "BA", "+387 65 529 502"},
		{"003850989780542", "BA", "+385 98 978 0542"},
		{"+38765477898", "BA", "+387 65 477 898"},
		{"+381642613901", "BA", "+381 64 261 3901"},
		{"+4917664079509", "BA", "+49 176 64079509"},
		{"8072", "BA", "8072"},
		{"065 333 733", "", "065 333 733"},
	}
	for _, tc := range cases {
		if got := NormalizePhone(tc.raw, tc.region); got != tc.want {
			t.Errorf("NormalizePhone(%q, %q) = %q, want %q", tc.raw, tc.region, got, tc.want)
		}
	}
}

func TestDedupePhones(t *testing.T) {
	in := []Field{
		{Label: "mobile", Value: "065 333 733"},
		{Label: "work", Value: "+387 65 333 733", Pref: true},
		{Label: "home", Value: "+387 51 379 910"},
	}
	out, changed := DedupePhones(in)
	if !changed || len(out) != 2 {
		t.Fatalf("got changed=%v len=%d (%+v)", changed, len(out), out)
	}
	if out[0].Value != "+387 65 333 733" || !out[0].Pref {
		t.Fatalf("expected international preferred phone kept, got %+v", out[0])
	}
}

func TestParseFreeText(t *testing.T) {
	sig := `
Marko Petrović
Senior Software Engineer | Acme Solutions d.o.o.
M: 065 123 456
E: marko@acme.ba
https://acme.ba
https://linkedin.com/in/markopetrovic
`
	ct := ParseFreeText(sig, "BA")
	if ct.Given != "Marko" || ct.Family != "Petrović" {
		t.Fatalf("name = %q %q", ct.Given, ct.Family)
	}
	if ct.Title != "Senior Software Engineer" || ct.Org != "Acme Solutions d.o.o." {
		t.Fatalf("work = %q @ %q", ct.Title, ct.Org)
	}
	if len(ct.Phones) != 1 || ct.Phones[0].Value != "+387 65 123 456" {
		t.Fatalf("phones = %+v", ct.Phones)
	}
	if len(ct.Emails) != 1 || ct.Emails[0].Value != "marko@acme.ba" {
		t.Fatalf("emails = %+v", ct.Emails)
	}
	if len(ct.URLs) != 1 || len(ct.Socials) != 1 {
		t.Fatalf("urls=%+v socials=%+v", ct.URLs, ct.Socials)
	}
}
