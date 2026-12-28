package concession

import (
	"errors"
	"fmt"
	"html/template"
	"io"
	"strings"
)

// Every letter this tool prepares is laid out in this one file. Neither
// notification prescribes a format for the order, the copy to the officer,
// the warehouse papers or the proof of export; these are the tool's own
// working layouts, and every page says so on screen.

// LetterLine is one row of a letter's goods table.
type LetterLine struct {
	Description, HSN, Unit, Qty, Value string
	Invoice, InvoiceDate, Deadline     string
	Verdict                            string
}

type Letter struct {
	Kind, Title, Ref string
	Date             string // the date on the letter: the order date, or today for a letter written now
	From             Party
	FromExtra        []string
	To               []string
	Subject          string
	Paras            []string
	Lines            []LetterLine
	ShowInvoice      bool
	Totals           []string
	Undertakings     []string
	CopyTo           []string
	Stamp            string // printed: the paper must not be used as it stands
	Warnings         []string
	Status           []string // screen only: what has and has not been marked sent
	Revised          string
}

// Prepare builds one letter from the register. doc is "order", "intimation",
// "warehouse" or "proof"; ref is the entry it is about; supplier picks the
// supplier on a shipping bill that carries goods from more than one.
func (b *Book) Prepare(doc string, ref int, supplier string, today Date) (Letter, error) {
	v := Replay(b.Entries)
	root := v.root(ref)
	board := b.BuildBoard(today)
	sent := map[string]Date{}
	for _, r := range v.Roots(KindSent) {
		s := v.live[r].Sent
		sent[fmt.Sprintf("%s|%d|%s|%s", s.Doc, s.Ref, s.Supplier, s.To)] = s.On
	}
	sentLine := func(key, who string) string {
		if on, ok := sent[key]; ok {
			return fmt.Sprintf("Marked sent to the %s on %s (your own record).", who, on.Pretty())
		}
		return fmt.Sprintf("Prepared only. Not marked sent to the %s: once you have sent it, record that under Orders or Exports.", who)
	}

	switch doc {
	case "order", DocIntimation:
		o := v.order(root)
		if o == nil {
			return Letter{}, fmt.Errorf("there is no live order #%d", ref)
		}
		value, cgst, sgst, igst := o.Totals()
		l := Letter{Kind: doc, Ref: o.Number, Date: o.Date.Pretty(), From: o.Exporter,
			FromExtra: []string{"Registered with " + o.Council + ", RCMC No. " + o.RCMC + rcmcTo(o)}}
		if n := len(v.versions[root]); n > 1 {
			l.Revised = fmt.Sprintf("Revised order: this version replaces %d earlier version(s) in the register; reason given: %s", n-1, v.live[root].Reason)
		}
		for _, ln := range o.Lines {
			l.Lines = append(l.Lines, LetterLine{Description: ln.Description, HSN: ln.HSN, Unit: ln.Unit, Qty: FormatQty(ln.Qty), Value: FormatPaise(ln.Value)})
		}
		l.Totals = []string{"Total taxable value: " + FormatPaise(value)}
		if o.Supply == "inter" {
			l.Totals = append(l.Totals, fmt.Sprintf("Integrated tax at %s: %s", FormatBps(o.Rates.IGSTBps), FormatPaise(igst)))
		} else {
			l.Totals = append(l.Totals, fmt.Sprintf("Central tax at %s: %s", FormatBps(o.Rates.CGSTBps), FormatPaise(cgst)),
				fmt.Sprintf("State / UT tax at %s: %s", FormatBps(o.Rates.SGSTBps), FormatPaise(sgst)))
		}
		l.Totals = append(l.Totals, "Tax worked on the total, each head rounded to the nearest paisa. Your tax invoice governs.")
		if issue := rcmcIssue(o, o.Date); issue != "" {
			if o.RCMCValidTo.Zero() {
				l.Warnings = append(l.Warnings, "Condition (iv): "+issue+". Add the RCMC's validity before you send this.")
			} else {
				l.Stamp = "RCMC NOT VALID ON THE ORDER DATE"
				l.Warnings = append(l.Warnings, "Condition (iv): "+issue+". The concession needs you to be registered with a council or board.")
			}
		}
		move := "directly from your premises to " + o.ExportFrom + ", from where they will be exported"
		if o.Route == "warehouse" {
			move = "directly from your premises to the registered warehouse " + o.Warehouse + ", from where they will move to the port, ICD, airport or land customs station of export"
		}
		if doc == "order" {
			l.Title = "Purchase order for supply at the concessional rate for export"
			l.To = []string{o.Supplier.Name, "GSTIN " + o.Supplier.GSTIN, o.Supplier.Address}
			l.Subject = fmt.Sprintf("Order No. %s: supply of goods for export under Notification No. %s", o.Number, notification(o))
			l.Paras = []string{
				fmt.Sprintf("We place this order on you for the goods below, which we are procuring for export at the concessional rate (%s) under Notification No. %s.", o.TaxHeads(), notification(o)),
				"Please supply them on a tax invoice (condition (i)) that shows this order number. The goods are to move " + move + " (condition (vi)).",
			}
			l.Undertakings = []string{
				"We are registered with " + o.Council + " (RCMC No. " + o.RCMC + ") (condition (iv)).",
				"We will export the goods within ninety days from the date of your tax invoice (condition (ii)).",
				"Our shipping bill or bill of export will show your GSTIN " + o.Supplier.GSTIN + " and your tax invoice number (condition (iii)).",
				"A copy of this order is being given to your jurisdictional tax officer (condition (v)).",
				"Once the goods are exported we will give you and your jurisdictional tax officer a copy of the shipping bill and proof that the export general manifest or export report was filed (condition (ix)).",
			}
			if o.Route == "warehouse" {
				l.Undertakings = append(l.Undertakings, "On receipt in the warehouse we will endorse the receipt on your tax invoice and give you and your jurisdictional tax officer the endorsed invoice and the warehouse operator's acknowledgement (condition (viii)).")
			}
			l.CopyTo = []string{o.Officer + " (jurisdictional tax officer of the supplier)"}
		} else {
			l.Title = "Copy of a concessional purchase order to the supplier's jurisdictional officer"
			l.To = []string{o.Officer}
			l.Subject = fmt.Sprintf("Copy of order No. %s dated %s placed on %s (GSTIN %s) under Notification No. %s", o.Number, o.Date.Pretty(), o.Supplier.Name, o.Supplier.GSTIN, notification(o))
			l.Paras = []string{
				"As required by condition (v) of the notification, we enclose a copy of our order placed on the supplier named above for procuring the goods below at the concessional rate for export.",
				"The goods are to move " + move + ". We will export them within ninety days from the date of the supplier's tax invoice, and will send you and the supplier a copy of the shipping bill and proof of the export general manifest or export report (condition (ix)).",
			}
			l.Status = []string{sentLine(fmt.Sprintf("%s|%d||officer", DocIntimation, root), "officer")}
		}
		return l, nil

	case DocWarehouse:
		e, ok := v.live[root]
		if !ok || e.Kind != KindWarehouse {
			return Letter{}, fmt.Errorf("there is no live warehouse receipt #%d", ref)
		}
		w := e.Warehouse
		inv := v.invoice(w.Invoice)
		o := v.order(inv.Order)
		l := Letter{Kind: doc, Title: "Endorsed tax invoice and warehouse acknowledgement", Ref: inv.Number, Date: today.Pretty(), From: o.Exporter,
			To:      []string{o.Supplier.Name + " (GSTIN " + o.Supplier.GSTIN + ")", o.Officer + " (jurisdictional tax officer of the supplier)"},
			Subject: fmt.Sprintf("Receipt in a registered warehouse of goods on tax invoice %s dated %s, order No. %s, Notification No. %s", inv.Number, inv.Date.Pretty(), o.Number, notification(o)),
			Paras: []string{
				fmt.Sprintf("The goods on the tax invoice above were received in the registered warehouse %s on %s.", o.Warehouse, w.ReceivedOn.Pretty()),
				fmt.Sprintf("As required by condition (viii), we enclose the tax invoice with our endorsement of receipt and the warehouse operator's acknowledgement of receipt, reference %s.", w.Ack),
			},
			Status: []string{sentLine(fmt.Sprintf("%s|%d||supplier", DocWarehouse, root), "supplier"), sentLine(fmt.Sprintf("%s|%d||officer", DocWarehouse, root), "officer")},
		}
		if !w.Endorsed {
			l.Stamp = "RECEIPT NOT YET ENDORSED ON THE INVOICE"
			l.Warnings = append(l.Warnings, "You have not recorded that receipt was endorsed on the tax invoice. Endorse it, then correct the warehouse entry.")
		}
		for _, il := range inv.Lines {
			ol := o.Lines[il.Line]
			l.Lines = append(l.Lines, LetterLine{Description: ol.Description, HSN: ol.HSN, Unit: ol.Unit, Qty: FormatQty(il.Qty), Value: FormatPaise(il.Value)})
		}
		return l, nil

	case DocProof:
		x := v.export(root)
		if x == nil {
			return Letter{}, fmt.Errorf("there is no live shipping bill #%d", ref)
		}
		var g *EGM
		for _, r := range v.Roots(KindEGM) {
			if v.live[r].EGM.Export == root {
				g = v.live[r].EGM
			}
		}
		suppliers := map[string]*Order{}
		var order []string
		for _, xl := range x.Lines {
			o := v.order(v.invoice(xl.Invoice).Order)
			if _, ok := suppliers[o.Supplier.GSTIN]; !ok {
				suppliers[o.Supplier.GSTIN] = o
				order = append(order, o.Supplier.GSTIN)
			}
		}
		gstin := NormaliseGSTIN(supplier)
		if gstin == "" && len(order) == 1 {
			gstin = order[0]
		}
		o, ok := suppliers[gstin]
		if !ok {
			return Letter{}, fmt.Errorf("shipping bill %s carries goods from %s: say which supplier this letter is for", x.SBNo, strings.Join(order, ", "))
		}
		l := Letter{Kind: doc, Title: "Proof of export of goods procured at the concessional rate", Ref: x.SBNo, Date: today.Pretty(), From: o.Exporter,
			To:          []string{o.Supplier.Name + " (GSTIN " + o.Supplier.GSTIN + ")", o.Officer + " (jurisdictional tax officer of the supplier)"},
			Subject:     fmt.Sprintf("Export of goods supplied under Notification No. %s: shipping bill %s dated %s, %s", notification(o), x.SBNo, x.SBDate.Pretty(), x.Port),
			ShowInvoice: true,
		}
		egm := "The export general manifest or export report is not yet recorded."
		if g != nil {
			egm = fmt.Sprintf("The export general manifest or export report No. %s dated %s has been filed.", g.Number, g.Date.Pretty())
		} else {
			l.Stamp = "NO EGM RECORDED: NOT YET PROOF OF EXPORT"
		}
		leo := ""
		if !x.LEODate.Zero() {
			leo = fmt.Sprintf(", let export order dated %s", x.LEODate.Pretty())
		}
		l.Paras = []string{
			fmt.Sprintf("The goods below, supplied by you on the tax invoices shown, were exported on shipping bill or bill of export No. %s dated %s at %s%s. %s", x.SBNo, x.SBDate.Pretty(), x.Port, leo, egm),
			"As required by condition (ix), we enclose a copy of the shipping bill, which shows your GSTIN and tax invoice numbers, and the proof of filing of the export general manifest or export report.",
		}
		if !x.GSTINShown {
			l.Warnings = append(l.Warnings, "You have not confirmed that this shipping bill shows the supplier's GSTIN and invoice numbers (condition (iii)). Check the shipping bill before sending this.")
		}
		verdicts := map[[2]int]string{}
		for _, st := range board.Invoices {
			for _, ls := range st.Lines {
				for _, a := range ls.Allocations {
					if a.Export == root {
						verdicts[[2]int{st.Seq, ls.Line}] = verdictText(a.Verdict)
					}
				}
			}
		}
		for _, xl := range x.Lines {
			inv := v.invoice(xl.Invoice)
			io := v.order(inv.Order)
			if io.Supplier.GSTIN != gstin {
				continue // another supplier's goods stay out of this supplier's letter
			}
			il := inv.Lines[xl.Line]
			ol := io.Lines[il.Line]
			l.Lines = append(l.Lines, LetterLine{Description: ol.Description, HSN: ol.HSN, Unit: ol.Unit, Qty: FormatQty(xl.Qty),
				Value: FormatPaise(Share(il.Value, xl.Qty, il.Qty)), Invoice: inv.Number, InvoiceDate: inv.Date.Pretty(),
				Deadline: Deadline(inv.Date, io.Rates.PeriodDays).Pretty(), Verdict: verdicts[[2]int{xl.Invoice, xl.Line}]})
		}
		l.Totals = []string{"Value shown is the share of each invoice line's taxable value for the quantity on this shipping bill, rounded to the nearest paisa."}
		key := fmt.Sprintf("%s|%d|%s|", DocProof, root, gstin)
		l.Status = []string{sentLine(key+"supplier", "supplier"), sentLine(key+"officer", "officer")}
		return l, nil
	}
	return Letter{}, errors.New("unknown letter: use order, intimation, warehouse or proof")
}

func verdictText(v string) string {
	return map[string]string{
		"intime":   "within 90 days",
		"lastday":  "on day 90",
		"straddle": "check: dates either side of day 90",
		"noegm":    "EGM not recorded",
		"late":     "after day 90",
	}[v]
}

func rcmcTo(o *Order) string {
	if o.RCMCValidTo.Zero() {
		return ""
	}
	return ", valid to " + o.RCMCValidTo.Pretty()
}

func notification(o *Order) string {
	if o.Supply == "inter" {
		return "41/2017-Integrated Tax (Rate) dated 23 October 2017"
	}
	return "40/2017-Central Tax (Rate) dated 23 October 2017 and the corresponding State / Union territory tax notification"
}

var letterPage = template.Must(template.New("letter").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'self'; base-uri 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; font-src 'self'; form-action 'self'; connect-src 'self'">
<meta name="robots" content="noindex, nofollow">
<title>{{.Title}} · {{.Ref}}</title>
<link rel="icon" href="/assets/favicon.svg" type="image/svg+xml">
<script src="/assets/theme-init.js"></script>
<link rel="stylesheet" href="/assets/style.css">
<link rel="stylesheet" href="/assets/accent.css">
<link rel="stylesheet" href="/assets/app.css">
</head>
<body>
<header class="topbar noprint">
  <div class="wrap">
    <span class="brand"><span class="dot"></span> 0.1% Procurement Tracker <span class="tag">Open MSME</span></span>
    <span class="sp"></span>
    <a class="home" href="/">Back to the tracker</a>
    <button class="themer" type="button" data-themer>Theme</button>
  </div>
</header>
<main class="wrap letter">
  <div class="noprint layoutnote">
    <p><strong>This is this tool's own working layout.</strong> Neither Notification 40/2017-Central Tax (Rate) nor 41/2017-Integrated Tax (Rate) prescribes a format for this paper. Read it through, check it with your tax adviser, and put it on your letterhead before you sign and send it.</p>
    {{range .Status}}<p class="status">{{.}}</p>{{end}}
    {{range .Warnings}}<p class="warnline">{{.}}</p>{{end}}
    <div class="btnrow"><button class="btn primary" type="button" data-print>Print or save as PDF</button></div>
  </div>
  {{if .Stamp}}<p class="stamp bad">{{.Stamp}}</p>{{end}}
  <h1>{{.Title}}</h1>
  {{if .Revised}}<p class="small">{{.Revised}}</p>{{end}}
  <dl class="facts">
    <dt>Reference</dt><dd>{{.Ref}}</dd>
    <dt>Date</dt><dd>{{.Date}}</dd>
    <dt>From</dt><dd>{{.From.Name}}<br>GSTIN {{.From.GSTIN}}<br>{{.From.Address}}{{range .FromExtra}}<br>{{.}}{{end}}</dd>
    <dt>To</dt><dd>{{range $i, $t := .To}}{{if $i}}<br>{{end}}{{$t}}{{end}}</dd>
  </dl>
  <p><strong>Subject:</strong> {{.Subject}}</p>
  {{range .Paras}}<p>{{.}}</p>{{end}}
  {{if .Lines}}
  <div class="tablewrap" tabindex="0">
  <table class="breakdown stack">
    <thead><tr>{{if .ShowInvoice}}<th>Invoice</th><th>Day 90</th>{{end}}<th>Goods</th><th>HSN</th><th class="num">Quantity</th><th>Unit</th><th class="num">Taxable value</th>{{if .ShowInvoice}}<th>Shipped</th>{{end}}</tr></thead>
    <tbody>
    {{range .Lines}}<tr>{{if $.ShowInvoice}}<td data-l="Invoice">{{.Invoice}}, {{.InvoiceDate}}</td><td data-l="Day 90">{{.Deadline}}</td>{{end}}<td data-l="Goods">{{.Description}}</td><td data-l="HSN">{{.HSN}}</td><td class="num" data-l="Quantity">{{.Qty}}</td><td data-l="Unit">{{.Unit}}</td><td class="num" data-l="Taxable value">{{.Value}}</td>{{if $.ShowInvoice}}<td data-l="Shipped">{{.Verdict}}</td>{{end}}</tr>
    {{end}}
    </tbody>
  </table>
  </div>
  {{end}}
  {{range .Totals}}<p class="total">{{.}}</p>{{end}}
  {{if .Undertakings}}<h2>We undertake</h2><ol>{{range .Undertakings}}<li>{{.}}</li>{{end}}</ol>{{end}}
  {{if .CopyTo}}<p><strong>Copy to:</strong> {{range .CopyTo}}{{.}} {{end}}</p>{{end}}
  <div class="signs"><div>For {{.From.Name}}: authorised signatory</div><div>Name and designation</div><div>Place and date</div></div>
</main>
<script src="/assets/ui.js"></script>
<script src="/assets/print.js"></script>
</body>
</html>
`))

// Render writes a letter as a printable page.
func (l Letter) Render(w io.Writer) error { return letterPage.Execute(w, l) }
