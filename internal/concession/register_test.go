package concession

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const (
	exporterGSTIN = "27AAPFU0939F1ZV" // Maharashtra
	supplierGSTIN = "24AAACC1206D1ZM" // Gujarat
	otherGSTIN    = "29AAGCB7383J1Z4" // Karnataka
)

func at(day string) time.Time {
	t, _ := time.Parse("2006-01-02 15:04", day+" 10:00")
	return t
}

func orderIn(no, date, supplier string) *OrderIn {
	return &OrderIn{
		Number: no, Date: date,
		Exporter: Party{Name: "Made-up Exports", GSTIN: exporterGSTIN, Address: "Pune"},
		Council:  "EEPC India", RCMC: "RCMC/123", RCMCValidTo: "2030-03-31",
		Supplier: Party{Name: "Made-up Castings", GSTIN: supplier, Address: "Rajkot"},
		Officer:  "Superintendent, Range II, Rajkot", Supply: "inter", Route: "direct", ExportFrom: "INNSA1 Nhava Sheva",
		Lines: []LineIn{
			{Description: "Brass valves", HSN: "848180", Unit: "pcs", Qty: "1,000", Value: "5,00,000"},
			{Description: "Brass fittings", HSN: "741220", Unit: "kg", Qty: "250.5", Value: "1,25,250"},
		},
	}
}

func must(t *testing.T, b *Book, day string, req Request) Entry {
	t.Helper()
	e, err := b.Record(req, at(day))
	if err != nil {
		t.Fatalf("recording %s on %s: %v", req.Kind, day, err)
	}
	return e
}

func refuse(t *testing.T, b *Book, day string, req Request, want string) {
	t.Helper()
	n := len(b.Entries)
	_, err := b.Record(req, at(day))
	if err == nil {
		t.Fatalf("%s on %s was recorded; want a refusal about %q", req.Kind, day, want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("refusal %q does not mention %q", err, want)
	}
	if len(b.Entries) != n {
		t.Fatal("a refused entry changed the register")
	}
}

// book: order #1, intimation #2, invoice #3 dated 2026-01-01 (day 90 = 2026-04-01).
func book(t *testing.T) *Book {
	b := New()
	must(t, b, "2025-12-20", Request{Kind: KindOrder, Order: orderIn("PO-1", "2025-12-20", supplierGSTIN)})
	must(t, b, "2025-12-21", Request{Kind: KindSent, Sent: &SentIn{Doc: DocIntimation, Ref: 1, To: "officer", On: "2025-12-21", Mode: "email"}})
	must(t, b, "2026-01-01", Request{Kind: KindInvoice, Invoice: &InvoiceIn{Order: 1, Number: "GT/101", Date: "2026-01-01",
		Lines: []InvoiceLineIn{{Line: 0, Qty: "1000", Value: "500000"}, {Line: 1, Qty: "250.5", Value: "125250"}}}})
	return b
}

func ship(no, date, leo string, lines ...ExportLineIn) Request {
	return Request{Kind: KindExport, Export: &ExportIn{SBNo: no, SBDate: date, LEODate: leo, Port: "INNSA1", GSTINShown: true, Lines: lines}}
}

func egm(export int, date string) Request {
	return Request{Kind: KindEGM, EGM: &EGMIn{Export: export, Number: "EGM-" + date, Date: date}}
}

func proofSent(export int, day string) []Request {
	return []Request{
		{Kind: KindSent, Sent: &SentIn{Doc: DocProof, Ref: export, Supplier: supplierGSTIN, To: "supplier", On: day, Mode: "email"}},
		{Kind: KindSent, Sent: &SentIn{Doc: DocProof, Ref: export, Supplier: supplierGSTIN, To: "officer", On: day, Mode: "email"}},
	}
}

func only(t *testing.T, b *Book, asOf Date) InvoiceStatus {
	t.Helper()
	bd := b.BuildBoard(asOf)
	if len(bd.Invoices) != 1 {
		t.Fatalf("board has %d invoices", len(bd.Invoices))
	}
	return bd.Invoices[0]
}

func condition(s InvoiceStatus, code string) ConditionStatus {
	for _, c := range s.Conditions {
		if c.Code == code {
			return c
		}
	}
	return ConditionStatus{}
}

// Hazard 1: the clock. Day 90 is the invoice date + 90, counted from the
// invoice, not the order; the nearing flag comes on inside the window.
func TestClockCountsFromTheInvoiceDate(t *testing.T) {
	b := book(t)
	s := only(t, b, "2026-01-01")
	if s.Deadline != "2026-04-01" || s.DaysLeft != 90 || s.Level != Open {
		t.Fatalf("deadline %s, %d days left, %s", s.Deadline, s.DaysLeft, s.Level)
	}
	s = only(t, b, "2026-03-17") // 15 days left = the default window
	if s.Level != Amber || !strings.HasPrefix(s.Headline, "Nearing day 90: 15 days left") {
		t.Fatalf("at 15 days: %s %q", s.Level, s.Headline)
	}
	if bd := b.BuildBoard("2026-03-17"); bd.Counts.Nearing != 1 {
		t.Fatalf("nearing count %d", bd.Counts.Nearing)
	}
	s = only(t, b, "2026-03-16")
	if s.Level != Open {
		t.Fatalf("at 16 days: %s", s.Level)
	}
	s = only(t, b, "2026-04-01") // day 90 itself: still open
	if s.Level != Amber || s.DaysLeft != 0 {
		t.Fatalf("on day 90: %s %d", s.Level, s.DaysLeft)
	}
	s = only(t, b, "2026-04-02") // the day after: lost, with the whole value at risk
	if s.Level != Red || s.AtRisk != 62525000 || condition(s, "ii").State != Failed {
		t.Fatalf("day 91: %s at risk %d %s", s.Level, s.AtRisk, condition(s, "ii").State)
	}
}

// Hazard 2: a partial export must not read as exported.
func TestPartialExportIsNotExported(t *testing.T) {
	b := book(t)
	must(t, b, "2026-02-10", ship("1234567", "2026-02-10", "2026-02-10", ExportLineIn{Invoice: 3, Line: 0, Qty: "600"}, ExportLineIn{Invoice: 3, Line: 1, Qty: "250.5"}))
	must(t, b, "2026-02-12", egm(4, "2026-02-12"))
	for _, r := range proofSent(4, "2026-02-15") {
		must(t, b, "2026-02-15", r)
	}
	s := only(t, b, "2026-02-20")
	if s.Level == Green || s.Lines[0].Remaining != 400000 {
		t.Fatalf("400 of 1,000 valves unexported, but level %s, remaining %d", s.Level, s.Lines[0].Remaining)
	}
	// After day 90: 400/1000 of Rs 5,00,000 = Rs 2,00,000 at risk; the fittings went in time.
	s = only(t, b, "2026-04-02")
	if s.Level != Red || s.AtRisk != 20000000 {
		t.Fatalf("after day 90: %s, at risk %d, want 20000000", s.Level, s.AtRisk)
	}
	// Shipping more than was invoiced is refused, naming what is already counted.
	refuse(t, b, "2026-03-01", ship("7654321", "2026-03-01", "", ExportLineIn{Invoice: 3, Line: 0, Qty: "400.001"}), "shipping bill 1234567 #4: 600")
	// The rest, in time: now green.
	must(t, b, "2026-03-01", ship("7654321", "2026-03-01", "", ExportLineIn{Invoice: 3, Line: 0, Qty: "400"}))
	must(t, b, "2026-03-03", egm(8, "2026-03-03"))
	for _, r := range proofSent(8, "2026-03-04") {
		must(t, b, "2026-03-04", r)
	}
	s = only(t, b, "2026-04-02")
	if s.Level != Green || s.AtRisk != 0 {
		t.Fatalf("fully exported in time: %s %q %v", s.Level, s.Headline, s.Reasons)
	}
}

// Hazard 3: a shipping bill is not proof of export, and dates either side of
// day 90 are not called in time.
func TestExportDatesAroundDay90(t *testing.T) {
	cases := []struct {
		name, sb, leo, egm, verdict string
	}{
		{"all before", "2026-03-30", "2026-03-30", "2026-03-31", "intime"},
		{"EGM on day 90", "2026-03-30", "", "2026-04-01", "lastday"},
		{"EGM after day 90", "2026-03-30", "2026-03-31", "2026-04-03", "straddle"},
		{"LEO after day 90", "2026-04-01", "2026-04-02", "2026-04-02", "straddle"},
		{"no EGM", "2026-03-30", "", "", "noegm"},
		{"bill after day 90", "2026-04-02", "", "2026-04-03", "late"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := book(t)
			must(t, b, string(Latest(Date(c.sb), Date(c.leo))), ship("SB1", c.sb, c.leo, ExportLineIn{Invoice: 3, Line: 0, Qty: "1000"}, ExportLineIn{Invoice: 3, Line: 1, Qty: "250.5"}))
			if c.egm != "" {
				must(t, b, c.egm, egm(4, c.egm))
			}
			s := only(t, b, "2026-04-10")
			got := s.Lines[0].Allocations[0].Verdict
			if got != c.verdict {
				t.Fatalf("verdict %s, want %s", got, c.verdict)
			}
			switch c.verdict {
			case "late":
				if s.Level != Red || s.AtRisk != s.Value {
					t.Fatalf("late: %s at risk %d", s.Level, s.AtRisk)
				}
			case "intime":
				if s.Level != Amber { // proof not yet marked sent
					t.Fatalf("in time, proof unsent: %s", s.Level)
				}
			default:
				if s.Level != Amber || s.AtRisk != 0 {
					t.Fatalf("%s: level %s at risk %d; want amber and no false loss", c.verdict, s.Level, s.AtRisk)
				}
			}
		})
	}
}

// Hazard 3 again: a missing condition is never green.
func TestConditionsKeepItOffGreen(t *testing.T) {
	full := func(t *testing.T, b *Book, inv int) {
		must(t, b, "2026-02-10", ship("SB9", "2026-02-10", "", ExportLineIn{Invoice: inv, Line: 0, Qty: "1000"}, ExportLineIn{Invoice: inv, Line: 1, Qty: "250.5"}))
		x := len(b.Entries)
		must(t, b, "2026-02-11", egm(x, "2026-02-11"))
		for _, r := range proofSent(x, "2026-02-12") {
			must(t, b, "2026-02-12", r)
		}
	}
	b := book(t)
	full(t, b, 3)
	if s := only(t, b, "2026-02-20"); s.Level != Green || condition(s, "vii").State != NA {
		t.Fatalf("baseline should be green with (vii) not needed: %s %v", s.Level, s.Reasons)
	}

	// Intimation never marked sent.
	b = New()
	must(t, b, "2025-12-20", Request{Kind: KindOrder, Order: orderIn("PO-1", "2025-12-20", supplierGSTIN)})
	must(t, b, "2026-01-01", Request{Kind: KindInvoice, Invoice: &InvoiceIn{Order: 1, Number: "GT/101", Date: "2026-01-01",
		Lines: []InvoiceLineIn{{Line: 0, Qty: "1000", Value: "500000"}, {Line: 1, Qty: "250.5", Value: "125250"}}}})
	full(t, b, 2)
	s := only(t, b, "2026-02-20")
	if s.Level != Amber || condition(s, "v").State != Pending {
		t.Fatalf("no intimation: %s, (v) %s", s.Level, condition(s, "v").State)
	}

	// RCMC expired before the order: red, and the order letter is stamped.
	b = New()
	o := orderIn("PO-1", "2025-12-20", supplierGSTIN)
	o.RCMCValidTo = "2025-12-01"
	must(t, b, "2025-12-20", Request{Kind: KindOrder, Order: o})
	if s := b.BuildBoard("2025-12-20"); s.Orders[0].RCMCIssue == "" {
		t.Fatal("expired RCMC not flagged on the order")
	}
	l, err := b.Prepare("order", 1, "", "2025-12-20")
	if err != nil || l.Stamp == "" {
		t.Fatalf("order letter not stamped: %v %q", err, l.Stamp)
	}
	must(t, b, "2026-01-01", Request{Kind: KindInvoice, Invoice: &InvoiceIn{Order: 1, Number: "A1", Date: "2026-01-01", Lines: []InvoiceLineIn{{Line: 0, Qty: "1", Value: "1"}}}})
	if s := only(t, b, "2026-01-02"); s.Level != Red || condition(s, "iv").State != Failed {
		t.Fatalf("expired RCMC: %s %s", s.Level, condition(s, "iv").State)
	}

	// GSTIN not confirmed on the shipping bill.
	b = book(t)
	req := ship("SB9", "2026-02-10", "", ExportLineIn{Invoice: 3, Line: 0, Qty: "1000"}, ExportLineIn{Invoice: 3, Line: 1, Qty: "250.5"})
	req.Export.GSTINShown = false
	must(t, b, "2026-02-10", req)
	must(t, b, "2026-02-11", egm(4, "2026-02-11"))
	for _, r := range proofSent(4, "2026-02-12") {
		must(t, b, "2026-02-12", r)
	}
	if s := only(t, b, "2026-02-20"); s.Level != Amber || condition(s, "iii").State != Pending {
		t.Fatalf("GSTIN unconfirmed: %s %s", s.Level, condition(s, "iii").State)
	}
}

func TestWarehouseRoute(t *testing.T) {
	b := New()
	o := orderIn("PO-W", "2026-01-02", supplierGSTIN)
	o.Route, o.ExportFrom, o.Warehouse = "warehouse", "", "Made-up Bonded Warehouse, Bhiwandi"
	must(t, b, "2026-01-02", Request{Kind: KindOrder, Order: o})
	must(t, b, "2026-01-02", Request{Kind: KindSent, Sent: &SentIn{Doc: DocIntimation, Ref: 1, To: "officer", On: "2026-01-02", Mode: "email"}})
	must(t, b, "2026-01-05", Request{Kind: KindInvoice, Invoice: &InvoiceIn{Order: 1, Number: "W1", Date: "2026-01-05", Lines: []InvoiceLineIn{{Line: 0, Qty: "10", Value: "1000"}}}})
	must(t, b, "2026-01-20", ship("SBW", "2026-01-20", "", ExportLineIn{Invoice: 3, Line: 0, Qty: "10"}))
	must(t, b, "2026-01-21", egm(4, "2026-01-21"))
	for _, r := range proofSent(4, "2026-01-22") {
		must(t, b, "2026-01-22", r)
	}
	s := only(t, b, "2026-01-25")
	if s.Level != Amber || condition(s, "viii").State != Pending {
		t.Fatalf("no warehouse receipt: %s %s", s.Level, condition(s, "viii").State)
	}
	refuse(t, b, "2026-01-25", Request{Kind: KindWarehouse, Warehouse: &WarehouseIn{Invoice: 3, ReceivedOn: "2026-01-04", Ack: "ACK1", Endorsed: true}}, "before invoice")
	must(t, b, "2026-01-25", Request{Kind: KindWarehouse, Warehouse: &WarehouseIn{Invoice: 3, ReceivedOn: "2026-01-06", Ack: "ACK1", Endorsed: true}})
	if s := only(t, b, "2026-01-25"); condition(s, "viii").State != Pending {
		t.Fatal("papers not yet sent should keep (viii) open")
	}
	for _, to := range []string{"supplier", "officer"} {
		must(t, b, "2026-01-25", Request{Kind: KindSent, Sent: &SentIn{Doc: DocWarehouse, Ref: 8, To: to, On: "2026-01-25", Mode: "hand"}})
	}
	if s := only(t, b, "2026-01-25"); s.Level != Green {
		t.Fatalf("warehouse route complete: %s %v", s.Level, s.Reasons)
	}
	// A direct-route invoice cannot take a warehouse receipt.
	b2 := book(t)
	refuse(t, b2, "2026-01-05", Request{Kind: KindWarehouse, Warehouse: &WarehouseIn{Invoice: 3, ReceivedOn: "2026-01-02", Ack: "A", Endorsed: true}}, "directly")
}

// Hazard 4: an order with no invoice has no clock, and says so; an empty
// register counts nothing rather than reporting "all clear".
func TestNoInvoiceNoClock(t *testing.T) {
	b := New()
	if bd := b.BuildBoard("2026-01-01"); bd.Counts.Invoices != 0 || len(bd.Orders) != 0 {
		t.Fatal("empty board not empty")
	}
	must(t, b, "2025-12-20", Request{Kind: KindOrder, Order: orderIn("PO-1", "2025-12-20", supplierGSTIN)})
	bd := b.BuildBoard("2026-06-01")
	if len(bd.Orders) != 1 || bd.Orders[0].Invoiced || bd.Orders[0].Intimated || bd.Counts.Invoices != 0 {
		t.Fatalf("order without invoice: %+v", bd.Orders)
	}
}

// Hazard 5: history cannot be rewritten without showing.
func TestLateCorrectionGivesTheSameAnswer(t *testing.T) {
	// Recorded right first time: invoice dated 2026-01-01.
	right := book(t)
	must(t, right, "2026-02-10", ship("SB1", "2026-02-10", "", ExportLineIn{Invoice: 3, Line: 0, Qty: "1000"}))
	must(t, right, "2026-02-11", egm(4, "2026-02-11"))

	// Recorded with the wrong date (2025-11-01: day 90 = 30 Jan, so the bill
	// would be late), then corrected after the shipping bill and EGM.
	wrong := New()
	must(t, wrong, "2025-12-20", Request{Kind: KindOrder, Order: orderIn("PO-1", "2025-10-20", supplierGSTIN)})
	must(t, wrong, "2025-12-21", Request{Kind: KindSent, Sent: &SentIn{Doc: DocIntimation, Ref: 1, To: "officer", On: "2025-12-21", Mode: "email"}})
	must(t, wrong, "2026-01-01", Request{Kind: KindInvoice, Invoice: &InvoiceIn{Order: 1, Number: "GT/101", Date: "2025-11-01",
		Lines: []InvoiceLineIn{{Line: 0, Qty: "1000", Value: "500000"}, {Line: 1, Qty: "250.5", Value: "125250"}}}})
	must(t, wrong, "2026-02-10", ship("SB1", "2026-02-10", "", ExportLineIn{Invoice: 3, Line: 0, Qty: "1000"}))
	must(t, wrong, "2026-02-11", egm(4, "2026-02-11"))
	if s := only(t, wrong, "2026-02-20"); s.Lines[0].Late != 1000000 {
		t.Fatal("the wrong date should make the bill late before correction")
	}
	refuse(t, wrong, "2026-02-20", Request{Kind: KindInvoice, Corrects: 3, Invoice: &InvoiceIn{Order: 1, Number: "GT/101", Date: "2026-01-01"}}, "say why")
	must(t, wrong, "2026-02-20", Request{Kind: KindOrder, Corrects: 1, Reason: "order date typed wrong", Order: orderIn("PO-1", "2025-12-20", supplierGSTIN)})
	must(t, wrong, "2026-02-20", Request{Kind: KindInvoice, Corrects: 3, Reason: "invoice date typed wrong", Invoice: &InvoiceIn{Order: 1, Number: "GT/101", Date: "2026-01-01",
		Lines: []InvoiceLineIn{{Line: 0, Qty: "1000", Value: "500000"}, {Line: 1, Qty: "250.5", Value: "125250"}}}})

	a, c := only(t, right, "2026-04-10"), only(t, wrong, "2026-04-10")
	if a.Level != c.Level || a.AtRisk != c.AtRisk || a.Deadline != c.Deadline || a.Lines[1].Remaining != c.Lines[1].Remaining {
		t.Fatalf("late correction differs: %s %d %s vs %s %d %s", a.Level, a.AtRisk, a.Deadline, c.Level, c.AtRisk, c.Deadline)
	}
	if c.Corrections != 1 {
		t.Fatalf("the correction is not visible: %d", c.Corrections)
	}
	// The original stays in the register, marked replaced.
	snap := wrong.Snapshot("2026-04-10")
	if snap.Register[2].Status != "replaced by #7" || snap.Register[2].Invoice.Date != "2025-11-01" {
		t.Fatalf("original invoice entry: %q %s", snap.Register[2].Status, snap.Register[2].Invoice.Date)
	}
}

// Trap 24: a correction that would leave entries counted at the old value is
// refused and names them.
func TestCorrectionNamesWhatStillCounts(t *testing.T) {
	b := book(t)
	must(t, b, "2026-02-10", ship("SB1", "2026-02-10", "", ExportLineIn{Invoice: 3, Line: 0, Qty: "800"}))
	refuse(t, b, "2026-02-12", Request{Kind: KindInvoice, Corrects: 3, Reason: "fewer valves", Invoice: &InvoiceIn{Order: 1, Number: "GT/101", Date: "2026-01-01",
		Lines: []InvoiceLineIn{{Line: 0, Qty: "700", Value: "350000"}}}}, "shipping bill SB1 #4: 800")
	refuse(t, b, "2026-02-12", Request{Kind: KindVoid, Reason: "mistake", Void: &Void{Target: 3}}, "withdrawn by entry #")
	refuse(t, b, "2026-02-12", Request{Kind: KindInvoice, Invoice: &InvoiceIn{Order: 1, Number: "GT/102", Date: "2026-01-02", Lines: []InvoiceLineIn{{Line: 0, Qty: "1", Value: "1"}}}}, "invoice GT/101 #3: 1,000")
}

func TestDuplicatesAndLookAlikes(t *testing.T) {
	b := book(t)
	refuse(t, b, "2026-01-02", Request{Kind: KindInvoice, Invoice: &InvoiceIn{Order: 1, Number: "gt/101", Date: "2026-01-02", Lines: []InvoiceLineIn{{Line: 0, Qty: "0", Value: "1"}}}}, "more than zero")
	refuse(t, b, "2026-01-02", Request{Kind: KindOrder, Order: orderIn("po-1", "2026-01-02", otherGSTIN)}, "already order #1")
	// Same supplier, invoice typed "GT 101": the same invoice, refused.
	b2 := New()
	o := orderIn("PO-1", "2025-12-20", supplierGSTIN)
	o.Lines[0].Qty = "5000"
	must(t, b2, "2025-12-20", Request{Kind: KindOrder, Order: o})
	must(t, b2, "2026-01-01", Request{Kind: KindInvoice, Invoice: &InvoiceIn{Order: 1, Number: "GT/101", Date: "2026-01-01", Lines: []InvoiceLineIn{{Line: 0, Qty: "10", Value: "10"}}}})
	refuse(t, b2, "2026-01-02", Request{Kind: KindInvoice, Invoice: &InvoiceIn{Order: 1, Number: "gt/ 101", Date: "2026-01-02", Lines: []InvoiceLineIn{{Line: 0, Qty: "10", Value: "10"}}}}, "already recorded as #2")
	// "GT-101" differs only by punctuation: recorded, but shown beside the other.
	must(t, b2, "2026-01-02", Request{Kind: KindInvoice, Invoice: &InvoiceIn{Order: 1, Number: "GT-101", Date: "2026-01-02", Lines: []InvoiceLineIn{{Line: 0, Qty: "10", Value: "10"}}}})
	for _, s := range b2.BuildBoard("2026-01-03").Invoices {
		if len(s.LookAlikes) != 1 {
			t.Fatalf("invoice %s look-alikes %v", s.Number, s.LookAlikes)
		}
	}
	// A shipping bill number recorded twice at the same port.
	must(t, b2, "2026-01-05", ship("SB 55", "2026-01-05", "", ExportLineIn{Invoice: 2, Line: 0, Qty: "1"}))
	refuse(t, b2, "2026-01-06", ship("sb55", "2026-01-06", "", ExportLineIn{Invoice: 2, Line: 0, Qty: "1"}), "already recorded")
}

func TestRefusals(t *testing.T) {
	b := book(t)
	refuse(t, b, "2026-01-02", Request{Kind: KindInvoice, Invoice: &InvoiceIn{Order: 1, Number: "X", Date: "2026-01-03", Lines: []InvoiceLineIn{{Line: 0, Qty: "1", Value: "1"}}}}, "after today")
	refuse(t, b, "2026-01-02", ship("S", "2025-12-31", "", ExportLineIn{Invoice: 3, Line: 0, Qty: "1"}), "before invoice")
	refuse(t, b, "2026-01-05", ship("S", "2026-01-04", "2026-01-03", ExportLineIn{Invoice: 3, Line: 0, Qty: "1"}), "let export order")
	refuse(t, b, "2026-01-05", Request{Kind: KindSent, Sent: &SentIn{Doc: DocProof, Ref: 3, Supplier: supplierGSTIN, To: "supplier", On: "2026-01-05", Mode: "email"}}, "shipping bill")
	must(t, b, "2026-01-05", ship("S", "2026-01-04", "", ExportLineIn{Invoice: 3, Line: 0, Qty: "1"}))
	refuse(t, b, "2026-01-05", proofSent(4, "2026-01-05")[0], "record the EGM")
	refuse(t, b, "2026-01-05", egm(4, "2026-01-03"), "before shipping bill")
	refuse(t, b, "2026-01-05", Request{Kind: KindSent, Sent: &SentIn{Doc: DocIntimation, Ref: 1, To: "officer", On: "2026-01-05", Mode: "post"}}, "already marked sent")
	bad := orderIn("PO-2", "2026-01-05", "24AAACC1206D1ZX")
	refuse(t, b, "2026-01-05", Request{Kind: KindOrder, Order: bad}, "check digit")
	bad = orderIn("PO-2", "2026-01-05", supplierGSTIN)
	bad.Lines[0].Value = "5,00,00"
	refuse(t, b, "2026-01-05", Request{Kind: KindOrder, Order: bad}, "5,00,00")
	bad = orderIn("PO-2", "2026-01-05", supplierGSTIN)
	bad.Council = ""
	refuse(t, b, "2026-01-05", Request{Kind: KindOrder, Order: bad}, "condition (iv)")
	refuse(t, b, "2026-01-05", Request{Kind: "payment"}, "not something")
}

// Hazard 5: the chain catches an edited entry and names where it breaks.
func TestChainDetectsTampering(t *testing.T) {
	b := book(t)
	if r := Verify(b.Entries); !r.OK || r.Entries != 3 || r.Head == "" {
		t.Fatalf("fresh chain: %+v", r)
	}
	raw, _ := json.Marshal(b)
	tampered := strings.Replace(string(raw), `"date":"2026-01-01"`, `"date":"2026-01-20"`, 1)
	if tampered == string(raw) {
		t.Fatal("fixture: nothing replaced")
	}
	var nb Book
	if err := json.Unmarshal([]byte(tampered), &nb); err != nil {
		t.Fatal(err)
	}
	r := Verify(nb.Entries)
	if r.OK || r.BrokenAt != 3 || !strings.Contains(r.Problem, "contents do not match") {
		t.Fatalf("tampered chain: %+v", r)
	}
	// Removing an entry breaks the numbering.
	nb2 := Book{Entries: append([]Entry{b.Entries[0]}, b.Entries[2])}
	if r := Verify(nb2.Entries); r.OK || r.BrokenAt != 2 {
		t.Fatalf("removed entry: %+v", r)
	}
}

// Rates are a snapshot inside the order, so a correction keeps them.
func TestOrderKeepsItsRates(t *testing.T) {
	b := book(t)
	b.Entries[0].Order.Rates.IGSTBps = 99 // as if recorded under another version of the rules
	b.Entries[0].Hash = HashEntry(b.Entries[0])
	// (re-chain so the correction can be recorded)
	for i := 1; i < len(b.Entries); i++ {
		b.Entries[i].Prev = b.Entries[i-1].Hash
		b.Entries[i].Hash = HashEntry(b.Entries[i])
	}
	e := must(t, b, "2026-01-02", Request{Kind: KindOrder, Corrects: 1, Reason: "address", Order: orderIn("PO-1", "2025-12-20", supplierGSTIN)})
	if e.Order.Rates.IGSTBps != 99 {
		t.Fatalf("correction took new rates %d", e.Order.Rates.IGSTBps)
	}
}

func TestOrderTotalsAndLetters(t *testing.T) {
	b := book(t)
	o := Replay(b.Entries).order(1)
	v, _, _, igst := o.Totals()
	if v != 62525000 || igst != 62525 { // Rs 6,25,250 at 0.1% = Rs 625.25
		t.Fatalf("totals %d %d", v, igst)
	}
	intra := orderIn("PO-I", "2026-01-02", otherGSTIN)
	intra.Supply = "intra"
	intra.Lines = []LineIn{{Description: "Odd", Unit: "pcs", Qty: "1", Value: "12,345.67"}}
	e := must(t, b, "2026-01-02", Request{Kind: KindOrder, Order: intra})
	_, c, s, _ := e.Order.Totals()
	if c != 617 || s != 617 { // 0.05% of 12,345.67 = 6.1728 → Rs 6.17 each
		t.Fatalf("intra-State tax %d %d", c, s)
	}
	for _, doc := range []string{"order", DocIntimation} {
		l, err := b.Prepare(doc, 1, "", "2026-01-02")
		if err != nil {
			t.Fatal(err)
		}
		var sb strings.Builder
		if err := l.Render(&sb); err != nil {
			t.Fatal(err)
		}
		page := sb.String()
		for _, want := range []string{"own working layout", "41/2017-Integrated Tax (Rate)", supplierGSTIN, "Superintendent, Range II, Rajkot"} {
			if !strings.Contains(page, want) {
				t.Errorf("%s letter lacks %q", doc, want)
			}
		}
		if doc == DocIntimation && !strings.Contains(page, "Marked sent to the officer on 21 Dec 2025") {
			t.Error("intimation does not show it was marked sent")
		}
	}
}

func TestProofLetterKeepsSuppliersApart(t *testing.T) {
	b := book(t)
	must(t, b, "2026-01-02", Request{Kind: KindOrder, Order: orderIn("PO-2", "2026-01-02", otherGSTIN)})
	must(t, b, "2026-01-03", Request{Kind: KindInvoice, Invoice: &InvoiceIn{Order: 4, Number: "KA-9", Date: "2026-01-03", Lines: []InvoiceLineIn{{Line: 0, Qty: "5", Value: "2500"}}}})
	must(t, b, "2026-01-10", ship("SBX", "2026-01-10", "", ExportLineIn{Invoice: 3, Line: 0, Qty: "10"}, ExportLineIn{Invoice: 5, Line: 0, Qty: "5"}))
	if _, err := b.Prepare(DocProof, 6, "", "2026-01-10"); err == nil || !strings.Contains(err.Error(), "which supplier") {
		t.Fatalf("two suppliers, none named: %v", err)
	}
	l, err := b.Prepare(DocProof, 6, otherGSTIN, "2026-01-10")
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Lines) != 1 || l.Lines[0].Invoice != "KA-9" || l.Stamp == "" {
		t.Fatalf("proof letter lines %+v stamp %q", l.Lines, l.Stamp)
	}
}
