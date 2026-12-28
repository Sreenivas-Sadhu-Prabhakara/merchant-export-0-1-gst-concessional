package concession

import "fmt"

// Snapshot is everything the interface draws, worked out in one pass.
type Snapshot struct {
	Board      Board             `json:"board"`
	Register   []RegisterRow     `json:"register"`
	Orders     []OrderRow        `json:"orders"`
	Invoices   []InvoiceRow      `json:"invoices"`
	Warehouses []WarehouseRow    `json:"warehouses"`
	Exports    []ExportRow       `json:"exports"`
	Verify     VerifyResult      `json:"verify"`
	Sources    []Source          `json:"sources"`
	Conditions map[string]string `json:"conditions"`
	Rates      Rates             `json:"rates"`
	Stale      []string          `json:"stale"` // orders whose exporter details differ from the settings
}

type RegisterRow struct {
	Entry
	Label  string `json:"label"`
	Status string `json:"status"` // "current", "replaced by #n", "withdrawn by #n", "withdrawal"
}

type OrderRow struct {
	Seq      int             `json:"seq"`
	Versions []int           `json:"versions"`
	Order    Order           `json:"order"`
	Invoiced []int64         `json:"invoicedMilli"` // per order line
	Value    int64           `json:"valuePaise"`
	Sent     map[string]Date `json:"sent"`
}

type InvoiceLineRow struct {
	InvoiceLine
	Description string `json:"description"`
	Unit        string `json:"unit"`
	Shipped     int64  `json:"shippedMilli"`
}

type InvoiceRow struct {
	Seq      int              `json:"seq"`
	Invoice  Invoice          `json:"invoice"`
	OrderNo  string           `json:"orderNo"`
	Route    string           `json:"route"`
	Supplier Party            `json:"supplier"`
	Deadline Date             `json:"deadline"`
	Lines    []InvoiceLineRow `json:"lines"`
}

type WarehouseRow struct {
	Seq       int             `json:"seq"`
	Warehouse Warehouse       `json:"warehouse"`
	InvoiceNo string          `json:"invoiceNo"`
	Sent      map[string]Date `json:"sent"`
}

type ExportRow struct {
	Seq       int             `json:"seq"`
	Export    Export          `json:"export"`
	EGM       *EGM            `json:"egm"`
	EGMSeq    int             `json:"egmSeq"`
	Suppliers []Party         `json:"suppliers"`
	Sent      map[string]Date `json:"sent"` // supplier GSTIN + "|" + recipient → date
}

func (b *Book) Snapshot(asOf Date) Snapshot {
	v := Replay(b.Entries)
	s := Snapshot{Board: b.BuildBoard(asOf), Verify: Verify(b.Entries), Sources: Sources(), Conditions: Conditions, Rates: CurrentRates(),
		Register: []RegisterRow{}, Orders: []OrderRow{}, Invoices: []InvoiceRow{}, Warehouses: []WarehouseRow{}, Exports: []ExportRow{}, Stale: []string{}}

	sentOn := map[string]Date{}
	for _, r := range v.Roots(KindSent) {
		x := v.live[r].Sent
		sentOn[fmt.Sprintf("%s|%d|%s|%s", x.Doc, x.Ref, x.Supplier, x.To)] = x.On
	}
	pick := func(doc string, ref int, supplier string) map[string]Date {
		out := map[string]Date{}
		for _, to := range []string{"supplier", "officer"} {
			if d, ok := sentOn[fmt.Sprintf("%s|%d|%s|%s", doc, ref, supplier, to)]; ok {
				out[to] = d
			}
		}
		return out
	}

	invoiced := map[[2]int]int64{}
	shipped := map[[2]int]int64{}
	for _, r := range v.Roots(KindInvoice) {
		for _, l := range v.invoice(r).Lines {
			invoiced[[2]int{v.invoice(r).Order, l.Line}] += l.Qty
		}
	}
	for _, r := range v.Roots(KindExport) {
		for _, l := range v.export(r).Lines {
			shipped[[2]int{l.Invoice, l.Line}] += l.Qty
		}
	}

	set := b.Settings
	for _, r := range v.Roots(KindOrder) {
		o := v.order(r)
		row := OrderRow{Seq: r, Versions: v.versions[r], Order: *o, Sent: pick(DocIntimation, r, "")}
		row.Value, _, _, _ = o.Totals()
		for i := range o.Lines {
			row.Invoiced = append(row.Invoiced, invoiced[[2]int{r, i}])
		}
		s.Orders = append(s.Orders, row)
		if set.Exporter.GSTIN != "" && (o.Exporter != set.Exporter || o.Council != set.Council || o.RCMC != set.RCMC || o.RCMCValidTo != set.RCMCValidTo) {
			s.Stale = append(s.Stale, fmt.Sprintf("order %s (#%d)", o.Number, r))
		}
	}
	for _, r := range v.Roots(KindInvoice) {
		inv := v.invoice(r)
		o := v.order(inv.Order)
		if o == nil {
			continue
		}
		row := InvoiceRow{Seq: r, Invoice: *inv, OrderNo: o.Number, Route: o.Route, Supplier: o.Supplier, Deadline: Deadline(inv.Date, o.Rates.PeriodDays)}
		for i, l := range inv.Lines {
			row.Lines = append(row.Lines, InvoiceLineRow{InvoiceLine: l, Description: o.Lines[l.Line].Description, Unit: o.Lines[l.Line].Unit, Shipped: shipped[[2]int{r, i}]})
		}
		s.Invoices = append(s.Invoices, row)
	}
	for _, r := range v.Roots(KindWarehouse) {
		w := v.live[r].Warehouse
		no := ""
		if inv := v.invoice(w.Invoice); inv != nil {
			no = inv.Number
		}
		s.Warehouses = append(s.Warehouses, WarehouseRow{Seq: r, Warehouse: *w, InvoiceNo: no, Sent: pick(DocWarehouse, r, "")})
	}
	egmOf := map[int]int{}
	for _, r := range v.Roots(KindEGM) {
		egmOf[v.live[r].EGM.Export] = r
	}
	for _, r := range v.Roots(KindExport) {
		x := v.export(r)
		row := ExportRow{Seq: r, Export: *x, Sent: map[string]Date{}, Suppliers: []Party{}}
		if g, ok := egmOf[r]; ok {
			row.EGM, row.EGMSeq = v.live[g].EGM, g
		}
		seen := map[string]bool{}
		for _, l := range x.Lines {
			if inv := v.invoice(l.Invoice); inv != nil {
				if o := v.order(inv.Order); o != nil && !seen[o.Supplier.GSTIN] {
					seen[o.Supplier.GSTIN] = true
					row.Suppliers = append(row.Suppliers, o.Supplier)
					for to, d := range pick(DocProof, r, o.Supplier.GSTIN) {
						row.Sent[o.Supplier.GSTIN+"|"+to] = d
					}
				}
			}
		}
		s.Exports = append(s.Exports, row)
	}

	for _, e := range b.Entries {
		row := RegisterRow{Entry: e, Label: label(v, e), Status: "current"}
		root := v.root(e.Seq)
		switch {
		case e.Kind == KindVoid:
			row.Status = "withdrawal"
		case v.voided[root] != 0:
			row.Status = fmt.Sprintf("withdrawn by #%d", v.voided[root])
		default:
			if cur, ok := v.live[root]; ok && cur.Seq != e.Seq {
				row.Status = fmt.Sprintf("replaced by #%d", cur.Seq)
			}
		}
		s.Register = append(s.Register, row)
	}
	return s
}

func label(v *View, e Entry) string {
	switch e.Kind {
	case KindOrder:
		return fmt.Sprintf("Order %s dated %s on %s (%s)", e.Order.Number, e.Order.Date.Pretty(), e.Order.Supplier.Name, e.Order.Supplier.GSTIN)
	case KindInvoice:
		return fmt.Sprintf("Supplier invoice %s dated %s against order #%d", e.Invoice.Number, e.Invoice.Date.Pretty(), e.Invoice.Order)
	case KindWarehouse:
		return fmt.Sprintf("Warehouse receipt %s on %s for invoice #%d", e.Warehouse.Ack, e.Warehouse.ReceivedOn.Pretty(), e.Warehouse.Invoice)
	case KindExport:
		return fmt.Sprintf("Shipping bill %s dated %s at %s", e.Export.SBNo, e.Export.SBDate.Pretty(), e.Export.Port)
	case KindEGM:
		return fmt.Sprintf("EGM %s dated %s for shipping bill #%d", e.EGM.Number, e.EGM.Date.Pretty(), e.EGM.Export)
	case KindSent:
		what := map[string]string{DocIntimation: "Copy of order #%d", DocWarehouse: "Warehouse papers #%d", DocProof: "Proof of export for shipping bill #%d"}[e.Sent.Doc]
		return fmt.Sprintf(what, e.Sent.Ref) + fmt.Sprintf(" marked sent to the %s on %s by %s", e.Sent.To, e.Sent.On.Pretty(), e.Sent.Mode)
	case KindVoid:
		return fmt.Sprintf("Withdraws entry #%d", e.Void.Target)
	}
	return e.Kind
}
