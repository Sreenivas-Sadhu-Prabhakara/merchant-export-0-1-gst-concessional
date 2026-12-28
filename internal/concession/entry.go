package concession

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// The register is an append-only log. Nothing in it is edited or deleted: a
// correction is a new entry that names the entry it replaces and says why, and
// a withdrawal is a new entry that takes an entry out of the reckoning. Every
// status the tool shows is worked out afresh from the log, so there is no
// stored running total that could drift from the entries behind it.

const (
	KindOrder     = "order"     // the concessional purchase order, condition (v)
	KindInvoice   = "invoice"   // the supplier's tax invoice: starts the 90-day clock
	KindWarehouse = "warehouse" // receipt in a registered warehouse, condition (viii)
	KindExport    = "export"    // a shipping bill or bill of export
	KindEGM       = "egm"       // the export general manifest or export report for a shipping bill
	KindSent      = "sent"      // a letter the operator says they sent, with the date they give
	KindVoid      = "void"      // withdraws an entry recorded by mistake
)

// Documents a Sent entry can mark as sent.
const (
	DocIntimation = "intimation" // copy of the order to the supplier's officer, condition (v)
	DocWarehouse  = "warehouse"  // endorsed invoice and warehouse acknowledgement, condition (viii)
	DocProof      = "proof"      // shipping bill and EGM proof, condition (ix)
)

// SchemeStart is the date both notifications were issued.
const SchemeStart Date = "2017-10-23"

type Party struct {
	Name    string `json:"name"`
	GSTIN   string `json:"gstin"`
	Address string `json:"address"`
}

// Line is one item on the order. Qty is in thousandths of Unit; Value is the
// taxable value in paise.
type Line struct {
	Description string `json:"description"`
	HSN         string `json:"hsn"`
	Unit        string `json:"unit"`
	Qty         int64  `json:"qtyMilli"`
	Value       int64  `json:"valuePaise"`
}

type Order struct {
	Number      string `json:"number"`
	Date        Date   `json:"date"`
	Exporter    Party  `json:"exporter"`
	Council     string `json:"council"`     // the Export Promotion Council or Commodity Board, condition (iv)
	RCMC        string `json:"rcmc"`        // registration-cum-membership certificate number
	RCMCValidTo Date   `json:"rcmcValidTo"` // "" when not stated
	Supplier    Party  `json:"supplier"`
	Officer     string `json:"officer"`    // the supplier's jurisdictional tax officer, as the operator typed it
	Supply      string `json:"supply"`     // "intra" (CGST + SGST/UTGST) or "inter" (IGST)
	Route       string `json:"route"`      // "direct" or "warehouse", condition (vi)
	ExportFrom  string `json:"exportFrom"` // port, ICD, airport or land customs station
	Warehouse   string `json:"warehouse"`  // registered warehouse, on the warehouse route
	Lines       []Line `json:"lines"`
	Rates       Rates  `json:"rates"` // the figures this order was recorded under
}

// InvoiceLine refers to the order line it supplies, by position (0-based).
type InvoiceLine struct {
	Line  int   `json:"line"`
	Qty   int64 `json:"qtyMilli"`
	Value int64 `json:"valuePaise"`
}

type Invoice struct {
	Order  int           `json:"order"` // the order's first entry number
	Number string        `json:"number"`
	Date   Date          `json:"date"`
	Lines  []InvoiceLine `json:"lines"`
}

type Warehouse struct {
	Invoice    int    `json:"invoice"`
	ReceivedOn Date   `json:"receivedOn"`
	Ack        string `json:"ack"`      // the warehouse operator's acknowledgement reference
	Endorsed   bool   `json:"endorsed"` // receipt endorsed on the tax invoice
}

// ExportLine is the quantity of one invoice line this shipping bill carries.
type ExportLine struct {
	Invoice int   `json:"invoice"`
	Line    int   `json:"line"` // position in the invoice's lines
	Qty     int64 `json:"qtyMilli"`
}

type Export struct {
	SBNo       string       `json:"sbNo"`
	SBDate     Date         `json:"sbDate"`
	Port       string       `json:"port"`
	LEODate    Date         `json:"leoDate"`    // let export order, "" if not stated
	GSTINShown bool         `json:"gstinShown"` // operator confirms the shipping bill carries each supplier's GSTIN and invoice number
	Lines      []ExportLine `json:"lines"`
}

type EGM struct {
	Export int    `json:"export"`
	Number string `json:"number"`
	Date   Date   `json:"date"`
}

type Sent struct {
	Doc      string `json:"doc"`
	Ref      int    `json:"ref"`
	Supplier string `json:"supplier,omitempty"` // the supplier GSTIN a proof letter is for
	To       string `json:"to"`                 // "officer" or "supplier"
	On       Date   `json:"on"`
	Mode     string `json:"mode"`
	Note     string `json:"note"`
}

type Void struct {
	Target int `json:"target"`
}

// Entry is one line of the log. RecordedAt is when it was typed in, taken from
// the clock; every date inside the payload is a date the operator asserts.
type Entry struct {
	V          string     `json:"v"`
	Seq        int        `json:"seq"`
	Kind       string     `json:"kind"`
	Corrects   int        `json:"corrects,omitempty"` // the first entry number of what this replaces
	Reason     string     `json:"reason,omitempty"`
	RecordedAt string     `json:"recordedAt"`
	Order      *Order     `json:"order,omitempty"`
	Invoice    *Invoice   `json:"invoice,omitempty"`
	Warehouse  *Warehouse `json:"warehouse,omitempty"`
	Export     *Export    `json:"export,omitempty"`
	EGM        *EGM       `json:"egm,omitempty"`
	Sent       *Sent      `json:"sent,omitempty"`
	Void       *Void      `json:"void,omitempty"`
	Prev       string     `json:"prev"`
	Hash       string     `json:"hash"`
}

type Settings struct {
	Exporter    Party  `json:"exporter"`
	Council     string `json:"council"`
	RCMC        string `json:"rcmc"`
	RCMCValidTo Date   `json:"rcmcValidTo"`
	WarnDays    int    `json:"warnDays"`
}

// Book is everything in the data file.
type Book struct {
	Settings Settings `json:"settings"`
	Entries  []Entry  `json:"entries"`
}

func New() *Book {
	b := &Book{}
	b.Normalise()
	return b
}

func (b *Book) Normalise() {
	if b.Entries == nil {
		b.Entries = []Entry{}
	}
	if b.Settings.WarnDays <= 0 {
		b.Settings.WarnDays = DefaultWarnDays
	}
}

// ---------- what the interface sends ----------

// Request is one thing to record. Amounts and quantities arrive as the text
// that was typed, and are read here, strictly.
type Request struct {
	Kind      string       `json:"kind"`
	Corrects  int          `json:"corrects"`
	Reason    string       `json:"reason"`
	Order     *OrderIn     `json:"order"`
	Invoice   *InvoiceIn   `json:"invoice"`
	Warehouse *WarehouseIn `json:"warehouse"`
	Export    *ExportIn    `json:"export"`
	EGM       *EGMIn       `json:"egm"`
	Sent      *SentIn      `json:"sent"`
	Void      *Void        `json:"void"`
}

type LineIn struct {
	Description string `json:"description"`
	HSN         string `json:"hsn"`
	Unit        string `json:"unit"`
	Qty         string `json:"qty"`
	Value       string `json:"value"`
}

type OrderIn struct {
	Number      string   `json:"number"`
	Date        string   `json:"date"`
	Exporter    Party    `json:"exporter"`
	Council     string   `json:"council"`
	RCMC        string   `json:"rcmc"`
	RCMCValidTo string   `json:"rcmcValidTo"`
	Supplier    Party    `json:"supplier"`
	Officer     string   `json:"officer"`
	Supply      string   `json:"supply"`
	Route       string   `json:"route"`
	ExportFrom  string   `json:"exportFrom"`
	Warehouse   string   `json:"warehouse"`
	Lines       []LineIn `json:"lines"`
}

type InvoiceLineIn struct {
	Line  int    `json:"line"`
	Qty   string `json:"qty"`
	Value string `json:"value"`
}

type InvoiceIn struct {
	Order  int             `json:"order"`
	Number string          `json:"number"`
	Date   string          `json:"date"`
	Lines  []InvoiceLineIn `json:"lines"`
}

type WarehouseIn struct {
	Invoice    int    `json:"invoice"`
	ReceivedOn string `json:"receivedOn"`
	Ack        string `json:"ack"`
	Endorsed   bool   `json:"endorsed"`
}

type ExportLineIn struct {
	Invoice int    `json:"invoice"`
	Line    int    `json:"line"`
	Qty     string `json:"qty"`
}

type ExportIn struct {
	SBNo       string         `json:"sbNo"`
	SBDate     string         `json:"sbDate"`
	Port       string         `json:"port"`
	LEODate    string         `json:"leoDate"`
	GSTINShown bool           `json:"gstinShown"`
	Lines      []ExportLineIn `json:"lines"`
}

type EGMIn struct {
	Export int    `json:"export"`
	Number string `json:"number"`
	Date   string `json:"date"`
}

type SentIn struct {
	Doc      string `json:"doc"`
	Ref      int    `json:"ref"`
	Supplier string `json:"supplier"`
	To       string `json:"to"`
	On       string `json:"on"`
	Mode     string `json:"mode"`
	Note     string `json:"note"`
}

// ---------- recording ----------

// Record checks a request against the whole register as it would stand with
// the request added, and appends it only if everything still holds. On any
// error the book is unchanged.
func (b *Book) Record(req Request, now time.Time) (Entry, error) {
	today := DateOf(now)
	e, err := b.build(req, today)
	if err != nil {
		return Entry{}, err
	}
	e.V = EntryVersion
	e.Seq = len(b.Entries) + 1
	e.RecordedAt = now.Format(time.RFC3339)
	if n := len(b.Entries); n > 0 {
		e.Prev = b.Entries[n-1].Hash
	}
	e.Hash = HashEntry(e)

	candidate := append(append([]Entry{}, b.Entries...), e)
	view := Replay(candidate)
	if len(view.Problems) > 0 {
		return Entry{}, errors.New(view.Problems[0])
	}
	if err := view.Check(); err != nil {
		return Entry{}, err
	}
	b.Entries = candidate
	return e, nil
}

func (b *Book) build(req Request, today Date) (Entry, error) {
	e := Entry{Kind: strings.TrimSpace(req.Kind), Reason: strings.TrimSpace(req.Reason)}
	view := Replay(b.Entries)

	if req.Corrects != 0 {
		root, ok := view.rootOf[req.Corrects]
		if !ok {
			return e, fmt.Errorf("there is no entry #%d to correct", req.Corrects)
		}
		if e.Kind == KindVoid {
			return e, errors.New("a withdrawal cannot itself be a correction")
		}
		if view.Entries[root-1].Kind != e.Kind {
			return e, fmt.Errorf("entry #%d is a %s; a correction must be of the same kind", req.Corrects, view.Entries[root-1].Kind)
		}
		if _, gone := view.voided[root]; gone {
			return e, fmt.Errorf("entry #%d was withdrawn and cannot be corrected", root)
		}
		e.Corrects = root
	}
	if (e.Corrects != 0 || e.Kind == KindVoid) && len(e.Reason) < 3 {
		return e, errors.New("say why: a correction or withdrawal needs a reason, which stays in the register")
	}

	future := func(d Date, what string) error {
		if d.After(today) {
			return fmt.Errorf("the %s %s is after today (%s); record things that have happened", what, d.Pretty(), today.Pretty())
		}
		return nil
	}

	switch e.Kind {
	case KindOrder:
		if req.Order == nil {
			return e, errors.New("no order details were sent")
		}
		o, err := buildOrder(*req.Order)
		if err != nil {
			return e, err
		}
		if err := future(o.Date, "order date"); err != nil {
			return e, err
		}
		o.Rates = CurrentRates()
		if e.Corrects != 0 {
			o.Rates = view.live[e.Corrects].Order.Rates // the figures it was first recorded under stay
			if err := view.invoicedLinesStay(e.Corrects, view.live[e.Corrects].Order, &o); err != nil {
				return e, err
			}
		}
		e.Order = &o
	case KindInvoice:
		if req.Invoice == nil {
			return e, errors.New("no invoice details were sent")
		}
		in := req.Invoice
		inv := Invoice{Order: view.root(in.Order), Number: clean(in.Number)}
		if inv.Number == "" {
			return e, errors.New("the supplier's tax invoice number is needed: it goes on the shipping bill (condition iii)")
		}
		d, err := needDate(in.Date, "invoice date")
		if err != nil {
			return e, err
		}
		inv.Date = d
		if err := future(d, "invoice date"); err != nil {
			return e, err
		}
		if d.Before(SchemeStart) {
			return e, fmt.Errorf("the invoice date %s is before the notifications took effect on %s", d.Pretty(), SchemeStart.Pretty())
		}
		seen := map[int]bool{}
		for _, l := range in.Lines {
			if strings.TrimSpace(l.Qty) == "" && strings.TrimSpace(l.Value) == "" {
				continue
			}
			if seen[l.Line] {
				return e, fmt.Errorf("order line %d appears twice on this invoice", l.Line+1)
			}
			seen[l.Line] = true
			q, err := ParseQty(l.Qty)
			if err != nil {
				return e, fmt.Errorf("invoice, order line %d, quantity: %w", l.Line+1, err)
			}
			v, err := ParsePaise(l.Value)
			if err != nil {
				return e, fmt.Errorf("invoice, order line %d, taxable value: %w", l.Line+1, err)
			}
			if q == 0 || v == 0 {
				return e, fmt.Errorf("invoice, order line %d: quantity and taxable value must both be more than zero, or both left empty", l.Line+1)
			}
			inv.Lines = append(inv.Lines, InvoiceLine{Line: l.Line, Qty: q, Value: v})
		}
		if len(inv.Lines) == 0 {
			return e, errors.New("type the quantity and taxable value of at least one line from the supplier's invoice")
		}
		if e.Corrects != 0 {
			old := view.invoice(e.Corrects)
			inv.Lines = keepPlaces(old.Lines, inv.Lines)
			if err := view.shippedLinesStay(e.Corrects, old, inv.Lines); err != nil {
				return e, err
			}
		}
		e.Invoice = &inv
	case KindWarehouse:
		if req.Warehouse == nil {
			return e, errors.New("no warehouse receipt details were sent")
		}
		in := req.Warehouse
		w := Warehouse{Invoice: view.root(in.Invoice), Ack: clean(in.Ack), Endorsed: in.Endorsed}
		d, err := needDate(in.ReceivedOn, "date the warehouse received the goods")
		if err != nil {
			return e, err
		}
		if err := future(d, "warehouse receipt date"); err != nil {
			return e, err
		}
		w.ReceivedOn = d
		if w.Ack == "" {
			return e, errors.New("the warehouse operator's acknowledgement reference is needed (condition viii)")
		}
		e.Warehouse = &w
	case KindExport:
		if req.Export == nil {
			return e, errors.New("no shipping bill details were sent")
		}
		in := req.Export
		x := Export{SBNo: clean(in.SBNo), Port: strings.ToUpper(clean(in.Port)), GSTINShown: in.GSTINShown}
		if x.SBNo == "" {
			return e, errors.New("the shipping bill or bill of export number is needed")
		}
		if x.Port == "" {
			return e, errors.New("the port, ICD, airport or land customs station is needed")
		}
		d, err := needDate(in.SBDate, "shipping bill date")
		if err != nil {
			return e, err
		}
		x.SBDate = d
		if x.LEODate, err = ParseDate(in.LEODate); err != nil {
			return e, fmt.Errorf("let export order date: %w", err)
		}
		for _, dd := range []struct {
			d Date
			w string
		}{{x.SBDate, "shipping bill date"}, {x.LEODate, "let export order date"}} {
			if err := future(dd.d, dd.w); err != nil {
				return e, err
			}
		}
		if !x.LEODate.Zero() && x.LEODate.Before(x.SBDate) {
			return e, fmt.Errorf("the let export order date %s is before the shipping bill date %s", x.LEODate.Pretty(), x.SBDate.Pretty())
		}
		seen := map[[2]int]bool{}
		for _, l := range in.Lines {
			if strings.TrimSpace(l.Qty) == "" {
				continue
			}
			inv := view.root(l.Invoice)
			key := [2]int{inv, l.Line}
			if seen[key] {
				return e, fmt.Errorf("invoice entry #%d line %d appears twice on this shipping bill", inv, l.Line+1)
			}
			seen[key] = true
			q, err := ParseQty(l.Qty)
			if err != nil {
				return e, fmt.Errorf("shipping bill, invoice entry #%d line %d, quantity: %w", inv, l.Line+1, err)
			}
			if q == 0 {
				continue
			}
			x.Lines = append(x.Lines, ExportLine{Invoice: inv, Line: l.Line, Qty: q})
		}
		if len(x.Lines) == 0 {
			return e, errors.New("type the quantity this shipping bill carries against at least one invoice line")
		}
		e.Export = &x
	case KindEGM:
		if req.EGM == nil {
			return e, errors.New("no EGM details were sent")
		}
		in := req.EGM
		g := EGM{Export: view.root(in.Export), Number: clean(in.Number)}
		if g.Number == "" {
			return e, errors.New("the EGM or export report number is needed")
		}
		d, err := needDate(in.Date, "EGM date")
		if err != nil {
			return e, err
		}
		if err := future(d, "EGM date"); err != nil {
			return e, err
		}
		g.Date = d
		e.EGM = &g
	case KindSent:
		if req.Sent == nil {
			return e, errors.New("no details of what was sent")
		}
		in := req.Sent
		s := Sent{Doc: strings.TrimSpace(in.Doc), Ref: view.root(in.Ref), To: strings.TrimSpace(in.To), Mode: clean(in.Mode), Note: clean(in.Note)}
		if s.Doc != DocIntimation && s.Doc != DocWarehouse && s.Doc != DocProof {
			return e, fmt.Errorf("%q is not a letter this tool tracks", in.Doc)
		}
		if s.To != "officer" && s.To != "supplier" {
			return e, fmt.Errorf("%q is not a recipient: choose the supplier or the supplier's officer", in.To)
		}
		if s.Doc == DocProof {
			g, err := ValidateGSTIN(in.Supplier, "supplier")
			if err != nil {
				return e, err
			}
			s.Supplier = g
		}
		d, err := needDate(in.On, "date it was sent")
		if err != nil {
			return e, err
		}
		if err := future(d, "date sent"); err != nil {
			return e, err
		}
		s.On = d
		if s.Mode == "" {
			return e, errors.New("say how it was sent (email, hand delivery, post) so you can prove it later")
		}
		e.Sent = &s
	case KindVoid:
		if req.Void == nil {
			return e, errors.New("say which entry to withdraw")
		}
		root, ok := view.rootOf[req.Void.Target]
		if !ok || view.Entries[root-1].Kind == KindVoid {
			return e, fmt.Errorf("there is no entry #%d that can be withdrawn", req.Void.Target)
		}
		if _, gone := view.voided[root]; gone {
			return e, fmt.Errorf("entry #%d is already withdrawn", root)
		}
		e.Void = &Void{Target: root}
	default:
		return e, fmt.Errorf("%q is not something this register records", req.Kind)
	}
	return e, nil
}

var hsnShape = regexp.MustCompile(`^[0-9]{4}([0-9]{2}){0,2}$`)

func buildOrder(in OrderIn) (Order, error) {
	o := Order{
		Number: clean(in.Number), Council: clean(in.Council), RCMC: clean(in.RCMC),
		Officer: clean(in.Officer), Supply: strings.TrimSpace(in.Supply), Route: strings.TrimSpace(in.Route),
		ExportFrom: clean(in.ExportFrom), Warehouse: clean(in.Warehouse),
		Exporter: Party{Name: clean(in.Exporter.Name), Address: clean(in.Exporter.Address)},
		Supplier: Party{Name: clean(in.Supplier.Name), Address: clean(in.Supplier.Address)},
	}
	var err error
	if o.Number == "" {
		return o, errors.New("the order number is needed")
	}
	if o.Date, err = needDate(in.Date, "order date"); err != nil {
		return o, err
	}
	if o.Date.Before(SchemeStart) {
		return o, fmt.Errorf("the order date %s is before the notifications took effect on %s", o.Date.Pretty(), SchemeStart.Pretty())
	}
	if o.Exporter.Name == "" {
		return o, errors.New("your business name is needed on the order (set it once under Settings)")
	}
	if o.Exporter.GSTIN, err = ValidateGSTIN(in.Exporter.GSTIN, "exporter's"); err != nil {
		return o, err
	}
	if o.Council == "" || o.RCMC == "" {
		return o, errors.New("your Export Promotion Council or Commodity Board and your RCMC number are needed: registration is condition (iv)")
	}
	if o.RCMCValidTo, err = ParseDate(in.RCMCValidTo); err != nil {
		return o, fmt.Errorf("RCMC valid to: %w", err)
	}
	if o.Supplier.Name == "" {
		return o, errors.New("the supplier's name is needed")
	}
	if o.Supplier.GSTIN, err = ValidateGSTIN(in.Supplier.GSTIN, "supplier's"); err != nil {
		return o, err
	}
	if o.Supplier.GSTIN == o.Exporter.GSTIN {
		return o, errors.New("the supplier's GSTIN is your own GSTIN")
	}
	if o.Officer == "" {
		return o, errors.New("the supplier's jurisdictional tax officer is needed (designation and office, from the supplier's registration): the copy of this order goes to them, condition (v)")
	}
	if o.Supply != "intra" && o.Supply != "inter" {
		return o, errors.New("choose intra-State (CGST + SGST/UTGST) or inter-State (IGST)")
	}
	switch o.Route {
	case "direct":
		if o.ExportFrom == "" {
			return o, errors.New("name the port, ICD, airport or land customs station the goods move to directly (condition vi(a))")
		}
	case "warehouse":
		if o.Warehouse == "" {
			return o, errors.New("name the registered warehouse the goods move to (condition vi(b))")
		}
	default:
		return o, errors.New("choose how the goods move: directly to the place of export, or to a registered warehouse")
	}
	for i, l := range in.Lines {
		if strings.TrimSpace(l.Description+l.HSN+l.Unit+l.Qty+l.Value) == "" {
			continue
		}
		line := Line{Description: clean(l.Description), HSN: strings.ReplaceAll(clean(l.HSN), " ", ""), Unit: clean(l.Unit)}
		if line.Description == "" || line.Unit == "" {
			return o, fmt.Errorf("order line %d needs a description and a unit", i+1)
		}
		if line.HSN != "" && !hsnShape.MatchString(line.HSN) {
			return o, fmt.Errorf("order line %d: HSN %q should be 4, 6 or 8 digits", i+1, line.HSN)
		}
		if line.Qty, err = ParseQty(l.Qty); err != nil {
			return o, fmt.Errorf("order line %d, quantity: %w", i+1, err)
		}
		if line.Value, err = ParsePaise(l.Value); err != nil {
			return o, fmt.Errorf("order line %d, taxable value: %w", i+1, err)
		}
		if line.Qty == 0 || line.Value == 0 {
			return o, fmt.Errorf("order line %d: quantity and value must be more than zero", i+1)
		}
		o.Lines = append(o.Lines, line)
	}
	if len(o.Lines) == 0 {
		return o, errors.New("the order needs at least one line")
	}
	return o, nil
}

func needDate(raw, what string) (Date, error) {
	d, err := ParseDate(raw)
	if err != nil {
		return "", fmt.Errorf("%s: %w", what, err)
	}
	if d.Zero() {
		return "", fmt.Errorf("the %s is needed", what)
	}
	return d, nil
}

// clean trims and collapses inner runs of white space.
func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

// exactKey is how two document numbers are judged the same for refusal:
// case and spaces ignored only. Key (punctuation ignored too) is weaker and
// only raises a look-alike warning, because "1/23" and "12/3" are different.
func exactKey(s string) string { return strings.ToUpper(strings.Join(strings.Fields(s), "")) }

// Supply tax heads, for a display or a letter.
func (o Order) TaxHeads() string {
	if o.Supply == "inter" {
		return "IGST " + FormatBps(o.Rates.IGSTBps)
	}
	return "CGST " + FormatBps(o.Rates.CGSTBps) + " + SGST/UTGST " + FormatBps(o.Rates.SGSTBps)
}

// Totals is the order's taxable value and the tax at the concessional rate,
// each head rounded half up to the paisa on the total.
func (o Order) Totals() (value, cgst, sgst, igst int64) {
	for _, l := range o.Lines {
		value += l.Value
	}
	if o.Supply == "inter" {
		return value, 0, 0, TaxAt(value, o.Rates.IGSTBps)
	}
	return value, TaxAt(value, o.Rates.CGSTBps), TaxAt(value, o.Rates.SGSTBps), 0
}
