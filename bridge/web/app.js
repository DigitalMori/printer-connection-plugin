"use strict";
// Bridge panel: configures printers and allowed sites through the bridge's same-origin API.
// The ZenShop backoffice talks to the bridge directly (/api/v1, see backoffice.go), not through this page.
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

// Two-step button instead of confirm(): native web views (WKWebView) may not show JS dialogs.
function confirmClick(button, question, action) {
  const label = button.textContent;
  button.onclick = async () => {
    if (button.dataset.armed !== "1") {
      button.dataset.armed = "1"; button.textContent = "Confermi?"; status(question, false);
      setTimeout(() => { if (button.isConnected) { button.dataset.armed = ""; button.textContent = label; } }, 4000);
      return;
    }
    button.dataset.armed = ""; button.textContent = label;
    await action();
  };
  return button;
}

function status(msg, ok) { $("status").textContent = msg; $("status").className = "small " + (ok ? "ok" : "err"); }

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
      confirmClick(btn("Elimina"), `Premi di nuovo «Confermi?» per eliminare «${p.name}».`, async () => {
        try { printers = await api("/api/printers/" + encodeURIComponent(p.id), { method: "DELETE" }); render(); status("Stampante eliminata.", true); }
        catch (e) { status(e.message, false); }
      }));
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
    edit(null); render(); status("Stampante salvata.", true);
  } catch (err) { status(err.message, false); }
});

// ---- allowed sites ----
function renderOrigins() {
  const ul = $("origins");
  ul.replaceChildren();
  $("noOrigins").hidden = allowed.length > 0;
  for (const o of allowed) {
    const li = document.createElement("li"), info = document.createElement("div"), b = document.createElement("button");
    info.className = "info"; info.textContent = o;
    b.type = "button"; b.className = "ghost"; b.textContent = "Rimuovi";
    confirmClick(b, `Premi di nuovo «Confermi?» per rimuovere ${o}: da quel sito non si potrà più stampare.`,
      () => saveOrigins(allowed.filter((x) => x !== o), "Sito rimosso."));
    li.append(info, b);
    ul.append(li);
  }
}
async function saveOrigins(list, done) {
  try { allowed = await api("/api/origins", { method: "POST", body: { origins: list } }); renderOrigins(); status(done, true); return true; }
  catch (e) { status(e.message, false); return false; }
}
$("originForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  if (await saveOrigins([...allowed, $("origin").value], "Sito autorizzato.")) $("origin").value = "";
});

(async function init() {
  try {
    const cfg = await api("/api/config");
    allowed = cfg.allowed_origins || []; printers = cfg.printers || []; version = cfg.version;
    $("version").textContent = version;
    render(); renderOrigins();
    showType("network");
  } catch (e) { status("Errore bridge: " + e.message, false); }
})();
