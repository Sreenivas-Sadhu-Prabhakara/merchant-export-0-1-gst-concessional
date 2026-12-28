package concession

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Every amount in this package is an exact integer. Money is in paise; a
// quantity is in thousandths of the unit it is counted in (so 1,250.5 kg is
// 1250500). Nothing is held in a binary float.

const (
	MaxPaise = 1_000_000_000_000_00 // Rs 10 lakh crore: far above any one order line
	MaxMilli = 1_000_000_000_000    // a thousand million units in one line
)

// A comma is accepted only as a well-formed thousands separator: the Indian
// grouping (1,00,000 or 12,34,567.50) or the international one (100,000 or
// 1,234,567.50). Anything else ("1,5", "80,50", "1,00,00") is refused, because
// stripping it would silently turn a decimal comma into a number ten or a
// hundred times larger.
var (
	indianGroups = regexp.MustCompile(`^[0-9]{1,2}(,[0-9]{2})*,[0-9]{3}$`)
	intlGroups   = regexp.MustCompile(`^[0-9]{1,3}(,[0-9]{3})+$`)
	digitsOnly   = regexp.MustCompile(`^[0-9]+$`)
)

// ParseDecimal reads a non-negative decimal a person typed into an integer
// scaled by 10^places, exactly. More decimals than the unit carries are
// refused rather than rounded, so a typed figure is never silently changed.
func ParseDecimal(raw string, places int) (int64, error) {
	s := strings.TrimSpace(raw)
	for _, prefix := range []string{"₹", "Rs.", "Rs", "INR"} {
		if strings.HasPrefix(s, prefix) {
			s = strings.TrimSpace(s[len(prefix):])
			break
		}
	}
	if s == "" {
		return 0, errors.New("a number is needed")
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%q is negative; this tool takes only amounts and quantities of zero or more", raw)
	}
	whole, frac, hasPoint := strings.Cut(s, ".")
	if strings.Contains(frac, ",") || strings.Contains(frac, ".") {
		return 0, fmt.Errorf("%q is not a number this tool can read: after the decimal point only digits may follow", raw)
	}
	if strings.Contains(whole, ",") {
		if !indianGroups.MatchString(whole) && !intlGroups.MatchString(whole) {
			return 0, fmt.Errorf("%q is not a number this tool can read: a comma is accepted only between groups of digits, as in 1,00,000 or 100,000. For a decimal, use a point (1.5, not 1,5)", raw)
		}
		whole = strings.ReplaceAll(whole, ",", "")
	}
	if whole == "" {
		whole = "0"
		if !hasPoint || frac == "" {
			return 0, fmt.Errorf("%q is not a number", raw)
		}
	}
	if !digitsOnly.MatchString(whole) || (frac != "" && !digitsOnly.MatchString(frac)) {
		return 0, fmt.Errorf("%q is not a plain number", raw)
	}
	if hasPoint && frac == "" {
		return 0, fmt.Errorf("%q ends in a decimal point; type the digits after it, or leave the point out", raw)
	}
	if len(frac) > places {
		if places == 0 {
			return 0, fmt.Errorf("%q must be a whole number", raw)
		}
		return 0, fmt.Errorf("%q has more than %d decimal places; type it as it appears on the paper, to at most %d", raw, places, places)
	}
	if len(whole) > 15 {
		return 0, fmt.Errorf("%q is too large", raw)
	}
	frac += strings.Repeat("0", places-len(frac))
	v, err := strconv.ParseInt(whole+frac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not a number", raw)
	}
	return v, nil
}

// ParsePaise reads rupees with up to two decimals into paise.
func ParsePaise(raw string) (int64, error) {
	v, err := ParseDecimal(raw, 2)
	if err != nil {
		return 0, err
	}
	if v > MaxPaise {
		return 0, fmt.Errorf("%s is larger than this tool accepts for one line", strings.TrimSpace(raw))
	}
	return v, nil
}

// ParseQty reads a quantity with up to three decimals into thousandths.
func ParseQty(raw string) (int64, error) {
	v, err := ParseDecimal(raw, 3)
	if err != nil {
		return 0, err
	}
	if v > MaxMilli {
		return 0, fmt.Errorf("%s is a larger quantity than this tool accepts for one line", strings.TrimSpace(raw))
	}
	return v, nil
}

// TaxAt is the tax at a rate in basis points (1 bp = 0.01 per cent) on a
// value in paise, rounded half up to the paisa. 0.05 per cent is 5 bp.
func TaxAt(valuePaise, bps int64) int64 {
	return (valuePaise*bps + 5000) / 10000
}

// Share is value × part ÷ whole, rounded half up to the paisa: the taxable
// value of the part of an invoice line that was not exported in time.
func Share(valuePaise, part, whole int64) int64 {
	if whole <= 0 || part <= 0 {
		return 0
	}
	if part >= whole {
		return valuePaise
	}
	// value ≤ 1e14 and part < whole ≤ 1e12 could overflow int64, so split.
	q, r := valuePaise/whole, valuePaise%whole
	return q*part + (r*part+whole/2)/whole
}

// FormatPaise writes paise as rupees with Indian digit grouping:
// 123456789 → "₹12,34,567.89".
func FormatPaise(p int64) string {
	sign := ""
	if p < 0 {
		sign, p = "-", -p
	}
	return fmt.Sprintf("%s₹%s.%02d", sign, group(p/100), p%100)
}

// PlainPaise writes paise as a plain decimal a form can take back: "4500.00".
func PlainPaise(p int64) string { return fmt.Sprintf("%d.%02d", p/100, p%100) }

// FormatQty writes thousandths with Indian grouping and no trailing zeros:
// 1250500 → "1,250.5".
func FormatQty(m int64) string {
	out := group(m / 1000)
	if rest := m % 1000; rest != 0 {
		out += strings.TrimRight(fmt.Sprintf(".%03d", rest), "0")
	}
	return out
}

// PlainQty is FormatQty without grouping, for a form field.
func PlainQty(m int64) string {
	out := strconv.FormatInt(m/1000, 10)
	if rest := m % 1000; rest != 0 {
		out += strings.TrimRight(fmt.Sprintf(".%03d", rest), "0")
	}
	return out
}

// FormatBps writes basis points as a percentage: 5 → "0.05%".
func FormatBps(bps int64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%d.%02d", bps/100, bps%100), "0"), ".") + "%"
}

// group writes n the Indian way: last three digits, then pairs.
func group(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	head, tail := s[:len(s)-3], s[len(s)-3:]
	var parts []string
	for len(head) > 2 {
		parts = append([]string{head[len(head)-2:]}, parts...)
		head = head[:len(head)-2]
	}
	parts = append([]string{head}, parts...)
	return strings.Join(parts, ",") + "," + tail
}
