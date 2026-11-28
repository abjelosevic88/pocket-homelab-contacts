package vcard

import (
	"regexp"
	"strings"
)

// RegionCallingCodes maps ISO-3166-1 alpha-2 codes to their E.164 country calling code.
var RegionCallingCodes = map[string]string{
	"BA": "387", "RS": "381", "HR": "385", "ME": "382", "SI": "386", "MK": "389",
	"AT": "43", "DE": "49", "CH": "41", "GB": "44", "US": "1", "CA": "1",
	"NL": "31", "SE": "46", "IT": "39", "FR": "33", "ES": "34", "PL": "48",
	"CZ": "420", "SK": "421", "HU": "36", "RO": "40", "BG": "359", "GR": "30",
	"MT": "356", "AL": "355", "RU": "7", "UA": "380", "TR": "90", "AU": "61",
}

// knownCCs ordered longest-first for splitting E.164 numbers cleanly.
var knownCCs = []string{
	"387", "381", "385", "382", "386", "389", "356", "355", "359", "380", "420", "421",
	"49", "44", "43", "41", "39", "34", "33", "31", "46", "48", "36", "40", "30", "90", "61",
	"1", "7",
}

// trunkZeroCCs drop a redundant leading 0 right after the country code (e.g. 00385098... -> +38598...).
var trunkZeroCCs = map[string]bool{
	"387": true, "381": true, "385": true, "382": true, "386": true, "389": true,
	"43": true, "49": true, "41": true, "44": true, "31": true, "46": true, "33": true, "61": true,
}

// NormalizePhone turns a phone number into clean international format (+CC ...) using
// region (e.g. "BA") for local numbers. Short codes (< 7 digits) or unparseable strings
// are returned trimmed as-is.
func NormalizePhone(raw, region string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	// Preserve extensions / SIP / letters.
	if strings.ContainsAny(trimmed, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ;*#") {
		return trimmed
	}
	d := Digits(trimmed)
	bare := strings.TrimPrefix(d, "+")
	if len(bare) < 7 {
		return trimmed
	}

	cc := RegionCallingCodes[strings.ToUpper(strings.TrimSpace(region))]
	var e164 string // digits without leading +

	switch {
	case strings.HasPrefix(d, "+"):
		e164 = bare
	case strings.HasPrefix(bare, "00") && len(bare) >= 9:
		e164 = bare[2:]
	case strings.HasPrefix(bare, "0") && cc != "":
		if cc == "39" {
			// Italy keeps leading 0 on landlines.
			e164 = cc + bare
		} else {
			e164 = cc + strings.TrimLeft(bare, "0")
		}
	case cc != "":
		// Local number typed without trunk zero (e.g. "65 828 163" in BA -> +387 65 828 163).
		if strings.HasPrefix(bare, cc) && len(bare) >= len(cc)+7 {
			e164 = bare
		} else if len(bare) >= 7 && len(bare) <= 10 {
			e164 = cc + bare
		} else {
			return trimmed
		}
	default:
		return trimmed
	}

	// Fix redundant trunk zero right after country code (e.g. +385098... -> +38598...).
	for _, code := range knownCCs {
		if strings.HasPrefix(e164, code) && len(e164) > len(code)+6 {
			rest := e164[len(code):]
			if trunkZeroCCs[code] && strings.HasPrefix(rest, "0") && len(rest) >= 8 {
				rest = strings.TrimLeft(rest, "0")
			}
			return formatE164(code, rest)
		}
	}
	return "+" + e164
}

func formatE164(cc, rest string) string {
	if rest == "" {
		return "+" + cc
	}
	switch cc {
	case "1":
		if len(rest) == 10 {
			return "+1 " + rest[:3] + " " + rest[3:6] + " " + rest[6:]
		}
	case "387", "381", "385", "382", "386", "389":
		// Balkan 2-digit area/mobile prefix + groups of 3/3 or 3/4.
		if len(rest) == 8 {
			return "+" + cc + " " + rest[:2] + " " + rest[2:5] + " " + rest[5:]
		}
		if len(rest) == 9 {
			return "+" + cc + " " + rest[:2] + " " + rest[2:5] + " " + rest[5:]
		}
	case "49", "43", "44":
		if len(rest) >= 9 {
			return "+" + cc + " " + rest[:3] + " " + rest[3:]
		}
	}
	// Generic readable grouping: 2 or 3 then remainder in 3-4 digit chunks.
	if len(rest) >= 7 && len(rest) <= 10 {
		return "+" + cc + " " + rest[:2] + " " + rest[2:5] + " " + rest[5:]
	}
	return "+" + cc + " " + rest
}

// DedupePhones removes duplicate phone entries on the same contact (matched by PhoneKey),
// preferring international (+...) numbers and preserving Pref if any duplicate was preferred.
func DedupePhones(phones []Field) ([]Field, bool) {
	if len(phones) < 2 {
		return phones, false
	}
	out := make([]Field, 0, len(phones))
	idxByKey := map[string]int{}
	changed := false
	for _, f := range phones {
		k := PhoneKey(f.Value)
		if k == "" || len(k) < 6 {
			k = strings.ToLower(strings.TrimSpace(f.Value))
		}
		if prevIdx, ok := idxByKey[k]; ok {
			changed = true
			prev := out[prevIdx]
			// Prefer the international (+) representation when keeping one.
			if !strings.HasPrefix(strings.TrimSpace(prev.Value), "+") && strings.HasPrefix(strings.TrimSpace(f.Value), "+") {
				prev.Value = f.Value
			}
			if f.Pref {
				prev.Pref = true
			}
			if prev.Label == "" || prev.Label == "other" {
				if f.Label != "" {
					prev.Label = f.Label
				}
			}
			out[prevIdx] = prev
			continue
		}
		idxByKey[k] = len(out)
		out = append(out, f)
	}
	return out, changed
}

// DedupeEmails removes case-insensitive duplicate emails on the same contact.
func DedupeEmails(emails []Field) ([]Field, bool) {
	if len(emails) < 2 {
		return emails, false
	}
	out := make([]Field, 0, len(emails))
	idxByKey := map[string]int{}
	changed := false
	for _, f := range emails {
		k := strings.ToLower(strings.TrimSpace(f.Value))
		if k == "" {
			continue
		}
		if prevIdx, ok := idxByKey[k]; ok {
			changed = true
			if f.Pref {
				out[prevIdx].Pref = true
			}
			continue
		}
		idxByKey[k] = len(out)
		out = append(out, f)
	}
	return out, changed
}

var phoneOnlyNameRe = regexp.MustCompile(`^[\+\d\s\-().\/]+$`)

// IsPhoneOnlyName reports whether fn is just a phone number (no letters).
func IsPhoneOnlyName(fn string) bool {
	s := strings.TrimSpace(fn)
	if s == "" {
		return false
	}
	d := strings.TrimPrefix(Digits(s), "+")
	return len(d) >= 6 && phoneOnlyNameRe.MatchString(s)
}
