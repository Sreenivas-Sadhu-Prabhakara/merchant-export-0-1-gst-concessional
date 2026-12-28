package concession

import (
	"fmt"
	"regexp"
	"strings"
)

// The shipping bill must carry the supplier's GSTIN (condition (iii)), so a
// GSTIN typed with one wrong character is not a cosmetic slip: it is the
// condition failing. Every GSTIN is checked for shape and for its check digit.

var gstinShape = regexp.MustCompile(`^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][1-9A-Z][0-9A-Z][0-9A-Z]$`)

const base36 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// NormaliseGSTIN upper-cases and removes spaces, so "27aapfu 0939f1zv" and
// "27AAPFU0939F1ZV" are the same supplier.
func NormaliseGSTIN(raw string) string {
	return strings.ToUpper(strings.Join(strings.Fields(raw), ""))
}

// GSTINCheckChar is the 15th character a GSTIN must end in, worked from the
// first fourteen: each character's base-36 value times a factor alternating
// 1, 2; the quotient and remainder of each product by 36 summed; the check is
// what brings the sum to a multiple of 36.
func GSTINCheckChar(first14 string) byte {
	sum := 0
	for i := 0; i < 14; i++ {
		v := strings.IndexByte(base36, first14[i])
		p := v * (1 + i%2)
		sum += p/36 + p%36
	}
	return base36[(36-sum%36)%36]
}

// ValidateGSTIN returns the normalised GSTIN or says exactly what is wrong.
func ValidateGSTIN(raw, whose string) (string, error) {
	g := NormaliseGSTIN(raw)
	if g == "" {
		return "", fmt.Errorf("the %s GSTIN is needed: both sides of a 0.1%% supply must be registered", whose)
	}
	if len(g) != 15 {
		return "", fmt.Errorf("the %s GSTIN %q has %d characters; a GSTIN has 15", whose, g, len(g))
	}
	if !gstinShape.MatchString(g) {
		return "", fmt.Errorf("the %s GSTIN %q is not in the shape of a GSTIN (2-digit State code, 10-character PAN, entity number, two more characters)", whose, g)
	}
	if sc := g[:2]; sc < "01" || (sc > "38" && sc != "97") {
		return "", fmt.Errorf("the %s GSTIN %q starts with %s, which is not a State or Union territory code", whose, g, sc)
	}
	if want := GSTINCheckChar(g[:14]); g[14] != want {
		return "", fmt.Errorf("the %s GSTIN %q fails its check digit (it should end in %c if the first 14 characters are right): one character is probably mistyped", whose, g, want)
	}
	return g, nil
}

// Key reduces a document number to what identifies it, so "INV-001",
// "inv 001" and "INV/001" are recognised as the same invoice: case, spaces and
// punctuation removed.
func Key(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(raw) {
		if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') {
			b.WriteRune(r)
		}
	}
	return b.String()
}
