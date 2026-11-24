"use strict";
// Bridge panel: configures printers and allowed sites through the bridge's same-origin API.
// The ZenShop backoffice talks to the bridge directly (/api/v1, see backoffice.go), not through this page.
const $ = (id) => document.getElementById(id);
let allowed = [], printers = [], version = "", queues = null;
const isSystem = (p) => p.type === "system";
const target = (p) => isSystem(p) ? `USB · ${p.queue}` : `${p.host}:${p.port}`;

const token = (() => {
  const m = /^#token=([0-9a-f]+)$/i.exec(location.hash);
  if (m) {
    try { sessionStorage.setItem("pb.token", m[1]); } catch (_) {}
    history.replaceState(null, "", location.pathname);
    return m[1];
  }
  try { return sessionStorage.getItem("pb.token") || ""; } catch (_) { return ""; }
})();

async function api(path, opts = {}) {
  const res = await fetch(path, {
    method: opts.method || "GET",
    headers: { "X-Print-Bridge": "1", "X-Print-Bridge-Token": token, "Content-Type": "application/json" },
    body: opts.body ? JSON.stringify(opts.body) : undefined
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

// ---- messages: each under the control that caused it; confirmations clear after 5 s ----
const msgTimers = {};
function say(slot, msg, kind) {
  const el = $(slot);
  clearTimeout(msgTimers[slot]);
  el.hidden = !msg; el.textContent = msg || "";
  el.className = "msg" + (kind === "ok" ? " ok" : kind === "err" ? " err" : "");
  el.setAttribute("role", kind === "err" ? "alert" : "status");
  if (kind === "ok") msgTimers[slot] = setTimeout(() => say(slot, ""), 5000);
}

// Two-step button instead of confirm(): native web views (WKWebView) may not show JS dialogs.
function confirmClick(button, slot, question, action) {
  const label = button.textContent;
  button.onclick = async () => {
    if (button.dataset.armed !== "1") {
      button.dataset.armed = "1"; button.textContent = "Conferma"; say(slot, question);
      setTimeout(() => { if (button.isConnected && button.dataset.armed === "1") { button.dataset.armed = ""; button.textContent = label; say(slot, ""); } }, 4000);
      return;
    }
    button.dataset.armed = ""; button.textContent = label;
    await action();
  };
  return button;
}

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
    const btn = (label, fn, cls = "ghost") => { const b = document.createElement("button"); b.type = "button"; b.className = cls; b.textContent = label; if (fn) b.onclick = fn; return b; };
    const actions = document.createElement("div"); actions.className = "actions";
    actions.append(
      btn("Prova", async (ev) => {
        const b = ev.currentTarget; if (b.disabled) return;
        b.disabled = true; b.textContent = "Verifica…"; say("printersMsg", `Verifica di «${p.name}»…`);
        try { await api("/api/test", { method: "POST", body: { printer: p.id } }); say("printersMsg", `«${p.name}» raggiungibile.`, "ok"); }
        catch (e) { say("printersMsg", e.message, "err"); }
        finally { b.disabled = false; b.textContent = "Prova"; }
      }),
      btn("Modifica", () => edit(p)),
      confirmClick(btn("Elimina", null, "ghost danger"), "printersMsg", `Premi «Conferma» per eliminare «${p.name}».`, async () => {
        try { printers = await api("/api/printers/" + encodeURIComponent(p.id), { method: "DELETE" }); render(); say("printersMsg", `«${p.name}» eliminata.`, "ok"); }
        catch (e) { say("printersMsg", e.message, "err"); }
      }));
    li.append(info, actions);
    ul.append(li);
  }
}

// ---- system (USB) print queues ----
async function loadQueues(selected) {
  const sel = $("pqueue"), btn = $("reloadQueues");
  btn.disabled = true;
  let failed = false;
  try { queues = (await api("/api/system-printers")).printers || []; say("formMsg", ""); }
  catch (e) { queues = []; failed = true; say("formMsg", e.message, "err"); }
  finally { btn.disabled = false; }
  sel.replaceChildren();
  const names = selected && !queues.includes(selected) ? [selected, ...queues] : queues;
  if (!names.length) {
    // A failed read is not an empty list: say which one it is.
    const o = new Option(failed ? "Elenco non disponibile: premi Aggiorna" : "Nessuna stampante installata nel sistema", "", true, true);
    o.disabled = true; sel.add(o); return;
  }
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
  $("formTitle").textContent = p ? `Modifica «${p.name}»` : "Aggiungi stampante";
  $("save").textContent = p ? "Salva modifiche" : "Aggiungi stampante";
  $("cancel").hidden = !p;
  say("formMsg", "");
  if (p) { $("form").scrollIntoView({ block: "start", behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" }); $("pname").focus({ preventScroll: true }); }
}
$("cancel").onclick = () => edit(null);
$("form").addEventListener("submit", async (e) => {
  e.preventDefault();
  try {
    const type = $("ptype").value, body = { id: $("pid").value, name: $("pname").value, type, dpi: Number($("pdpi").value) };
    if (type === "system") body.queue = $("pqueue").value;
    else { body.host = $("phost").value; body.port = Number($("pport").value); }
    const editing = Boolean(body.id);
    printers = await api("/api/printers", { method: "POST", body });
    edit(null); render();
    say("formMsg", editing ? "Modifiche salvate." : "Stampante aggiunta: nella pagina Etichette di ZenShop premi aggiorna per vederla.", "ok");
  } catch (err) { say("formMsg", err.message, "err"); }
});

// ---- allowed sites ----
function renderOrigins() {
  const ul = $("origins");
  ul.replaceChildren();
  $("noOrigins").hidden = allowed.length > 0;
  for (const o of allowed) {
    const li = document.createElement("li"), info = document.createElement("div"), b = document.createElement("button");
    info.className = "info"; info.textContent = o;
    b.type = "button"; b.className = "ghost danger"; b.textContent = "Rimuovi";
    confirmClick(b, "originsMsg", `Premi «Conferma» per rimuovere ${o}: da quel sito non si potrà più stampare.`,
      () => saveOrigins(allowed.filter((x) => x !== o), `${o} rimosso.`));
    li.append(info, b);
    ul.append(li);
  }
}
async function saveOrigins(list, done) {
  try { allowed = await api("/api/origins", { method: "POST", body: { origins: list } }); renderOrigins(); say("originsMsg", done, "ok"); return true; }
  catch (e) { say("originsMsg", e.message, "err"); return false; }
}
$("originForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  if (await saveOrigins([...allowed, $("origin").value], "Sito autorizzato: da lì ora si può stampare.")) $("origin").value = "";
});

(async function init() {
  try {
    const cfg = await api("/api/config");
    allowed = cfg.allowed_origins || []; printers = cfg.printers || []; version = cfg.version;
    $("version").textContent = version;
    render(); renderOrigins();
    showType("network");
  } catch (e) { say("printersMsg", "Configurazione non leggibile: " + e.message, "err"); }
})();
