"use strict";
// Bridge page: talks to the ZenShop backoffice through postMessage, and to the local bridge API.
const NS = "zs-print-bridge";
const $ = (id) => document.getElementById(id);
let allowed = [], printers = [], version = "", queues = null;
const isSystem = (p) => p.type === "system";
const target = (p) => isSystem(p) ? `USB · ${p.queue}` : `${p.host}:${p.port}`;

async function api(path, opts = {}) {
  const res = await fetch(path, {
    method: opts.method || "GET",
    headers: { "X-Print-Bridge": "1", "Content-Type": "application/json" },
    body: opts.body ? JSON.stringify(opts.body) : undefined
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

function status(msg, ok) { $("status").textContent = msg; $("status").className = "small " + (ok ? "ok" : "err"); }
const publicPrinters = () => printers.map(({ id, name, dpi }) => ({ id, name, dpi }));

function render() {
  const ul = $("printers");
  ul.replaceChildren();
  $("empty").hidden = printers.length > 0;
  for (const p of printers) {
    const li = document.createElement("li"), info = document.createElement("div");
    info.className = "info";
    const n = document.createElement("span"); n.textContent = p.name;
    const d = document.createElement("span"); d.className = "muted small"; d.textContent = `${target(p)} · ${p.dpi} dpi`;
    info.append(n, d);
    const btn = (label, fn) => { const b = document.createElement("button"); b.type = "button"; b.className = "ghost"; b.textContent = label; b.onclick = fn; return b; };
    li.append(info,
      btn("Prova", async (ev) => {
        const b = ev.currentTarget; if (b.disabled) return;
        b.disabled = true; b.textContent = "Verifica…"; status(`Verifica di «${p.name}»…`, true); $("status").className = "small muted";
        try { await api("/api/test", { method: "POST", body: { printer: p.id } }); status(`«${p.name}» raggiungibile.`, true); }
        catch (e) { status(e.message, false); }
        finally { b.disabled = false; b.textContent = "Prova"; }
      }),
      btn("Modifica", () => edit(p)),
      btn("Elimina", async () => { if (!confirm(`Eliminare «${p.name}»?`)) return; try { printers = await api("/api/printers/" + encodeURIComponent(p.id), { method: "DELETE" }); render(); announce(); } catch (e) { status(e.message, false); } }));
    ul.append(li);
  }
}

// ---- system (USB) print queues ----
async function loadQueues(selected) {
  const sel = $("pqueue"), btn = $("reloadQueues");
  btn.disabled = true;
  try { queues = (await api("/api/system-printers")).printers || []; }
  catch (e) { queues = []; status(e.message, false); }
  finally { btn.disabled = false; }
  sel.replaceChildren();
  const names = selected && !queues.includes(selected) ? [selected, ...queues] : queues;
  if (!names.length) { const o = new Option("Nessuna stampante di sistema trovata", "", true, true); o.disabled = true; sel.add(o); return; }
  for (const q of names) sel.add(new Option(q, q, false, q === selected));
}
$("reloadQueues").onclick = () => loadQueues($("pqueue").value);

function showType(type) {
  const sys = type === "system";
  $("ptype").value = sys ? "system" : "network";
  $("netFields").hidden = sys; $("sysFields").hidden = !sys;
  $("phost").required = !sys;
  if (sys && queues === null) loadQueues("");
}
$("ptype").onchange = () => showType($("ptype").value);

function edit(p) {
  $("pid").value = p ? p.id : ""; $("pname").value = p ? p.name : ""; $("phost").value = p && p.host ? p.host : "";
  $("pport").value = p && p.port ? p.port : 9100; $("pdpi").value = p ? String(p.dpi) : "203";
  showType(p && isSystem(p) ? "system" : "network");
  if (p && isSystem(p)) loadQueues(p.queue);
  $("formTitle").textContent = p ? "Modifica stampante" : "Aggiungi stampante";
  $("cancel").hidden = !p;
}
$("cancel").onclick = () => edit(null);
$("form").addEventListener("submit", async (e) => {
  e.preventDefault();
  try {
    const type = $("ptype").value, body = { id: $("pid").value, name: $("pname").value, type, dpi: Number($("pdpi").value) };
    if (type === "system") body.queue = $("pqueue").value;
    else { body.host = $("phost").value; body.port = Number($("pport").value); }
    printers = await api("/api/printers", { method: "POST", body });
    edit(null); render(); announce(); status("Stampante salvata.", true);
  } catch (err) { status(err.message, false); }
});

// ---- postMessage protocol with the backoffice ----
// in : {ns, type: "hello"} | {ns, type: "print", id, printer, zpl}
// out: {ns, type: "ready", version, printers} | {ns, type: "result", id, ok, error}
const peers = new Map(); // origin -> window
function post(win, origin, msg) { try { win.postMessage({ ns: NS, ...msg }, origin); } catch (_) {} }
function announce() { for (const [origin, win] of peers) post(win, origin, { type: "ready", version, printers: publicPrinters() }); }

window.addEventListener("message", async (event) => {
  const msg = event.data;
  if (!msg || msg.ns !== NS || !allowed.includes(event.origin) || !event.source) return;
  peers.set(event.origin, event.source);
  $("link").textContent = "Collegato a " + new URL(event.origin).host;
  $("link").className = "ok";
  if (msg.type === "hello") {
    post(event.source, event.origin, { type: "ready", version, printers: publicPrinters() });
  } else if (msg.type === "print") {
    try {
      await api("/api/print", { method: "POST", body: { printer: String(msg.printer || ""), zpl: String(msg.zpl || "") } });
      post(event.source, event.origin, { type: "result", id: msg.id, ok: true });
      status("Etichette inviate a «" + ((printers.find((p) => p.id === msg.printer) || {}).name || "?") + "».", true);
    } catch (e) {
      post(event.source, event.origin, { type: "result", id: msg.id, ok: false, error: e.message });
      status(e.message, false);
    }
  }
});

(async function init() {
  try {
    const cfg = await api("/api/config");
    allowed = cfg.allowed_origins || []; printers = cfg.printers || []; version = cfg.version;
    $("version").textContent = version;
    render();
    showType("network");
    // Tell the window that opened us (if any) that we are up; targetOrigin limits delivery to allowed origins.
    if (window.opener) for (const origin of allowed) post(window.opener, origin, { type: "ready", version, printers: publicPrinters() });
  } catch (e) { status("Errore bridge: " + e.message, false); }
})();
