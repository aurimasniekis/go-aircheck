// Package normalize derives conservative identity keys for artists and
// tracks. Display values are preserved elsewhere; keys are only used to decide
// whether two observations refer to the same artist or track.
//
// The rules are intentionally minimal:
//   - Unicode is normalized to NFC so composed and decomposed forms match.
//   - Leading/trailing whitespace is trimmed and internal runs collapsed.
//   - Case is folded with Unicode full case folding.
//
// Nothing else is removed or rewritten: remix/edit/version suffixes,
// "feat." credits, punctuation and diacritics all remain part of the key, and
// collaborative artist strings ("A & B", "A x B") are never split.
package normalize

import (
	"strings"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

var folder = cases.Fold()

// Display trims, NFC-normalizes and collapses whitespace without changing
// case or content. It is used for the stored display value.
func Display(s string) string {
	s = norm.NFC.String(s)
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			space = true
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	return b.String()
}

// Key returns the identity key for a single name or title.
func Key(s string) string {
	// Folding can produce decomposed sequences, so normalize again afterwards.
	return norm.NFC.String(folder.String(Display(s)))
}

// TrackKey combines artist and title keys into a track identity.
func TrackKey(artist, title string) string {
	return Key(artist) + "\x1f" + Key(title)
}

// Search returns a key for finding a name however it was typed: folded, and
// without accents and punctuation, so "seimos medis" finds "Šeimos medis!".
// It is never an identity: different names can share one.
func Search(s string) string {
	s = norm.NFD.String(folder.String(Display(s)))
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Mn, r) || r == '\'' || r == '’':
			continue
		case !unicode.IsLetter(r) && !unicode.IsNumber(r):
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		if plain, ok := letters[r]; ok {
			b.WriteString(plain)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// letters are those Unicode does not decompose.
var letters = map[rune]string{'ł': "l", 'ø': "o", 'đ': "d", 'æ': "ae", 'œ': "oe", 'ı': "i", 'ß': "ss"}

// Slug returns s as a lower-case identifier of letters, digits and dashes.
func Slug(s string) string {
	var b strings.Builder
	for _, r := range Search(s) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' && b.Len() > 0:
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}
