// Label printer page: search, preview and printing (bridge, WebUSB, browser print). Needs engine.js.
(function () {
  "use strict";
  const $ = (id) => document.getElementById(id);
  // Translated strings come from the page (#lpMessages, a non-executable JSON block).
  const T = JSON.parse(document.getElementById("lpMessages").textContent);
  const M = T.page;
  Object.assign(LabelEngine.messages, T.engine);
  const store = {
    get: (k, d) => { try { return localStorage.getItem("lp." + k) ?? d; } catch (_) { return d; } },
    set: (k, v) => { try { localStorage.setItem("lp." + k, v); } catch (_) {} }
  };

  // ---- messages, shown next to what caused them ----
  // kind: "error" | "ok" | "info" | null (hide). Errors are announced assertively.
  // Confirmations are always green and errors always red: fixed colours, not the backoffice theme's
  // (the theme remaps Tailwind's palette). Confirmations disappear after 5 seconds.
  const MESSAGE_COLORS = { ok: "#22c55e", error: "#ef4444" };
  const OK_MESSAGE_MS = 5000;
  const sayTimers = {};
  function say(id, msg, kind) {
    const el = $(id);
    clearTimeout(sayTimers[id]);
    el.classList.remove("hidden", "text-rose-400", "text-emerald-400", "text-slate-400");
    el.style.color = "";
    if (!kind) { el.classList.add("hidden"); el.textContent = ""; return; }
    el.setAttribute("aria-live", kind === "error" ? "assertive" : "polite");
    if (MESSAGE_COLORS[kind]) el.style.color = MESSAGE_COLORS[kind];
    else el.classList.add("text-slate-400");
    el.textContent = msg;
    if (kind === "ok") sayTimers[id] = setTimeout(() => say(id, "", null), OK_MESSAGE_MS);
  }
  const status = (msg, isError) => say("lpStatus", msg, isError ? "error" : "ok");

  // ---- label model: only what the catalog says, never typed by hand ----
  let current = null; // label of the selected catalog item
  let codeType = store.get("lpCodeType", "barcode") === "qr" ? "qr" : "barcode";

  // Disables a ui.button while its action runs, swapping in a progress label.
  async function busy(btn, label, fn) {
    if (btn.disabled) return;
    const span = btn.querySelector("span"), prev = span ? span.textContent : "";
    btn.disabled = true; btn.setAttribute("aria-busy", "true");
    if (span) span.textContent = label;
    try { return await fn(); } finally {
      btn.disabled = !current; btn.removeAttribute("aria-busy");
      if (span) span.textContent = prev;
    }
  }

  // ---- settings persisted per browser ----
  ["lpCopies", "lpWidth", "lpHeight"].forEach((id) => {
    $(id).value = store.get(id, $(id).value);
    $(id).addEventListener("change", () => store.set(id, $(id).value));
    $(id).addEventListener("input", renderPreview);
  });

  // ---- barcode / QR switch ----
  function showCodeType() {
    document.querySelectorAll(".lp-code").forEach((b) => {
      const on = b.dataset.lpCode === codeType;
      b.classList.toggle("bg-emerald-500", on); b.classList.toggle("text-slate-950", on);
      b.classList.toggle("bg-slate-800", !on); b.classList.toggle("text-slate-200", !on);
      b.setAttribute("aria-pressed", String(on));
    });
  }
  document.querySelectorAll(".lp-code").forEach((b) => b.addEventListener("click", () => {
    codeType = b.dataset.lpCode; store.set("lpCodeType", codeType); showCodeType(); renderPreview();
  }));
  showCodeType();

  const readJob = () => ({
    widthMm: Number($("lpWidth").value), heightMm: Number($("lpHeight").value), copies: Number($("lpCopies").value),
    dpi: printerDpi(), codeType
  });
  function qrMatrix(text) {
    if (typeof qrcode !== "function") return null;
    const qr = qrcode(0, "M"); qr.addData(text); qr.make();
    const n = qr.getModuleCount();
    return Array.from({ length: n }, (_, r) => Array.from({ length: n }, (_, c) => qr.isDark(r, c)));
  }
  function svgFor(label, job) {
    return LabelEngine.labelSvg(label, job, job.codeType === "qr" ? qrMatrix(label.code) : null);
  }

  // ---- preview ----
  function renderPreview() {
    const job = readJob(), box = $("lpPreview");
    if (job.widthMm > 0 && job.heightMm > 0) $("lpPreviewBox").style.aspectRatio = job.widthMm + " / " + job.heightMm;
    if ($("lpPrint").getAttribute("aria-busy") !== "true") $("lpPrint").disabled = !current;
    if (!current) { box.innerHTML = ""; box.removeAttribute("aria-label"); $("lpPreviewMsg").textContent = M.pickItem; return; }
    try {
      LabelEngine.validate(current, { ...job, copies: 1 });
      box.innerHTML = svgFor(current, job);
      box.setAttribute("aria-label", [M.previewOf, current.name, current.variant, current.size,
        current.priceCents == null ? "" : LabelEngine.formatPrice(current.priceCents), current.code].filter(Boolean).join(", "));
      $("lpPreviewMsg").textContent = "";
    } catch (e) {
      box.innerHTML = ""; box.removeAttribute("aria-label");
      $("lpPreviewMsg").textContent = e.message;
    }
  }

  // ---- sellable items (catalog API, same-origin session, products:read) ----
  // /api/v1/products/sellable-items returns one entry per sellable unit: a size row (with its own
  // barcode/SKU) or a variant without sizes; a scanned barcode/SKU is an exact hit. Labels show the list price.
  let searchTimer = null, searchSeq = 0;
  const labelOf = (it) => ({
    name: it.display_name || it.name || "", variant: it.variant_name && it.variant_name !== it.name ? it.variant_name : "",
    size: it.size_value || "", code: it.barcode || it.sku || "", sku: it.sku || "", barcode: it.barcode || "",
    priceCents: it.list_price == null ? null : Math.round(it.list_price * 100)
  });
  function select(l) {
    current = l;
    $("lpList").querySelectorAll("button").forEach((b) => {
      const on = b._label === l;
      b.setAttribute("aria-pressed", String(on));
      b.classList.toggle("bg-white/10", on);
    });
    renderPreview();
  }
  function row(l) {
    const li = document.createElement("li"), b = document.createElement("button");
    b.type = "button"; b._label = l; b.setAttribute("aria-pressed", "false");
    b.className = "w-full flex items-center gap-4 text-left px-4 py-3 hover:bg-white/5 focus-visible:bg-white/5";
    const text = document.createElement("span"); text.className = "flex flex-col min-w-0 flex-1";
    const title = document.createElement("span"); title.className = "text-sm text-slate-100 truncate"; title.textContent = l.name;
    const sub = document.createElement("span"); sub.className = "text-xs text-slate-400 truncate";
    sub.textContent = [l.variant, l.size ? M.size.replace("{size}", l.size) : "", l.sku].filter(Boolean).join(" · ");
    const code = document.createElement("span"); code.className = "shrink-0 text-xs font-mono text-slate-300";
    code.textContent = l.barcode || M.fromSku;
    text.append(title, sub); b.append(text, code);
    b.addEventListener("click", () => select(l));
    li.appendChild(b);
    return li;
  }
  // Resolves to the listed labels, or null when the search failed or a newer one replaced it.
  async function search(term) {
    const seq = ++searchSeq, list = $("lpList");
    let labels;
    try {
      const { ok, data, message } = await ZenUI.api.request("/api/v1/products/sellable-items?limit=100&q=" + encodeURIComponent(term));
      if (!ok) throw new Error(message || "");
      labels = (data.items || []).map(labelOf);
    } catch (e) {
      if (seq === searchSeq) { list.replaceChildren(); say("lpSearchMsg", (M.searchFailed + " " + (e.message || "")).trim(), "error"); }
      return null;
    }
    if (seq !== searchSeq) return null;
    list.replaceChildren(...labels.map(row));
    say("lpSearchMsg", labels.length ? "" : M.noResults, labels.length ? null : "info");
    if (current) {
      const same = labels.find((l) => l.code === current.code && l.sku === current.sku);
      if (same) select(same);
    }
    return labels;
  }
  $("lpSearch").setAttribute("autocomplete", "off");
  $("lpSearch").addEventListener("input", () => { clearTimeout(searchTimer); searchTimer = setTimeout(() => search($("lpSearch").value.trim()), 250); });
  // Barcode scanners type the code and press Enter: select the exact match (or the only result) and go to Print.
  $("lpSearch").addEventListener("keydown", async (e) => {
    if (e.key !== "Enter") return;
    e.preventDefault(); clearTimeout(searchTimer);
    const term = $("lpSearch").value.trim(), labels = await search(term);
    if (!labels || !labels.length) return;
    const t = term.toLowerCase(), exact = labels.filter((l) => [l.barcode, l.sku].some((c) => c && c.toLowerCase() === t));
    const pick = exact.length === 1 ? exact[0] : labels.length === 1 ? labels[0] : null;
    if (pick) { select(pick); $("lpPrint").focus(); }
  });

  // ---- printers: one list, as in LSMS (bridge printers, then this browser's options) ----
  // Values: "bridge:<id>", "usb", "system". The last choice is restored on the next visit.
  const hasUsb = !!navigator.usb;
  let device = null, bridgePrinters = [], bridgeReady = false;
  const savedBridge = () => { try { return JSON.parse(store.get("bridgePrinter", "null")); } catch (_) { return null; } };
  function selectedPrinter() {
    const v = $("lpPrinter").value || "";
    if (v.startsWith("bridge:")) {
      const id = v.slice(7), saved = savedBridge();
      const info = bridgePrinters.find((p) => p.id === id) || (saved && saved.id === id ? saved : { id, name: id, dpi: 203 });
      return { kind: "bridge", id, info };
    }
    return { kind: v };
  }
  function printerDpi() {
    const p = selectedPrinter();
    return p.kind === "bridge" ? Number(p.info.dpi) || 203 : 203;
  }
  function renderPrinters() {
    const sel = $("lpPrinter"), wanted = sel.value || store.get("printer", "");
    sel.replaceChildren();
    const group = (label) => { const g = document.createElement("optgroup"); g.label = label; sel.appendChild(g); return g; };
    const bridge = group(M.groupBridge), saved = savedBridge();
    const known = bridgeReady ? bridgePrinters : (saved ? [saved] : []);
    known.forEach((p) => bridge.appendChild(new Option(`${p.name} · ${p.dpi} dpi`, "bridge:" + p.id)));
    if (!known.length) { const o = new Option(bridgeReady ? M.bridgeNoPrinters : M.bridgeConnectFirst, ""); o.disabled = true; bridge.appendChild(o); }
    const local = group(M.groupBrowser);
    if (hasUsb) local.appendChild(new Option(device ? `${device.productName || "USB"} (WebUSB)` : M.usbPrinter, "usb"));
    local.appendChild(new Option(M.systemPrinter, "system"));
    const values = Array.from(sel.options).filter((o) => !o.disabled).map((o) => o.value);
    if (values.includes(wanted)) sel.value = wanted;
    else { const o = new Option(M.choosePrinter, "", true, true); o.disabled = true; sel.prepend(o); sel.value = ""; }
    showHint();
  }
  function showHint() {
    const p = selectedPrinter();
    $("lpHint").textContent = p.kind === "bridge" ? M.hintBridge.replace("{name}", p.info.name).replace("{dpi}", p.info.dpi)
      : p.kind === "usb" ? (hasUsb ? M.hintUsb : M.noUsb) : p.kind === "system" ? M.hintSystem : "";
  }
  $("lpPrinter").addEventListener("change", () => {
    const p = selectedPrinter();
    store.set("printer", $("lpPrinter").value);
    if (p.kind === "bridge") store.set("bridgePrinter", JSON.stringify({ id: p.info.id, name: p.info.name, dpi: p.info.dpi }));
    say("lpStatus", "", null); showHint(); renderPreview();
  });

  // ---- USB (WebUSB, raw ZPL to the printer's bulk OUT endpoint) ----
  async function restoreDevice() {
    if (!hasUsb) return;
    try {
      const saved = JSON.parse(store.get("usb", "null"));
      if (!saved) return;
      const list = await navigator.usb.getDevices();
      device = list.find((d) => d.vendorId === saved.v && d.productId === saved.p) || null;
    } catch (_) {}
  }
  // Asks for the device when none is paired yet: must start inside the click (user activation).
  function pairUsb() {
    if (!hasUsb) return Promise.reject(new Error(M.noUsb));
    if (device) return Promise.resolve(device);
    return navigator.usb.requestDevice({ filters: [{ classCode: 7 }] }).then((d) => {
      device = d; store.set("usb", JSON.stringify({ v: d.vendorId, p: d.productId })); renderPrinters(); return d;
    });
  }
  async function sendUsb(text) {
    if (!device.opened) await device.open();
    if (!device.configuration) await device.selectConfiguration(1);
    let target = null;
    for (const itf of device.configuration.interfaces) {
      for (const alt of itf.alternates) {
        const ep = alt.endpoints.find((e) => e.direction === "out" && e.type === "bulk");
        // Restrict to USB Printer Class (7) bulk OUT endpoints so raw ZPL is never sent to unrelated devices.
        if (ep && alt.interfaceClass === 7) target = { itf: itf.interfaceNumber, alt: alt.alternateSetting, ep: ep.endpointNumber };
      }
    }
    if (!target) throw new Error(M.noEndpoint);
    await device.claimInterface(target.itf);
    try {
      if (target.alt) await device.selectAlternateInterface(target.itf, target.alt);
      const bytes = new TextEncoder().encode(text);
      for (let i = 0; i < bytes.length; i += 4096) await device.transferOut(target.ep, bytes.slice(i, i + 4096));
    } finally { try { await device.releaseInterface(target.itf); } catch (_) {} }
  }

  // ---- network and USB printers through the local print bridge ----
  // The page calls the bridge directly: plugin.py declares it in loopback_origins, so ZenShop adds it to
  // this page's connect-src. The bridge answers CORS only to the sites authorised in its panel.
  // Chrome asks once for "local network access" (targetAddressSpace tells it this is a loopback call).
  const BRIDGE = "http://127.0.0.1:9180"; // must match loopback_origins in plugin.py
  // A failed fetch only says "TypeError": remember a CSP refusal of the bridge to explain it.
  let bridgeCspBlocked = false;
  document.addEventListener("securitypolicyviolation", (e) => {
    if (e.effectiveDirective === "connect-src" && String(e.blockedURI || "").startsWith(BRIDGE)) bridgeCspBlocked = true;
  });
  async function bridgeFailure() {
    if (bridgeCspBlocked) return M.bridgeCsp;
    try {
      const st = await navigator.permissions.query({ name: "loopback-network" });
      if (st.state === "denied") return M.bridgeLna;
    } catch (_) { /* permission name unknown to this browser */ }
    return M.bridgeTimeout;
  }
  async function bridgeFetch(path, init) {
    let res;
    try {
      res = await fetch(BRIDGE + path, { mode: "cors", credentials: "omit", targetAddressSpace: "loopback",
        signal: AbortSignal.timeout(20000), ...init });
    } catch (_) { await new Promise((r) => setTimeout(r, 0)); throw new Error(await bridgeFailure()); }
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || M.printFailed);
    return data;
  }
  async function loadBridge(announce) {
    try {
      const data = await bridgeFetch("/api/v1/printers");
      bridgePrinters = Array.isArray(data.printers) ? data.printers : []; bridgeReady = true;
      if (announce) status(M.bridgeOn + (data.version ? " · v" + data.version : ""), false);
    } catch (e) {
      bridgePrinters = []; bridgeReady = false;
      if (announce) status(e.message, true);
    }
    renderPrinters();
  }
  function sendBridge(printer, zpl) {
    return bridgeFetch("/api/v1/print", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ printer, zpl }) });
  }
  $("lpRefresh").addEventListener("click", async () => {
    const btn = $("lpRefresh");
    if (btn.disabled) return;
    btn.disabled = true; btn.querySelector("i").classList.add("animate-spin");
    say("lpStatus", M.connecting, "info");
    try { await loadBridge(true); } finally { btn.disabled = false; btn.querySelector("i").classList.remove("animate-spin"); }
  });

  // ---- system printer: labels rendered in-page, sized via @page, then window.print() ----
  function printSystem(label, job) {
    const area = $("lpPrintArea"), svg = svgFor(label, job);
    area.innerHTML = Array(job.copies).fill(svg).join("");
    const css = document.createElement("style");
    css.textContent = `@page { size: ${job.widthMm}mm ${job.heightMm}mm; margin: 0; }`;
    document.head.appendChild(css);
    const cleanup = () => { css.remove(); area.innerHTML = ""; window.removeEventListener("afterprint", cleanup); };
    window.addEventListener("afterprint", cleanup);
    window.print();
  }

  // ---- print ----
  // The button stays disabled until the job settles, so a double click cannot print twice.
  // The WebUSB chooser opens synchronously inside the click, before the first await.
  $("lpPrint").addEventListener("click", (e) => {
    const viaKeyboard = e.detail === 0, printer = selectedPrinter(), job = readJob(), label = current;
    let ready = Promise.resolve();
    try {
      if (!label) throw new Error(M.pickItem);
      if (!printer.kind) throw new Error(M.choosePrinter);
      LabelEngine.validate(label, job);
      if (printer.kind === "usb") ready = pairUsb();
    } catch (err) { status(err.message, true); return; }
    busy($("lpPrint"), M.sending, async () => {
      try {
        await ready;
        say("lpStatus", M.sending, "info");
        if (printer.kind === "bridge") await sendBridge(printer.id, LabelEngine.buildZpl(label, job));
        else if (printer.kind === "usb") await sendUsb(LabelEngine.buildZpl(label, job));
        else { say("lpStatus", "", null); printSystem(label, job); return; }
        status(M.sent, false);
        // Scanner loop: scan, Enter, Enter. Back to the search box, ready for the next code.
        if (viaKeyboard) { $("lpSearch").focus(); $("lpSearch").select(); }
      } catch (err) {
        if (err && err.name === "NotFoundError") { say("lpStatus", "", null); return; } // USB chooser cancelled
        status(err.message || M.printFailed, true);
      }
    });
  });

  // ---- start ----
  Promise.allSettled([restoreDevice(), loadBridge(false)]).then(() => {
    renderPrinters();
    if ($("lpPrinter").value) {
      const opt = $("lpPrinter").selectedOptions[0];
      say("lpStatus", M.restored.replace("{name}", opt ? opt.text : ""), "info");
    }
  });
  renderPreview();
  search("");
})();
