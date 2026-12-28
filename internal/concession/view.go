package concession

import (
	"fmt"
	"sort"
	"strings"
)

// View is the register as it stands after replaying every entry: for each
// thing first recorded, its current version (the latest correction wins), and
// what has been withdrawn. Which version wins depends only on entry numbers,
// never on when a correction happens to be replayed, so a correction recorded
// late gives the same answer as the right figure recorded first time.
type View struct {
	Entries  []Entry
	live     map[int]*Entry // first entry number → current version
	voided   map[int]int    // first entry number → the withdrawal's number
	versions map[int][]int  // first entry number → every entry number of it, in order
	rootOf   map[int]int    // any entry number → the first entry number of what it is about
	Problems []string       // structural faults found on replay (only a hand-edited file has any)
}

func Replay(entries []Entry) *View {
	v := &View{Entries: entries, live: map[int]*Entry{}, voided: map[int]int{}, versions: map[int][]int{}, rootOf: map[int]int{}}
	for i := range entries {
		e := &entries[i]
		switch {
		case e.Kind == KindVoid:
			if e.Void == nil {
				v.Problems = append(v.Problems, fmt.Sprintf("entry #%d is a withdrawal with no target", e.Seq))
				continue
			}
			t := e.Void.Target
			if _, ok := v.live[t]; !ok {
				v.Problems = append(v.Problems, fmt.Sprintf("entry #%d withdraws #%d, which is not a live entry", e.Seq, t))
				continue
			}
			v.voided[t] = e.Seq
			delete(v.live, t)
			v.rootOf[e.Seq] = e.Seq
		case e.Corrects != 0:
			r := e.Corrects
			cur, ok := v.live[r]
			if !ok || cur.Kind != e.Kind {
				v.Problems = append(v.Problems, fmt.Sprintf("entry #%d corrects #%d, which is not a live %s", e.Seq, r, e.Kind))
				continue
			}
			v.live[r] = e
			v.versions[r] = append(v.versions[r], e.Seq)
			v.rootOf[e.Seq] = r
		default:
			v.live[e.Seq] = e
			v.versions[e.Seq] = []int{e.Seq}
			v.rootOf[e.Seq] = e.Seq
		}
	}
	return v
}

// root maps any entry number to the first entry number of what it is about.
func (v *View) root(seq int) int {
	if r, ok := v.rootOf[seq]; ok {
		return r
	}
	return seq
}

// Live is the current version of what was first recorded as entry root.
func (v *View) Live(root int) (*Entry, bool) { e, ok := v.live[root]; return e, ok }

// Roots lists the first entry numbers of live things of one kind, in order.
func (v *View) Roots(kind string) []int {
	var out []int
	for r, e := range v.live {
		if e.Kind == kind {
			out = append(out, r)
		}
	}
	sort.Ints(out)
	return out
}

func (v *View) Versions(root int) []int { return v.versions[root] }
func (v *View) VoidedBy(root int) int   { return v.voided[root] }

func (v *View) order(r int) *Order {
	if e, ok := v.live[r]; ok && e.Kind == KindOrder {
		return e.Order
	}
	return nil
}
func (v *View) invoice(r int) *Invoice {
	if e, ok := v.live[r]; ok && e.Kind == KindInvoice {
		return e.Invoice
	}
	return nil
}
func (v *View) export(r int) *Export {
	if e, ok := v.live[r]; ok && e.Kind == KindExport {
		return e.Export
	}
	return nil
}

// refName names a missing reference the way the operator can act on it.
func (v *View) refName(r int, kind string) string {
	if w, gone := v.voided[r]; gone {
		return fmt.Sprintf("%s #%d, which was withdrawn by entry #%d", kind, r, w)
	}
	return fmt.Sprintf("%s #%d, which is not in the register", kind, r)
}

// Check is every rule that ties entries to each other. Record runs it on the
// register as it would stand with a new entry, and refuses the entry if any
// rule fails, naming the entries involved.
func (v *View) Check() error {
	orderNos := map[string]int{}
	for _, r := range v.Roots(KindOrder) {
		o := v.order(r)
		k := exactKey(o.Number)
		if other, dup := orderNos[k]; dup {
			return fmt.Errorf("order number %q is already order #%d", o.Number, other)
		}
		orderNos[k] = r
	}

	// Invoices: against a live order, within what was ordered, never twice.
	invoiced := map[[2]int]int64{} // order, order line → quantity invoiced
	invoiceNos := map[string]int{}
	for _, r := range v.Roots(KindInvoice) {
		inv := v.invoice(r)
		o := v.order(inv.Order)
		if o == nil {
			return fmt.Errorf("invoice %s (#%d) refers to %s; withdraw or correct the invoice first", inv.Number, r, v.refName(inv.Order, "order"))
		}
		k := o.Supplier.GSTIN + "|" + exactKey(inv.Number)
		if other, dup := invoiceNos[k]; dup {
			return fmt.Errorf("invoice %s from %s is already recorded as #%d; correct that entry instead of recording it again", inv.Number, o.Supplier.GSTIN, other)
		}
		invoiceNos[k] = r
		for _, l := range inv.Lines {
			if l.Line < 0 || l.Line >= len(o.Lines) {
				return fmt.Errorf("invoice %s (#%d) refers to line %d of order %s, which has %d lines", inv.Number, r, l.Line+1, o.Number, len(o.Lines))
			}
			invoiced[[2]int{inv.Order, l.Line}] += l.Qty
		}
	}
	for key, q := range invoiced {
		o := v.order(key[0])
		if ordered := o.Lines[key[1]].Qty; q > ordered {
			return fmt.Errorf("invoices against order %s line %d (%s) would total %s %s, more than the %s ordered: goods beyond the order are not covered by it (%s)",
				o.Number, key[1]+1, o.Lines[key[1]].Description, FormatQty(q), o.Lines[key[1]].Unit, FormatQty(ordered), v.invoicesOn(key[0], key[1]))
		}
	}

	// Warehouse receipts: warehouse route only, one per invoice, not before the invoice.
	whOf := map[int]int{}
	for _, r := range v.Roots(KindWarehouse) {
		w := v.live[r].Warehouse
		inv := v.invoice(w.Invoice)
		if inv == nil {
			return fmt.Errorf("warehouse receipt #%d refers to %s", r, v.refName(w.Invoice, "invoice"))
		}
		if o := v.order(inv.Order); o.Route != "warehouse" {
			return fmt.Errorf("invoice %s is on order %s, which moves goods directly to %s, not through a warehouse", inv.Number, o.Number, o.ExportFrom)
		}
		if other, dup := whOf[w.Invoice]; dup {
			return fmt.Errorf("invoice %s already has a warehouse receipt, #%d; correct that one instead", inv.Number, other)
		}
		whOf[w.Invoice] = r
		if w.ReceivedOn.Before(inv.Date) {
			return fmt.Errorf("the warehouse receipt date %s is before invoice %s dated %s", w.ReceivedOn.Pretty(), inv.Number, inv.Date.Pretty())
		}
	}

	// Shipping bills: against live invoice lines, never more than was invoiced.
	exported := map[[2]int]int64{}
	sbNos := map[string]int{}
	for _, r := range v.Roots(KindExport) {
		x := v.export(r)
		k := exactKey(x.SBNo) + "|" + exactKey(x.Port)
		if other, dup := sbNos[k]; dup {
			return fmt.Errorf("shipping bill %s at %s is already recorded as #%d; correct that entry instead", x.SBNo, x.Port, other)
		}
		sbNos[k] = r
		for _, l := range x.Lines {
			inv := v.invoice(l.Invoice)
			if inv == nil {
				return fmt.Errorf("shipping bill %s (#%d) refers to %s; correct the shipping bill first", x.SBNo, r, v.refName(l.Invoice, "invoice"))
			}
			if l.Line < 0 || l.Line >= len(inv.Lines) {
				return fmt.Errorf("shipping bill %s (#%d) refers to line %d of invoice %s, which has %d lines", x.SBNo, r, l.Line+1, inv.Number, len(inv.Lines))
			}
			if x.SBDate.Before(inv.Date) {
				return fmt.Errorf("shipping bill %s is dated %s, before invoice %s dated %s that it is meant to carry", x.SBNo, x.SBDate.Pretty(), inv.Number, inv.Date.Pretty())
			}
			exported[[2]int{l.Invoice, l.Line}] += l.Qty
		}
	}
	for key, q := range exported {
		inv := v.invoice(key[0])
		o := v.order(inv.Order)
		il := inv.Lines[key[1]]
		if q > il.Qty {
			return fmt.Errorf("shipping bills against invoice %s line %d (%s) would total %s %s, more than the %s invoiced (%s)",
				inv.Number, key[1]+1, o.Lines[il.Line].Description, FormatQty(q), o.Lines[il.Line].Unit, FormatQty(il.Qty), v.billsOn(key[0], key[1]))
		}
	}

	// EGMs: one per shipping bill, not before it.
	egmOf := map[int]int{}
	for _, r := range v.Roots(KindEGM) {
		g := v.live[r].EGM
		x := v.export(g.Export)
		if x == nil {
			return fmt.Errorf("EGM %s (#%d) refers to %s", g.Number, r, v.refName(g.Export, "shipping bill"))
		}
		if other, dup := egmOf[g.Export]; dup {
			return fmt.Errorf("shipping bill %s already has an EGM, #%d; correct that one instead", x.SBNo, other)
		}
		egmOf[g.Export] = r
		if first := Latest(x.SBDate, x.LEODate); g.Date.Before(first) {
			return fmt.Errorf("the EGM date %s is before shipping bill %s's date %s", g.Date.Pretty(), x.SBNo, first.Pretty())
		}
	}

	// Letters marked sent: about something live, after it existed, once per recipient.
	sentKeys := map[string]int{}
	for _, r := range v.Roots(KindSent) {
		s := v.live[r].Sent
		var since Date
		switch s.Doc {
		case DocIntimation:
			o := v.order(s.Ref)
			if o == nil {
				return fmt.Errorf("sent mark #%d refers to %s", r, v.refName(s.Ref, "order"))
			}
			if s.To != "officer" {
				return fmt.Errorf("the intimation goes to the supplier's jurisdictional officer (condition v); the order itself is what the supplier gets")
			}
			since = o.Date
		case DocWarehouse:
			e, ok := v.live[s.Ref]
			if !ok || e.Kind != KindWarehouse {
				return fmt.Errorf("sent mark #%d refers to %s", r, v.refName(s.Ref, "warehouse receipt"))
			}
			since = e.Warehouse.ReceivedOn
		case DocProof:
			x := v.export(s.Ref)
			if x == nil {
				return fmt.Errorf("sent mark #%d refers to %s", r, v.refName(s.Ref, "shipping bill"))
			}
			g, ok := egmOf[s.Ref]
			if !ok {
				return fmt.Errorf("record the EGM or export report for shipping bill %s first: the proof under condition (ix) includes it", x.SBNo)
			}
			if !v.billCarriesSupplier(x, s.Supplier) {
				return fmt.Errorf("shipping bill %s carries no invoice from supplier %s", x.SBNo, s.Supplier)
			}
			since = v.live[g].EGM.Date
		}
		if s.On.Before(since) {
			return fmt.Errorf("it cannot have been sent on %s, before the paper it sends existed (%s)", s.On.Pretty(), since.Pretty())
		}
		k := fmt.Sprintf("%s|%d|%s|%s", s.Doc, s.Ref, s.Supplier, s.To)
		if other, dup := sentKeys[k]; dup {
			return fmt.Errorf("that letter is already marked sent to the %s, entry #%d; correct that entry instead", s.To, other)
		}
		sentKeys[k] = r
	}
	return nil
}

func (v *View) billCarriesSupplier(x *Export, gstin string) bool {
	for _, l := range x.Lines {
		if inv := v.invoice(l.Invoice); inv != nil {
			if o := v.order(inv.Order); o != nil && o.Supplier.GSTIN == gstin {
				return true
			}
		}
	}
	return false
}

// invoicesOn names the invoices counted against an order line, so a refused
// correction says which entries still hold the old quantity.
func (v *View) invoicesOn(order, line int) string {
	var names []string
	for _, r := range v.Roots(KindInvoice) {
		inv := v.invoice(r)
		if inv.Order != order {
			continue
		}
		for _, l := range inv.Lines {
			if l.Line == line {
				names = append(names, fmt.Sprintf("invoice %s #%d: %s", inv.Number, r, FormatQty(l.Qty)))
			}
		}
	}
	return "counted: " + strings.Join(names, "; ")
}

func (v *View) billsOn(invoice, line int) string {
	var names []string
	for _, r := range v.Roots(KindExport) {
		x := v.export(r)
		for _, l := range x.Lines {
			if l.Invoice == invoice && l.Line == line {
				names = append(names, fmt.Sprintf("shipping bill %s #%d: %s", x.SBNo, r, FormatQty(l.Qty)))
			}
		}
	}
	return "counted: " + strings.Join(names, "; ")
}

// Later entries point at lines by position: a shipping bill at an invoice's
// line 2, an invoice at an order's line 2. A correction must not slide a
// different item into a position something already counts against, or the
// shipped or invoiced quantity silently moves to other goods.

// keepPlaces orders a corrected invoice's lines so every order line keeps the
// position it had in the version being replaced; lines new to the invoice go
// at the end.
func keepPlaces(old, next []InvoiceLine) []InvoiceLine {
	out := make([]InvoiceLine, 0, len(next))
	used := make([]bool, len(next))
	for _, o := range old {
		for i, n := range next {
			if !used[i] && n.Line == o.Line {
				out, used[i] = append(out, n), true
				break
			}
		}
	}
	for i, n := range next {
		if !used[i] {
			out = append(out, n)
		}
	}
	return out
}

// shippedLinesStay refuses an invoice correction that drops or moves a line a
// shipping bill carries.
func (v *View) shippedLinesStay(root int, old *Invoice, next []InvoiceLine) error {
	o := v.order(old.Order)
	for _, xr := range v.Roots(KindExport) {
		x := v.export(xr)
		for _, xl := range x.Lines {
			if xl.Invoice != root || xl.Line >= len(old.Lines) {
				continue
			}
			was := old.Lines[xl.Line].Line
			if xl.Line < len(next) && next[xl.Line].Line == was {
				continue
			}
			goods := fmt.Sprintf("order line %d", was+1)
			if o != nil && was < len(o.Lines) {
				goods = o.Lines[was].Description
			}
			return fmt.Errorf("shipping bill %s (#%d) carries %s of %s from this invoice, and this correction would drop that line or move it to another place: correct or withdraw the shipping bill first", x.SBNo, xr, FormatQty(xl.Qty), goods)
		}
	}
	return nil
}

func sameGoods(a, b Line) bool {
	return Key(a.Description) == Key(b.Description) && Key(a.Unit) == Key(b.Unit)
}

// invoicedLinesStay refuses an order correction that removes or reorders a
// line an invoice is counted against. A line changed in place (a spelling, a
// figure) is allowed; another of the order's goods turning up in its place,
// or the line itself turning up elsewhere, is a move.
func (v *View) invoicedLinesStay(root int, old *Order, next *Order) error {
	for _, r := range v.Roots(KindInvoice) {
		inv := v.invoice(r)
		if inv.Order != root {
			continue
		}
		for _, l := range inv.Lines {
			i := l.Line
			if i >= len(old.Lines) || (i < len(next.Lines) && sameGoods(old.Lines[i], next.Lines[i])) {
				continue
			}
			moved := i >= len(next.Lines)
			for k := range old.Lines {
				if k != i && i < len(next.Lines) && sameGoods(old.Lines[k], next.Lines[i]) {
					moved = true
				}
			}
			for j := range next.Lines {
				if j != i && sameGoods(old.Lines[i], next.Lines[j]) {
					moved = true
				}
			}
			if moved {
				return fmt.Errorf("invoice %s (#%d) is counted against order line %d (%s), and this correction would remove that line or put other goods in its place: keep every invoiced line where it is (change its figures there, add new lines at the end), or correct that invoice first", inv.Number, r, i+1, old.Lines[i].Description)
			}
		}
	}
	return nil
}
