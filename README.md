# Merchant Export 0.1% GST Concessional-Procurement Tracker

Part of **Open MSME**, a set of free, open-source tools for micro and small businesses in India and the Philippines ([all tools](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)).

A merchant exporter can buy goods for export with only 0.1% GST charged, under Notification No. 40/2017-Central Tax (Rate) and 41/2017-Integrated Tax (Rate). The concession holds only if nine conditions hold. The main ones: an order on the supplier with a copy to the supplier's jurisdictional tax officer, goods moved directly to the port or a registered warehouse, and export within 90 days of the supplier's tax invoice. Miss one and the supplier is not eligible for the exemption, so the full tax, with interest, comes back to the deal. This tool keeps track of every such purchase until it is safely exported and proved.

## What it does

- **Prepares the papers.** For each concessional purchase it prepares the purchase order to the supplier and a covering letter for the supplier's jurisdictional officer (condition v). For the warehouse route it prepares a letter forwarding the endorsed invoice and the warehouse acknowledgement (condition viii). Once exported, it prepares a proof-of-export letter for each supplier listing that supplier's invoices against the shipping bill and EGM (condition ix). All are printable pages, and all are the tool's own layout (see below).
- **Runs a 90-day clock on every supplier invoice**, line by line. Day 90 is shown as a date. Invoices with goods still to export are flagged inside a warning window you set (15 days by default).
- **Links shipping bills and EGMs by quantity.** A shipping bill is tied to the exact quantities of the invoice lines it carried, so 800 of 1,200 valves is not "exported". It refuses to ship more than was invoiced, or invoice more than was ordered. Once day 90 passes it states the taxable value that no longer qualifies.
- **Checks every condition per invoice** and shows each one as met, declared by you, to do, check, or failed, with the condition's own number. It never says a purchase is "compliant": green means every condition this register can see is recorded as met.
- **Keeps an append-only register.** Nothing is edited or deleted. A correction is a new entry that replaces an earlier one and gives a reason; a withdrawal takes an entry out of the reckoning. Every entry is hash-chained with SHA-256 (canonical form tagged `msme654-entry-v1`), and the Register tab re-walks the chain and names the first entry that does not check out. All statuses are worked out afresh from the log, so a correction recorded late gives the same answer as the right figure recorded first time.
- **Never sends anything.** You mark a letter as sent, with the date and how. Until you do, it is shown as "prepared, not marked sent".

## Who it's for

Merchant exporters (traders who buy finished goods from Indian suppliers and export them under their own name), their accountants, and the suppliers who need the export proof back.

## The rules it implements

| Rule | Figure in the tool | Source | Read on | Status |
|---|---|---|---|---|
| Central tax on an intra-State supply to a registered recipient for export | 0.05% (exempt above it) | Notification No. 40/2017-Central Tax (Rate), 23 Oct 2017, para 1: <https://gstcouncil.gov.in/sites/default/files/2024-05/download_64.pdf> | 2026-12-29 | read in the official text |
| State / UT tax, same supply | 0.05% | Each State's or UT's own notification; secondary source: <https://www.aaptaxlaw.com/gst-online/gst-0-1-percent-supply-to-merchant-exporters.html> | 2026-12-29 | secondary source: confirm your State's notification |
| Integrated tax on an inter-State supply for export | 0.1% | Notification No. 41/2017-Integrated Tax (Rate), 23 Oct 2017, para 1 (copy of the text annexed to a BHEL tender): <https://tenders.bhel.com/sites/default/files/annexure-vi_-notification-40-dt-23-oct-2017-cgst-rate-for-supplies-to-merchant-exporters-1604036164.pdf>; also <https://taxguru.in/goods-and-service-tax/sell-merchant-exporter-gst-guide-notif-40-2017-41-2017.html> | 2026-12-29 | read in the text |
| Conditions (i) to (ix) | as quoted in the interface | Both notifications, para 1 (same URLs) | 2026-12-29 | read in the text |
| Export time limit | 90 days from the date of issue of the supplier's tax invoice | Both notifications, condition (ii) and para 2 | 2026-12-29 | read in the text |
| Counting the 90 days | day 1 is the day after the invoice date; day 90 = invoice date + 90 | General Clauses Act, 1897, section 9 ("from" excludes the first day): <https://www.indiacode.nic.in/bitstream/123456789/2328/1/A1897-10.pdf> | 2026-12-29 | **the tool's reading**: an export whose last customs date falls on day 90 itself is flagged amber, because if the invoice day is counted it is one day late |
| Failing the 90 days | supplier not eligible for the exemption | Both notifications, para 2. Secondary sources add that full tax with interest becomes payable | 2026-12-29 | read in the text |
| Scheme still in force | no rescission found | GST Council listing <https://gstcouncil.gov.in/node/4463> shows no amendment; a practitioner guide of 17 Dec 2026 describes it as in force | 2026-12-29 | **check current rules**: no official 2026 confirmation was read |

Every figure is a constant in one file, `internal/concession/rules.go`. Each order keeps a copy of the figures it was recorded under, so a later change cannot rewrite how an old order is judged.

**Which customs date is "the export"?** The notifications do not say. The tool judges each shipping bill three ways:
- after day 90 if the shipping bill date is after it;
- not yet proved if no EGM is recorded;
- **"check: dates either side of day 90"** (amber, never green or red) if the shipping bill is in time but the let export order or EGM date is after day 90;
- in time only if the shipping bill, LEO and EGM dates are all on or before day 90.

**Intra- or inter-State** is your choice on each order. The tool compares the two GSTINs' State codes and tells you when your choice differs, because place of supply, not the GSTIN, decides it.

## Install and run

You need Go 1.25 or later. No other dependency.

```sh
git clone https://github.com/sreenivas-sadhu-prabhakara/merchant-export-0-1-gst-concessional.git
cd merchant-export-0-1-gst-concessional
go build .
./merchant-export-0-1-gst-concessional -addr 127.0.0.1:8080 -data ./merchant-export-0-1-gst-concessional-data.json
```

Open the address it prints. Fill in your details under Settings, then record an order.

- Tests: `go test ./...`
- Checks: `gofmt -l .` and `go vet ./...`

**Your data.** Everything is in the one JSON file named by `-data`. It is written atomically (temporary file, then rename) with permissions `0600`, so only the user account that runs the tool (and anyone with administrator rights on the machine) can read it. It holds your suppliers' names, GSTINs and addresses, prices and shipping bill numbers. Back it up the way you back up your accounts.

A damaged, empty or cut-off file is refused at start-up with a message; it is never opened as an empty register. The tool makes no outbound network connection.

## Scope and accuracy: what it does NOT do

- It does **not** compute the tax at the normal rate, or the interest, that falls due when the concession is lost. It states the taxable value that no longer qualifies.
- It cannot see your shipping bill, warehouse, post or email. Conditions (iii), (vi), (vii), (viii) and (ix) rest on what you record and are shown as "declared by you". Goods from two suppliers on one shipping bill, moved directly rather than through a registered warehouse, are flagged "check" under condition (vii).
- The letters are **this tool's own working layout**. Neither notification prescribes a format for the order, the copy to the officer, the warehouse papers or the proof of export. Every layout lives in one file, `internal/concession/letters.go`. Check them with your adviser and put them on your letterhead.
- It does not file anything or connect to ICEGATE, the GST portal or any government system.
- It does not prepare the supplier's refund claim. Form RFD-01 was replaced on 1 December 2026; the new form has its own category for suppliers to merchant exporters and asks for invoices linked to shipping bills. The proof letter's invoice-to-shipping-bill table may help the supplier, but it is not that statement. See [GST Export Refund Reconciler](https://sreenivas-sadhu-prabhakara.github.io/gst-export-refund-reconciler-6a-rfd/).
- It does not track your export proceeds under FEMA (see [Export Proceeds Radar](https://sreenivas-sadhu-prabhakara.github.io/export-proceeds-radar-edpms-ebrc/)) or an LUT under Rule 96A (see [LUT Autopilot](https://sreenivas-sadhu-prabhakara.github.io/lut-autopilot-annual-rfd-11-pack/)). It does not tell you which council to register with (see [RCMC & Export-Council Compass](https://sreenivas-sadhu-prabhakara.github.io/rcmc-export-council-compass/)).
- Corrections to an order or invoice keep the lines **in their positions**: line 2 stays line 2, because shipping bills point at invoice lines and invoices at order lines by position. An invoice correction keeps each item where it was and adds new items at the end. A correction that would drop a line something is counted against, or put other goods in its place, is refused and names the entry; correct or withdraw that entry first.
- One register serves one exporter. It does not sync between machines.

This is a record-keeping aid, not tax advice. The notifications and your adviser govern.

## Licence

MIT. See `LICENSE`.
