package vcard

import (
	"regexp"
	"strings"
)

var (
	reEmail   = regexp.MustCompile(`(?i)[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}`)
	reURL     = regexp.MustCompile(`(?i)\b(?:https?://|www\.)[^\s<>()]+`)
	rePhone   = regexp.MustCompile(`(?:\+|00)?\d[\d\s\-()./]{6,}\d`)
	reTitleKw = regexp.MustCompile(`(?i)\b(ceo|cto|cfo|coo|founder|co-founder|owner|director|manager|engineer|developer|designer|consultant|lead|head|vp|president|architect|analyst|lawyer|attorney|doctor|professor|specialist|coordinator|partner|sales|marketing|support|admin)\b`)
	reOrgKw   = regexp.MustCompile(`(?i)\b(d\.o\.o\.?|doo|inc\.?|llc|ltd\.?|gmbh|ag|s\.r\.o\.?|corp\.?|company|studio|labs|group|solutions|systems|bank|banka|agency|consulting|tech|technologies|media|clinic|klinika|hotel|apartman|servis|shop|store|cafe|bar|restoran|pivnica)\b`)
)

// ParseFreeText extracts structured contact fields from an email signature,
// business card OCR output, or pasted contact text.
func ParseFreeText(raw, phoneRegion string) Contact {
	ct := Contact{Kind: "individual"}
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")

	seenEmails := map[string]bool{}
	seenPhones := map[string]bool{}
	seenURLs := map[string]bool{}
	var leftover []string

	for _, line := range strings.Split(raw, "\n") {
		l := strings.TrimSpace(line)
		if l == "" || strings.Trim(l, "-_=•|·—–") == "" {
			continue
		}
		rest := l
		// Emails
		for _, m := range reEmail.FindAllString(l, -1) {
			low := strings.ToLower(m)
			if !seenEmails[low] {
				seenEmails[low] = true
				label := "work"
				if strings.HasSuffix(low, "@gmail.com") || strings.HasSuffix(low, "@yahoo.com") || strings.HasSuffix(low, "@hotmail.com") || strings.HasSuffix(low, "@icloud.com") {
					label = "home"
				}
				ct.Emails = append(ct.Emails, Field{Label: label, Value: m, Pref: len(ct.Emails) == 0})
			}
			rest = strings.ReplaceAll(rest, m, " ")
		}
		// URLs & social links
		for _, u := range reURL.FindAllString(rest, -1) {
			uClean := strings.TrimRight(u, ".,;:)")
			low := strings.ToLower(uClean)
			if !seenURLs[low] {
				seenURLs[low] = true
				switch {
				case strings.Contains(low, "linkedin.com"):
					ct.Socials = append(ct.Socials, Field{Label: "linkedin", Value: uClean})
				case strings.Contains(low, "github.com"):
					ct.Socials = append(ct.Socials, Field{Label: "github", Value: uClean})
				case strings.Contains(low, "instagram.com"):
					ct.Socials = append(ct.Socials, Field{Label: "instagram", Value: uClean})
				case strings.Contains(low, "twitter.com") || strings.Contains(low, "x.com"):
					ct.Socials = append(ct.Socials, Field{Label: "twitter", Value: uClean})
				default:
					ct.URLs = append(ct.URLs, Field{Label: "work", Value: uClean})
				}
			}
			rest = strings.ReplaceAll(rest, u, " ")
		}
		// Phones
		for _, p := range rePhone.FindAllString(rest, -1) {
			pClean := strings.TrimSpace(p)
			digits := strings.TrimPrefix(Digits(pClean), "+")
			if len(digits) < 7 || len(digits) > 16 {
				continue
			}
			// Avoid matching dates like 2026-11-28 or 12.05.1990
			if regexp.MustCompile(`^\d{4}[-/.]\d{2}[-/.]\d{2}$|^\d{2}[-/.]\d{2}[-/.]\d{4}$`).MatchString(pClean) {
				continue
			}
			key := PhoneKey(pClean)
			if !seenPhones[key] {
				seenPhones[key] = true
				val := pClean
				if phoneRegion != "" || strings.HasPrefix(pClean, "+") || strings.HasPrefix(pClean, "00") {
					val = NormalizePhone(pClean, phoneRegion)
				}
				label := "mobile"
				lowLine := strings.ToLower(l)
				if strings.Contains(lowLine, "fax") {
					label = "work fax"
				} else if strings.Contains(lowLine, "office") || strings.Contains(lowLine, "work") || strings.Contains(lowLine, "tel") {
					label = "work"
				}
				ct.Phones = append(ct.Phones, Field{Label: label, Value: val, Pref: len(ct.Phones) == 0})
			}
			rest = strings.ReplaceAll(rest, p, " ")
		}

		// Strip common field prefixes ("M:", "T:", "E:", "Tel:", "Email:", "Web:", etc.)
		rest = regexp.MustCompile(`(?i)\b(tel|phone|mob|mobile|cell|fax|email|e-mail|mail|web|www|m|t|e|w|p)\s*[:.]\s*`).ReplaceAllString(rest, " ")
		rest = strings.TrimSpace(strings.Trim(rest, "|•·,/:-"))
		if rest != "" {
			leftover = append(leftover, rest)
		}
	}

	// Assign leftover text lines to Name, Title, Org.
	for _, line := range leftover {
		// Split "Title | Company" or "Title at Company"
		if ct.FN != "" && ct.Title == "" && ct.Org == "" {
			if parts := strings.Split(line, "|"); len(parts) == 2 {
				p0, p1 := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
				if reTitleKw.MatchString(p0) {
					ct.Title, ct.Org = p0, p1
					continue
				}
				if reTitleKw.MatchString(p1) {
					ct.Org, ct.Title = p0, p1
					continue
				}
			}
		}
		if ct.FN == "" && !reOrgKw.MatchString(line) && !reTitleKw.MatchString(line) && len(strings.Fields(line)) <= 4 {
			ct.FN = line
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				ct.Given = parts[0]
				ct.Family = strings.Join(parts[1:], " ")
			} else if len(parts) == 1 {
				ct.Given = parts[0]
			}
			continue
		}
		if ct.Title == "" && reTitleKw.MatchString(line) {
			ct.Title = line
			continue
		}
		if ct.Org == "" && (reOrgKw.MatchString(line) || ct.FN != "") {
			ct.Org = line
			continue
		}
	}
	if ct.FN == "" && ct.Org != "" {
		ct.Kind = "org"
		ct.FN = ct.Org
	}
	ct.Clean()
	return ct
}

// LikelyCompany reports whether a contact stored as an individual looks like a company/service.
func LikelyCompany(fn, org string) bool {
	if strings.TrimSpace(org) != "" && strings.EqualFold(strings.TrimSpace(fn), strings.TrimSpace(org)) {
		return true
	}
	return reOrgKw.MatchString(fn)
}
