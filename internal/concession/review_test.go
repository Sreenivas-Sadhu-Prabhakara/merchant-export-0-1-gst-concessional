package concession

import "testing"

// Review: a shipping bill points at an invoice line by position. Adding a
// forgotten item to the invoice later must not slide it into that position,
// or 250.5 kg of fittings shipped reads as 250.5 pcs of valves shipped.
func TestInvoiceCorrectionKeepsShippedGoodsInPlace(t *testing.T) {
	b := New()
	must(t, b, "2025-12-20", Request{Kind: KindOrder, Order: orderIn("PO-1", "2025-12-20", supplierGSTIN)})
	must(t, b, "2026-01-01", Request{Kind: KindInvoice, Invoice: &InvoiceIn{Order: 1, Number: "GT/101", Date: "2026-01-01",
		Lines: []InvoiceLineIn{{Line: 1, Qty: "250.5", Value: "125250"}}}})
	must(t, b, "2026-01-10", ship("SB1", "2026-01-10", "", ExportLineIn{Invoice: 2, Line: 0, Qty: "250.5"}))
	must(t, b, "2026-01-11", Request{Kind: KindInvoice, Corrects: 2, Reason: "valves left off", Invoice: &InvoiceIn{Order: 1, Number: "GT/101", Date: "2026-01-01",
		Lines: []InvoiceLineIn{{Line: 0, Qty: "1000", Value: "500000"}, {Line: 1, Qty: "250.5", Value: "125250"}}}})
	s := only(t, b, "2026-04-02")
	got := map[string][2]int64{}
	for _, l := range s.Lines {
		got[l.Description] = [2]int64{l.Unsettled + l.InTime, l.Remaining}
	}
	if got["Brass fittings"] != [2]int64{250500, 0} || got["Brass valves"] != [2]int64{0, 1000000} {
		t.Fatalf("shipped quantity moved to other goods: %v", got)
	}
	if s.AtRisk != 50000000 { // all 1,000 valves unshipped after day 90: ₹5,00,000.00
		t.Fatalf("at risk %d", s.AtRisk)
	}
	// Dropping the shipped line is refused, naming the shipping bill.
	refuse(t, b, "2026-01-12", Request{Kind: KindInvoice, Corrects: 2, Reason: "no fittings", Invoice: &InvoiceIn{Order: 1, Number: "GT/101", Date: "2026-01-01",
		Lines: []InvoiceLineIn{{Line: 0, Qty: "1000", Value: "500000"}}}}, "shipping bill SB1")
}

// Review: an invoice points at an order line by position. Removing the line
// before it in an order correction would turn the invoiced fittings into
// whatever comes next.
func TestOrderCorrectionKeepsInvoicedGoodsInPlace(t *testing.T) {
	b := New()
	must(t, b, "2025-12-20", Request{Kind: KindOrder, Order: orderIn("PO-1", "2025-12-20", supplierGSTIN)})
	must(t, b, "2026-01-01", Request{Kind: KindInvoice, Invoice: &InvoiceIn{Order: 1, Number: "GT/101", Date: "2026-01-01",
		Lines: []InvoiceLineIn{{Line: 1, Qty: "100", Value: "50000"}}}})
	moved := orderIn("PO-1", "2025-12-20", supplierGSTIN)
	moved.Lines = append(moved.Lines[1:], LineIn{Description: "Brass valves", Unit: "pcs", Qty: "1000", Value: "500000"})
	refuse(t, b, "2026-01-02", Request{Kind: KindOrder, Corrects: 1, Reason: "reordered", Order: moved}, "invoice GT/101")
	dropped := orderIn("PO-1", "2025-12-20", supplierGSTIN)
	dropped.Lines = dropped.Lines[1:]
	refuse(t, b, "2026-01-02", Request{Kind: KindOrder, Corrects: 1, Reason: "valves dropped", Order: dropped}, "invoice GT/101")

	// A spelling fixed in place, and a line added at the end, are fine.
	fixed := orderIn("PO-1", "2025-12-20", supplierGSTIN)
	fixed.Lines[1].Description = "Brass fittings, polished"
	fixed.Lines = append(fixed.Lines, LineIn{Description: "Brass taps", Unit: "pcs", Qty: "10", Value: "1000"})
	must(t, b, "2026-01-02", Request{Kind: KindOrder, Corrects: 1, Reason: "spelling, and taps added", Order: fixed})
	if s := only(t, b, "2026-01-03"); s.Lines[0].Description != "Brass fittings, polished" {
		t.Fatalf("invoice now reads %q", s.Lines[0].Description)
	}
}

// Review: condition (vii). Two suppliers' goods on one shipping bill, each
// moved directly to the port, must not read as every condition met.
func TestAggregatedSuppliersNeedAWarehouse(t *testing.T) {
	b := book(t) // order #1, intimation #2, invoice #3 from supplierGSTIN
	must(t, b, "2026-01-02", Request{Kind: KindOrder, Order: orderIn("PO-2", "2026-01-02", otherGSTIN)})
	must(t, b, "2026-01-02", Request{Kind: KindSent, Sent: &SentIn{Doc: DocIntimation, Ref: 4, To: "officer", On: "2026-01-02", Mode: "email"}})
	must(t, b, "2026-01-03", Request{Kind: KindInvoice, Invoice: &InvoiceIn{Order: 4, Number: "KA-9", Date: "2026-01-03", Lines: []InvoiceLineIn{{Line: 0, Qty: "5", Value: "2500"}}}})
	must(t, b, "2026-02-10", ship("SB9", "2026-02-10", "", ExportLineIn{Invoice: 3, Line: 0, Qty: "1000"}, ExportLineIn{Invoice: 3, Line: 1, Qty: "250.5"}, ExportLineIn{Invoice: 6, Line: 0, Qty: "5"}))
	must(t, b, "2026-02-11", egm(7, "2026-02-11"))
	for _, g := range []string{supplierGSTIN, otherGSTIN} {
		for _, to := range []string{"supplier", "officer"} {
			must(t, b, "2026-02-12", Request{Kind: KindSent, Sent: &SentIn{Doc: DocProof, Ref: 7, Supplier: g, To: to, On: "2026-02-12", Mode: "email"}})
		}
	}
	bd := b.BuildBoard("2026-02-20")
	if len(bd.Invoices) != 2 {
		t.Fatalf("%d invoices", len(bd.Invoices))
	}
	for _, s := range bd.Invoices {
		if s.Level != Amber || condition(s, "vii").State != Check || len(s.Conditions) != 9 {
			t.Fatalf("invoice %s: %s, (vii) %q, %d conditions", s.Number, s.Level, condition(s, "vii").State, len(s.Conditions))
		}
	}
}
