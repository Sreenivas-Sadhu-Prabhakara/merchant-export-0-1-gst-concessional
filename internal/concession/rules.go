package concession

// Every statutory figure this tool uses is here, in one place, with the
// instrument it comes from and where its text was read. Each procurement order
// keeps a copy of the figures it was recorded under (see Rates), so a later
// change to this file cannot rewrite how an old order is judged.

const (
	// RatesVersion names the set of figures below. Bump it if any changes.
	RatesVersion = "2017-10-23"

	// Notification No. 40/2017-Central Tax (Rate), 23 October 2017: central
	// tax on an intra-State supply to a registered recipient for export is
	// exempt above 0.05 per cent. The State or Union territory tax is cut to
	// the same 0.05 per cent by each State's or UT's own notification.
	CGSTBps = 5
	SGSTBps = 5

	// Notification No. 41/2017-Integrated Tax (Rate), 23 October 2017: the
	// same for an inter-State supply, above 0.1 per cent.
	IGSTBps = 10

	// Condition (ii) of both notifications: export "within a period of ninety
	// days from the date of issue of a tax invoice by the registered supplier".
	PeriodDays = 90

	// DefaultWarnDays is when an open invoice starts to be flagged as nearing
	// day 90. It is the operator's choice, not a rule.
	DefaultWarnDays = 15
)

// Rates is the copy of the figures kept inside each procurement order.
type Rates struct {
	Version    string `json:"version"`
	CGSTBps    int64  `json:"cgstBps"`
	SGSTBps    int64  `json:"sgstBps"`
	IGSTBps    int64  `json:"igstBps"`
	PeriodDays int    `json:"periodDays"`
}

// CurrentRates is the set new orders are recorded under.
func CurrentRates() Rates {
	return Rates{Version: RatesVersion, CGSTBps: CGSTBps, SGSTBps: SGSTBps, IGSTBps: IGSTBps, PeriodDays: PeriodDays}
}

// Source is one row of the rules table the interface and the README show.
type Source struct {
	Rule    string `json:"rule"`
	Figure  string `json:"figure"`
	Where   string `json:"where"`
	URL     string `json:"url"`
	Checked string `json:"checked"`
	Status  string `json:"status"` // "read in the text" or "the tool's reading"
}

// Conditions are the nine conditions of paragraph 1 of both notifications, in
// their own order, shortened. The full text is in the README.
var Conditions = map[string]string{
	"i":    "The supplier supplies the goods on a tax invoice.",
	"ii":   "You export the goods within 90 days from the date of the supplier's tax invoice.",
	"iii":  "Your shipping bill or bill of export shows the supplier's GSTIN and tax invoice number.",
	"iv":   "You are registered with an Export Promotion Council or a Commodity Board recognised by the Department of Commerce.",
	"v":    "You place an order on the supplier for procuring at the concessional rate, and give a copy to the supplier's jurisdictional tax officer.",
	"vi":   "The goods move from the supplier's place directly to the port, ICD, airport or land customs station of export, or directly to a registered warehouse.",
	"vii":  "To aggregate supplies from several suppliers, each supplier's goods move to a registered warehouse first.",
	"viii": "Through a warehouse: you endorse receipt on the tax invoice, get the warehouse operator's acknowledgement, and give both to the supplier and the supplier's jurisdictional tax officer.",
	"ix":   "Once exported: you give a copy of the shipping bill (with the supplier's GSTIN and invoice) and proof that the export general manifest or export report was filed, to the supplier and the supplier's jurisdictional tax officer.",
}

// Sources is the rules table.
func Sources() []Source {
	const n40 = "https://gstcouncil.gov.in/sites/default/files/2024-05/download_64.pdf"
	const n41 = "https://tenders.bhel.com/sites/default/files/annexure-vi_-notification-40-dt-23-oct-2017-cgst-rate-for-supplies-to-merchant-exporters-1604036164.pdf"
	return []Source{
		{Rule: "Central tax rate, intra-State supply for export", Figure: "0.05%", Where: "Notification No. 40/2017-Central Tax (Rate), 23 Oct 2017, para 1", URL: n40, Checked: "2026-12-29", Status: "read in the text"},
		{Rule: "State / UT tax rate, intra-State supply for export", Figure: "0.05%", Where: "Each State's or UT's notification under its own GST Act; secondary sources agree on 0.05%", URL: "https://www.aaptaxlaw.com/gst-online/gst-0-1-percent-supply-to-merchant-exporters.html", Checked: "2026-12-29", Status: "secondary source: confirm your State's notification"},
		{Rule: "Integrated tax rate, inter-State supply for export", Figure: "0.1%", Where: "Notification No. 41/2017-Integrated Tax (Rate), 23 Oct 2017, para 1 (copy of the gazette text annexed to a BHEL tender)", URL: n41, Checked: "2026-12-29", Status: "read in the text"},
		{Rule: "Export time limit", Figure: "90 days from the date of issue of the supplier's tax invoice", Where: "Both notifications, condition (ii) and para 2", URL: n40, Checked: "2026-12-29", Status: "read in the text"},
		{Rule: "Counting the 90 days", Figure: "day 1 is the day after the invoice date, so day 90 is invoice date + 90", Where: "General Clauses Act, 1897, section 9 (\"from\" excludes the first day). Applying it to a notification is this tool's reading", URL: "https://www.indiacode.nic.in/bitstream/123456789/2328/1/A1897-10.pdf", Checked: "2026-12-29", Status: "the tool's reading"},
		{Rule: "Conditions (i) to (ix)", Figure: "nine conditions", Where: "Both notifications, para 1", URL: n40, Checked: "2026-12-29", Status: "read in the text"},
		{Rule: "Failing condition (ii)", Figure: "the supplier is not eligible for the exemption", Where: "Both notifications, para 2. Secondary sources add that full tax with interest becomes payable", URL: n40, Checked: "2026-12-29", Status: "read in the text"},
		{Rule: "Scheme still in force", Figure: "no rescission found", Where: "GST Council notification listing shows no amendment; a practitioner guide of 17 Dec 2026 describes it as in force. No official 2026 confirmation was read", URL: "https://gstcouncil.gov.in/node/4463", Checked: "2026-12-29", Status: "check current rules"},
	}
}
