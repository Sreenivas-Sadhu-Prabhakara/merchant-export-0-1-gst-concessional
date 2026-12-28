/* Merchant Export 0.1% GST Concessional-Procurement Tracker: the local interface.
 *
 * Every rule, every date sum and every amount lives in the Go package behind
 * /api. This page sends what was typed (amounts and quantities as text, read
 * strictly by the server) and draws the answers. It does no money arithmetic.
 *
 * Everything is built with createElement and textContent, never innerHTML,
 * and no style attribute is ever set: the page's strict policy would drop it. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var n = document.createElement(tag);
    if (className) n.className = className;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function byId(id) { return document.getElementById(id); }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function val(id) { return byId(id).value.trim(); }
  function setVal(id, v) { byId(id).value = v === undefined || v === null ? "" : String(v); }
  function option(value, text) { var o = el("option", null, text); o.value = String(value); return o; }
  function cell(tr, label, text, className) {
    var td = el("td", className, text);
    td.setAttribute("data-l", label);
    tr.appendChild(td);
    return td;
  }
  function button(text, onClick, className) {
    var b = el("button", className || "ghostbtn", text);
    b.type = "button";
    b.addEventListener("click", onClick);
    return b;
  }
  function link(text, href) {
    var a = el("a", "btnlink", text);
    a.href = href; a.target = "_blank"; a.rel = "noopener";
    return a;
  }

  function flash(msg, level, box) {
    box = box || byId("flash");
    box.textContent = msg || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !msg;
  }

  function api(method, path, body) {
    var opt = { method: method, headers: {} };
    if (body !== undefined) { opt.headers["Content-Type"] = "application/json"; opt.body = JSON.stringify(body); }
    return fetch(path, opt).then(function (res) {
      return res.json().then(function (p) {
        if (!res.ok) throw new Error((p && p.error) || ("the tool answered " + res.status));
        return p;
      }, function () { throw new Error("the tool answered " + res.status + " with something that is not JSON"); });
    });
  }

  /* ---------- formatting (display only) ---------- */
  function group(digits) {
    if (digits.length <= 3) return digits;
    var head = digits.slice(0, -3), tail = digits.slice(-3), parts = [];
    while (head.length > 2) { parts.unshift(head.slice(-2)); head = head.slice(0, -2); }
    parts.unshift(head);
    return parts.join(",") + "," + tail;
  }
  function money(p) {
    var neg = p < 0, a = Math.abs(p), f = String(a % 100);
    return (neg ? "-" : "") + "₹" + group(String((a - a % 100) / 100)) + "." + (f.length < 2 ? "0" + f : f);
  }
  function plainMoney(p) { var f = String(p % 100); return String((p - p % 100) / 100) + "." + (f.length < 2 ? "0" + f : f); }
  function qty(m) {
    var r = m % 1000, out = group(String((m - r) / 1000));
    if (r) out += ("." + ("00" + r).slice(-3)).replace(/0+$/, "");
    return out;
  }
  function plainQty(m) { var r = m % 1000; return String((m - r) / 1000) + (r ? ("." + ("00" + r).slice(-3)).replace(/0+$/, "") : ""); }
  var MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
  function pretty(d) {
    if (!d) return "not stated";
    var p = d.split("-");
    return String(Number(p[2])) + " " + MONTHS[Number(p[1]) - 1] + " " + p[0];
  }

  var state = null;

  /* ---------- tabs ---------- */
  var current = "clock";
  function show(tab) {
    current = tab;
    document.querySelectorAll("[data-tab]").forEach(function (b) { b.setAttribute("aria-pressed", String(b.getAttribute("data-tab") === tab)); });
    document.querySelectorAll("section.panel").forEach(function (p) { p.hidden = p.id !== "panel-" + tab; });
    flash("");
  }
  document.querySelectorAll("[data-tab]").forEach(function (b) {
    b.addEventListener("click", function () { show(b.getAttribute("data-tab")); });
  });

  /* ---------- load and draw ---------- */
  function load() {
    var asOf = val("asof");
    return api("GET", "/api/state" + (asOf ? "?asOf=" + encodeURIComponent(asOf) : "")).then(function (s) {
      state = s;
      draw();
    }).catch(function (e) { flash("Could not read the register: " + e.message, "bad"); });
  }

  function draw() {
    byId("data-file").textContent = state.dataFile;
    var probs = [];
    if (!state.verify.ok) probs.push("The register's hash chain is broken at entry #" + state.verify.brokenAt + ": " + state.verify.problem + ". The data file was changed outside this tool. Restore your backup copy, or keep this file as evidence and ask your adviser.");
    (state.board.problems || []).forEach(function (p) { probs.push(p); });
    var pb = byId("problems");
    clear(pb);
    probs.forEach(function (p) { pb.appendChild(el("p", null, p)); });
    pb.hidden = probs.length === 0;

    drawClock();
    drawOrders();
    drawInvoices();
    drawExports();
    drawRegister();
    drawSettings();
    fillOrderSelect();
    fillInvoiceSelects();
    fillExportLines();
  }

  function levelName(l) { return { red: "Concession lost", amber: "Needs you", open: "Clock running", green: "Conditions recorded as met" }[l] || l; }
  function stateName(s) { return { met: "met", open: "to do", failed: "failed", check: "check", declared: "declared by you", "n/a": "not needed" }[s] || s; }

  function drawClock() {
    var b = state.board;
    byId("warn-text").textContent = "Invoices with goods still to export are flagged " + b.warnDays + " days before day 90. Change it under Settings.";
    var counts = byId("counts");
    clear(counts);
    function c(n, l, cls) {
      var d = el("div", "c " + (cls || ""));
      d.appendChild(el("div", "n", n));
      d.appendChild(el("div", "l", l));
      counts.appendChild(d);
    }
    c(b.counts.invoices, "invoices on the clock");
    c(b.counts.red, "concession lost", b.counts.red ? "red" : "");
    c(b.counts.amber, "need you", b.counts.amber ? "amber" : "");
    c(b.counts.nearing, "nearing day 90", b.counts.nearing ? "amber" : "");
    c(money(b.counts.atRiskPaise), "taxable value no longer qualifying", b.counts.atRiskPaise ? "red" : "");

    var box = byId("board");
    clear(box);
    if (!b.invoices.length) {
      box.appendChild(el("p", "empty", state.orders.length
        ? "No supplier invoice is recorded yet, so no 90-day clock is running. This is not an all-clear: record each invoice under Supplier invoices."
        : "Nothing is recorded yet. Fill in your details under Settings, then record an order."));
    }
    b.invoices.forEach(function (s) {
      var card = el("article", "inv " + s.level);
      var top = el("div", "invtop");
      top.appendChild(el("span", "chip " + s.level, levelName(s.level)));
      var h = el("h3", null, "Invoice " + s.number + " · " + s.supplier.name);
      top.appendChild(h);
      card.appendChild(top);
      card.appendChild(el("p", "headline", s.headline));
      var facts = el("dl", "facts");
      function f(k, v) { facts.appendChild(el("dt", null, k)); facts.appendChild(el("dd", null, v)); }
      f("Invoice date", pretty(s.date));
      f("Day 90", pretty(s.deadline) + (s.daysLeft >= 0 ? " (" + s.daysLeft + " days from " + pretty(b.asOf) + ")" : " (" + (-s.daysLeft) + " days ago)"));
      f("Order", s.orderNo + " · supplier GSTIN " + s.supplier.gstin);
      f("Taxable value", money(s.valuePaise));
      if (s.atRiskPaise) f("No longer qualifying", money(s.atRiskPaise) + " of taxable value: the supplier is not eligible for the concession on it (para 2 of the notification). The tool does not work out the tax at the normal rate or the interest.");
      if (s.corrections) f("Corrected", s.corrections + " time(s): see the register");
      card.appendChild(facts);
      if (s.lookAlikes.length) card.appendChild(el("p", "warnline", "Looks like another invoice from the same supplier: " + s.lookAlikes.join(", ") + ". If it is the same invoice, withdraw the duplicate."));

      var wrap = el("div", "tablewrap"); wrap.tabIndex = 0;
      var t = el("table", "breakdown stack");
      var thead = el("thead"), hr = el("tr");
      ["Goods", "Invoiced", "Shipped in time", "Unproved or straddling", "Shipped late", "Not shipped", "No longer qualifying"].forEach(function (x, i) { hr.appendChild(el("th", i ? "num" : null, x)); });
      thead.appendChild(hr); t.appendChild(thead);
      var tb = el("tbody");
      s.lines.forEach(function (l) {
        var tr = el("tr");
        cell(tr, "Goods", l.description + (l.hsn ? " (HSN " + l.hsn + ")" : ""));
        cell(tr, "Invoiced", qty(l.qtyMilli) + " " + l.unit, "num");
        cell(tr, "Shipped in time", qty(l.inTimeMilli) + " " + l.unit, "num");
        cell(tr, "Unproved or straddling", qty(l.unsettledMilli) + " " + l.unit, "num");
        cell(tr, "Shipped late", qty(l.lateMilli) + " " + l.unit, "num" + (l.lateMilli ? " badtext" : ""));
        cell(tr, "Not shipped", qty(l.remainingMilli) + " " + l.unit, "num" + (l.remainingMilli && s.daysLeft < 0 ? " badtext" : ""));
        cell(tr, "No longer qualifying", money(l.atRiskPaise), "num");
        tb.appendChild(tr);
        l.allocations.forEach(function (a) {
          var r2 = el("tr", "sub");
          var txt = "Shipping bill " + a.sbNo + " of " + pretty(a.sbDate) + (a.leoDate ? ", LEO " + pretty(a.leoDate) : "") + (a.egmNo ? ", EGM " + a.egmNo + " of " + pretty(a.egmDate) : ", no EGM yet") + ": " + qty(a.qtyMilli) + " " + l.unit + (a.note ? ". " + a.note : "");
          var td = cell(r2, "", txt);
          td.colSpan = 7;
          tb.appendChild(r2);
        });
      });
      t.appendChild(tb); wrap.appendChild(t); card.appendChild(wrap);

      var det = el("details", "conds");
      det.appendChild(el("summary", null, "The nine conditions for this invoice"));
      var ul = el("ul", "condlist");
      s.conditions.forEach(function (c) {
        var li = el("li", "cond " + c.state.replace("/", ""));
        li.appendChild(el("span", "chip " + chipFor(c.state), "(" + c.code + ") " + stateName(c.state)));
        li.appendChild(el("span", "condrule", " " + c.rule + " "));
        li.appendChild(el("span", "conddetail", c.detail));
        ul.appendChild(li);
      });
      det.appendChild(ul);
      if (s.reasons.length > 1) {
        det.appendChild(el("p", "small", "Everything flagged: " + s.reasons.join(" · ")));
      }
      card.appendChild(det);
      box.appendChild(card);
    });

    var w = byId("waiting");
    clear(w);
    var waiting = state.board.orders.filter(function (o) { return !o.invoiced || !o.intimated || o.rcmcIssue; });
    if (!waiting.length) {
      w.appendChild(el("p", "empty", state.board.orders.length ? "Every order has at least one invoice recorded and its copy marked sent to the officer." : "No orders recorded."));
    }
    waiting.forEach(function (o) {
      var p = el("p", "waitline");
      p.appendChild(el("strong", null, "Order " + o.number + " (" + pretty(o.date) + ") · " + o.supplier.name + ": "));
      var bits = [];
      if (!o.invoiced) bits.push("no invoice yet, so no clock");
      else if (o.unbilled) bits.push("part of the order is not yet invoiced");
      if (!o.intimated) bits.push("copy to the officer not marked sent (condition v)");
      if (o.rcmcIssue) bits.push(o.rcmcIssue);
      p.appendChild(document.createTextNode(bits.join("; ") + "."));
      w.appendChild(p);
    });
  }
  function chipFor(st) { return { met: "green", declared: "green", open: "amber", check: "amber", failed: "red" }[st] || ""; }

  /* ---------- orders ---------- */
  function lineRow(l) {
    var box = el("div", "lineedit");
    function f(cls, label, v, ph) {
      var d = el("div", "field " + cls);
      var id = "ol-" + Math.random().toString(36).slice(2);
      var lb = el("label", null, label); lb.htmlFor = id;
      var inp = el("input"); inp.id = id; inp.value = v || ""; if (ph) inp.placeholder = ph;
      inp.setAttribute("data-k", cls);
      d.appendChild(lb); var wrap = el("div", "inp"); wrap.appendChild(inp); d.appendChild(wrap);
      box.appendChild(d);
    }
    f("description", "Goods", l && l.description, "e.g. Brass valves, 25 mm");
    f("hsn", "HSN", l && l.hsn);
    f("qty", "Quantity", l && plainQty(l.qtyMilli));
    f("unit", "Unit", l && l.unit, "pcs, kg, m");
    f("value", "Taxable value, ₹", l && plainMoney(l.valuePaise));
    box.appendChild(button("Remove line", function () { box.parentNode.removeChild(box); }, "ghostbtn danger"));
    byId("o-lines").appendChild(box);
  }
  byId("o-add-line").addEventListener("click", function () { lineRow(null); });

  function orderFromSettings() {
    var s = state.settings;
    setVal("o-ex-name", s.exporter.name); setVal("o-ex-gstin", s.exporter.gstin); setVal("o-ex-address", s.exporter.address);
    setVal("o-council", s.council); setVal("o-rcmc", s.rcmc); setVal("o-rcmc-to", s.rcmcValidTo);
  }
  function routeFields() {
    var r = val("o-route");
    byId("o-from-field").hidden = r === "warehouse";
    byId("o-wh-field").hidden = r !== "warehouse";
  }
  byId("o-route").addEventListener("change", routeFields);
  function supplyHint() {
    var a = val("o-ex-gstin").toUpperCase().slice(0, 2), b = val("o-sup-gstin").toUpperCase().slice(0, 2), h = byId("o-supply-hint");
    if (a.length < 2 || b.length < 2) { h.textContent = ""; return; }
    var guess = a === b ? "intra" : "inter";
    h.textContent = "Your GSTIN starts " + a + " and the supplier's " + b + ": that usually means " + (guess === "intra" ? "intra-State" : "inter-State") +
      ". The place of supply decides, and goods delivered at a port in another State can change it: confirm with your adviser." +
      (val("o-supply") && val("o-supply") !== guess ? " Your choice differs from the GSTIN codes." : "");
  }
  ["o-ex-gstin", "o-sup-gstin", "o-supply"].forEach(function (id) { byId(id).addEventListener("input", supplyHint); byId(id).addEventListener("change", supplyHint); });

  var editing = {}; // form name → entry number being corrected

  function setCorrecting(name, seq, label) {
    editing[name] = seq || 0;
    var banner = byId(name + "-correcting");
    banner.hidden = !seq;
    banner.textContent = seq ? "Correcting entry #" + seq + " (" + label + "). The original stays in the register, marked replaced; give a reason below." : "";
    var rf = byId(name + "-reason-field"); if (rf) rf.hidden = !seq;
    var cancel = byId(name + "-cancel"); if (cancel) cancel.hidden = !seq;
    if (!seq) setVal(name + "-reason", "");
  }

  function resetOrderForm() {
    byId("order-form").reset();
    clear(byId("o-lines"));
    lineRow(null);
    orderFromSettings();
    routeFields();
    setCorrecting("order", 0);
    byId("order-title").textContent = "New concessional purchase order";
    supplyHint();
  }
  byId("order-cancel").addEventListener("click", resetOrderForm);

  function fillOrder(row) {
    var o = row.order;
    resetOrderForm();
    setVal("o-number", o.number); setVal("o-date", o.date);
    setVal("o-ex-name", o.exporter.name); setVal("o-ex-gstin", o.exporter.gstin); setVal("o-ex-address", o.exporter.address);
    setVal("o-council", o.council); setVal("o-rcmc", o.rcmc); setVal("o-rcmc-to", o.rcmcValidTo);
    setVal("o-sup-name", o.supplier.name); setVal("o-sup-gstin", o.supplier.gstin); setVal("o-sup-address", o.supplier.address);
    setVal("o-officer", o.officer); setVal("o-supply", o.supply); setVal("o-route", o.route);
    setVal("o-from", o.exportFrom); setVal("o-wh", o.warehouse);
    clear(byId("o-lines"));
    o.lines.forEach(lineRow);
    routeFields(); supplyHint();
    setCorrecting("order", row.seq, "order " + o.number);
    byId("order-title").textContent = "Correct order " + o.number;
    show("orders");
    byId("o-number").focus();
  }

  byId("order-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var lines = [];
    byId("o-lines").querySelectorAll(".lineedit").forEach(function (box) {
      function g(k) { return box.querySelector("[data-k=" + k + "]").value; }
      lines.push({ description: g("description"), hsn: g("hsn"), unit: g("unit"), qty: g("qty"), value: g("value") });
    });
    var req = {
      kind: "order", corrects: editing.order || 0, reason: val("order-reason"),
      order: {
        number: val("o-number"), date: val("o-date"),
        exporter: { name: val("o-ex-name"), gstin: val("o-ex-gstin"), address: val("o-ex-address") },
        council: val("o-council"), rcmc: val("o-rcmc"), rcmcValidTo: val("o-rcmc-to"),
        supplier: { name: val("o-sup-name"), gstin: val("o-sup-gstin"), address: val("o-sup-address") },
        officer: val("o-officer"), supply: val("o-supply"), route: val("o-route"),
        exportFrom: val("o-route") === "warehouse" ? "" : val("o-from"), warehouse: val("o-route") === "warehouse" ? val("o-wh") : "",
        lines: lines
      }
    };
    api("POST", "/api/record", req).then(function (e) {
      resetOrderForm();
      return load().then(function () {
        flash("Recorded as entry #" + e.seq + ". Print the order and the copy for the officer from the list below, then mark the copy as sent once it has gone.", "ok");
      });
    }).catch(function (e) { flash(e.message, "bad"); });
  });

  function drawOrders() {
    var box = byId("orders-list");
    clear(box);
    if (!state.orders.length) { box.appendChild(el("p", "empty", "No orders yet.")); return; }
    var wrap = el("div", "tablewrap"); wrap.tabIndex = 0;
    var t = el("table", "breakdown stack");
    var hr = el("tr");
    ["#", "Order", "Supplier", "Value", "Copy to officer", ""].forEach(function (x) { hr.appendChild(el("th", null, x)); });
    var th = el("thead"); th.appendChild(hr); t.appendChild(th);
    var tb = el("tbody");
    state.orders.forEach(function (row) {
      var o = row.order, tr = el("tr");
      cell(tr, "#", "#" + row.seq + (row.versions.length > 1 ? " (corrected)" : ""));
      cell(tr, "Order", o.number + ", " + pretty(o.date));
      cell(tr, "Supplier", o.supplier.name + " · " + o.supplier.gstin, "mono");
      cell(tr, "Value", money(row.valuePaise), "num");
      cell(tr, "Copy to officer", row.sent.officer ? "marked sent " + pretty(row.sent.officer) : "prepared, not marked sent");
      var acts = cell(tr, "", null, "acts");
      acts.appendChild(link("Purchase order", "/letter?doc=order&ref=" + row.seq));
      acts.appendChild(link("Copy for the officer", "/letter?doc=intimation&ref=" + row.seq));
      if (!row.sent.officer) acts.appendChild(button("Mark the copy sent", function () { openSent({ doc: "intimation", ref: row.seq, to: "officer" }, "Copy of order " + o.number + " to " + o.officer); }));
      acts.appendChild(button("Record its invoice", function () { setVal("i-order", row.seq); resetInvoiceForm(row.seq); show("invoices"); byId("i-number").focus(); }));
      acts.appendChild(button("Correct", function () { fillOrder(row); }));
      acts.appendChild(button("Withdraw", function () { openVoid(row.seq, "order " + o.number); }, "ghostbtn danger"));
      tb.appendChild(tr);
    });
    t.appendChild(tb); wrap.appendChild(t); box.appendChild(wrap);
  }

  /* ---------- invoices ---------- */
  function fillOrderSelect() {
    var s = byId("i-order"), keep = s.value;
    clear(s);
    s.appendChild(option("", "Choose the order…"));
    state.orders.forEach(function (row) { s.appendChild(option(row.seq, "#" + row.seq + " · " + row.order.number + " · " + row.order.supplier.name)); });
    s.value = keep;
    if (s.value !== keep) s.value = "";
    if (!editing.invoice) drawInvoiceLines(null);
  }
  function orderRow(seq) { return state.orders.filter(function (r) { return String(r.seq) === String(seq); })[0]; }

  function drawInvoiceLines(inv) {
    var box = byId("i-lines");
    clear(box);
    var row = orderRow(val("i-order"));
    if (!row) { box.appendChild(el("p", "empty", "Choose an order to see its lines.")); return; }
    row.order.lines.forEach(function (l, i) {
      var have = inv && inv.lines.filter(function (x) { return x.line === i; })[0];
      var left = l.qtyMilli - row.invoicedMilli[i] + (have ? have.qtyMilli : 0);
      var d = el("div", "lineedit");
      d.setAttribute("data-line", String(i));
      d.appendChild(el("p", "linehead", "Line " + (i + 1) + ": " + l.description + " · ordered " + qty(l.qtyMilli) + " " + l.unit + ", not yet invoiced " + qty(left)));
      [["qty", "Quantity on this invoice (" + l.unit + ")", have ? plainQty(have.qtyMilli) : ""], ["value", "Taxable value on this invoice, ₹", have ? plainMoney(have.valuePaise) : ""]].forEach(function (x) {
        var f = el("div", "field"), id = "il-" + i + "-" + x[0];
        var lb = el("label", null, x[1]); lb.htmlFor = id;
        var inp = el("input"); inp.id = id; inp.value = x[2]; inp.setAttribute("data-k", x[0]);
        var w = el("div", "inp"); w.appendChild(inp);
        f.appendChild(lb); f.appendChild(w); d.appendChild(f);
      });
      box.appendChild(d);
    });
  }
  byId("i-order").addEventListener("change", function () { drawInvoiceLines(null); });
  function deadlineHint() {
    var d = val("i-date"), h = byId("i-deadline");
    if (!/^\d{4}-\d{2}-\d{2}$/.test(d)) { h.textContent = ""; return; }
    var t = new Date(d + "T00:00:00Z");
    t.setUTCDate(t.getUTCDate() + state.rates.periodDays);
    h.textContent = "Day 90 for this invoice: " + pretty(t.toISOString().slice(0, 10)) + " (counting from the day after the invoice date). The server works it out again when you record it.";
  }
  byId("i-date").addEventListener("input", deadlineHint);
  byId("i-date").addEventListener("change", deadlineHint);

  function resetInvoiceForm(orderSeq) {
    byId("invoice-form").reset();
    setCorrecting("invoice", 0);
    byId("invoice-title").textContent = "Record a supplier's tax invoice";
    if (orderSeq) setVal("i-order", orderSeq);
    drawInvoiceLines(null);
    deadlineHint();
  }
  byId("invoice-cancel").addEventListener("click", function () { resetInvoiceForm(); });

  byId("invoice-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var lines = [];
    byId("i-lines").querySelectorAll(".lineedit").forEach(function (d) {
      lines.push({ line: Number(d.getAttribute("data-line")), qty: d.querySelector("[data-k=qty]").value, value: d.querySelector("[data-k=value]").value });
    });
    if (!val("i-order")) { flash("Choose the order this invoice supplies.", "bad"); return; }
    var req = { kind: "invoice", corrects: editing.invoice || 0, reason: val("invoice-reason"),
      invoice: { order: Number(val("i-order")), number: val("i-number"), date: val("i-date"), lines: lines } };
    api("POST", "/api/record", req).then(function (e) {
      resetInvoiceForm();
      return load().then(function () { flash("Recorded as entry #" + e.seq + ". Its 90-day clock is on the Day-90 clock tab.", "ok"); });
    }).catch(function (e) { flash(e.message, "bad"); });
  });

  function fillInvoice(row) {
    resetInvoiceForm(row.invoice.order);
    setVal("i-number", row.invoice.number); setVal("i-date", row.invoice.date);
    drawInvoiceLines(row.invoice);
    deadlineHint();
    setCorrecting("invoice", row.seq, "invoice " + row.invoice.number);
    byId("invoice-title").textContent = "Correct invoice " + row.invoice.number;
    show("invoices");
    byId("i-number").focus();
  }

  function fillInvoiceSelects() {
    var w = byId("w-invoice"), keep = w.value;
    clear(w);
    w.appendChild(option("", "Choose the invoice…"));
    state.invoices.filter(function (r) { return r.route === "warehouse"; }).forEach(function (r) {
      w.appendChild(option(r.seq, "#" + r.seq + " · " + r.invoice.number + " · " + r.supplier.name));
    });
    w.value = keep; if (w.value !== keep) w.value = "";
    var g = byId("g-export"), keepG = g.value;
    clear(g);
    g.appendChild(option("", "Choose the shipping bill…"));
    state.exports.forEach(function (x) { g.appendChild(option(x.seq, "#" + x.seq + " · " + x.export.sbNo + " · " + pretty(x.export.sbDate))); });
    g.value = keepG; if (g.value !== keepG) g.value = "";
  }

  function resetWh() { byId("wh-form").reset(); setCorrecting("wh", 0); }
  byId("wh-cancel").addEventListener("click", resetWh);
  byId("wh-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    if (!val("w-invoice")) { flash("Choose the invoice. Only invoices on orders routed through a warehouse are listed.", "bad"); return; }
    var req = { kind: "warehouse", corrects: editing.wh || 0, reason: val("wh-reason"),
      warehouse: { invoice: Number(val("w-invoice")), receivedOn: val("w-date"), ack: val("w-ack"), endorsed: byId("w-endorsed").checked } };
    api("POST", "/api/record", req).then(function (e) {
      resetWh();
      return load().then(function () { flash("Recorded as entry #" + e.seq + ". Print the covering letter from the invoice list and mark it sent to the supplier and the officer.", "ok"); });
    }).catch(function (e) { flash(e.message, "bad"); });
  });

  function drawInvoices() {
    var box = byId("invoices-list");
    clear(box);
    if (!state.invoices.length) { box.appendChild(el("p", "empty", "No invoices yet.")); return; }
    var whOf = {};
    state.warehouses.forEach(function (w) { whOf[w.warehouse.invoice] = w; });
    var wrap = el("div", "tablewrap"); wrap.tabIndex = 0;
    var t = el("table", "breakdown stack");
    var hr = el("tr");
    ["#", "Invoice", "Order", "Day 90", "Lines", ""].forEach(function (x) { hr.appendChild(el("th", null, x)); });
    var th = el("thead"); th.appendChild(hr); t.appendChild(th);
    var tb = el("tbody");
    state.invoices.forEach(function (row) {
      var tr = el("tr");
      cell(tr, "#", "#" + row.seq);
      cell(tr, "Invoice", row.invoice.number + ", " + pretty(row.invoice.date));
      cell(tr, "Order", row.orderNo + " · " + row.supplier.name);
      cell(tr, "Day 90", pretty(row.deadline));
      cell(tr, "Lines", row.lines.map(function (l) { return l.description + ": " + qty(l.qtyMilli) + " " + l.unit + " (" + qty(l.shippedMilli) + " on shipping bills)"; }).join("; "));
      var acts = cell(tr, "", null, "acts");
      acts.appendChild(button("Correct", function () { fillInvoice(row); }));
      acts.appendChild(button("Withdraw", function () { openVoid(row.seq, "invoice " + row.invoice.number); }, "ghostbtn danger"));
      var w = whOf[row.seq];
      if (row.route === "warehouse") {
        if (!w) acts.appendChild(el("span", "small", "Warehouse receipt not recorded."));
        else {
          acts.appendChild(link("Warehouse covering letter", "/letter?doc=warehouse&ref=" + w.seq));
          ["supplier", "officer"].forEach(function (to) {
            if (w.sent[to]) acts.appendChild(el("span", "small", "Sent to the " + to + " " + pretty(w.sent[to]) + ". "));
            else acts.appendChild(button("Mark sent to the " + to, function () { openSent({ doc: "warehouse", ref: w.seq, to: to }, "Endorsed invoice " + row.invoice.number + " and warehouse acknowledgement " + w.warehouse.ack + " to the " + to); }));
          });
          acts.appendChild(button("Correct the receipt", function () {
            resetWh();
            setVal("w-invoice", w.warehouse.invoice); setVal("w-date", w.warehouse.receivedOn); setVal("w-ack", w.warehouse.ack);
            byId("w-endorsed").checked = w.warehouse.endorsed;
            setCorrecting("wh", w.seq, "warehouse receipt " + w.warehouse.ack);
            byId("w-date").focus();
          }));
        }
      }
      tb.appendChild(tr);
    });
    t.appendChild(tb); wrap.appendChild(t); box.appendChild(wrap);
  }

  /* ---------- exports ---------- */
  function fillExportLines(x) {
    if (editing.export && !x) return;
    var box = byId("x-lines");
    clear(box);
    if (!state.invoices.length) { box.appendChild(el("p", "empty", "Record a supplier invoice first: a shipping bill is tied to invoice lines.")); return; }
    var listed = 0;
    state.invoices.forEach(function (row) {
      row.lines.forEach(function (l, i) {
        var have = x && x.export.lines.filter(function (y) { return y.invoice === row.seq && y.line === i; })[0];
        var left = l.qtyMilli - l.shippedMilli + (have ? have.qtyMilli : 0);
        if (left <= 0 && !have) return;
        listed++;
        var d = el("div", "lineedit xl");
        d.setAttribute("data-invoice", String(row.seq)); d.setAttribute("data-line", String(i));
        var id = "xl-" + row.seq + "-" + i;
        var lb = el("label", null, "Invoice " + row.invoice.number + " (" + row.supplier.gstin + "), " + l.description + ": " + qty(left) + " " + l.unit + " not yet on a shipping bill; day 90 is " + pretty(row.deadline));
        lb.htmlFor = id;
        var inp = el("input"); inp.id = id; inp.setAttribute("data-k", "qty"); inp.placeholder = "quantity on this shipping bill";
        if (have) inp.value = plainQty(have.qtyMilli);
        var f = el("div", "field"); f.appendChild(lb);
        var w = el("div", "inp"); w.appendChild(inp); f.appendChild(w);
        d.appendChild(f);
        box.appendChild(d);
      });
    });
    if (!listed) box.appendChild(el("p", "empty", "Every invoiced quantity is already on a shipping bill."));
  }

  function resetExport() {
    byId("export-form").reset();
    setCorrecting("export", 0);
    byId("export-title").textContent = "Record a shipping bill";
    fillExportLines();
  }
  byId("export-cancel").addEventListener("click", resetExport);
  byId("export-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var lines = [];
    byId("x-lines").querySelectorAll(".xl").forEach(function (d) {
      var q = d.querySelector("[data-k=qty]").value.trim();
      if (q) lines.push({ invoice: Number(d.getAttribute("data-invoice")), line: Number(d.getAttribute("data-line")), qty: q });
    });
    var req = { kind: "export", corrects: editing.export || 0, reason: val("export-reason"),
      export: { sbNo: val("x-no"), sbDate: val("x-date"), port: val("x-port"), leoDate: val("x-leo"), gstinShown: byId("x-gstin").checked, lines: lines } };
    api("POST", "/api/record", req).then(function (e) {
      editing.export = 0;
      resetExport();
      return load().then(function () { flash("Recorded as entry #" + e.seq + ". Record the EGM when it is filed: until then the export is not proved.", "ok"); });
    }).catch(function (e) { flash(e.message, "bad"); });
  });

  function resetEgm() { byId("egm-form").reset(); setCorrecting("egm", 0); }
  byId("egm-cancel").addEventListener("click", resetEgm);
  byId("egm-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    if (!val("g-export")) { flash("Choose the shipping bill.", "bad"); return; }
    var req = { kind: "egm", corrects: editing.egm || 0, reason: val("egm-reason"), egm: { export: Number(val("g-export")), number: val("g-no"), date: val("g-date") } };
    api("POST", "/api/record", req).then(function (e) {
      resetEgm();
      return load().then(function () { flash("Recorded as entry #" + e.seq + ". Print the proof of export for each supplier from the list below.", "ok"); });
    }).catch(function (e) { flash(e.message, "bad"); });
  });

  function drawExports() {
    var box = byId("exports-list");
    clear(box);
    if (!state.exports.length) { box.appendChild(el("p", "empty", "No shipping bills yet.")); return; }
    var wrap = el("div", "tablewrap"); wrap.tabIndex = 0;
    var t = el("table", "breakdown stack");
    var hr = el("tr");
    ["#", "Shipping bill", "EGM", "Proof to each supplier and officer", ""].forEach(function (x) { hr.appendChild(el("th", null, x)); });
    var th = el("thead"); th.appendChild(hr); t.appendChild(th);
    var tb = el("tbody");
    state.exports.forEach(function (row) {
      var x = row.export, tr = el("tr");
      cell(tr, "#", "#" + row.seq);
      cell(tr, "Shipping bill", x.sbNo + ", " + pretty(x.sbDate) + ", " + x.port + (x.leoDate ? ", LEO " + pretty(x.leoDate) : "") + (x.gstinShown ? "" : " · GSTIN on the bill not confirmed"));
      cell(tr, "EGM", row.egm ? row.egm.number + ", " + pretty(row.egm.date) : "not recorded: the export is not proved yet");
      var pr = cell(tr, "Proof", null);
      row.suppliers.forEach(function (s) {
        var d = el("div", "proofline");
        d.appendChild(el("span", "small", s.name + " (" + s.gstin + "): "));
        d.appendChild(link("Proof letter", "/letter?doc=proof&ref=" + row.seq + "&supplier=" + encodeURIComponent(s.gstin)));
        ["supplier", "officer"].forEach(function (to) {
          var on = row.sent[s.gstin + "|" + to];
          if (on) d.appendChild(el("span", "small", " sent to the " + to + " " + pretty(on) + "."));
          else if (row.egm) d.appendChild(button("Mark sent to the " + to, function () { openSent({ doc: "proof", ref: row.seq, supplier: s.gstin, to: to }, "Proof of export on shipping bill " + x.sbNo + " for " + s.name + ", to the " + to); }));
        });
        pr.appendChild(d);
      });
      var acts = cell(tr, "", null, "acts");
      acts.appendChild(button("Correct", function () {
        resetExport();
        editing.export = row.seq;
        setVal("x-no", x.sbNo); setVal("x-date", x.sbDate); setVal("x-port", x.port); setVal("x-leo", x.leoDate);
        byId("x-gstin").checked = x.gstinShown;
        fillExportLines(row);
        setCorrecting("export", row.seq, "shipping bill " + x.sbNo);
        byId("export-title").textContent = "Correct shipping bill " + x.sbNo;
        byId("x-no").focus();
      }));
      if (row.egm) acts.appendChild(button("Correct the EGM", function () {
        resetEgm();
        setVal("g-export", row.seq); setVal("g-no", row.egm.number); setVal("g-date", row.egm.date);
        setCorrecting("egm", row.egmSeq, "EGM " + row.egm.number);
        byId("g-no").focus();
      }));
      acts.appendChild(button("Withdraw", function () { openVoid(row.seq, "shipping bill " + x.sbNo); }, "ghostbtn danger"));
      tb.appendChild(tr);
    });
    t.appendChild(tb); wrap.appendChild(t); box.appendChild(wrap);
  }

  /* ---------- sent and withdraw dialogs ---------- */
  var sentTarget = null;
  function openSent(target, what, entry) {
    sentTarget = target;
    byId("sent-form").reset();
    byId("sent-what").textContent = what + ". Record it only once it has actually gone: the tool sends nothing itself.";
    flash("", null, byId("sent-flash"));
    setCorrecting("sent", entry ? entry.seq : 0, entry ? "sent mark" : "");
    if (entry) { setVal("sent-on", entry.sent.on); setVal("sent-mode", entry.sent.mode); setVal("sent-note", entry.sent.note); }
    byId("sent-dialog").showModal();
    byId("sent-on").focus();
  }
  byId("sent-close").addEventListener("click", function () { byId("sent-dialog").close(); });
  byId("sent-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var t = sentTarget;
    var req = { kind: "sent", corrects: editing.sent || 0, reason: val("sent-reason"),
      sent: { doc: t.doc, ref: t.ref, supplier: t.supplier || "", to: t.to, on: val("sent-on"), mode: val("sent-mode"), note: val("sent-note") } };
    api("POST", "/api/record", req).then(function (e) {
      byId("sent-dialog").close();
      return load().then(function () { flash("Recorded as entry #" + e.seq + ".", "ok"); });
    }).catch(function (e) { flash(e.message, "bad", byId("sent-flash")); });
  });

  var voidTarget = 0;
  function openVoid(seq, what) {
    voidTarget = seq;
    byId("void-form").reset();
    byId("void-what").textContent = "Withdraw entry #" + seq + " (" + what + "). It stays in the register, marked withdrawn, and stops counting. Anything that depends on it must be withdrawn or corrected first.";
    flash("", null, byId("void-flash"));
    byId("void-dialog").showModal();
    byId("void-reason").focus();
  }
  byId("void-close").addEventListener("click", function () { byId("void-dialog").close(); });
  byId("void-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("POST", "/api/record", { kind: "void", reason: val("void-reason"), void: { target: voidTarget } }).then(function (e) {
      byId("void-dialog").close();
      return load().then(function () { flash("Entry #" + voidTarget + " withdrawn by entry #" + e.seq + ".", "ok"); });
    }).catch(function (e) { flash(e.message, "bad", byId("void-flash")); });
  });

  /* ---------- register ---------- */
  function drawRegister() {
    var v = byId("verify");
    clear(v);
    var p = el("p", "verify " + (state.verify.ok ? "okline" : "badline"));
    p.textContent = state.verify.ok
      ? "Chain checked just now: " + state.verify.entries + " entries, every link and hash matches." + (state.verify.head ? " Latest hash " + state.verify.head.slice(0, 16) + "…: write it down to prove later that nothing up to here was rewritten." : "")
      : "Chain broken at entry #" + state.verify.brokenAt + ": " + state.verify.problem + ".";
    v.appendChild(p);

    var box = byId("register-list");
    clear(box);
    if (!state.register.length) { box.appendChild(el("p", "empty", "The register is empty.")); return; }
    var wrap = el("div", "tablewrap"); wrap.tabIndex = 0;
    var t = el("table", "breakdown stack");
    var hr = el("tr");
    ["#", "Recorded", "Entry", "Status", ""].forEach(function (x) { hr.appendChild(el("th", null, x)); });
    var th = el("thead"); th.appendChild(hr); t.appendChild(th);
    var tb = el("tbody");
    state.register.slice().reverse().forEach(function (e) {
      var tr = el("tr", e.status === "current" || e.status === "withdrawal" ? "" : "struck");
      cell(tr, "#", "#" + e.seq);
      cell(tr, "Recorded", e.recordedAt.replace("T", " ").slice(0, 16));
      var txt = e.label + (e.corrects ? " · corrects #" + e.corrects : "") + (e.reason ? " · reason: " + e.reason : "");
      cell(tr, "Entry", txt);
      cell(tr, "Status", e.status);
      var acts = cell(tr, "", null, "acts");
      if (e.kind === "sent" && e.status === "current") {
        acts.appendChild(button("Correct", function () { openSent({ doc: e.sent.doc, ref: e.sent.ref, supplier: e.sent.supplier, to: e.sent.to }, "Correcting a sent mark", e); }));
        acts.appendChild(button("Withdraw", function () { openVoid(e.corrects || e.seq, "sent mark"); }, "ghostbtn danger"));
      }
      if (e.kind === "egm" && e.status === "current") acts.appendChild(button("Withdraw", function () { openVoid(e.corrects || e.seq, "EGM " + e.egm.number); }, "ghostbtn danger"));
      if (e.kind === "warehouse" && e.status === "current") acts.appendChild(button("Withdraw", function () { openVoid(e.corrects || e.seq, "warehouse receipt"); }, "ghostbtn danger"));
      var hash = el("span", "sub2 mono", "hash " + e.hash.slice(0, 16) + "…");
      acts.appendChild(hash);
      tb.appendChild(tr);
    });
    t.appendChild(tb); wrap.appendChild(t); box.appendChild(wrap);
  }

  /* ---------- settings and rules ---------- */
  var settingsDrawn = false;
  function drawSettings() {
    if (!settingsDrawn) {
      var s = state.settings;
      setVal("s-name", s.exporter.name); setVal("s-gstin", s.exporter.gstin); setVal("s-address", s.exporter.address);
      setVal("s-council", s.council); setVal("s-rcmc", s.rcmc); setVal("s-rcmc-to", s.rcmcValidTo); setVal("s-warn", s.warnDays);
      settingsDrawn = true;
      resetOrderForm();
    }
    var tb = byId("rules-table").querySelector("tbody");
    clear(tb);
    state.sources.forEach(function (r) {
      var tr = el("tr");
      cell(tr, "Rule", r.rule);
      cell(tr, "Figure", r.figure);
      var w = cell(tr, "Where", r.where + " ");
      var a = el("a", null, "source"); a.href = r.url; a.rel = "noopener noreferrer"; a.target = "_blank";
      w.appendChild(a);
      w.appendChild(document.createTextNode(" (read " + r.checked + ")"));
      cell(tr, "Status", r.status, r.status === "read in the text" ? "" : "warntext");
      tb.appendChild(tr);
    });
    var ol = byId("conds");
    clear(ol);
    ["i", "ii", "iii", "iv", "v", "vi", "vii", "viii", "ix"].forEach(function (k) { ol.appendChild(el("li", null, "(" + k + ") " + state.conditions[k])); });
  }
  byId("settings-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var body = { exporter: { name: val("s-name"), gstin: val("s-gstin"), address: val("s-address") }, council: val("s-council"), rcmc: val("s-rcmc"), rcmcValidTo: val("s-rcmc-to"), warnDays: val("s-warn") };
    api("PUT", "/api/settings", body).then(function (r) {
      var st = byId("stale");
      if (r.stale.length) flash("Saved. These orders keep the details they were placed under, which now differ from yours: " + r.stale.join(", ") + ". If a detail on them was wrong, correct each order.", "warn", st);
      else flash("Saved.", "ok", st);
      settingsDrawn = false;
      return load();
    }).catch(function (e) { flash(e.message, "bad", byId("stale")); });
  });

  byId("asof").addEventListener("change", load);
  load();
})();
