package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/abjelosevic88/pocket-homelab-contacts/internal/store"
	"github.com/abjelosevic88/pocket-homelab-contacts/internal/vcard"
)

// Google Contacts OAuth2 sync (via Google People API):
// Enabled when GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET are set.
// Stores the OAuth refresh token sealed in accounts.secret with kind="google".

const (
	googleAuthURL   = "https://accounts.google.com/o/oauth2/v2/auth"
	googleTokenURL  = "https://oauth2.googleapis.com/token"
	googlePeopleURL = "https://people.googleapis.com/v1/people/me/connections"
	googleUserURL   = "https://www.googleapis.com/oauth2/v2/userinfo"
)

func (s *Server) googleConfigured() bool {
	return s.cfg.GoogleClientID != "" && s.cfg.GoogleClientSecret != ""
}

func (s *Server) googleRedirectURI(r *http.Request) string {
	return s.appURL(r, "/api/v1/accounts/google/callback")
}

func (s *Server) handleGoogleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"configured":   s.googleConfigured(),
		"redirect_uri": s.googleRedirectURI(r),
	})
}

func (s *Server) handleGoogleStart(w http.ResponseWriter, r *http.Request) {
	if !s.googleConfigured() {
		writeErr(w, http.StatusBadRequest, "Google sync needs GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET in the server environment")
		return
	}
	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	if mode != "import" && mode != "read_only" {
		mode = "read_only"
	}
	state := store.RandomToken(16) + "|" + mode
	http.SetCookie(w, &http.Cookie{
		Name:     "pcon_gstate",
		Value:    state,
		Path:     "/",
		MaxAge:   600,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	})
	q := url.Values{
		"client_id":     {s.cfg.GoogleClientID},
		"redirect_uri":  {s.googleRedirectURI(r)},
		"response_type": {"code"},
		"scope":         {"https://www.googleapis.com/auth/contacts.readonly email"},
		"access_type":   {"offline"},
		"prompt":        {"consent"},
		"state":         {state},
	}
	http.Redirect(w, r, googleAuthURL+"?"+q.Encode(), http.StatusFound)
}

func (s *Server) handleGoogleCallback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := userFrom(ctx)
	fail := func(msg string) {
		http.Redirect(w, r, "/settings/accounts?google_err="+url.QueryEscape(msg), http.StatusFound)
	}
	if !s.googleConfigured() {
		fail("Google sync is not configured")
		return
	}
	if errMsg := r.URL.Query().Get("error"); errMsg != "" {
		fail("Google sign-in cancelled: " + errMsg)
		return
	}
	cookie, err := r.Cookie("pcon_gstate")
	state := r.URL.Query().Get("state")
	if err != nil || cookie.Value == "" || cookie.Value != state {
		fail("invalid OAuth state — try connecting again")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "pcon_gstate", Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	_, mode, _ := strings.Cut(state, "|")
	if mode != "import" && mode != "read_only" {
		mode = "read_only"
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		fail("missing authorization code")
		return
	}

	form := url.Values{
		"code":          {code},
		"client_id":     {s.cfg.GoogleClientID},
		"client_secret": {s.cfg.GoogleClientSecret},
		"redirect_uri":  {s.googleRedirectURI(r)},
		"grant_type":    {"authorization_code"},
	}
	res, err := s.http.PostForm(googleTokenURL, form)
	if err != nil {
		fail("could not reach Google: " + err.Error())
		return
	}
	defer res.Body.Close()
	var tok struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		Error        string `json:"error"`
		ErrorDesc    string `json:"error_description"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&tok); err != nil || tok.AccessToken == "" {
		fail(firstNonEmpty(tok.ErrorDesc, tok.Error, "could not exchange Google token"))
		return
	}
	if tok.RefreshToken == "" {
		tok.RefreshToken = tok.AccessToken
	}

	// Identify the Google email.
	email := "Google"
	if req, err := http.NewRequestWithContext(ctx, http.MethodGet, googleUserURL, nil); err == nil {
		req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		if ur, err := s.http.Do(req); err == nil {
			defer ur.Body.Close()
			var info struct {
				Email string `json:"email"`
			}
			if json.NewDecoder(io.LimitReader(ur.Body, 1<<16)).Decode(&info) == nil && info.Email != "" {
				email = info.Email
			}
		}
	}

	sealed, err := s.seal(tok.RefreshToken)
	if err != nil {
		fail("could not store token")
		return
	}

	// Reuse existing account for same Google email or create a new one.
	var acct *store.Account
	if existing, err := s.store.ListAccounts(ctx, u.ID); err == nil {
		for _, o := range existing {
			if o.Kind == "google" && strings.EqualFold(o.Username, email) {
				acct = o
				break
			}
		}
	}
	if acct == nil {
		acct = &store.Account{
			UserID: u.ID, Kind: "google", Name: "Google (" + email + ")", URL: "https://contacts.google.com",
			Username: email, Secret: sealed, HasSecret: true, Via: "direct", Mode: mode, Enabled: true, SyncMinutes: 60,
		}
		if err := s.store.SaveAccount(ctx, acct); err != nil {
			fail("could not save account")
			return
		}
		own, _ := s.store.OwnAddressBooks(ctx, u.ID)
		accID := acct.ID
		nb := &store.AddressBook{
			UserID: u.ID, Name: "Google Contacts", Color: syncPalette[len(own)%len(syncPalette)],
			Kind: "google", AccountID: &accID, RemoteHref: "google:people", ReadOnly: mode == "read_only",
		}
		if err := s.store.CreateAddressBook(ctx, nb); err != nil {
			fail("could not create Google address book")
			return
		}
		s.store.AddActivity(ctx, u.ID, nil, nil, "account_added", acct.Name, "google, "+mode)
	} else {
		acct.Secret, acct.HasSecret, acct.Mode, acct.Enabled = sealed, true, mode, true
		_ = s.store.SaveAccount(ctx, acct)
	}
	s.kickSync(acct.ID)
	s.touch()
	http.Redirect(w, r, "/settings/accounts?google=connected", http.StatusFound)
}

func (s *Server) googleAccessToken(ctx context.Context, a *store.Account) (string, error) {
	if !s.googleConfigured() {
		return "", errors.New("GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET are not set")
	}
	refresh, err := s.open(a.Secret)
	if err != nil {
		return "", err
	}
	form := url.Values{
		"client_id":     {s.cfg.GoogleClientID},
		"client_secret": {s.cfg.GoogleClientSecret},
		"refresh_token": {refresh},
		"grant_type":    {"refresh_token"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, googleTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := s.http.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var tok struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
		ErrorDesc   string `json:"error_description"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&tok); err != nil {
		return "", err
	}
	if tok.AccessToken == "" {
		return "", errors.New(firstNonEmpty(tok.ErrorDesc, tok.Error, "Google token refresh failed — reconnect Google"))
	}
	return tok.AccessToken, nil
}

type googlePerson struct {
	ResourceName string `json:"resourceName"`
	ETag         string `json:"etag"`
	Names        []struct {
		DisplayName string `json:"displayName"`
		GivenName   string `json:"givenName"`
		MiddleName  string `json:"middleName"`
		FamilyName  string `json:"familyName"`
		Prefix      string `json:"honorificPrefix"`
		Suffix      string `json:"honorificSuffix"`
	} `json:"names"`
	Nicknames []struct {
		Value string `json:"value"`
	} `json:"nicknames"`
	EmailAddresses []struct {
		Value string `json:"value"`
		Type  string `json:"type"`
	} `json:"emailAddresses"`
	PhoneNumbers []struct {
		Value string `json:"value"`
		Type  string `json:"type"`
	} `json:"phoneNumbers"`
	Organizations []struct {
		Name       string `json:"name"`
		Department string `json:"department"`
		Title      string `json:"title"`
	} `json:"organizations"`
	Birthdays []struct {
		Date struct {
			Year  int `json:"year"`
			Month int `json:"month"`
			Day   int `json:"day"`
		} `json:"date"`
	} `json:"birthdays"`
	Addresses []struct {
		Type          string `json:"type"`
		StreetAddress string `json:"streetAddress"`
		City          string `json:"city"`
		Region        string `json:"region"`
		PostalCode    string `json:"postalCode"`
		Country       string `json:"country"`
	} `json:"addresses"`
	Biographies []struct {
		Value string `json:"value"`
	} `json:"biographies"`
	URLs []struct {
		Value string `json:"value"`
		Type  string `json:"type"`
	} `json:"urls"`
}

func googlePersonToCard(p googlePerson) *vcard.Card {
	ct := vcard.Contact{Kind: "individual"}
	if len(p.Names) > 0 {
		n := p.Names[0]
		ct.FN, ct.Given, ct.Middle, ct.Family, ct.Prefix, ct.Suffix = n.DisplayName, n.GivenName, n.MiddleName, n.FamilyName, n.Prefix, n.Suffix
	}
	if len(p.Nicknames) > 0 {
		ct.Nickname = p.Nicknames[0].Value
	}
	if len(p.Organizations) > 0 {
		o := p.Organizations[0]
		ct.Org, ct.Department, ct.Title = o.Name, o.Department, o.Title
	}
	for i, e := range p.EmailAddresses {
		if strings.TrimSpace(e.Value) != "" {
			ct.Emails = append(ct.Emails, vcard.Field{Label: strings.ToLower(firstNonEmpty(e.Type, "home")), Value: e.Value, Pref: i == 0})
		}
	}
	for i, ph := range p.PhoneNumbers {
		if strings.TrimSpace(ph.Value) != "" {
			ct.Phones = append(ct.Phones, vcard.Field{Label: strings.ToLower(firstNonEmpty(ph.Type, "mobile")), Value: ph.Value, Pref: i == 0})
		}
	}
	for _, b := range p.Birthdays {
		if b.Date.Month > 0 && b.Date.Day > 0 {
			if b.Date.Year > 0 {
				ct.Birthday = fmt.Sprintf("%04d-%02d-%02d", b.Date.Year, b.Date.Month, b.Date.Day)
			} else {
				ct.Birthday = fmt.Sprintf("--%02d-%02d", b.Date.Month, b.Date.Day)
			}
			break
		}
	}
	for _, a := range p.Addresses {
		ct.Addresses = append(ct.Addresses, vcard.Address{
			Label: strings.ToLower(firstNonEmpty(a.Type, "home")), Street: a.StreetAddress, City: a.City, Region: a.Region, Postcode: a.PostalCode, Country: a.Country,
		})
	}
	for _, u := range p.URLs {
		if strings.TrimSpace(u.Value) != "" {
			ct.URLs = append(ct.URLs, vcard.Field{Label: strings.ToLower(firstNonEmpty(u.Type, "homepage")), Value: u.Value})
		}
	}
	if len(p.Biographies) > 0 {
		ct.Note = p.Biographies[0].Value
	}
	ct.Clean()
	uid := "google-" + strings.TrimPrefix(p.ResourceName, "people/")
	return vcard.New(uid, ct)
}

func (s *Server) syncGoogleAccount(ctx context.Context, a *store.Account) error {
	token, err := s.googleAccessToken(ctx, a)
	if err != nil {
		return err
	}
	books, err := s.store.AddressBooksOfAccount(ctx, a.ID)
	if err != nil || len(books) == 0 {
		return errors.New("no Google address book found")
	}
	ab := books[0]
	fields := "names,nicknames,emailAddresses,phoneNumbers,organizations,birthdays,addresses,biographies,urls"
	pageToken := ""
	seen := map[string]bool{}
	for {
		q := url.Values{"personFields": {fields}, "pageSize": {"500"}}
		if pageToken != "" {
			q.Set("pageToken", pageToken)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, googlePeopleURL+"?"+q.Encode(), nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := s.http.Do(req)
		if err != nil {
			return err
		}
		var page struct {
			Connections   []googlePerson `json:"connections"`
			NextPageToken string         `json:"nextPageToken"`
			Error         *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		decErr := json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(&page)
		res.Body.Close()
		if decErr != nil {
			return decErr
		}
		if page.Error != nil {
			return errors.New(page.Error.Message)
		}
		for _, p := range page.Connections {
			card := googlePersonToCard(p)
			if card.Contact().DisplayName() == "" {
				continue
			}
			seen[p.ResourceName] = true
			existing, _ := s.store.GetContactByRemote(ctx, ab.ID, p.ResourceName)
			if existing != nil && existing.RemoteETag == p.ETag && p.ETag != "" {
				continue
			}
			href := ""
			if existing != nil {
				href = existing.Href
			}
			_, _, _ = s.store.SaveContact(ctx, store.ContactWrite{
				AddressBookID: ab.ID, Href: href, VCF: card.String(), Source: "remote",
				Actor: a.UserID, FromRemote: true, RemoteHref: p.ResourceName, RemoteETag: p.ETag,
			})
		}
		if page.NextPageToken == "" {
			break
		}
		pageToken = page.NextPageToken
	}
	// Remove contacts deleted on Google when mirroring.
	if a.Mode == "read_only" {
		if existing, err := s.store.ListContacts(ctx, ab.ID); err == nil {
			for _, e := range existing {
				if e.RemoteHref != "" && !seen[e.RemoteHref] {
					_ = s.store.DeleteContact(ctx, e, store.DeleteContactOpts{Actor: a.UserID, FromRemote: true, KeepCopy: true})
				}
			}
		}
	}
	if a.Mode == "import" {
		a.Mode = "off"
		_, _ = s.store.DB.ExecContext(ctx, `UPDATE addressbooks SET read_only = 0 WHERE account_id = ?`, a.ID)
	}
	a.LastSyncAt = store.Now()
	a.LastError = ""
	_ = s.store.SaveAccount(ctx, a)
	s.touch()
	return nil
}

// Keep unused time import guarded if refactored.
var _ = time.Second
