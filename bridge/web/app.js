"use strict";
// Bridge panel: configures printers and allowed sites through the bridge's same-origin API.
// The ZenShop backoffice talks to the bridge directly (/api/v1, see backoffice.go), not through this page.
const $ = (id) => document.getElementById(id);
let allowed = [], printers = [], version = "", queues = null, queueReq = 0;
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

// ---- messages: live regions stay mounted; confirmations clear after 5 s if unchanged ----
const msgTimers = {};
function say(slot, msg, kind) {
  const el = $(slot);
  clearTimeout(msgTimers[slot]);
  el.textContent = msg || "";
  el.className = "msg" + (kind === "ok" ? " ok" : kind === "err" ? " err" : "");
  if (kind === "ok" && msg) {
    msgTimers[slot] = setTimeout(() => { if (el.textContent === msg) say(slot, ""); }, 5000);
  }
}

// Two-step button instead of confirm(): native web views (WKWebView) may not show JS dialogs.
let armed = null;
function disarm(clearMsg = true) {
  if (!armed) return;
  const { button, label, slot, question, timer } = armed;
  clearTimeout(timer);
  armed = null;
  if (button.isConnected) {
    button.dataset.armed = "";
    button.textContent = label;
  }
  if (clearMsg && $(slot).textContent === question) say(slot, "");
}
document.addEventListener("keydown", (e) => { if (e.key === "Escape" && armed) disarm(true); });

function confirmClick(button, slot, question, action, busyLabel = "Rimozione…") {
  const label = button.textContent;
  button.onclick = async () => {
    if (button.disabled) return;
    if (button.dataset.armed !== "1") {
      disarm(true);
      button.dataset.armed = "1";
      button.textContent = "Conferma";
      say(slot, question);
      const timer = setTimeout(() => { if (armed && armed.button === button) disarm(true); }, 10000);
      armed = { button, label, slot, question, timer };
      return;
    }
    disarm(false);
    button.disabled = true;
    button.textContent = busyLabel;
    try { await action(); }
    finally { if (button.isConnected) { button.disabled = false; button.textContent = label; } }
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
    const btn = (label, ariaLabel, fn, cls = "ghost") => {
      const b = document.createElement("button");
      b.type = "button"; b.className = cls; b.textContent = label; b.setAttribute("aria-label", ariaLabel);
      if (fn) b.onclick = fn;
      return b;
    };
    const actions = document.createElement("div"); actions.className = "actions";
    actions.append(
      btn("Prova", `Prova ${p.name}`, async (ev) => {
        const b = ev.currentTarget; if (b.disabled) return;
        b.disabled = true; b.textContent = "Verifica…"; say("printersMsg", `Verifica di «${p.name}»…`);
        try { await api("/api/test", { method: "POST", body: { printer: p.id } }); say("printersMsg", `«${p.name}» raggiungibile.`, "ok"); }
        catch (e) { say("printersMsg", e.message, "err"); }
        finally { b.disabled = false; b.textContent = "Prova"; }
      }),
      btn("Modifica", `Modifica ${p.name}`, () => edit(p)),
      confirmClick(btn("Elimina", `Elimina ${p.name}`, null, "ghost danger"), "printersMsg",
        `Premi «Conferma» per eliminare «${p.name}» (Esc per annullare).`, async () => {
          try {
            printers = await api("/api/printers/" + encodeURIComponent(p.id), { method: "DELETE" });
            if ($("pid").value === p.id) edit(null);
            render();
            say("printersMsg", `«${p.name}» eliminata.`, "ok");
          } catch (e) { say("printersMsg", e.message, "err"); }
        }, "Eliminazione…"));
    li.append(info, actions);
    ul.append(li);
  }
}

// ---- system (USB) print queues ----
async function loadQueues(selected) {
  const req = ++queueReq;
  const sel = $("pqueue"), btn = $("reloadQueues");
  btn.disabled = true;
  if (!sel.options.length) {
    const loading = new Option("Caricamento stampanti di sistema…", "", true, true);
    loading.disabled = true;
    sel.replaceChildren(loading);
  }
  let failed = false;
  try {
    const data = await api("/api/system-printers");
    if (req !== queueReq) return;
    queues = data.printers || [];
    say("formMsg", "");
  } catch (e) {
    if (req !== queueReq) return;
    queues = []; failed = true; say("formMsg", e.message, "err");
  } finally {
    if (req === queueReq) btn.disabled = false;
  }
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

function showType(type, selectedQueue = "") {
  const sys = type === "system";
  $("ptype").value = sys ? "system" : "network";
  $("netFields").hidden = sys; $("sysFields").hidden = !sys;
  $("phost").required = !sys;
  if (sys && (queues === null || selectedQueue)) loadQueues(selectedQueue);
}
$("ptype").onchange = () => showType($("ptype").value);

function edit(p) {
  $("pid").value = p ? p.id : ""; $("pname").value = p ? p.name : ""; $("phost").value = p && p.host ? p.host : "";
  $("pport").value = p && p.port ? p.port : 9100; $("pdpi").value = p ? String(p.dpi) : "203";
  showType(p && isSystem(p) ? "system" : "network", p && isSystem(p) ? p.queue : "");
  $("formTitle").textContent = p ? `Modifica «${p.name}»` : "Aggiungi stampante";
  $("save").textContent = p ? "Salva modifiche" : "Aggiungi stampante";
  $("cancel").hidden = !p;
  say("formMsg", "");
  if (p) { $("form").scrollIntoView({ block: "start", behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" }); $("pname").focus({ preventScroll: true }); }
}
$("cancel").onclick = () => edit(null);
$("form").addEventListener("submit", async (e) => {
  e.preventDefault();
  const saveBtn = $("save"), cancelBtn = $("cancel");
  if (saveBtn.disabled) return;
  const type = $("ptype").value, body = { id: $("pid").value, name: $("pname").value, type, dpi: Number($("pdpi").value) };
  if (type === "system") body.queue = $("pqueue").value;
  else { body.host = $("phost").value; body.port = Number($("pport").value); }
  const editing = Boolean(body.id), prevLabel = saveBtn.textContent;
  saveBtn.disabled = true; cancelBtn.disabled = true;
  saveBtn.textContent = editing ? "Salvataggio…" : "Aggiunta…";
  let saved = false;
  try {
    printers = await api("/api/printers", { method: "POST", body });
    saved = true;
    edit(null); render();
    say("formMsg", editing ? "Modifiche salvate." : "Stampante aggiunta: nella pagina Etichette di ZenShop premi aggiorna per vederla.", "ok");
  } catch (err) {
    say("formMsg", err.message, "err");
  } finally {
    saveBtn.disabled = false; cancelBtn.disabled = false;
    if (!saved) saveBtn.textContent = prevLabel;
  }
});

// ---- allowed sites ----
function renderOrigins() {
  const ul = $("origins");
  ul.replaceChildren();
  $("noOrigins").hidden = allowed.length > 0;
  for (const o of allowed) {
    const li = document.createElement("li"), info = document.createElement("div"), b = document.createElement("button");
    info.className = "info"; info.textContent = o;
    b.type = "button"; b.className = "ghost danger"; b.textContent = "Rimuovi"; b.setAttribute("aria-label", `Rimuovi ${o}`);
    confirmClick(b, "originsMsg", `Premi «Conferma» per rimuovere ${o}: da quel sito non si potrà più stampare (Esc per annullare).`,
      () => saveOrigins(allowed.filter((x) => x !== o), `${o} rimosso.`));
    li.append(info, b);
    ul.append(li);
  }
}
async function saveOrigins(list, done) {
  try {
    const prev = allowed.length;
    allowed = await api("/api/origins", { method: "POST", body: { origins: list } });
    renderOrigins();
    say("originsMsg", typeof done === "function" ? done(prev, allowed.length) : done, "ok");
    return true;
  } catch (e) { say("originsMsg", e.message, "err"); return false; }
}
$("originForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const btn = $("originSave");
  if (btn.disabled) return;
  btn.disabled = true; btn.textContent = "Salvataggio…";
  try {
    const ok = await saveOrigins([...allowed, $("origin").value], (before, after) =>
      after === before ? "Sito già autorizzato." : "Sito autorizzato: da lì ora si può stampare.");
    if (ok) $("origin").value = "";
  } finally {
    btn.disabled = false; btn.textContent = "Autorizza";
  }
});

async function init() {
  $("loading").hidden = false;
  $("initErr").hidden = true;
  say("printersMsg", "");
  try {
    const cfg = await api("/api/config");
    allowed = cfg.allowed_origins || []; printers = cfg.printers || []; version = cfg.version;
    $("version").textContent = version;
    $("loading").hidden = true;
    render(); renderOrigins();
    showType("network");
  } catch (e) {
    $("loading").hidden = true;
    $("initErr").hidden = false;
    say("printersMsg", "Configurazione non leggibile: " + e.message, "err");
  }
}
$("retryInit").onclick = init;
init();
