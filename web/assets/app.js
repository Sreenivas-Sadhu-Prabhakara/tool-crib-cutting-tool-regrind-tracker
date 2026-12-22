/* Tool Crib: the local interface. Every rule and every sum lives in the Go
 * package behind /api. This file asks, draws the answer, and posts entries.
 * Typed text goes into the page with textContent, never as markup. */
(function () {
  "use strict";

  /* ---------- helpers ---------- */

  function byId(id) { return document.getElementById(id); }
  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function button(label, onClick) {
    var b = el("button", "tbtn", label);
    b.type = "button";
    b.addEventListener("click", onClick);
    return b;
  }
  function row(table, cells, cls) {
    var tr = el("tr", cls), heads = byId(table).tHead.rows[0].cells;
    cells.forEach(function (c, i) { c.setAttribute("data-label", heads[i].textContent); tr.appendChild(c); });
    byId(table).tBodies[0].appendChild(tr);
  }
  function cell(text, cls, sub) {
    var td = el("td", cls, text);
    if (sub) td.appendChild(el("span", "sub2", sub));
    return td;
  }
  function actions(list) {
    var td = el("td", "acts");
    list.forEach(function (b) { if (b) td.appendChild(b); });
    return td;
  }
  function empty(table) { byId(table).tBodies[0].replaceChildren(); }
  function tile(box, n, label, level) {
    var c = el("div", "c " + (n ? level || "" : ""));
    c.appendChild(el("div", "n", n)); c.appendChild(el("div", "l", label));
    byId(box).appendChild(c);
  }
  // Amounts arrive as decimal text and stay text: only separators are added.
  function money(s) {
    if (!s) return "";
    var p = s.split(".");
    var whole = S.currency === "INR" ? p[0].replace(/(\d)(?=(\d\d)+\d$)/g, "$1,") : p[0].replace(/\B(?=(\d{3})+$)/g, ",");
    return (S.currency === "INR" ? "₹" : "₱") + whole + "." + p[1];
  }
  function count(n, one, many) { return n + " " + (n === 1 ? one : many); }
  function days(n) { return n === 0 ? "today" : count(n, "day", "days"); }

  function flash(msg, level) {
    var box = byId("flash");
    box.textContent = msg || "";
    box.setAttribute("data-level", level || "ok");
    box.hidden = !msg;
  }
  function api(path, body) {
    var opts = body ? { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) } : {};
    return fetch(path, opts).then(function (res) {
      return res.json().then(function (out) {
        if (!res.ok) throw new Error(out.error || ("the tool answered " + res.status));
        return out;
      });
    }, function () { throw new Error("The tool is not answering, so nothing was saved. Is its window still open?"); });
  }

  /* ---------- state ---------- */

  var S = null; // the last /api/state

  function stockOf(item) { return S.stock.filter(function (r) { return r.item === item; })[0]; }
  function toolsOf(item) { return S.tools.filter(function (t) { return t.item === item; }); }
  // The entry now standing for #seq, after any correction.
  function standing(seq) {
    var first = S.history.filter(function (h) { return h.entry.seq === seq; })[0];
    if (!first.correctedBy) return first.entry;
    return S.history.filter(function (h) { return h.entry.seq === first.correctedBy; })[0].entry;
  }

  function load() {
    return api("api/state").then(function (s) {
      S = s;
      byId("data-file").textContent = s.dataFile;
      byId("as-of").textContent = "Tool crib, as this log stood on " + s.today + ".";
      byId("currency-ask").hidden = !!s.currency;
      drawStock(); drawHeld(); drawTools(); drawCosts(); drawHistory();
    });
  }
  function fail(err) { flash(err.message, "bad"); }

  /* ---------- stock ---------- */

  var STATUS = {
    "reorder": ["red", "Reorder"], "chase": ["amber", "Low, chase"], "no-minimum": ["amber", "No minimum"],
    "ok": ["green", "OK"], "dropped": ["", "Not stocked"]
  };

  function drawStock() {
    empty("stock-table"); byId("stock-counts").replaceChildren();
    function n(fn) { return S.stock.filter(fn).length; }
    if (S.stock.length) {
      tile("stock-counts", n(function (r) { return r.status === "reorder"; }), "to reorder", "red");
      tile("stock-counts", n(function (r) { return r.ready === 0 && r.status !== "dropped"; }), "with none ready", "red");
      tile("stock-counts", n(function (r) { return r.status === "chase"; }), "low, more coming", "amber");
      tile("stock-counts", n(function (r) { return r.status === "no-minimum"; }), "with no minimum set", "amber");
    }
    S.stock.forEach(function (r) {
      var d = r.def, first = el("td"), rest = [];
      first.appendChild(el("span", "chip " + STATUS[r.status][0], STATUS[r.status][1]));
      if (r.out) rest.push(r.out + " with operators");
      if (r.part) rest.push(r.part + " part-used here");
      if (r.dull) rest.push(r.dull + " dull here");
      if (r.dead) rest.push(r.dead + " worn out here");
      if (r.grinding) rest.push(r.grinding + " at the grinder");
      if (r.onOrder) rest.push(r.onOrder + " on order");
      row("stock-table", [
        first, cell(d.code, "", d.name), el("td", "num"), cell(d.min === null ? "–" : d.min, "num"),
        cell(r.suggest || "–", "num"), cell(rest.join(", ") || "Nothing elsewhere", "wrapcell", r.why),
        actions([
          (r.ready || r.part) && button("Issue", function () { openEntry("issue", { item: r.item, partUsed: !r.ready }); }),
          button("Receive", function () { openEntry("receive", { item: r.item, fromOrder: r.onOrder > 0 }); }),
          button("On order", function () { openEntry("order", { item: r.item }); }),
          r.onOrder > 0 && button("Not coming", function () { openEntry("close-order", { item: r.item }); }),
          !d.numbered && button("Count", function () { openEntry("count", { item: r.item }); }),
          !d.numbered && (r.ready || r.part) && button("Write off", function () { openEntry("write-off", { item: r.item }); }),
          button("Edit", function () { openEntry("item", Object.assign({ item: r.item }, d)); })
        ])
      ]);
      byId("stock-table").tBodies[0].lastChild.cells[2].appendChild(el("b", "", r.ready));
    });
    byId("stock-empty").hidden = S.stock.length > 0;
  }

  /* ---------- who has what ---------- */

  function drawHeld() {
    empty("held-table"); empty("people-table");
    S.held.forEach(function (h) {
      row("held-table", [
        cell(h.name), cell(h.unit || h.code, "", h.partUsed ? "part-used" : ""), cell(h.qty, "num"),
        cell(h.on, "", days(h.days)), cell(h.job || "–"),
        actions([button("Return", function () { openEntry("return", { issue: h.issue }); })])
      ]);
    });
    byId("held-table").hidden = !S.held.length;
    byId("held-empty").hidden = S.held.length > 0;
    byId("held-empty").textContent = S.history.some(function (h) { return h.entry.kind === "issue"; })
      ? "No issue is open in this log." : "Nothing has been issued through this log yet, so it cannot say who holds what.";
    S.operators.forEach(function (o) {
      var out = S.held.reduce(function (n, h) { return n + (h.operator === o.id ? h.qty : 0); }, 0);
      row("people-table", [
        cell(o.name, "", o.left ? "left" : ""), cell(out, "num"),
        actions([button("Edit", function () { openEntry("operator", { operator: o.id, name: o.name, left: o.left }); })])
      ], o.left ? "gone" : "");
    });
  }

  /* ---------- regrind ---------- */

  var WHERE = { ready: "In the crib, sharp", out: "With", dull: "In the crib, dull", grinding: "At the grinder", scrapped: "Scrapped", lost: "Lost" };

  function where(t) {
    if (t.status === "out") return "With " + t.who;
    if (t.status === "lost") return "Lost" + (t.who ? ", last with " + t.who : "");
    if (t.status === "grinding") return "At the grinder" + (t.who ? ": " + t.who : "");
    if (t.dead) return "In the crib, worn out: scrap it";
    return WHERE[t.status];
  }

  function drawTools() {
    empty("tool-table"); byId("regrind-counts").replaceChildren();
    function n(fn) { return S.tools.filter(fn).length; }
    if (S.tools.length) {
      tile("regrind-counts", n(function (t) { return t.status === "dull" && !t.dead; }), "dull, can be reground", "amber");
      tile("regrind-counts", n(function (t) { return t.status === "grinding"; }), "at the grinder");
      tile("regrind-counts", n(function (t) { return t.dead; }), "worn out, to scrap", "red");
    }
    byId("send-regrind").disabled = !n(function (t) { return t.status === "dull" && !t.dead; });
    var want = byId("tool-filter").value.trim().toLowerCase(), shown = 0;
    S.tools.filter(function (t) { return (t.no + " " + t.code + " " + where(t)).toLowerCase().indexOf(want) >= 0; })
      .sort(function (a, b) { return isGone(a) - isGone(b); })
      .forEach(function (t) {
        shown++;
        var card = el("td", "wrapcell");
        if (t.prior) card.appendChild(el("span", "sub2", count(t.prior, "regrind", "regrinds") + " before this log"));
        if (t.cycles && t.cycles.length) {
          var box = el("details");
          box.appendChild(el("summary", "", count(t.cycles.length, "trip", "trips") + " to the grinder"));
          t.cycles.forEach(function (c) {
            box.appendChild(el("span", "sub2", c.out + " to " + c.in + ": " + c.result + ", " + money(c.cost) + (c.size ? ", " + c.size + " mm" : "") + (c.vendor ? ", " + c.vendor : "")));
          });
          card.appendChild(box);
        } else if (!t.prior) card.textContent = "Never reground";
        row("tool-table", [
          cell(t.no), cell(where(t), "", "since " + t.since + (isGone(t) ? "" : ", " + days(t.days))),
          cell(t.regrinds + " of " + t.max),
          cell(t.size ? t.size + " mm" : "Not kept", "", t.size ? t.measure + ", limit " + t.minSize + " mm" : ""),
          cell(money(t.spent), "num"), card,
          actions([
            t.status === "ready" && !t.dead && button("Issue", function () { openEntry("issue", { item: t.item, unit: t.no }); }),
            t.status === "grinding" && button("Back", function () { openEntry("regrind-in", { unit: t.no }); }),
            /ready|dull|grinding/.test(t.status) && button("Write off", function () { openEntry("write-off", { unit: t.no }); }),
            t.status === "lost" && button("Found", function () { openEntry("found", { unit: t.no }); })
          ])
        ], isGone(t) ? "gone" : "");
      });
    byId("tool-empty").hidden = shown > 0;
    byId("tool-empty").textContent = S.tools.length ? "No tool matches that." : "No numbered tools yet. Add a tool type that is tracked by number, then receive some.";
  }
  function isGone(t) { return t.status === "scrapped" || t.status === "lost" ? 1 : 0; }

  /* ---------- cost ---------- */

  function drawCosts() {
    empty("cost-table");
    S.costs.forEach(function (c) {
      var notes = c.notes.slice();
      if (c.few) notes.unshift("from only " + count(c.pieces, "piece", "pieces") + ", too few to judge by");
      if (c.regrindEach) notes.push("a regrind costs " + money(c.regrindEach) + " on average");
      row("cost-table", [
        cell(c.code, "", c.name),
        cell(c.perEdge ? money(c.perEdge) : "–", "num", c.perEdge ? "" : c.pieces ? "no edge used" : "nothing finished yet"),
        cell(c.onPaper ? money(c.onPaper) : "–", "num", c.onPaper ? "" : "no price or regrind yet"),
        cell(c.edges + " of " + c.possible, "num"),
        cell(money(c.cost) || "–", "num", count(c.pieces, "piece", "pieces")),
        cell(c.lost, "num", c.lost ? money(c.lostCost) : ""),
        cell(notes.map(function (n) { return n.charAt(0).toUpperCase() + n.slice(1) + "."; }).join(" ") || "–", "wrapcell")
      ]);
    });
    byId("cost-empty").hidden = S.costs.length > 0;
    byId("lost-total").textContent = S.currency ? "Tools lost or missing so far, at what was paid for them: " + money(S.lostCost) + ". Inserts lost when part-used are not in this sum." : "";
  }

  /* ---------- history ---------- */

  var SHOW = 200;

  function drawHistory() {
    empty("history-table");
    var want = byId("history-filter").value.trim().toLowerCase();
    var hits = S.history.filter(function (h) { return ("#" + h.entry.seq + " " + h.text + " " + (h.entry.reason || "")).toLowerCase().indexOf(want) >= 0; });
    hits.slice(0, SHOW).forEach(function (h) {
      var e = h.entry, td = el("td", "wrapcell"), sub = [];
      td.appendChild(el("span", "what", h.text));
      if (e.corrects) sub.push("Correction of #" + e.corrects + ": " + e.reason);
      if (h.correctedBy) sub.push("Replaced by #" + h.correctedBy);
      if (sub.length) td.appendChild(el("span", "sub2", sub.join(". ")));
      row("history-table", [
        cell("#" + e.seq), cell(e.on), td, cell(e.at.slice(0, 16).replace("T", " ")),
        actions(e.corrects ? [] : [
          button("Correct", function () { correct(e.seq); }),
          button("Cancel", function () { openEntry("void", { corrects: e.seq, text: h.text }); })
        ])
      ], h.correctedBy ? "gone" : "");
    });
    byId("history-more").textContent = !hits.length ? (want ? "No line matches that." : "Nothing typed in yet.")
      : hits.length > SHOW ? "Showing the newest " + SHOW + " of " + hits.length + ". Use the find box, or download the CSV for all of them." : "";
  }

  function correct(seq) {
    var e = standing(seq);
    if (e.void) e = S.history.filter(function (h) { return h.entry.seq === seq; })[0].entry;
    try { openEntry(e.kind, Object.assign({}, e, e.def, e.person, e.back, { corrects: seq, reason: "" })); }
    catch (err) { fail(new Error("Entry #" + seq + " belongs to a tool type or tool that was cancelled. Correct that entry first.")); }
  }

  /* ---------- entry forms ---------- */

  // An option list that always keeps the value already chosen, so correcting
  // an old entry can still show what it said.
  function pick(list, value, label) {
    if (value !== undefined && value !== 0 && value !== "" && !list.some(function (o) { return o[0] === String(value); })) list.push([String(value), label || String(value)]);
    return list;
  }
  function people(v) {
    return pick(S.operators.filter(function (o) { return !o.left; }).map(function (o) { return [String(o.id), o.name]; }), v.operator,
      (S.operators.filter(function (o) { return o.id === v.operator; })[0] || {}).name);
  }
  function readyTools(v) {
    return pick(toolsOf(v.item).filter(function (t) { return t.status === "ready" && !t.dead; }).map(function (t) {
      return [t.no, t.no + (t.size ? ", " + t.measure + " " + t.size + " mm" : "") + ", " + count(t.regrinds, "regrind", "regrinds")];
    }), v.unit);
  }
  var ON = { id: "on", label: "Happened on", type: "date" };
  var NOTE = { id: "note", label: "Note", hint: "optional" };

  /* Each kind: title(v), hint(v), fields(v), and build(v) from field values to entry. v starts as the preset. */
  var FORMS = {
    "item": {
      title: function (v) { return v.item ? "Edit " + v.code : "Add a tool type"; },
      hint: function (v) { return v.item && !v.corrects ? "The change counts from now on. If the entry was wrong from the start, correct it in the history instead." : ""; },
      fields: function (v) {
        var fixed = !!v.item && !v.corrects, numbered = function (x) { return x.numbered === "yes"; }, sized = function (x) { return numbered(x) && x.measure !== ""; };
        return [
          { id: "code", label: "Code", hint: "short, as on the bin" }, { id: "name", label: "Description", hint: "optional" },
          { id: "numbered", label: "How is it tracked?", type: "select", fixed: fixed, options: [["", "Choose"], ["no", "By quantity: inserts, small drills, taps"], ["yes", "One by one with a number: tools you regrind"]], value: v.numbered === undefined ? "" : v.numbered ? "yes" : "no" },
          { id: "edges", label: "Usable cutting edges on one piece", hint: "count the corners you can really index to, on both sides if both cut", type: "int", fixed: fixed, when: function (x) { return x.numbered === "no"; } },
          { id: "maxRegrinds", label: "How many times may one tool be reground?", hint: "ask the tool maker or your grinder", type: "int", when: numbered },
          { id: "measure", label: "What does a regrind take off?", type: "select", fixed: fixed, options: [["", "Do not keep a size"], ["diameter", "Diameter"], ["length", "Length"]], when: numbered },
          { id: "newSize", label: "Size when new, mm", type: "decimal", when: sized },
          { id: "minSize", label: "Do not use below, mm", type: "decimal", when: sized },
          { id: "min", label: "Minimum: reorder when this many or fewer are ready", hint: "blank means no alert, ever", type: "int" },
          { id: "orderTo", label: "Order back up to", type: "int" },
          { id: "dropped", label: "No longer stocked: stop the alerts", type: "check" }
        ];
      },
      build: function (x, v) {
        return { item: v.corrects ? v.item : v.item || 0, def: {
          code: x.code, name: x.name, numbered: x.numbered === "yes", edges: x.edges || 0, min: x.min, orderTo: x.orderTo,
          maxRegrinds: x.maxRegrinds || 0, measure: x.measure || "", newSize: x.newSize || null, minSize: x.minSize || null, dropped: x.dropped
        } };
      },
      check: function (x) { return !x.numbered ? "Choose how the tool is tracked." : x.numbered === "yes" && x.maxRegrinds === undefined ? "Say how many times it may be reground, 0 if never." : ""; }
    },
    "operator": {
      title: function (v) { return v.name ? "Edit " + v.name : "Add a person"; },
      fields: function (v) {
        return [{ id: "name", label: "Name", hint: "add an initial or badge number if two people share it" }].concat(v.name ? [{ id: "left", label: "Has left: nothing more can be issued", type: "check" }] : []);
      },
      build: function (x, v) { return { operator: v.operator || 0, person: { name: x.name, left: !!x.left } }; }
    },
    "receive": {
      title: function (v) { return "Receive " + stockOf(v.item).def.code; },
      hint: function () { return "Also use this for tools already on the shelf on day one."; },
      fields: function (v) {
        var d = stockOf(v.item).def, used = function (x) { return x.prior > 0; };
        return [
          { id: "qty", label: "How many pieces", hint: "pieces, not boxes", type: "int" },
          { id: "price", label: "Price of ONE piece, " + S.currency, hint: "a box of 10 at 4,200 is 420.00 each. Leave out GST or VAT you claim back, and do it the same way every time", type: "decimal" },
          { id: "fromOrder", label: "These are from the order", type: "check", when: function () { return stockOf(v.item).onOrder > 0 || v.fromOrder; } }
        ].concat(d.numbered ? [
          { id: "prior", label: "Regrinds already done before this log", hint: "0 for new tools. Receive tools with different histories one by one", type: "int", value: v.prior || 0 },
          { id: "size", label: "Measured " + (d.measure || "size") + " now, mm", type: "decimal", when: function (x) { return used(x) && !!d.measure; } }
        ] : [], [ON, NOTE]);
      },
      build: function (x, v) { return { item: v.item, qty: x.qty || 0, price: x.price || null, fromOrder: !!x.fromOrder, prior: x.prior || 0, size: x.size || null }; }
    },
    "order": {
      title: function (v) { return "Ordered " + stockOf(v.item).def.code; },
      hint: function () { return "Write down what you ordered, so the alert does not make you order twice. Nothing is sent to anyone."; },
      fields: function () { return [{ id: "qty", label: "How many pieces", type: "int" }, ON, { id: "note", label: "Supplier or order number", hint: "optional" }]; },
      build: function (x, v) { return { item: v.item, qty: x.qty || 0 }; }
    },
    "close-order": {
      title: function (v) { return "Not coming: " + stockOf(v.item).def.code; },
      hint: function (v) { return count(stockOf(v.item).onOrder, "piece is", "pieces are") + " on order. Take off the ones the supplier will not send."; },
      fields: function () { return [{ id: "qty", label: "How many will not come", type: "int" }, ON, NOTE]; },
      build: function (x, v) { return { item: v.item, qty: x.qty || 0 }; }
    },
    "issue": {
      title: function (v) { return "Issue " + stockOf(v.item || toolItem(v.unit)).def.code; },
      fields: function (v) {
        v.item = v.item || toolItem(v.unit);
        var r = stockOf(v.item);
        return (r.def.numbered
          ? [{ id: "unit", label: "Which tool", type: "select", options: [["", "Choose the number on the shank"]].concat(readyTools(v)) }]
          : [{ id: "qty", label: "How many pieces", hint: r.ready + " unused and " + r.part + " part-used in the crib", type: "int" },
             { id: "partUsed", label: "From the part-used box", type: "check", when: function () { return r.part > 0 || v.partUsed; } }]
        ).concat([
          { id: "operator", label: "To", hint: S.operators.length ? "" : "add people under Who has what first", type: "select", options: [["", "Choose a person"]].concat(people(v)) },
          { id: "job", label: "Job or machine", hint: "optional" }, ON
        ]);
      },
      build: function (x, v) {
        var out = { operator: Number(x.operator), job: x.job };
        if (x.unit !== undefined) out.unit = x.unit; else { out.item = v.item; out.qty = x.qty || 0; out.partUsed = !!x.partUsed; }
        return out;
      },
      check: function (x) { return x.unit === "" ? "Choose which tool." : ""; }
    },
    "return": {
      title: function (v) { var i = standing(v.issue); return "Return " + (i.unit || stockOf(i.item).def.code); },
      hint: function (v) {
        var i = standing(v.issue), h = S.held.filter(function (r) { return r.issue === v.issue; })[0];
        return "Issue #" + v.issue + " of " + i.on + (h ? ", " + count(h.qty, "piece", "pieces") + " still with " + h.name : "") + ".";
      },
      fields: function (v) {
        var i = standing(v.issue);
        if (i.unit) return [{ id: "result", label: "How did it come back?", type: "select", options: [["", "Choose"], ["sharp", "Still sharp: back on the shelf"], ["dull", "Dull: needs a regrind"], ["broken", "Broken: scrap"], ["lost", "Not returned: lost"]] }, ON, NOTE];
        var edges = stockOf(i.item).def.edges, most = i.partUsed ? edges - 1 : edges;
        var worn = function (x) { return x.part > 0 || x.spent > 0; };
        return [
          { id: "spent", label: "Finished, for scrap", hint: "pieces, broken ones too", type: "int" },
          { id: "part", label: "Part-used, with edges left", type: "int", when: function () { return most > 1; } },
          { id: "unused", label: i.partUsed ? "Not used this time" : "Unused", type: "int" },
          { id: "lost", label: "Lost", type: "int" },
          { id: "edges", label: "Cutting edges really used, all pieces together", hint: "count them: one piece had up to " + most + " to use. Edges thrown away unused are money lost", type: "int", when: worn },
          ON, NOTE
        ];
      },
      build: function (x, v) {
        if (x.result !== undefined) return { issue: v.issue, result: x.result };
        return { issue: v.issue, back: { unused: x.unused || 0, part: x.part || 0, spent: x.spent || 0, lost: x.lost || 0, edges: x.edges === undefined ? null : x.edges } };
      }
    },
    "regrind-out": {
      title: function () { return "Send for regrind"; },
      hint: function () { return "Tools with no regrind left are not in the list."; },
      fields: function (v) {
        var list = S.tools.filter(function (t) { return t.status === "dull" && !t.dead; }).map(function (t) { return [t.no, t.no + ", " + t.regrinds + " of " + t.max + " regrinds" + (t.size ? ", " + t.size + " mm" : "")]; });
        (v.units || []).forEach(function (no) { pick(list, no); });
        return [{ id: "units", label: "Tools", type: "many", options: list }, { id: "vendor", label: "Grinder", hint: "firm, or your own tool room" }, ON, NOTE];
      },
      build: function (x) { return { units: x.units, vendor: x.vendor }; }
    },
    "regrind-in": {
      title: function (v) { return v.unit + " back from the grinder"; },
      fields: function (v) {
        var t = S.tools.filter(function (u) { return u.no === v.unit; })[0];
        return [
          { id: "result", label: "Result", type: "select", options: [["", "Choose"], ["reground", "Reground, sharp"], ["rejected", "Cannot be reground: scrap"]] },
          { id: "size", label: "Measured " + (t.measure || "size") + " now, mm", hint: v.corrects ? "" : "it was " + t.size + " mm. Limit " + t.minSize + " mm", type: "decimal", when: function (x) { return x.result === "reground" && !!t.measure; } },
          { id: "cost", label: "Cost for this one tool, " + S.currency, hint: "with its share of transport. In your own tool room, put the labour and wheel cost", type: "decimal" },
          ON, NOTE
        ];
      },
      build: function (x, v) { return { unit: v.unit, result: x.result, size: x.size || null, cost: x.cost || null }; }
    },
    "write-off": {
      title: function (v) { return "Write off " + (v.unit || stockOf(v.item).def.code); },
      hint: function () { return "For a tool that is not with an operator. If someone has it, use Return."; },
      fields: function (v) {
        return (v.unit ? [] : [{ id: "qty", label: "How many pieces", type: "int" }, { id: "partUsed", label: "From the part-used box", type: "check", when: function () { return stockOf(v.item).part > 0 || v.partUsed; } }])
          .concat([{ id: "result", label: "What happened?", type: "select", options: [["", "Choose"], ["scrapped", "Scrapped"], ["lost", "Lost: not where it should be"]] }, { id: "note", label: "Why" }, ON]);
      },
      build: function (x, v) { return v.unit ? { unit: v.unit, result: x.result } : { item: v.item, qty: x.qty || 0, partUsed: !!x.partUsed, result: x.result }; }
    },
    "found": {
      title: function (v) { return "Found " + v.unit; },
      fields: function () { return [{ id: "result", label: "Condition", type: "select", options: [["", "Choose"], ["sharp", "Sharp"], ["dull", "Dull"]] }, ON, NOTE]; },
      build: function (x, v) { return { unit: v.unit, result: x.result }; }
    },
    "count": {
      title: function (v) { return "Count " + stockOf(v.item).def.code; },
      hint: function () { return "Count the bin first, then type. Missing pieces are written down as lost, at what was paid for them."; },
      fields: function (v) {
        return [{ id: "counted", label: "Unused pieces in the crib now", type: "int" }]
          .concat(stockOf(v.item).def.edges > 1 ? [{ id: "countedPart", label: "Part-used pieces in the crib now", type: "int" }] : [], [ON, NOTE]);
      },
      build: function (x, v) { return { item: v.item, counted: x.counted, countedPart: x.countedPart === undefined ? null : x.countedPart }; }
    },
    "currency": {
      title: function () { return "Currency"; },
      fields: function () { return [{ id: "currency", label: "All amounts are in", type: "select", options: [["INR", "₹ Indian rupee"], ["PHP", "₱ Philippine peso"]] }]; },
      build: function (x) { return { currency: x.currency }; }
    },
    "void": {
      title: function (v) { return "Cancel entry #" + v.corrects; },
      hint: function (v) { return v.text + ". The line stays in the history but no longer counts."; },
      fields: function () { return []; },
      build: function () { return { void: true }; }
    }
  };
  function toolItem(no) { return (S.tools.filter(function (t) { return t.no === no; })[0] || {}).item; }

  var current = null; // the open form: {kind, preset, fields}

  function openEntry(kind, preset) {
    var form = FORMS[kind], v = Object.assign({}, preset), on = v.on || S.today, fields;
    fields = form.fields(v);
    if (v.corrects) fields = fields.concat([{ id: "reason", label: "Why is it being " + (kind === "void" ? "cancelled" : "corrected") + "?" }]);
    current = { kind: kind, preset: v, fields: fields };
    byId("dialog-title").textContent = (v.corrects && kind !== "void" ? "Correct entry #" + v.corrects + ": " : "") + form.title(v);
    byId("dialog-hint").textContent = form.hint ? form.hint(v) : "";
    byId("form-error").hidden = true;
    var box = byId("fields"); box.replaceChildren();
    fields.forEach(function (f) {
      var value = f.value !== undefined ? f.value : f.id === "on" ? on : v[f.id];
      box.appendChild(drawField(f, value));
    });
    refresh();
    byId("dialog").showModal();
  }

  function drawField(f, value) {
    var wrap, input, label;
    if (f.type === "many") {
      wrap = el("fieldset", "field"); wrap.appendChild(el("legend", "", f.label));
      f.options.forEach(function (o) {
        label = el("label"); input = el("input"); input.type = "checkbox"; input.value = o[0]; input.name = "f-" + f.id;
        input.checked = (value || []).indexOf(o[0]) >= 0;
        label.appendChild(input); label.appendChild(document.createTextNode(" " + o[1])); wrap.appendChild(label);
      });
      wrap.id = "w-" + f.id;
      return wrap;
    }
    wrap = el("div", "field" + (f.type === "check" ? " check" : "")); wrap.id = "w-" + f.id;
    label = el("label"); label.htmlFor = "f-" + f.id;
    if (f.type === "select") {
      input = el("select");
      f.options.forEach(function (o) { var opt = el("option", "", o[1]); opt.value = o[0]; input.appendChild(opt); });
      input.value = value === undefined || value === null ? f.options[0][0] : String(value);
    } else {
      input = el("input");
      input.type = f.type === "check" ? "checkbox" : f.type === "date" ? "date" : f.type === "int" ? "number" : "text";
      if (f.type === "int") { input.min = "0"; input.step = "1"; }
      if (f.type === "decimal") input.inputMode = "decimal";
      if (f.type === "date") input.max = S.today;
      if (f.type === "check") input.checked = !!value; else input.value = value === undefined || value === null ? "" : value;
    }
    input.id = "f-" + f.id;
    input.disabled = !!f.fixed;
    if (f.type === "check") label.appendChild(input);
    label.appendChild(document.createTextNode(f.label));
    if (f.hint) label.appendChild(el("span", "hint", f.hint));
    wrap.appendChild(label);
    if (f.type !== "check") wrap.appendChild(input);
    return wrap;
  }

  // Values of the fields on show. A number box holding something that is not a
  // whole number is an error, never a blank.
  function read(strict) {
    var x = {};
    current.fields.forEach(function (f) {
      if (byId("w-" + f.id).hidden) return;
      if (f.type === "many") { x[f.id] = Array.prototype.map.call(document.querySelectorAll("[name=f-" + f.id + "]:checked"), function (c) { return c.value; }); return; }
      var n = byId("f-" + f.id);
      if (f.type === "check") x[f.id] = n.checked;
      else if (f.type === "int") {
        if (strict && (n.validity.badInput || (n.value !== "" && !/^\d{1,7}$/.test(n.value)))) throw new Error(f.label + ": type a whole number.");
        x[f.id] = n.value === "" ? (strict && (f.id === "min" || f.id === "orderTo" || f.id === "counted") ? null : undefined) : Number(n.value);
      } else x[f.id] = n.value.trim();
    });
    return x;
  }
  function refresh() {
    // Twice, because hiding one field can hide the next.
    for (var pass = 0; pass < 2; pass++) {
      var x = read(false);
      current.fields.forEach(function (f) { if (f.when) byId("w-" + f.id).hidden = !f.when(x); });
    }
  }

  byId("form").addEventListener("input", refresh);
  byId("cancel").addEventListener("click", function () { byId("dialog").close(); });
  byId("form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var form = FORMS[current.kind], v = current.preset, x, entry, problem;
    try { x = read(true); } catch (err) { problem = err.message; }
    problem = problem || (form.check ? form.check(x) : "");
    if (problem) { formError(problem); return; }
    entry = Object.assign({ kind: current.kind === "void" ? "" : current.kind, on: x.on || S.today }, form.build(x, v));
    if (x.note) entry.note = x.note;
    if (v.corrects) { entry.corrects = v.corrects; entry.reason = x.reason; }
    byId("save").disabled = true;
    api("api/entry", entry).then(function (out) {
      byId("dialog").close();
      flash(out.say, "ok");
      window.scrollTo(0, 0);
      return load().catch(function (err) { flash(out.say + " It is saved, but the page could not refresh: " + err.message, "bad"); });
    }).catch(function (err) { formError(err.message); }).then(function () { byId("save").disabled = false; });
  });
  function formError(msg) { byId("form-error").textContent = msg.charAt(0).toUpperCase() + msg.slice(1); byId("form-error").hidden = false; byId("form-error").scrollIntoView({ block: "nearest" }); }

  /* ---------- wiring ---------- */

  byId("add-item").addEventListener("click", function () { openEntry("item", {}); });
  byId("add-person").addEventListener("click", function () { openEntry("operator", {}); });
  byId("send-regrind").addEventListener("click", function () { openEntry("regrind-out", {}); });
  byId("tool-filter").addEventListener("input", drawTools);
  byId("history-filter").addEventListener("input", drawHistory);
  document.querySelectorAll("[data-print]").forEach(function (b) { b.addEventListener("click", function () { window.print(); }); });
  document.querySelectorAll("[data-currency]").forEach(function (b) {
    b.addEventListener("click", function () {
      api("api/entry", { kind: "currency", currency: b.getAttribute("data-currency") }).then(function (out) { flash(out.say, "ok"); return load(); }).catch(fail);
    });
  });
  var tabs = document.querySelectorAll("[data-tab]");
  tabs.forEach(function (t) {
    t.addEventListener("click", function () {
      tabs.forEach(function (o) {
        o.setAttribute("aria-pressed", String(o === t));
        byId("panel-" + o.getAttribute("data-tab")).hidden = o !== t;
      });
      flash("");
    });
  });

  // A page left open overnight, or changed from another window, catches up.
  window.addEventListener("focus", function () { if (S && !byId("dialog").open) load().catch(fail); });

  // So does a page nobody clicked away from: the first entry of a day must not
  // offer yesterday's date.
  var day = new Date().toDateString();
  window.setInterval(function () {
    if (!S || byId("dialog").open || day === new Date().toDateString()) return;
    load().then(function () { day = new Date().toDateString(); }).catch(fail);
  }, 30000);

  load().catch(fail);
})();
