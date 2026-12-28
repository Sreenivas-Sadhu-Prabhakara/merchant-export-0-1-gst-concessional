package concession

import (
	"fmt"
	"sort"
	"strings"
)

// Levels, worst first.
const (
	Red   = "red"   // the concession is lost or a condition has failed
	Amber = "amber" // something needs doing, or the answer depends on a reading
	Open  = "open"  // clock running, nothing due yet
	Green = "green" // every condition this register can see is met
)

// Condition states.
const (
	Met      = "met"
	Pending  = "open"
	Failed   = "failed"
	Check    = "check"    // depends on a reading or on something the tool cannot see
	Declared = "declared" // the operator's own statement; the tool cannot see it
	NA       = "n/a"
)

type ConditionStatus struct {
	Code   string `json:"code"` // the notification's own numbering
	Rule   string `json:"rule"`
	State  string `json:"state"`
	Detail string `json:"detail"`
}

// Allocation is one shipping bill's quantity against one invoice line, and
// how it is judged against day 90.
type Allocation struct {
	Export  int    `json:"export"`
	SBNo    string `json:"sbNo"`
	SBDate  Date   `json:"sbDate"`
	LEODate Date   `json:"leoDate"`
	EGMNo   string `json:"egmNo"`
	EGMDate Date   `json:"egmDate"`
	Qty     int64  `json:"qtyMilli"`
	Verdict string `json:"verdict"` // intime, lastday, straddle, noegm, late
	Note    string `json:"note"`
}

type LineStatus struct {
	Line        int          `json:"line"` // position on the invoice
	Description string       `json:"description"`
	HSN         string       `json:"hsn"`
	Unit        string       `json:"unit"`
	Qty         int64        `json:"qtyMilli"`
	Value       int64        `json:"valuePaise"`
	InTime      int64        `json:"inTimeMilli"`    // exported, every date on or before day 90
	Unsettled   int64        `json:"unsettledMilli"` // on a shipping bill, but its EGM is missing or its dates straddle day 90
	Late        int64        `json:"lateMilli"`      // shipping bill after day 90
	Remaining   int64        `json:"remainingMilli"`
	AtRisk      int64        `json:"atRiskPaise"` // taxable value of what is late, or unexported after day 90
	Allocations []Allocation `json:"allocations"`
}

type InvoiceStatus struct {
	Seq         int               `json:"seq"`
	Order       int               `json:"order"`
	OrderNo     string            `json:"orderNo"`
	Supplier    Party             `json:"supplier"`
	Number      string            `json:"number"`
	Date        Date              `json:"date"`
	Deadline    Date              `json:"deadline"`
	DaysLeft    int               `json:"daysLeft"` // negative once day 90 has passed
	Level       string            `json:"level"`
	Headline    string            `json:"headline"`
	Reasons     []string          `json:"reasons"`
	Lines       []LineStatus      `json:"lines"`
	Conditions  []ConditionStatus `json:"conditions"`
	AtRisk      int64             `json:"atRiskPaise"`
	Value       int64             `json:"valuePaise"`
	LookAlikes  []string          `json:"lookAlikes"`
	Corrections int               `json:"corrections"`
}

type OrderWaiting struct {
	Seq        int    `json:"seq"`
	Number     string `json:"number"`
	Date       Date   `json:"date"`
	Supplier   Party  `json:"supplier"`
	Value      int64  `json:"valuePaise"`
	Intimated  bool   `json:"intimated"`
	Invoiced   bool   `json:"invoiced"`
	Unbilled   bool   `json:"unbilled"` // some ordered quantity is not yet invoiced
	RCMCIssue  string `json:"rcmcIssue"`
	Intimation string `json:"intimation"`
}

type Counts struct {
	Invoices int   `json:"invoices"`
	Red      int   `json:"red"`
	Amber    int   `json:"amber"`
	Open     int   `json:"open"`
	Green    int   `json:"green"`
	Nearing  int   `json:"nearing"` // open quantity and day 90 within the warning window
	AtRisk   int64 `json:"atRiskPaise"`
}

type Board struct {
	AsOf     Date            `json:"asOf"`
	WarnDays int             `json:"warnDays"`
	Invoices []InvoiceStatus `json:"invoices"`
	Orders   []OrderWaiting  `json:"orders"`
	Counts   Counts          `json:"counts"`
	Problems []string        `json:"problems"`
}

// Deadline is day 90: the invoice date plus the period, counting from the day
// after the invoice (General Clauses Act, s. 9: "from" excludes the first day).
func Deadline(invoiceDate Date, periodDays int) Date { return invoiceDate.AddDays(periodDays) }

// judge places one shipping bill against day 90. The notifications do not say
// which customs date is "the" export date, so the tool takes the shipping bill
// date as the earliest reading and the latest of shipping bill, let export
// order and EGM as the safest one, and says so when they fall either side.
func judge(x *Export, g *EGM, deadline Date) (string, string) {
	switch {
	case x.SBDate.After(deadline):
		return "late", fmt.Sprintf("shipping bill dated %s, after day 90 (%s)", x.SBDate.Pretty(), deadline.Pretty())
	case g == nil:
		return "noegm", "shipping bill within day 90, but no EGM or export report is recorded yet: the export is not proved"
	}
	last := Latest(x.SBDate, x.LEODate, g.Date)
	switch {
	case last.After(deadline):
		return "straddle", fmt.Sprintf("shipping bill %s is within day 90 but the %s is after it (%s): the notifications do not say which date counts", x.SBDate.Pretty(), laterName(x, g, last), deadline.Pretty())
	case last == deadline:
		return "lastday", "the last customs date falls on day 90 itself: in time if the invoice date is not counted, one day late if it is"
	}
	return "intime", ""
}

func laterName(x *Export, g *EGM, last Date) string {
	if g.Date == last {
		return "EGM date " + g.Date.Pretty()
	}
	return "let export order date " + x.LEODate.Pretty()
}

// BuildBoard works out, as of a day, where every invoice stands.
func (b *Book) BuildBoard(asOf Date) Board {
	v := Replay(b.Entries)
	warn := b.Settings.WarnDays
	out := Board{AsOf: asOf, WarnDays: warn, Invoices: []InvoiceStatus{}, Orders: []OrderWaiting{}, Problems: append([]string{}, v.Problems...)}

	egmOf := map[int]*EGM{}
	for _, r := range v.Roots(KindEGM) {
		egmOf[v.live[r].EGM.Export] = v.live[r].EGM
	}
	sent := map[string]Date{}
	for _, r := range v.Roots(KindSent) {
		s := v.live[r].Sent
		sent[fmt.Sprintf("%s|%d|%s|%s", s.Doc, s.Ref, s.Supplier, s.To)] = s.On
	}
	whOf := map[int]*Warehouse{}
	whSeq := map[int]int{}
	for _, r := range v.Roots(KindWarehouse) {
		w := v.live[r].Warehouse
		whOf[w.Invoice], whSeq[w.Invoice] = w, r
	}
	invoiced := map[[2]int]int64{}
	byKey := map[string][]string{}
	for _, r := range v.Roots(KindInvoice) {
		inv := v.invoice(r)
		for _, l := range inv.Lines {
			invoiced[[2]int{inv.Order, l.Line}] += l.Qty
		}
		if o := v.order(inv.Order); o != nil {
			k := o.Supplier.GSTIN + "|" + Key(inv.Number)
			byKey[k] = append(byKey[k], fmt.Sprintf("%s (#%d)", inv.Number, r))
		}
	}

	// Orders: the clock has not started until there is an invoice.
	for _, r := range v.Roots(KindOrder) {
		o := v.order(r)
		w := OrderWaiting{Seq: r, Number: o.Number, Date: o.Date, Supplier: o.Supplier}
		w.Value, _, _, _ = o.Totals()
		_, w.Intimated = sent[fmt.Sprintf("%s|%d||officer", DocIntimation, r)]
		if w.Intimated {
			w.Intimation = sent[fmt.Sprintf("%s|%d||officer", DocIntimation, r)].Pretty()
		}
		for i, l := range o.Lines {
			q := invoiced[[2]int{r, i}]
			if q > 0 {
				w.Invoiced = true
			}
			if q < l.Qty {
				w.Unbilled = true
			}
		}
		w.RCMCIssue = rcmcIssue(o, o.Date)
		out.Orders = append(out.Orders, w)
	}

	for _, r := range v.Roots(KindInvoice) {
		inv := v.invoice(r)
		o := v.order(inv.Order)
		if o == nil {
			out.Problems = append(out.Problems, fmt.Sprintf("invoice #%d has no live order", r))
			continue
		}
		st := InvoiceStatus{Seq: r, Order: inv.Order, OrderNo: o.Number, Supplier: o.Supplier, Number: inv.Number, Date: inv.Date,
			Deadline: Deadline(inv.Date, o.Rates.PeriodDays), Corrections: len(v.versions[r]) - 1, Reasons: []string{}, LookAlikes: []string{}}
		st.DaysLeft = asOf.DaysUntil(st.Deadline)
		if same := byKey[o.Supplier.GSTIN+"|"+Key(inv.Number)]; len(same) > 1 {
			for _, s := range same {
				if s != fmt.Sprintf("%s (#%d)", inv.Number, r) {
					st.LookAlikes = append(st.LookAlikes, s)
				}
			}
		}
		exports := map[int]*Export{}
		for _, xr := range v.Roots(KindExport) {
			exports[xr] = v.export(xr)
		}
		billsUsed := []int{}
		for li, il := range inv.Lines {
			ol := o.Lines[il.Line]
			ls := LineStatus{Line: li, Description: ol.Description, HSN: ol.HSN, Unit: ol.Unit, Qty: il.Qty, Value: il.Value, Allocations: []Allocation{}}
			for _, xr := range v.Roots(KindExport) {
				x := exports[xr]
				for _, xl := range x.Lines {
					if xl.Invoice != r || xl.Line != li {
						continue
					}
					g := egmOf[xr]
					verdict, note := judge(x, g, st.Deadline)
					a := Allocation{Export: xr, SBNo: x.SBNo, SBDate: x.SBDate, LEODate: x.LEODate, Qty: xl.Qty, Verdict: verdict, Note: note}
					if g != nil {
						a.EGMNo, a.EGMDate = g.Number, g.Date
					}
					ls.Allocations = append(ls.Allocations, a)
					switch verdict {
					case "intime", "lastday":
						ls.InTime += xl.Qty
					case "late":
						ls.Late += xl.Qty
					default:
						ls.Unsettled += xl.Qty
					}
					billsUsed = appendOnce(billsUsed, xr)
				}
			}
			ls.Remaining = ls.Qty - ls.InTime - ls.Unsettled - ls.Late
			atRiskQty := ls.Late
			if st.DaysLeft < 0 {
				atRiskQty += ls.Remaining
			}
			ls.AtRisk = Share(ls.Value, atRiskQty, ls.Qty)
			st.AtRisk += ls.AtRisk
			st.Value += ls.Value
			st.Lines = append(st.Lines, ls)
		}

		st.Conditions, st.Level, st.Headline, st.Reasons = judgeInvoice(v, o, inv, r, st, billsUsed, exports, egmOf, sent, whOf[r], whSeq[r], warn)
		out.Invoices = append(out.Invoices, st)
	}

	rank := map[string]int{Red: 0, Amber: 1, Open: 2, Green: 3}
	sort.SliceStable(out.Invoices, func(i, j int) bool {
		a, b := out.Invoices[i], out.Invoices[j]
		if rank[a.Level] != rank[b.Level] {
			return rank[a.Level] < rank[b.Level]
		}
		return a.Deadline.Before(b.Deadline)
	})
	for _, s := range out.Invoices {
		out.Counts.Invoices++
		out.Counts.AtRisk += s.AtRisk
		switch s.Level {
		case Red:
			out.Counts.Red++
		case Amber:
			out.Counts.Amber++
		case Open:
			out.Counts.Open++
		case Green:
			out.Counts.Green++
		}
		if s.DaysLeft >= 0 && s.DaysLeft <= warn && remaining(s) > 0 {
			out.Counts.Nearing++
		}
	}
	return out
}

func remaining(s InvoiceStatus) int64 {
	var n int64
	for _, l := range s.Lines {
		n += l.Remaining + l.Unsettled
	}
	return n
}

func appendOnce(xs []int, x int) []int {
	for _, y := range xs {
		if y == x {
			return xs
		}
	}
	return append(xs, x)
}

func appendOnceText(xs []string, x string) []string {
	for _, y := range xs {
		if y == x {
			return xs
		}
	}
	return append(xs, x)
}

func rcmcIssue(o *Order, on Date) string {
	switch {
	case o.RCMCValidTo.Zero():
		return "the RCMC's validity date is not recorded on the order, so the tool cannot see whether you were registered"
	case o.RCMCValidTo.Before(on):
		return fmt.Sprintf("the RCMC on the order ran to %s, before %s", o.RCMCValidTo.Pretty(), on.Pretty())
	}
	return ""
}

func judgeInvoice(v *View, o *Order, inv *Invoice, r int, st InvoiceStatus, bills []int, exports map[int]*Export, egmOf map[int]*EGM,
	sent map[string]Date, wh *Warehouse, whSeq int, warn int) ([]ConditionStatus, string, string, []string) {

	level := Open
	var reasons []string
	firstOf := map[string]string{} // the first reason raised at each level becomes the headline
	raise := func(l, why string) {
		reasons = append(reasons, why)
		if _, ok := firstOf[l]; !ok {
			firstOf[l] = why
		}
		if l == Red || (l == Amber && level != Red) {
			level = l
		}
	}
	cs := []ConditionStatus{}
	add := func(code, state, detail string) {
		cs = append(cs, ConditionStatus{Code: code, Rule: Conditions[code], State: state, Detail: detail})
	}

	add("i", Met, fmt.Sprintf("tax invoice %s dated %s is recorded", inv.Number, inv.Date.Pretty()))

	// (ii) the 90 days.
	var rem, unsettled, late, inTime, lastDay int64
	straddle, noEGM := false, false
	for _, l := range st.Lines {
		rem += l.Remaining
		unsettled += l.Unsettled
		late += l.Late
		inTime += l.InTime
		for _, a := range l.Allocations {
			switch a.Verdict {
			case "lastday":
				lastDay += a.Qty
			case "straddle":
				straddle = true
			case "noegm":
				noEGM = true
			}
		}
	}
	day := fmt.Sprintf("day 90 is %s", st.Deadline.Pretty())
	switch {
	case late > 0:
		add("ii", Failed, fmt.Sprintf("%s; part was shipped after it", day))
		raise(Red, fmt.Sprintf("Exported after day 90: taxable value %s no longer qualifies", FormatPaise(st.AtRisk)))
	case rem > 0 && st.DaysLeft < 0:
		add("ii", Failed, fmt.Sprintf("%s, %d days ago, and part of the goods has no shipping bill", day, -st.DaysLeft))
		raise(Red, fmt.Sprintf("Day 90 has passed with goods not exported: taxable value %s no longer qualifies", FormatPaise(st.AtRisk)))
	case straddle || (noEGM && st.DaysLeft < 0):
		add("ii", Check, day+"; whether every shipment counts as in time depends on its EGM, see the shipping bills below")
	case rem > 0 || unsettled > 0:
		add("ii", Pending, fmt.Sprintf("%s, %d days from %s", day, st.DaysLeft, "the day asked about"))
	case lastDay > 0:
		add("ii", Check, day+"; the last customs date is day 90 itself")
	default:
		add("ii", Met, day+"; every line was shipped and proved by its EGM on or before it")
	}
	if rem > 0 && st.DaysLeft >= 0 {
		if st.DaysLeft <= warn {
			raise(Amber, fmt.Sprintf("Nearing day 90: %d days left (%s) and goods still to export", st.DaysLeft, st.Deadline.Pretty()))
		} else {
			raise(Open, fmt.Sprintf("%d days left to export (day 90 is %s)", st.DaysLeft, st.Deadline.Pretty()))
		}
	}
	if straddle {
		raise(Amber, "A shipping bill falls within day 90 but its EGM or let export order is after it: keep the papers and ask your adviser which date counts")
	}
	if noEGM {
		if st.DaysLeft < 0 {
			raise(Amber, "Day 90 has passed: a shipping bill was in time but its EGM is not recorded, so the export is not proved")
		} else {
			raise(Amber, "A shipping bill has no EGM or export report recorded yet")
		}
	}
	if lastDay > 0 {
		raise(Amber, "A shipment's last customs date is day 90 itself: in time on the usual reading, but keep the proof")
	}

	// (iii) GSTIN and invoice number on the shipping bill.
	switch {
	case len(bills) == 0:
		add("iii", Pending, fmt.Sprintf("not shipped yet: the shipping bill must show GSTIN %s and invoice %s", o.Supplier.GSTIN, inv.Number))
	default:
		unconfirmed := []string{}
		for _, xr := range bills {
			if !exports[xr].GSTINShown {
				unconfirmed = append(unconfirmed, exports[xr].SBNo)
			}
		}
		if len(unconfirmed) > 0 {
			add("iii", Pending, fmt.Sprintf("not confirmed on shipping bill %v: check that it shows GSTIN %s and invoice %s", unconfirmed, o.Supplier.GSTIN, inv.Number))
			raise(Amber, "Not confirmed that the shipping bill shows the supplier's GSTIN and invoice number (condition iii)")
		} else {
			add("iii", Declared, "you confirmed every shipping bill carrying this invoice shows the supplier's GSTIN and invoice number")
		}
	}

	// (iv) registration with a council or board.
	issue := rcmcIssue(o, Latest(o.Date, inv.Date))
	switch {
	case issue == "":
		add("iv", Declared, fmt.Sprintf("%s, RCMC %s, valid to %s", o.Council, o.RCMC, o.RCMCValidTo.Pretty()))
	case o.RCMCValidTo.Zero():
		add("iv", Check, issue)
		raise(Amber, "RCMC validity not recorded (condition iv)")
	default:
		add("iv", Failed, issue)
		raise(Red, "Your RCMC had expired by the order or invoice date (condition iv)")
	}

	// (v) the order and its copy to the officer.
	on, told := sent[fmt.Sprintf("%s|%d||officer", DocIntimation, inv.Order)]
	switch {
	case inv.Date.Before(o.Date):
		add("v", Check, fmt.Sprintf("the invoice (%s) is dated before the order (%s): the order should come first", inv.Date.Pretty(), o.Date.Pretty()))
		raise(Amber, "The invoice is dated before the order it is meant to be supplied against")
	case !told:
		add("v", Pending, "the copy of the order to the supplier's jurisdictional officer is not marked sent")
		raise(Amber, "Copy of the order to the supplier's officer not marked sent (condition v)")
	case on.After(inv.Date):
		add("v", Check, fmt.Sprintf("the copy went to the officer on %s, after the supply was invoiced on %s", on.Pretty(), inv.Date.Pretty()))
		raise(Amber, "The officer was sent the order only after the supply")
	default:
		add("v", Declared, fmt.Sprintf("order %s dated %s; copy marked sent to the officer on %s", o.Number, o.Date.Pretty(), on.Pretty()))
	}

	// (vi) movement, (vii) aggregation, and (viii) the warehouse papers.
	if o.Route == "direct" {
		add("vi", Declared, "you recorded that the goods move directly to "+o.ExportFrom)
	} else {
		add("vi", Declared, "you recorded that the goods move directly to the registered warehouse "+o.Warehouse)
	}
	var withOthers []string // shipping bills that also carry another supplier's goods
	for _, xr := range bills {
		for _, xl := range exports[xr].Lines {
			if i2 := v.invoice(xl.Invoice); i2 != nil {
				if o2 := v.order(i2.Order); o2 != nil && o2.Supplier.GSTIN != o.Supplier.GSTIN {
					withOthers = appendOnceText(withOthers, exports[xr].SBNo+" (with "+o2.Supplier.Name+")")
				}
			}
		}
	}
	switch {
	case len(withOthers) == 0:
		add("vii", NA, "no shipping bill recorded carries these goods together with another supplier's")
	case o.Route == "warehouse":
		add("vii", Declared, fmt.Sprintf("aggregated on shipping bill %s; you recorded that the goods went through the registered warehouse %s", strings.Join(withOthers, ", "), o.Warehouse))
	default:
		add("vii", Check, fmt.Sprintf("shipping bill %s also carries another supplier's goods, but this order moved the goods directly to %s: supplies aggregated from several suppliers must each go to a registered warehouse first", strings.Join(withOthers, ", "), o.ExportFrom))
		raise(Amber, "Goods from more than one supplier are on one shipping bill, but this order moved them directly rather than through a registered warehouse (condition vii)")
	}
	if o.Route == "direct" {
		add("viii", NA, "not through a warehouse")
	} else {
		switch {
		case wh == nil:
			add("viii", Pending, "no receipt in the warehouse is recorded for this invoice")
			raise(Amber, "Warehouse receipt not recorded (condition viii)")
		default:
			missing := []string{}
			if !wh.Endorsed {
				missing = append(missing, "receipt not endorsed on the tax invoice")
			}
			for _, to := range []string{"supplier", "officer"} {
				if _, ok := sent[fmt.Sprintf("%s|%d||%s", DocWarehouse, whSeq, to)]; !ok {
					missing = append(missing, "not marked sent to the "+to)
				}
			}
			if len(missing) == 0 {
				add("viii", Declared, fmt.Sprintf("received %s, acknowledgement %s, sent to the supplier and the officer", wh.ReceivedOn.Pretty(), wh.Ack))
			} else {
				add("viii", Pending, fmt.Sprintf("received %s, acknowledgement %s; %v", wh.ReceivedOn.Pretty(), wh.Ack, missing))
				raise(Amber, "Endorsed invoice and warehouse acknowledgement not complete or not sent (condition viii)")
			}
		}
	}

	// (ix) the proof of export.
	if len(bills) == 0 {
		add("ix", Pending, "nothing shipped yet")
	} else {
		missing := []string{}
		for _, xr := range bills {
			if egmOf[xr] == nil {
				missing = append(missing, "shipping bill "+exports[xr].SBNo+": no EGM yet")
				continue
			}
			for _, to := range []string{"supplier", "officer"} {
				if _, ok := sent[fmt.Sprintf("%s|%d|%s|%s", DocProof, xr, o.Supplier.GSTIN, to)]; !ok {
					missing = append(missing, "shipping bill "+exports[xr].SBNo+": proof not marked sent to the "+to)
				}
			}
		}
		if len(missing) == 0 {
			add("ix", Declared, "shipping bill and EGM proof marked sent to the supplier and the officer")
		} else {
			add("ix", Pending, fmt.Sprintf("%v", missing))
			if !noEGM {
				raise(Amber, "Proof of export not yet marked sent to the supplier and the officer (condition ix)")
			}
		}
	}

	headline := firstOf[level]
	if level == Open && rem+unsettled == 0 {
		level = Green
		headline = "Every line shipped in time, and every condition this register can see is recorded as met"
	}
	if reasons == nil {
		reasons = []string{}
	}
	return cs, level, headline, reasons
}
