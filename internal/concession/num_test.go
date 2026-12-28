package concession

import (
	"strings"
	"testing"
)

func TestParseDecimalCommas(t *testing.T) {
	ok := map[string]int64{
		"1,00,000":     10000000, // Indian grouping, paise
		"100,000":      10000000, // international grouping
		"12,34,567.50": 123456750,
		"1,234,567.5":  123456750,
		"4500":         450000,
		"₹ 2,50,000":   25000000,
		"Rs. 99.99":    9999,
		".5":           50,
		"0":            0,
	}
	for in, want := range ok {
		got, err := ParseDecimal(in, 2)
		if err != nil || got != want {
			t.Errorf("ParseDecimal(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	// A decimal comma or a misplaced group is refused, never read as a number
	// ten or a hundred times larger, and the message quotes what was typed.
	for _, in := range []string{"1,5", "80,50", "1,00,00", "10,0000", "1,000,00", "1.000,50", "12,", ",500", "-5", "1.2.3", "abc", "", "5."} {
		got, err := ParseDecimal(in, 2)
		if err == nil {
			t.Errorf("ParseDecimal(%q) = %d, want an error", in, got)
			continue
		}
		if in != "" && !strings.Contains(err.Error(), in) {
			t.Errorf("ParseDecimal(%q) error %q does not quote what was typed", in, err)
		}
	}
	if _, err := ParseDecimal("1.2345", 3); err == nil {
		t.Error("four decimals for a 3-place quantity must be refused, not rounded")
	}
}

func TestQuantitiesAndMoneyFormat(t *testing.T) {
	q, err := ParseQty("1,250.5")
	if err != nil || q != 1250500 {
		t.Fatalf("ParseQty = %d, %v", q, err)
	}
	if FormatQty(q) != "1,250.5" || PlainQty(q) != "1250.5" {
		t.Errorf("FormatQty %q PlainQty %q", FormatQty(q), PlainQty(q))
	}
	if got := FormatPaise(123456789); got != "₹12,34,567.89" {
		t.Errorf("FormatPaise = %q", got)
	}
	if FormatBps(5) != "0.05%" || FormatBps(10) != "0.1%" {
		t.Errorf("FormatBps %q %q", FormatBps(5), FormatBps(10))
	}
}

func TestTaxAtRoundsHalfUpToThePaisa(t *testing.T) {
	cases := []struct{ value, bps, want int64 }{
		{100000000, 5, 50000},   // Rs 10,00,000 at 0.05% = Rs 500.00
		{100000000, 10, 100000}, // at 0.1% = Rs 1,000.00
		{1000000, 5, 500},       // Rs 10,000 at 0.05% = Rs 5.00
		{10000, 5, 5},           // Rs 100 at 0.05% = 5 paise
		{1000, 5, 1},            // Rs 10: 0.5 paisa rounds up to 1
		{999, 5, 0},             // 0.4995 paisa rounds down
		{1234567, 10, 1235},     // Rs 12,345.67 at 0.1% = 12.34567 → Rs 12.35
	}
	for _, c := range cases {
		if got := TaxAt(c.value, c.bps); got != c.want {
			t.Errorf("TaxAt(%d, %d) = %d, want %d", c.value, c.bps, got, c.want)
		}
	}
}

func TestShare(t *testing.T) {
	// Rs 1,00,000 for 3 units, 1 unit unexported: 33,333.333 → 33,333.33
	if got := Share(10000000, 1000, 3000); got != 3333333 {
		t.Errorf("Share = %d", got)
	}
	// Rs 1,00,000 for 3 units, 2 unexported: 66,666.667 → 66,666.67
	if got := Share(10000000, 2000, 3000); got != 6666667 {
		t.Errorf("Share = %d", got)
	}
	if Share(500, 0, 10) != 0 || Share(500, 10, 10) != 500 {
		t.Error("Share edges")
	}
	// No overflow at the top of the range.
	if got := Share(MaxPaise, MaxMilli-1, MaxMilli); got <= 0 || got > MaxPaise {
		t.Errorf("Share overflowed: %d", got)
	}
}

func TestGSTIN(t *testing.T) {
	for _, g := range []string{"27AAPFU0939F1ZV", "29AAGCB7383J1Z4", "24AAACC1206D1ZM", " 27aapfu0939f1zv "} {
		if _, err := ValidateGSTIN(g, "test"); err != nil {
			t.Errorf("%q: %v", g, err)
		}
	}
	bad := map[string]string{
		"27AAPFU0939F1ZW": "check digit",
		"27AAPFU0939F1Z":  "14 characters",
		"99AAPFU0939F1ZV": "not a State",
		"27AAPF00939F1ZV": "shape",
		"":                "needed",
	}
	for g, want := range bad {
		_, err := ValidateGSTIN(g, "test")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want an error about %q", g, err, want)
		}
	}
}

func TestDates(t *testing.T) {
	if _, err := ParseDate("2026-02-30"); err == nil {
		t.Error("30 February accepted")
	}
	d, _ := ParseDate("2026-01-01")
	if Deadline(d, 90) != "2026-04-01" {
		t.Errorf("deadline = %s", Deadline(d, 90))
	}
	leap, _ := ParseDate("2028-01-01")
	if Deadline(leap, 90) != "2028-03-31" {
		t.Errorf("leap-year deadline = %s", Deadline(leap, 90))
	}
	if Date("2026-12-31").DaysUntil("2027-01-01") != 1 || Date("2027-01-01").DaysUntil("2026-12-31") != -1 {
		t.Error("DaysUntil")
	}
}
