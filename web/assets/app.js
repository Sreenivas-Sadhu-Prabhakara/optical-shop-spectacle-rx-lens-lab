/* Optical shop: spectacle Rx and lens-lab orders, the local interface.
 *
 * Every rule lives in the Go package behind /api: parsing a power, checking an
 * order, replaying a job's log, a warranty date. This file sends what was typed
 * and draws the answers. The only arithmetic here is turning stored hundredths
 * back into "-2.25" to pre-fill a correction form, and the server reads that
 * back again before anything is saved.
 *
 * Everything is built with createElement and textContent, never innerHTML: a
 * name or a note is whatever was typed and goes into the page as text. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }
  function show(node, on) { node.hidden = !on; }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
    if (message) box.scrollIntoView({ block: "nearest" });
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (!response.ok) {
          var err = new Error((payload && payload.error) || ("the tool answered " + response.status));
          err.status = response.status;
          err.payload = payload;
          throw err;
        }
        return payload;
      }, function () { throw new Error("the tool answered " + response.status + " with something unreadable"); });
    });
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function option(value, text) {
    var o = el("option", null, text);
    o.value = value;
    return o;
  }
  function fillSelect(select, list, placeholder) {
    var keep = select.value;
    clear(select);
    if (placeholder) select.appendChild(option("", placeholder));
    list.forEach(function (o) { select.appendChild(option(o.value, o.label)); });
    if (keep && list.some(function (o) { return o.value === keep; })) select.value = keep;
  }
  function button(text, className, onClick) {
    var b = el("button", className || "btn ghost", text);
    b.type = "button";
    b.addEventListener("click", onClick);
    return b;
  }
  function problemList(problems, cls) {
    var ul = el("ul", "problems " + (cls || "bad"));
    problems.forEach(function (p) { ul.appendChild(el("li", null, p.message || p)); });
    return ul;
  }

  /* ---------- page state ---------- */

  var st = null;          // last /api/state
  var job = null;         // job on screen
  var customer = null;    // customer on screen (the /api/customer payload)
  var rxCorrecting = "";  // the Rx id a correction is for
  var rxChecked = null;   // the Rx input that was last checked clean
  var orderCtx = null;    // { customer, rx, remakeOf, original }
  var orderChecked = null;

  function loadState() {
    return api("GET", "/api/state").then(function (s) {
      st = s;
      byId("data-file").textContent = s.dataFile;
      byId("s-file").textContent = s.dataFile;
      byId("today").textContent = s.today;
      show(byId("setup-note"), !s.settings.shopName || !s.settings.country);
      byId("layout-note").textContent = s.layoutNote;
      var countryLabel = { IN: "read as India, +91", PH: "read as Philippines, +63" }[s.settings.country] || "set the country first";
      byId("cust-phone-hint").textContent = countryLabel;
      fillSelect(byId("o-eyes"), s.options.eyeSets);
      fillSelect(byId("o-design"), s.options.designs, "Choose the design");
      fillSelect(byId("o-index"), s.options.indices, "Choose the index");
      fillSelect(byId("o-tint"), s.options.tintTypes);
      var labs = byId("o-labs");
      clear(labs);
      s.labs.forEach(function (l) { labs.appendChild(option(l, l)); });
      var coats = byId("o-coatings");
      if (!coats.firstChild) {
        s.options.coatings.forEach(function (c) {
          var lab = el("label", "check");
          var box = el("input");
          box.type = "checkbox";
          box.value = c.value;
          box.name = "coating";
          lab.appendChild(box);
          lab.appendChild(document.createTextNode(" " + c.label));
          coats.appendChild(lab);
        });
      }
      renderCounts();
      return s;
    });
  }

  function renderCounts() {
    var box = byId("job-counts");
    clear(box);
    [["ready", "Ready"], ["fitted", "Fitted"], ["at-lab", "At the lab"], ["ordered", "Ordered"]].forEach(function (c) {
      var d = el("div", "c " + c[0]);
      d.appendChild(el("div", "n", st.counts[c[0]] || 0));
      d.appendChild(el("div", "l", c[1]));
      box.appendChild(d);
    });
  }

  /* ---------- tabs ---------- */

  function showTab(name) {
    document.querySelectorAll("[data-tab]").forEach(function (b) {
      b.setAttribute("aria-pressed", String(b.getAttribute("data-tab") === name));
    });
    ["jobs", "customers", "order", "settings"].forEach(function (p) { show(byId("panel-" + p), p === name); });
    if (name === "jobs") loadJobs();
    if (name === "customers") searchCustomers();
    if (name === "settings") fillSettings();
  }

  /* ---------- jobs ---------- */

  function chip(status, text) { return el("span", "chip s-" + status, text); }

  function jobCard(j, onOpen) {
    var li = el("li", "jobcard");
    var b = el("button", "cardbtn");
    b.type = "button";
    var top = el("span", "top");
    top.appendChild(el("strong", null, j.id));
    top.appendChild(el("span", null, j.customer));
    top.appendChild(chip(j.status, j.statusLabel));
    b.appendChild(top);
    b.appendChild(el("span", "sub2", j.design + " · " + j.lab + " · ordered " + j.orderedOn + (j.remakeOf ? " · remake of " + j.remakeOf : "")));
    if (j.status === "ready") b.appendChild(el("span", "sub2", j.messageSent ? "Customer marked as told" : "Customer not yet marked as told"));
    if (j.status === "collected") j.warranty.forEach(function (w) { if (w.state !== "none") b.appendChild(el("span", "sub2", w.text)); });
    j.warnings.forEach(function (w) { b.appendChild(el("span", "warn", w)); });
    b.addEventListener("click", onOpen);
    li.appendChild(b);
    return li;
  }

  function loadJobs() {
    var filter = byId("job-filter").value;
    return api("GET", "/api/jobs?status=" + encodeURIComponent(filter)).then(function (list) {
      var ul = byId("job-list");
      clear(ul);
      list.forEach(function (j) { ul.appendChild(jobCard(j, function () { openJob(j.id); })); });
      var total = 0;
      Object.keys(st.counts).forEach(function (k) { total += st.counts[k]; });
      show(byId("job-empty"), list.length === 0 && total === 0);
      show(byId("job-none-match"), list.length === 0 && total > 0);
    }).catch(fail);
  }

  function openJob(id) {
    return api("GET", "/api/job?id=" + encodeURIComponent(id)).then(renderJob).catch(fail);
  }

  function fact(dl, k, v) {
    dl.appendChild(el("dt", null, k));
    var dd = el("dd");
    if (v instanceof Node) dd.appendChild(v); else dd.textContent = v;
    dl.appendChild(dd);
  }

  function renderJob(v) {
    job = v;
    var j = v.job;
    show(byId("job-detail"), true);
    byId("job-title").textContent = "Job " + j.id + " for " + v.customer;
    var warn = byId("job-warnings");
    clear(warn);
    v.warnings.forEach(function (w) { warn.appendChild(el("p", "alert", w)); });

    var dl = byId("job-facts");
    clear(dl);
    var status = el("span");
    status.appendChild(chip(v.status, v.statusLabel));
    status.appendChild(document.createTextNode(" since " + v.statusOn));
    fact(dl, "Status", status);
    fact(dl, "Customer", v.customer + " · " + v.phone);
    fact(dl, "Prescription", j.rx.id + ", examined " + j.rx.examDate + " (a copy is kept with this job)");
    fact(dl, "Lens", v.design + ", index " + j.lens.index);
    fact(dl, "Lab", j.lab);
    fact(dl, "Ordered on", j.orderedOn);
    if (j.remakeOf) fact(dl, "Remake of", j.remakeOf + ": " + j.remakeReason);
    if (v.original) {
      fact(dl, "Original's warranty on the day this remake was opened", v.original.warranty.map(function (w) { return w.text; }).join(" · "));
    }
    if (v.remakes.length) fact(dl, "Remade as", v.remakes.join(", "));
    v.warranty.forEach(function (w) { fact(dl, w.what === "lens" ? "Lens warranty" : "Frame warranty", w.text); });

    // ready message
    var ready = v.status === "ready";
    show(byId("job-message"), ready && !!v.message);
    show(byId("msg-blocked"), ready && !!v.messageError);
    byId("msg-blocked").textContent = v.messageError || "";
    if (ready && v.message) {
      byId("msg-text").textContent = v.message;
      byId("msg-sms").href = v.smsLink;
      byId("msg-wa").href = v.whatsAppLink;
      var told = !!v.sentEvent;
      byId("msg-mark").textContent = told ? "Marked as told on " + v.sentEvent.on + " (" + labelOf(st.channels, v.sentEvent.channel) + ")" : "Mark as told";
      byId("msg-mark").disabled = told;
      byId("msg-channel").disabled = told;
    }

    // next step
    var closed = v.status === "collected" || v.status === "cancelled";
    show(byId("move-fields"), !closed);
    show(byId("move-save"), !closed);
    show(byId("job-closed"), closed);
    var rank = { ordered: 0, "at-lab": 1, fitted: 2, ready: 3, collected: 4 };
    var next = st.statuses.filter(function (s) {
      if (s.value === "cancelled") return true;
      if (s.value === "collected") return v.status === "ready";
      return rank[s.value] > rank[v.status];
    });
    fillSelect(byId("move-status"), next, "Choose the new status");
    byId("move-status").value = "";
    byId("move-on").value = "";
    byId("move-on").max = st.today;
    byId("move-note").value = "";
    byId("move-checked").checked = false;
    show(byId("move-check-wrap"), false);

    // history
    var tl = byId("job-timeline");
    clear(tl);
    var voidedBy = {};
    j.events.forEach(function (e) { if (e.kind === "void") voidedBy[e.voids] = e; });
    j.events.slice().sort(function (a, b) { return a.seq - b.seq; }).forEach(function (e) {
      var li = el("li", voidedBy[e.seq] ? "voided" : "");
      var what;
      if (e.kind === "status") what = (labelOf(st.statuses, e.status) || e.status) + (e.checked ? ", lenses checked against the order" : "");
      else if (e.kind === "message") what = "Customer marked as told by " + (labelOf(st.channels, e.channel) || e.channel) + " (marked by you; this tool sends nothing)";
      else what = "Took back entry " + e.voids;
      var line = el("span", "what");
      line.appendChild(el("span", "seq", "#" + e.seq));
      line.appendChild(document.createTextNode(" " + e.on + ": " + what));
      li.appendChild(line);
      if (e.note) li.appendChild(el("span", "sub2", "Note: " + e.note));
      li.appendChild(el("span", "sub2", "recorded " + new Date(e.at).toLocaleString()));
      if (voidedBy[e.seq]) li.appendChild(el("span", "sub2 warnt", "Taken back by entry " + voidedBy[e.seq].seq + ": " + voidedBy[e.seq].note));
      tl.appendChild(li);
    });

    drawOrder(byId("job-order"), v.order);
    byId("job-order").setAttribute("data-text", v.order.join("\n"));
    byId("job-detail").scrollIntoView({ block: "start" });
  }

  // The order is drawn line by line, each "LABEL value" pair kept whole, so a
  // narrow screen wraps between pairs and never between AXIS and its number.
  function drawOrder(box, lines) {
    clear(box);
    lines.forEach(function (line) {
      var row = el("span", "oline");
      if (!line) row.appendChild(document.createTextNode("\u00a0"));
      line.split("  ").forEach(function (part, i) {
        if (i) row.appendChild(document.createTextNode("  ")); // real spaces, so text selected by hand still reads right
        row.appendChild(el("span", "pair", part));
      });
      box.appendChild(row);
    });
  }

  function labelOf(list, value) {
    for (var i = 0; i < list.length; i++) if (list[i].value === value) return list[i].label;
    return "";
  }

  function postEvent(body, done) {
    body.jobId = job.job.id;
    return api("POST", "/api/job/event", body).then(function (v) {
      flash(done, "ok");
      renderJob(v);
      return loadState().then(loadJobs);
    }).catch(fail);
  }

  function wireJob() {
    byId("job-filter").addEventListener("change", loadJobs);
    byId("move-status").addEventListener("change", function () {
      show(byId("move-check-wrap"), byId("move-status").value === "ready");
    });
    byId("move-save").addEventListener("click", function () {
      var status = byId("move-status").value;
      if (!status) { flash("Choose the new status first.", "bad"); return; }
      postEvent({ kind: "status", status: status, on: byId("move-on").value, note: byId("move-note").value, checked: byId("move-checked").checked },
        "Recorded: " + labelOf(st.statuses, status) + ".");
    });
    byId("move-undo").addEventListener("click", function () {
      if (!job.lastStep) { flash("There is no step after the order to take back. To stop the job, cancel it with a reason.", "bad"); return; }
      var note = byId("move-note").value.trim();
      if (!note) { flash("Write in the Note box why the latest step is being taken back, then press the button again.", "bad"); byId("move-note").focus(); return; }
      postEvent({ kind: "void", voids: job.lastStep, note: note }, "Entry " + job.lastStep + " taken back. It stays in the history, struck through.");
    });
    byId("msg-mark").addEventListener("click", function () {
      var ch = byId("msg-channel").value;
      if (!ch) { flash("Choose how you told the customer.", "bad"); return; }
      postEvent({ kind: "message", channel: ch }, "Marked as told. This records what you did; the tool sent nothing.");
    });
    byId("job-remake").addEventListener("click", startRemake);
    byId("order-print").addEventListener("click", function () {
      document.body.classList.add("print-order");
      window.print();
    });
    window.addEventListener("afterprint", function () { document.body.classList.remove("print-order"); });
    byId("order-copy").addEventListener("click", function () {
      var text = byId("job-order").getAttribute("data-text");
      if (!navigator.clipboard) { flash("This browser will not copy from here: select the order text and copy it by hand.", "bad"); return; }
      navigator.clipboard.writeText(text).then(function () { flash("Lab order copied. Paste it into your message to the lab.", "ok"); },
        function () { flash("Copying was refused: select the order text and copy it by hand.", "bad"); });
    });
  }

  function startRemake() {
    var v = job;
    api("GET", "/api/customer?id=" + encodeURIComponent(v.job.customerId)).then(function (c) {
      var current = c.prescriptions.filter(function (r) { return !r.supersededBy; })[0];
      if (!current) { flash("This customer has no current prescription to order on.", "bad"); return; }
      setOrder({ customer: c.customer, rx: current, remakeOf: v.job.id, original: v, from: v.job });
      showTab("order");
    }).catch(fail);
  }

  /* ---------- customers ---------- */

  var searchTimer = null;
  function searchCustomers() {
    var q = byId("cust-q").value;
    return api("GET", "/api/customers?q=" + encodeURIComponent(q)).then(function (list) {
      var ul = byId("cust-list");
      clear(ul);
      list.slice(0, 50).forEach(function (c) {
        var li = el("li");
        var b = el("button", "cardbtn");
        b.type = "button";
        var top = el("span", "top");
        top.appendChild(el("strong", null, c.name));
        top.appendChild(el("span", "mono", c.phoneDisplay));
        b.appendChild(top);
        b.appendChild(el("span", "sub2", c.id + " · " + c.rxs + " prescription" + (c.rxs === 1 ? "" : "s") + " · " + c.jobs + " job" + (c.jobs === 1 ? "" : "s")));
        b.addEventListener("click", function () { openCustomer(c.id); });
        li.appendChild(b);
        ul.appendChild(li);
      });
      show(byId("cust-empty"), list.length === 0);
    }).catch(fail);
  }

  var custEditing = "";
  function openCustomerForm(c) {
    custEditing = c ? c.id : "";
    byId("cust-form-title").textContent = c ? "Correct " + c.name + "'s details" : "New customer";
    byId("cust-name").value = c ? c.name : "";
    byId("cust-phone").value = c ? c.phoneDisplay : "";
    clear(byId("cust-lookalikes"));
    show(byId("cust-anyway"), false);
    show(byId("cust-form"), true);
    byId("cust-name").focus();
  }

  function saveCustomer(confirmDifferent) {
    var body = { id: custEditing, name: byId("cust-name").value, phone: byId("cust-phone").value, confirmDifferent: confirmDifferent };
    api(custEditing ? "PUT" : "POST", "/api/customers", body).then(function (r) {
      show(byId("cust-form"), false);
      flash("Saved " + r.customer.name + ", mobile " + r.phoneDisplay + ". Check the number is right: the ready message goes to it.", "ok");
      byId("cust-q").value = "";
      return loadState().then(searchCustomers).then(function () { return openCustomer(r.customer.id); });
    }).catch(function (err) {
      if (err.status === 409 && err.payload && err.payload.lookAlikes) {
        var box = byId("cust-lookalikes");
        clear(box);
        box.appendChild(el("p", "alert", "This may be someone you already have. Open their record instead, or save anyway if it is a different person."));
        var ul = el("ul", "cards");
        err.payload.lookAlikes.forEach(function (m) {
          var li = el("li");
          li.appendChild(button("Open " + m.customer.id + " " + m.customer.name + " (+" + m.customer.phone + "): " + m.why, "cardbtn", function () {
            show(byId("cust-form"), false);
            openCustomer(m.customer.id);
          }));
          ul.appendChild(li);
        });
        box.appendChild(ul);
        show(byId("cust-anyway"), true);
        flash("", "");
        return;
      }
      fail(err);
    });
  }

  function openCustomer(id) {
    return api("GET", "/api/customer?id=" + encodeURIComponent(id)).then(renderCustomer).catch(fail);
  }

  function renderCustomer(c) {
    customer = c;
    var cu = c.customer;
    show(byId("cust-detail"), true);
    show(byId("rx-form"), false);
    byId("cust-title").textContent = cu.name + " (" + cu.id + ")";
    byId("cust-contact").textContent = "Mobile " + cu.phoneDisplay + " · on file since " + cu.createdAt.slice(0, 10);
    var alike = byId("cust-alike");
    clear(alike);
    if (c.lookAlikes.length) {
      alike.appendChild(el("p", "alert", "May be the same person as another record. Check before you order, so their prescriptions are not split:"));
      var ul = el("ul", "cards");
      c.lookAlikes.forEach(function (m) {
        var li = el("li");
        li.appendChild(button(m.customer.id + " " + m.customer.name + " (+" + m.customer.phone + "): " + m.why, "cardbtn", function () { openCustomer(m.customer.id); }));
        ul.appendChild(li);
      });
      alike.appendChild(ul);
    }

    var rl = byId("rx-list");
    clear(rl);
    c.prescriptions.forEach(function (rx) {
      var li = el("li", "rxcard" + (rx.supersededBy ? " old" : ""));
      var top = el("div", "top");
      top.appendChild(el("strong", null, rx.id));
      top.appendChild(el("span", null, "examined " + rx.examDate + (rx.prescriber ? " by " + rx.prescriber : "")));
      li.appendChild(top);
      if (rx.supersededBy) li.appendChild(el("p", "alert", "Corrected by " + rx.supersededBy + ". Do not order on this one."));
      if (rx.supersedes) li.appendChild(el("p", "sub2", "Corrects " + rx.supersedes + ": " + rx.reason));
      var rb = el("ul", "readback");
      rx.readBack.forEach(function (line) { rb.appendChild(el("li", null, line)); });
      li.appendChild(rb);
      if (rx.notes) li.appendChild(el("p", "sub2", "Notes: " + rx.notes));
      li.appendChild(el("p", "sub2", "Recorded " + new Date(rx.recordedAt).toLocaleString() + (rx.jobs.length ? " · jobs: " + rx.jobs.join(", ") : "")));
      var row = el("div", "btnrow");
      if (!rx.supersededBy) {
        row.appendChild(button("Order on this Rx", "btn primary", function () {
          setOrder({ customer: cu, rx: rx });
          showTab("order");
        }));
        row.appendChild(button("Correct this Rx", "btn ghost", function () { openRxForm(rx); }));
      }
      li.appendChild(row);
      rl.appendChild(li);
    });
    show(byId("rx-empty"), c.prescriptions.length === 0);

    var jl = byId("cust-jobs");
    clear(jl);
    c.jobs.forEach(function (j) {
      jl.appendChild(jobCard(j, function () { showTab("jobs"); openJob(j.id); }));
    });
    show(byId("cust-jobs-empty"), c.jobs.length === 0);
  }

  /* ---------- prescription form ---------- */

  function pw(p, zero) {
    if (!p) return zero;
    var a = Math.abs(p);
    return (p < 0 ? "-" : "+") + Math.floor(a / 100) + "." + ("0" + (a % 100)).slice(-2);
  }
  function mm(t) { return t ? (t % 10 ? Math.floor(t / 10) + "." + (t % 10) : String(t / 10)) : ""; }

  var eyeKeys = ["sph", "cyl", "axis", "add", "prismH", "baseH", "prismV", "baseV"];

  function openRxForm(rx) {
    rxCorrecting = rx ? rx.id : "";
    byId("rx-form-title").textContent = rx ? "Correct " + rx.id + " (the old one is kept, marked corrected)" : "New prescription";
    show(byId("rx-reason-wrap"), !!rx);
    byId("rx-reason").value = "";
    byId("rx-exam").value = rx ? rx.examDate : "";
    byId("rx-exam").max = st.today;
    byId("rx-prescriber").value = rx ? rx.prescriber : "";
    ["right", "left"].forEach(function (side) {
      var e = rx ? rx[side] : {};
      byId("rx-" + side + "-sph").value = rx ? pw(e.sph, "plano") : "";
      byId("rx-" + side + "-cyl").value = rx ? pw(e.cyl, "") : "";
      byId("rx-" + side + "-axis").value = rx && e.axis ? String(e.axis) : "";
      byId("rx-" + side + "-add").value = rx ? pw(e.add, "") : "";
      byId("rx-" + side + "-prismH").value = rx && e.prismH ? pw(e.prismH, "").slice(1) : "";
      byId("rx-" + side + "-prismV").value = rx && e.prismV ? pw(e.prismV, "").slice(1) : "";
      byId("rx-" + side + "-baseH").value = rx ? e.baseH || "" : "";
      byId("rx-" + side + "-baseV").value = rx ? e.baseV || "" : "";
    });
    byId("rx-pd").value = rx ? mm(rx.pd.binocular) : "";
    byId("rx-pdr").value = rx ? mm(rx.pd.right) : "";
    byId("rx-pdl").value = rx ? mm(rx.pd.left) : "";
    byId("rx-pdn").value = rx ? mm(rx.pd.near) : "";
    byId("rx-notes").value = rx ? rx.notes : "";
    rxStale();
    show(byId("rx-form"), true);
    byId("rx-form").scrollIntoView({ block: "start" });
  }

  function rxInput() {
    var eye = function (side) {
      var o = {};
      eyeKeys.forEach(function (k) { o[k] = byId("rx-" + side + "-" + k).value; });
      return o;
    };
    return {
      customerId: customer.customer.id, supersedes: rxCorrecting, reason: byId("rx-reason").value,
      rx: {
        examDate: byId("rx-exam").value, prescriber: byId("rx-prescriber").value,
        right: eye("right"), left: eye("left"),
        pdBinocular: byId("rx-pd").value, pdRight: byId("rx-pdr").value, pdLeft: byId("rx-pdl").value, pdNear: byId("rx-pdn").value,
        notes: byId("rx-notes").value
      }
    };
  }

  // Any change after a check makes the check stale: Save waits for a new one.
  function rxStale() {
    rxChecked = null;
    byId("rx-save").disabled = true;
    clear(byId("rx-check-out"));
  }

  function checkRx() {
    var body = rxInput();
    api("POST", "/api/rx/check", body).then(function (plan) {
      var out = byId("rx-check-out");
      clear(out);
      if (plan.problems.length) {
        out.appendChild(el("p", "alert", "Not saved yet. Fix these first:"));
        out.appendChild(problemList(plan.problems));
        return;
      }
      var box = el("div", "subcard readbox");
      box.appendChild(el("h4", null, "Read this back against the slip before saving"));
      var ul = el("ul", "readback");
      plan.readBack.forEach(function (l) { ul.appendChild(el("li", null, l)); });
      box.appendChild(ul);
      if (plan.warnings.length) {
        box.appendChild(el("p", "warnt", "Check these on the slip:"));
        box.appendChild(problemList(plan.warnings, "warn"));
      }
      if (plan.affectedJobs.length) {
        box.appendChild(el("p", "alert", "Jobs already ordered on " + rxCorrecting + " keep the old figures and will be flagged: " + plan.affectedJobs.join(", ") + ". Check those lenses, and open a remake for any that are wrong."));
      }
      out.appendChild(box);
      rxChecked = JSON.stringify(body);
      byId("rx-save").disabled = false;
    }).catch(fail);
  }

  function saveRx() {
    var body = rxInput();
    if (JSON.stringify(body) !== rxChecked) { rxStale(); flash("The form changed after the check: check it again.", "bad"); return; }
    api("POST", "/api/rx", body).then(function (plan) {
      flash("Saved " + plan.rx.id + ".", "ok");
      return openCustomer(customer.customer.id);
    }).catch(function (err) {
      if (err.payload && err.payload.problems) {
        clear(byId("rx-check-out"));
        byId("rx-check-out").appendChild(problemList(err.payload.problems));
      }
      fail(err);
    });
  }

  function wireCustomers() {
    byId("cust-q").addEventListener("input", function () {
      clearTimeout(searchTimer);
      searchTimer = setTimeout(searchCustomers, 200);
    });
    byId("cust-new-btn").addEventListener("click", function () { openCustomerForm(null); });
    byId("cust-form").addEventListener("submit", function (e) { e.preventDefault(); saveCustomer(false); });
    byId("cust-anyway").addEventListener("click", function () { saveCustomer(true); });
    byId("cust-cancel").addEventListener("click", function () { show(byId("cust-form"), false); });
    ["cust-name", "cust-phone"].forEach(function (id) {
      byId(id).addEventListener("input", function () { show(byId("cust-anyway"), false); clear(byId("cust-lookalikes")); });
    });
    byId("cust-edit").addEventListener("click", function () { openCustomerForm(customer.customer); });
    byId("rx-new-btn").addEventListener("click", function () { openRxForm(null); });
    byId("rx-form").addEventListener("submit", function (e) { e.preventDefault(); checkRx(); });
    byId("rx-form").addEventListener("input", rxStale);
    byId("rx-form").addEventListener("change", function (e) { if (e.target.tagName === "SELECT") rxStale(); });
    byId("rx-save").addEventListener("click", saveRx);
    byId("rx-cancel").addEventListener("click", function () { show(byId("rx-form"), false); });
  }

  /* ---------- order form ---------- */

  function setOrder(ctx) {
    orderCtx = ctx;
    show(byId("order-none"), false);
    show(byId("order-form"), true);
    byId("order-for").textContent = "Order for " + ctx.customer.name + " on " + ctx.rx.id + ", examined " + ctx.rx.examDate;
    var ul = byId("order-rx");
    clear(ul);
    ctx.rx.readBack.forEach(function (l) { ul.appendChild(el("li", null, l)); });
    var f = ctx.from;
    byId("o-eyes").value = f ? f.lens.eyes : "both";
    byId("o-design").value = f ? f.lens.design : "";
    byId("o-index").value = f ? f.lens.index : "";
    byId("o-material").value = f ? f.lens.material : "";
    document.querySelectorAll("#o-coatings input").forEach(function (b) { b.checked = !!(f && f.lens.coatings && f.lens.coatings.indexOf(b.value) >= 0); });
    byId("o-tint").value = f ? f.lens.tintType : "none";
    byId("o-tint-colour").value = f ? f.lens.tintColour : "";
    byId("o-tint-pct").value = f && f.lens.tintPercent ? String(f.lens.tintPercent) : "";
    byId("o-fhr").value = f ? mm(f.lens.fitHeightR) : "";
    byId("o-fhl").value = f ? mm(f.lens.fitHeightL) : "";
    byId("o-frame").value = f ? f.frame.description : "";
    byId("o-frame-colour").value = f ? f.frame.colour : "";
    byId("o-frame-size").value = f ? f.frame.size : "";
    byId("o-frame-own").checked = !!(f && f.frame.own);
    byId("o-lab").value = f ? f.lab : "";
    byId("o-wl").value = f ? String(f.lensWarrantyMonths || "") : "";
    byId("o-wf").value = f ? String(f.frameWarrantyMonths || "") : "";
    byId("o-notes").value = "";
    byId("o-remake-reason").value = "";
    show(byId("o-remake-wrap"), !!ctx.remakeOf);
    var rn = byId("order-remake");
    show(rn, !!ctx.remakeOf);
    if (ctx.remakeOf) {
      var texts = ctx.original.warranty.map(function (w) { return w.text; }).join(" · ");
      rn.textContent = "Remake of " + ctx.remakeOf + ", filled in from it. This order uses the customer's current prescription " + ctx.rx.id +
        (ctx.rx.id !== ctx.from.rx.id ? " (the original was made on " + ctx.from.rx.id + ")" : "") + ". The original's warranty today: " + texts + ". Whether the remake is free is your own terms; this only shows the dates.";
    }
    orderStale();
  }

  function orderInput() {
    var coats = [];
    document.querySelectorAll("#o-coatings input:checked").forEach(function (b) { coats.push(b.value); });
    return {
      customerId: orderCtx.customer.id, rxId: orderCtx.rx.id,
      eyes: byId("o-eyes").value, design: byId("o-design").value, index: byId("o-index").value, material: byId("o-material").value,
      coatings: coats, tintType: byId("o-tint").value, tintColour: byId("o-tint-colour").value, tintPercent: byId("o-tint-pct").value,
      fitHeightR: byId("o-fhr").value, fitHeightL: byId("o-fhl").value,
      frameDescription: byId("o-frame").value, frameColour: byId("o-frame-colour").value, frameSize: byId("o-frame-size").value, frameOwn: byId("o-frame-own").checked,
      lab: byId("o-lab").value, lensWarrantyMonths: byId("o-wl").value, frameWarrantyMonths: byId("o-wf").value,
      remakeOf: orderCtx.remakeOf || "", remakeReason: byId("o-remake-reason").value, notes: byId("o-notes").value
    };
  }

  function orderStale() {
    orderChecked = null;
    byId("order-save").disabled = true;
    clear(byId("order-check-out"));
  }

  function checkOrder() {
    var body = orderInput();
    api("POST", "/api/jobs/check", body).then(function (r) {
      var out = byId("order-check-out");
      clear(out);
      if (r.problems.length) {
        out.appendChild(el("p", "alert", "The lab could not make this as asked. Fix these first:"));
        out.appendChild(problemList(r.problems));
        return;
      }
      out.appendChild(el("h4", null, "The order the lab will get"));
      var pre = el("div", "order");
      drawOrder(pre, r.order);
      pre.tabIndex = 0;
      out.appendChild(pre);
      orderChecked = JSON.stringify(body);
      byId("order-save").disabled = false;
    }).catch(fail);
  }

  function saveOrder() {
    var body = orderInput();
    if (JSON.stringify(body) !== orderChecked) { orderStale(); flash("The order changed after the check: check it again.", "bad"); return; }
    api("POST", "/api/jobs", body).then(function (v) {
      show(byId("order-form"), false);
      show(byId("order-none"), true);
      orderCtx = null;
      return loadState().then(function () {
        showTab("jobs");
        renderJob(v);
        flash("Saved job " + v.job.id + ". Print or copy the lab order below.", "ok");
      });
    }).catch(function (err) {
      if (err.payload && err.payload.problems) {
        clear(byId("order-check-out"));
        byId("order-check-out").appendChild(problemList(err.payload.problems));
      }
      fail(err);
    });
  }

  function wireOrder() {
    byId("order-form").addEventListener("submit", function (e) { e.preventDefault(); checkOrder(); });
    byId("order-form").addEventListener("input", orderStale);
    byId("order-form").addEventListener("change", orderStale);
    byId("order-save").addEventListener("click", saveOrder);
  }

  /* ---------- settings ---------- */

  function fillSettings() {
    byId("s-name").value = st.settings.shopName || "";
    byId("s-phone").value = st.settings.shopPhone || "";
    byId("s-country").value = st.settings.country || "";
  }

  function wireSettings() {
    byId("settings-form").addEventListener("submit", function (e) {
      e.preventDefault();
      api("PUT", "/api/settings", { shopName: byId("s-name").value, shopPhone: byId("s-phone").value, country: byId("s-country").value })
        .then(function () { flash("Shop details saved.", "ok"); return loadState(); }).catch(fail);
    });
  }

  /* ---------- start ---------- */

  document.querySelectorAll("[data-tab]").forEach(function (b) {
    b.addEventListener("click", function () { flash("", ""); showTab(b.getAttribute("data-tab")); });
  });
  wireJob();
  wireCustomers();
  wireOrder();
  wireSettings();
  loadState().then(function () { showTab("jobs"); }).catch(fail);
})();
