// Webdex's page (webdex.html): the browser on the left, drawn by Go over the
// #web area; history, intercept, repeater and scope on the right. Text from
// the web always goes into the page as text nodes, never as HTML.
//
// wd.X(...) calls Webdex's service in this process (proxy, browser,
// history: memory only). cmdex(...) asks the Cmdex that opened this window,
// which answers two calls only: paste a command into its terminal, add
// lines to its masked log.

const wd = new Proxy({}, { get: (_, name) => (...args) => window.go.webdex.Service[name](...args) });

async function cmdex(method, ...args) {
  const r = await window.go.viewer.Bridge.Call(method, JSON.stringify(args));
  return r === "" ? null : JSON.parse(r);
}

const W = {
  started: false, browser: false, detached: false,
  rows: [], byId: new Map(), cur: 0, detail: null, side: "req", pretty: true,
  filter: "", hideStatic: true, intercept: false,
  held: [], heldCur: 0,
  tab: "history",
  reps: [], repCur: 0, repNext: 1,
  sessOn: false,
  atk: { raw: "", target: "", payloads: "", rate: 10, results: [], running: false, sort: "n", checks: { "reflected-xss": true, "sql-error": true, "open-redirect": true }, prog: null },
  scope: [],
  issues: [],
  rules: [], rulesEdit: null, trusted: {}, certs: [], modal: false, project: "",
  cmp: { a: 0, b: 0, side: "resp", diff: null },
  dec: { input: "", op: "", out: null },
  mapOpen: new Set(),
};

const SECRET_HEADERS = new Set(["cookie", "set-cookie", "authorization", "proxy-authorization", "x-api-key", "x-auth-token", "x-csrf-token", "x-xsrf-token", "api-key"]);
const TABS = ["history", "intercept", "repeater", "attack", "comparer", "decoder", "sitemap", "issues", "rules", "scope"];
const SHOW_MAX = 300000; // characters drawn in a pane; the rest is noted

// ---- start ------------------------------------------------------------------

window.addEventListener("DOMContentLoaded", () => {
  applyTheme("graphite");
  zoomInit();
  window.runtime.EventsOn("view", m => { if (m.t === "hello") hello(m); });
  window.runtime.EventsOn("wd:entries", list => addRows(list || []));
  window.runtime.EventsOn("wd:held", hd => heldArrived(hd));
  window.runtime.EventsOn("wd:url", (u, inScope) => showURL(u, inScope));
  window.runtime.EventsOn("wd:detach", on => setDetached(on));
  window.runtime.EventsOn("wd:issues", list => issuesArrived(list || []));
  window.runtime.EventsOn("wd:cert", c => certArrived(c));
  window.runtime.EventsOn("wd:frames", (id, n) => framesArrived(id, n));
  window.runtime.EventsOn("wd:attack", r => attackResult(r));
  window.runtime.EventsOn("wd:attack-done", (err, stopped) => attackDone(err, stopped));
  window.runtime.EventsOn("wd:active", (sent, total) => activeProgress(sent, total));
  wireTop();
  wireSplit();
  window.go.viewer.Bridge.Ready();
});

async function hello(m) {
  App.theme = m.theme || "graphite";
  applyTheme(App.theme);
  const lang = m.lang === "vi" ? "vi" : "en";
  if (lang !== App.lang || !Object.keys(App.dict).length) await loadLang(lang);
  relabel();
  if (W.started) return;
  W.started = true;
  try {
    const info = await wd.Start();
    W.browser = info.browser;
    if (!info.browser) webMsg(t("wd.noBrowser") + (info.error ? " (" + info.error + ")" : ""));
    W.scope = await wd.Scope();
    W.issues = await wd.Issues();
    W.rules = await wd.Rules();
    W.trusted = await wd.Trusted();
  } catch (e) { setStatus(errText(e), true); }
  render();
  placeBrowser();
  document.getElementById("addr").focus();
}

function relabel() {
  document.title = "Webdex";
  document.querySelectorAll("[data-tip]").forEach(el => { el.title = t(el.dataset.tip); el.setAttribute("aria-label", t(el.dataset.tip)); });
  document.getElementById("recNote").textContent = "· " + t("wd.tempProfile");
  render();
}

function webMsg(text, action) {
  const box = clear(document.getElementById("webMsg"));
  if (!text) return;
  box.appendChild(h("div", { class: "box" }, h("div", {}, text), action || null));
}

// ---- the browser ------------------------------------------------------------

// placeBrowser puts the browser over #web (in the window's pixels).
const placeBrowser = (() => {
  let last = "";
  return () => {
    if (!W.browser) return;
    const el = document.getElementById("web");
    const r = el.getBoundingClientRect(), k = window.devicePixelRatio || 1;
    const box = W.detached || W.modal ? [0, 0, 0, 0] : [Math.round(r.left * k), Math.round(r.top * k), Math.round(r.width * k), Math.round(r.height * k)];
    const key = box.join(",");
    if (key === last) return;
    last = key;
    wd.Place(...box).catch(() => {});
  };
})();

function wireTop() {
  const addr = document.getElementById("addr");
  addr.addEventListener("input", () => { W.typing = true; });
  addr.addEventListener("blur", () => { W.typing = false; });
  document.getElementById("addrForm").addEventListener("submit", async e => {
    e.preventDefault();
    try { addr.value = await wd.Navigate(addr.value); W.typing = false; addr.blur(); } catch (err) { setStatus(errText(err), true); }
  });
  document.getElementById("back").onclick = () => wd.Back();
  document.getElementById("fwd").onclick = () => wd.Forward();
  document.getElementById("reload").onclick = () => wd.Reload();
  document.getElementById("clearSess").onclick = async () => { await wd.ClearSession(); setStatus(t("wd.sessionCleared")); };
  document.getElementById("detach").onclick = () => wd.Detach(!W.detached);
  document.getElementById("projBtn").onclick = e => projectMenu(e);
  document.getElementById("icBtn").onclick = () => setIntercept(!W.intercept);
  document.getElementById("scopeBtn").onclick = () => showTab("scope");
  document.addEventListener("keydown", e => {
    if (e.ctrlKey && !e.shiftKey && !e.altKey && e.key.toLowerCase() === "l") { e.preventDefault(); addr.select(); }
    if (e.ctrlKey && (e.key === "=" || e.key === "+")) { e.preventDefault(); zoomBy(0.1); }
    if (e.ctrlKey && e.key === "-") { e.preventDefault(); zoomBy(-0.1); }
    if (e.ctrlKey && e.key === "0") { e.preventDefault(); zoomBy(0); }
  });
  new ResizeObserver(() => placeBrowser()).observe(document.getElementById("web"));
  window.addEventListener("resize", placeBrowser);
}

function showURL(u, inScope) {
  const addr = document.getElementById("addr");
  if (!W.typing) addr.value = u === "about:blank" ? "" : u; // not over what the user is typing
  const lock = document.getElementById("lock");
  lock.className = "lock" + (u.startsWith("https:") ? " https" : "");
  lock.textContent = u.startsWith("https:") ? "🔒" : u.startsWith("http:") ? "⚠" : "";
  const tag = document.getElementById("scopeTag");
  tag.hidden = !/^https?:/.test(u);
  tag.classList.toggle("out", !inScope);
  tag.textContent = !W.scope.length ? t("wd.recAll") : inScope ? t("wd.inScope") : t("wd.outScope");
}

function setDetached(on) {
  W.detached = on;
  document.getElementById("wbody").classList.toggle("detached", on);
  document.getElementById("detach").classList.toggle("on", on);
  placeBrowser();
}

function wireSplit() {
  const sp = document.getElementById("split"), web = document.getElementById("web"), body = document.getElementById("wbody");
  const saved = parseFloat(localStorage.getItem("wd.split") || "");
  if (saved >= 20 && saved <= 80) web.style.width = saved + "%";
  sp.addEventListener("pointerdown", e => {
    sp.setPointerCapture(e.pointerId);
    sp.classList.add("drag");
    const move = ev => {
      const r = body.getBoundingClientRect();
      const p = Math.min(80, Math.max(20, (ev.clientX - r.left) / r.width * 100));
      web.style.width = p + "%";
      placeBrowser();
    };
    sp.addEventListener("pointermove", move);
    sp.addEventListener("pointerup", () => {
      sp.removeEventListener("pointermove", move);
      sp.classList.remove("drag");
      localStorage.setItem("wd.split", parseFloat(web.style.width) || 52);
    }, { once: true });
  });
}

// zoom: the dashboard's text size (the page tested has its own, Ctrl + in it)
function zoomInit() { document.documentElement.style.setProperty("--zoom", localStorage.getItem("wd.zoom") || "1"); }
function zoomBy(d) {
  let z = parseFloat(getComputedStyle(document.documentElement).getPropertyValue("--zoom")) || 1;
  z = d === 0 ? 1 : Math.min(1.6, Math.max(0.8, Math.round((z + d) * 10) / 10));
  document.documentElement.style.setProperty("--zoom", String(z));
  localStorage.setItem("wd.zoom", String(z));
  setStatus(t("wd.zoom", { n: Math.round(z * 100) }));
  setTimeout(placeBrowser, 50);
}

// ---- tabs -------------------------------------------------------------------

function showTab(name) { W.tab = name; render(); }

function render() {
  const tabs = clear(document.getElementById("wtabs"));
  for (const name of TABS) {
    const b = h("button", { type: "button", class: "wtab", role: "tab", "data-tab": name, "aria-selected": String(W.tab === name), onclick: () => showTab(name) },
      t("wd.tab." + name));
    if (name === "intercept" || name === "issues") b.appendChild(h("span", { class: "n" + (name === "issues" ? " soft" : "") }));
    tabs.appendChild(b);
  }
  tabBadges();
  const sel = tabs.querySelector('[aria-selected="true"]');
  if (sel) sel.scrollIntoView({ block: "nearest", inline: "nearest" });
  const pane = clear(document.getElementById("pane"));
  ({ history: renderHistory, intercept: renderIntercept, repeater: renderRepeater, comparer: renderComparer, decoder: renderDecoder,
    sitemap: renderSiteMap, issues: renderIssues, rules: renderRules, scope: renderScope, attack: renderAttack })[W.tab](pane);
  renderCerts();
  statusBar();
  document.getElementById("icBtn").classList.toggle("on", W.intercept);
}

function tabBadges() {
  const set = (name, n) => { const el = document.querySelector('.wtab[data-tab="' + name + '"] .n'); if (el) el.textContent = n ? String(n) : ""; };
  set("intercept", W.held.length);
  set("issues", W.issues.length);
}

function statusBar() {
  const rec = document.getElementById("recState");
  rec.textContent = t("wd.recording");
  rec.classList.toggle("off", !W.started);
  document.getElementById("recCount").textContent = "· " + t("wd.count", { n: W.rows.length });
  const hn = document.getElementById("heldNote");
  hn.hidden = !W.held.length;
  hn.textContent = t("wd.heldWaiting", { n: W.held.length });
}

// ---- history ----------------------------------------------------------------

function addRows(list) {
  for (const s of list) { W.rows.push(s); W.byId.set(s.id, s); }
  if (W.rows.length > 5000) { for (const s of W.rows.splice(0, W.rows.length - 5000)) W.byId.delete(s.id); }
  if (W.tab === "history") { appendRows(list); if (!W.detail) renderDetail(); }
  statusBar();
}

function visible(s, noFilter) {
  if (W.hideStatic && ["image", "style", "font"].includes(s.resource)) return false;
  if (!W.filter || noFilter) return true;
  const f = W.filter.toLowerCase();
  return (s.method + " " + s.host + s.path + " " + s.status + " " + (s.note || "")).toLowerCase().includes(f);
}

function renderHistory(pane) {
  const filter = h("input", { class: "field", type: "search", value: W.filter, placeholder: t("wd.filter"), spellcheck: "false",
    oninput: debounce(e => { W.filter = e.target.value.trim(); fillRows(); }, 150) });
  const hide = h("label", { class: "chk" }, h("input", { type: "checkbox", checked: W.hideStatic, onchange: e => { W.hideStatic = e.target.checked; fillRows(); } }), t("wd.hideStatic"));
  const clr = h("button", { type: "button", class: "pill sm", onclick: async () => {
    await wd.ClearHistory(); W.rows = []; W.byId.clear(); W.cur = 0; W.detail = null; W.issues = []; render();
  } }, t("wd.clear"));
  const bar = h("div", { class: "hbar rel" }, filter, hide);
  bar.append(harMenu(bar), clr);
  pane.appendChild(bar);
  const table = h("table", { class: "hist" },
    h("thead", {}, h("tr", {}, h("th", { class: "c-id" }, "#"), h("th", { class: "c-m" }, t("wd.col.method")), h("th", { class: "c-host" }, t("wd.col.host")),
      h("th", {}, t("wd.col.path")), h("th", { class: "c-st" }, t("wd.col.status")), h("th", { class: "c-sz" }, t("wd.col.size")), h("th", { class: "c-ms" }, "ms"))),
    h("tbody", { id: "hrows" }));
  pane.appendChild(h("div", { class: "hlist", id: "hlist" }, table));
  pane.appendChild(h("div", { class: "detail", id: "detail" }));
  fillRows();
  renderDetail();
}

function fillRows() {
  const body = document.getElementById("hrows");
  if (!body) return;
  clear(body);
  appendRows(W.rows);
}

function appendRows(list) {
  const body = document.getElementById("hrows");
  if (!body) return;
  const box = document.getElementById("hlist");
  const atEnd = box.scrollTop + box.clientHeight >= box.scrollHeight - 30;
  for (const s of list) {
    if (!visible(s)) continue;
    const st = s.status ? Math.floor(s.status / 100) : 0;
    const tr = h("tr", { class: "r" + (s.id === W.cur ? " cur" : ""), "data-id": s.id, onclick: () => pick(s.id) },
      h("td", { class: "c-id" }, String(s.id)),
      h("td", { class: "c-m" }, s.method),
      h("td", { class: "c-host", title: s.scheme + "://" + s.host }, s.host),
      h("td", { title: s.path }, s.path, s.edited ? h("span", { class: "mark" }, t("wd.edited")) : null,
        s.note === "repeater" ? h("span", { class: "mark" }, "R") : null, s.socket ? h("span", { class: "mark" }, "WS") : null),
      h("td", { class: "c-st st" + st }, s.status ? String(s.status) : (s.note ? "—" : "…")),
      h("td", { class: "c-sz" }, size(s.size)),
      h("td", { class: "c-ms" }, String(s.ms)));
    body.appendChild(tr);
  }
  if (atEnd) box.scrollTop = box.scrollHeight;
}

function size(n) { return n < 1024 ? n + " B" : n < 1048576 ? (n / 1024).toFixed(1) + " KB" : (n / 1048576).toFixed(1) + " MB"; }

async function pick(id) {
  W.cur = id;
  document.querySelectorAll("#hrows tr").forEach(tr => tr.classList.toggle("cur", Number(tr.dataset.id) === id));
  const row = document.querySelector('#hrows tr[data-id="' + id + '"]');
  if (row) row.scrollIntoView({ block: "nearest" });
  try { W.detail = await wd.Detail(id); } catch (e) { W.detail = null; setStatus(errText(e), true); }
  renderDetail();
}

function renderDetail() {
  const box = document.getElementById("detail");
  if (!box) return;
  clear(box);
  const d = W.detail;
  if (!d) { box.appendChild(h("div", { class: "empty" }, W.rows.length ? t("wd.pickRow") : t("wd.noRows"))); return; }
  if (W.side === "ws" && !d.socket) W.side = "resp";
  const seg = h("div", { class: "seg2" },
    h("button", { type: "button", "aria-pressed": String(W.side === "req"), onclick: () => { W.side = "req"; renderDetail(); } }, t("wd.request")),
    h("button", { type: "button", "aria-pressed": String(W.side === "resp"), onclick: () => { W.side = "resp"; renderDetail(); } }, t("wd.response")),
    d.socket ? h("button", { type: "button", "aria-pressed": String(W.side === "ws"), onclick: () => { W.side = "ws"; renderDetail(); } }, t("wd.messages")) : null);
  const pretty = h("label", { class: "chk" }, h("input", { type: "checkbox", checked: W.pretty, onchange: e => { W.pretty = e.target.checked; renderDetail(); } }), t("wd.pretty"));
  box.appendChild(h("div", { class: "dbar" }, seg, h("span", { class: "grow" }), d.note ? h("span", { class: "rp-meta" }, d.note) : null, pretty));
  if (W.side === "ws") { box.appendChild(framesView(d.id)); return; }
  const req = W.side === "req";
  box.appendChild(messageView(req ? d.request : d.response, req ? d.reqBody : d.respBody, req ? d.reqBinary : d.respBinary, req ? d.reqTrimmed : d.respTrimmed));
  box.appendChild(actions(() => d.request, () => targetOf(d), [d.id]));
}

function targetOf(d) { return d.scheme + "://" + d.host; }

// messageView draws a request or response: the first line, headers (names
// coloured, credentials marked), then the body (JSON indented if asked).
function messageView(text, body, binary, trimmed) {
  const pre = h("pre", { class: "view" });
  const cut = text.indexOf("\r\n\r\n");
  const head = cut >= 0 ? text.slice(0, cut) : text;
  const lines = head.split("\r\n");
  lines.forEach((line, i) => {
    if (i === 0) { pre.appendChild(h("span", { class: "first" }, line)); pre.appendChild(document.createTextNode("\n")); return; }
    const m = line.match(/^([^:]+):(.*)$/);
    if (!m) { pre.appendChild(document.createTextNode(line + "\n")); return; }
    pre.appendChild(h("span", { class: "k" }, m[1]));
    pre.appendChild(document.createTextNode(":"));
    pre.appendChild(SECRET_HEADERS.has(m[1].trim().toLowerCase()) ? h("span", { class: "tok" }, m[2]) : document.createTextNode(m[2]));
    pre.appendChild(document.createTextNode("\n"));
  });
  pre.appendChild(document.createTextNode("\n"));
  if (binary) pre.appendChild(h("span", { class: "note" }, t("wd.binary")));
  else if (body) {
    let shown = body;
    if (W.pretty) { try { const j = JSON.parse(body); if (j && typeof j === "object") shown = JSON.stringify(j, null, 2); } catch (e) { /* not JSON */ } }
    if (shown.length > SHOW_MAX) {
      pre.appendChild(document.createTextNode(shown.slice(0, SHOW_MAX)));
      pre.appendChild(h("span", { class: "note" }, "\n" + t("wd.cutShown", { n: size(shown.length) })));
    } else pre.appendChild(document.createTextNode(shown));
  }
  if (trimmed) pre.appendChild(h("span", { class: "note" }, "\n" + t("wd.trimmed")));
  return pre;
}

// actions: to Cmdex's terminal (as a command), to the repeater, to Cmdex's log.
function actions(getRaw, getTarget, ids) {
  const bar = h("div", { class: "acts" });
  const menuBtn = h("button", { type: "button", class: "pill sm" }, t("wd.toTerminal") + " ▾");
  menuBtn.onclick = e => {
    e.stopPropagation();
    const old = bar.querySelector(".menu");
    if (old) { old.remove(); return; }
    const pick = fmt => async () => {
      menu.remove();
      try {
        const c = await wd.Command(getRaw(), getTarget(), fmt);
        await cmdex("WebdexPaste", c.line, c.secrets || []);
        setStatus(t("wd.pasted"));
      } catch (err) { setStatus(errText(err), true); }
    };
    const menu = h("div", { class: "menu" },
      h("button", { type: "button", onclick: pick("powershell") }, "PowerShell", h("small", {}, t("wd.fmt.ps"))),
      h("button", { type: "button", onclick: pick("curl") }, "curl", h("small", {}, t("wd.fmt.curl"))));
    bar.appendChild(menu);
    setTimeout(() => document.addEventListener("click", () => menu.remove(), { once: true }));
  };
  bar.appendChild(menuBtn);
  bar.appendChild(h("button", { type: "button", class: "pill sm", onclick: () => toRepeater(getRaw(), getTarget()) }, t("wd.toRepeater")));
  bar.appendChild(h("button", { type: "button", class: "pill sm", title: t("wd.toAttackD"), onclick: () => toAttack(getRaw(), getTarget()) }, t("wd.toAttack")));
  if (ids) bar.appendChild(h("button", { type: "button", class: "pill sm", onclick: async () => {
    try { await cmdex("WebdexLog", await wd.LogLines(ids)); setStatus(t("wd.logged")); } catch (err) { setStatus(errText(err), true); }
  } }, t("wd.toLog")));
  if (ids && ids.length === 1) bar.appendChild(h("button", { type: "button", class: "pill sm", onclick: () => toComparer(ids[0]) }, t("wd.toComparer")));
  bar.appendChild(h("button", { type: "button", class: "pill sm", title: t("wd.toDecoderD"),
    onmousedown: e => e.preventDefault(), onclick: () => toDecoder(String(window.getSelection() || "").trim()) }, t("wd.toDecoder")));
  return bar;
}

// ---- intercept --------------------------------------------------------------

async function setIntercept(on) {
  try { await wd.SetIntercept(on); } catch (e) { setStatus(errText(e), true); return; }
  W.intercept = on;
  if (!on) { W.held = []; W.heldCur = 0; }
  setStatus(t(on ? "wd.icOn" : "wd.icOff"));
  render();
}

function heldArrived(hd) {
  W.held.push(hd);
  if (!W.heldCur) W.heldCur = hd.id;
  if (W.tab === "intercept" && document.getElementById("icEdit")) {
    const list = document.getElementById("icList");
    if (list) list.appendChild(heldRow(hd));
    statusBar();
    document.querySelector(".wtab .n").textContent = String(W.held.length);
    return;
  }
  if (W.held.length === 1) showTab("intercept"); else { statusBar(); render(); }
}

function heldRow(hd) {
  return h("div", { class: "ic-row" + (hd.id === W.heldCur ? " cur" : ""), title: hd.url, onclick: () => { W.heldCur = hd.id; render(); } },
    h("b", {}, hd.method), h("span", {}, hd.url));
}

function renderIntercept(pane) {
  const bar = h("div", { class: "hbar" },
    h("button", { type: "button", class: "pill sm" + (W.intercept ? " on" : ""), onclick: () => setIntercept(!W.intercept) }, t(W.intercept ? "wd.icIsOn" : "wd.icIsOff")),
    h("span", { class: "rp-meta" }, t("wd.icHelp")));
  pane.appendChild(bar);
  if (!W.held.length) { pane.appendChild(h("div", { class: "empty" }, t(W.intercept ? "wd.icNone" : "wd.icOffHelp"))); return; }
  pane.appendChild(h("div", { class: "ic-list", id: "icList" }, W.held.map(heldRow)));
  const cur = W.held.find(x => x.id === W.heldCur) || W.held[0];
  W.heldCur = cur.id;
  const ed = h("textarea", { class: "code", id: "icEdit", spellcheck: "false" });
  ed.value = cur.raw.replace(/\r\n/g, "\n");
  pane.appendChild(ed);
  const done = async drop => {
    try { await wd.Release(cur.id, ed.value, drop); } catch (e) { setStatus(errText(e), true); }
    W.held = W.held.filter(x => x.id !== cur.id);
    W.heldCur = W.held.length ? W.held[0].id : 0;
    render();
  };
  pane.appendChild(h("div", { class: "acts" },
    payloadButton(() => ed),
    h("button", { type: "button", class: "pill sm pri", onclick: () => done(false) }, t("wd.forward")),
    h("button", { type: "button", class: "pill sm", onclick: () => done(true) }, t("wd.drop")),
    h("button", { type: "button", class: "pill sm", onclick: () => setIntercept(false) }, t("wd.forwardAll")),
    h("button", { type: "button", class: "pill sm", onclick: () => toRepeater(ed.value, cur.url.replace(/^(https?:\/\/[^/]+).*$/, "$1")) }, t("wd.toRepeater"))));
}

// ---- repeater ---------------------------------------------------------------

function toRepeater(raw, target) {
  const r = { n: W.repNext++, raw: raw.replace(/\r\n/g, "\n"), target, resp: null, busy: false };
  W.reps.push(r);
  W.repCur = r.n;
  showTab("repeater");
}

function renderRepeater(pane) {
  if (!W.reps.length) {
    pane.appendChild(h("div", { class: "empty" }, t("wd.rpNone")));
    pane.appendChild(h("div", { class: "acts" }, h("button", { type: "button", class: "pill sm", onclick: () => toRepeater("GET / HTTP/1.1\nHost: example.com\n\n", "https://example.com") }, t("wd.rpNew"))));
    return;
  }
  const cur = W.reps.find(r => r.n === W.repCur) || W.reps[W.reps.length - 1];
  W.repCur = cur.n;
  const tabs = h("div", { class: "hbar" }, W.reps.map(r => h("button", { type: "button", class: "wtab", "aria-selected": String(r.n === cur.n), onclick: () => { W.repCur = r.n; render(); } }, "#" + r.n)),
    h("button", { type: "button", class: "wtab", title: t("wd.rpClose"), onclick: () => { W.reps = W.reps.filter(r => r !== cur); render(); } }, "×"));
  pane.appendChild(tabs);
  const target = h("input", { class: "field mono", value: cur.target, spellcheck: "false", oninput: e => { cur.target = e.target.value; } });
  const send = h("button", { type: "button", class: "pill sm pri", disabled: cur.busy }, t(cur.busy ? "wd.sending" : "wd.send"));
  const ed = h("textarea", { class: "code", spellcheck: "false", oninput: e => { cur.raw = e.target.value; } });
  pane.appendChild(h("div", { class: "hbar rel" }, h("span", { class: "rp-meta" }, t("wd.target")), target, payloadButton(() => ed), send));
  ed.value = cur.raw;
  const out = h("div", {});
  if (cur.resp) {
    out.appendChild(h("div", { class: "dbar" }, h("span", { class: "rp-meta" }, (cur.resp.status || "—") + " · " + cur.resp.ms + " ms · " + size(cur.resp.size) + (cur.resp.note && cur.resp.note !== "repeater" ? " · " + cur.resp.note : ""))));
    out.appendChild(messageView(cur.resp.response, cur.resp.respBody, cur.resp.respBinary, cur.resp.respTrimmed));
  } else out.appendChild(h("div", { class: "empty" }, t("wd.rpHelp")));
  pane.appendChild(h("div", { class: "rp-split" }, h("div", {}, ed), out));
  send.onclick = async () => {
    cur.busy = true; render();
    try { cur.resp = await wd.Repeat(cur.raw, cur.target); } catch (e) { setStatus(errText(e), true); }
    cur.busy = false; render();
  };
  pane.appendChild(actions(() => cur.raw, () => cur.target, cur.resp ? [cur.resp.id] : null));
}

// ---- active tests: Intruder-lite -------------------------------------------

function toAttack(raw, target) {
  W.atk.raw = (raw || "").replace(/\r\n/g, "\n");
  W.atk.target = target || "";
  W.atk.results = [];
  showTab("attack");
}

function renderAttack(pane) {
  const a = W.atk;
  pane.appendChild(h("div", { class: "scope-help" },
    h("b", {}, t("wd.atkTitle")), " ", t("wd.atkHelp")));

  const target = h("input", { class: "field mono", value: a.target, placeholder: "https://host", spellcheck: "false", oninput: e => { a.target = e.target.value; } });
  const ed = h("textarea", { class: "code atk-raw", spellcheck: "false", placeholder: t("wd.atkRawHelp"), oninput: e => { a.raw = e.target.value; } });
  ed.value = a.raw;
  const mark = h("button", { type: "button", class: "pill sm", title: t("wd.atkMarkD"), onmousedown: e => e.preventDefault(), onclick: () => markPosition(ed) }, "§ " + t("wd.atkMark"));
  pane.appendChild(h("div", { class: "hbar rel" }, h("span", { class: "rp-meta" }, t("wd.target")), target, mark));

  const pays = h("textarea", { class: "code atk-pays", spellcheck: "false", placeholder: t("wd.atkPayHelp"), oninput: e => { a.payloads = e.target.value; } });
  pays.value = a.payloads;
  pane.appendChild(h("div", { class: "atk-split" },
    h("div", { class: "atk-col" }, h("span", { class: "rp-meta" }, t("wd.atkReq")), ed, h("span", { class: "rp-meta" }, payloadButton(() => pays))),
    h("div", { class: "atk-col" }, h("span", { class: "rp-meta" }, t("wd.atkPay", { n: countPayloads(a.payloads) })), pays)));

  const rate = h("input", { class: "field num", type: "number", min: "1", max: "50", value: String(a.rate), oninput: e => { a.rate = Math.max(1, Math.min(50, +e.target.value || 10)); } });
  const run = h("button", { type: "button", class: "pill sm pri", disabled: a.running }, t("wd.atkRun"));
  run.onclick = () => startAttack();
  const stop = h("button", { type: "button", class: "pill sm", disabled: !a.running, onclick: () => wd.StopAttack() }, t("wd.atkStop"));
  const sess = h("button", { type: "button", class: "pill sm" + (W.sessOn ? " on" : ""), onclick: () => sessionDialog() }, t("wd.sessBtn"));
  pane.appendChild(h("div", { class: "hbar" },
    h("span", { class: "rp-meta" }, t("wd.atkRate")), rate,
    run, stop, sess,
    a.running ? h("span", { class: "rp-meta" }, t("wd.atkRunning", { n: a.results.length })) : (a.results.length ? h("span", { class: "rp-meta" }, t("wd.atkDoneN", { n: a.results.length })) : null)));

  pane.appendChild(activeRow(a));
  pane.appendChild(attackTable(a));
}

function activeRow(a) {
  const box = h("div", { class: "active-row" });
  box.appendChild(h("div", { class: "scope-help thin" }, h("b", {}, t("wd.actTitle")), " ", t("wd.actHelp")));
  const chk = (kind) => h("label", { class: "chk" },
    h("input", { type: "checkbox", checked: !!a.checks[kind], onchange: e => { a.checks[kind] = e.target.checked; } }),
    t("wd.iss." + kind));
  const run = h("button", { type: "button", class: "pill sm", disabled: a.running, onclick: () => startActive() }, t("wd.actRun"));
  box.appendChild(h("div", { class: "hbar wrap" },
    chk("reflected-xss"), chk("sql-error"), chk("open-redirect"),
    run,
    a.prog ? h("span", { class: "rp-meta" }, t("wd.actProgress", { s: a.prog[0], n: a.prog[1] })) : null));
  return box;
}

async function startActive() {
  const a = W.atk;
  const kinds = Object.keys(a.checks).filter(k => a.checks[k]);
  if (!kinds.length) { setStatus(t("wd.actPickOne"), true); return; }
  const cfg = { raw: a.raw, target: a.target, payloads: [], rate: a.rate };
  let plan;
  try { plan = await wd.ActivePreview(cfg, kinds); } catch (e) { setStatus(errText(e), true); return; }
  const ok = await wdDialog(t("wd.actConfirmTitle"), [
    h("p", { class: "soft" }, t("wd.actConfirm", { n: plan.requests, host: plan.host, p: plan.positions })),
    h("p", { class: "note" }, t("wd.atkConfirmRate", { r: plan.rate, s: plan.seconds })),
    h("p", { class: "note" }, t("wd.actConfirmNote"))],
    [{ label: t("common.cancel"), value: false }, { label: t("wd.atkRunN", { n: plan.requests }), pri: true, value: true }]);
  if (!ok) return;
  a.prog = [0, plan.requests];
  try { await wd.StartActive(cfg, kinds); a.running = true; render(); }
  catch (e) { a.prog = null; setStatus(errText(e), true); }
}

function activeProgress(sent, total) {
  W.atk.prog = [sent, total];
  if (W.tab === "attack") render();
}

// ---- session handling (token refresh) --------------------------------------

async function sessionDialog() {
  let r = {};
  try { r = await wd.SessionRule(); } catch (e) {}
  const on = h("input", { type: "checkbox", checked: !!r.on });
  const field = (val, ph) => h("input", { class: "field wide mono", value: val || "", placeholder: ph, spellcheck: "false" });
  const login = h("textarea", { class: "code", style: { minHeight: "6rem" }, spellcheck: "false", placeholder: "POST /login HTTP/1.1\nHost: host\n\n{...}" });
  login.value = r.login || "";
  const target = field(r.target, "https://host");
  const pat = field(r.pattern, "\"access_token\":\"([^\"]+)\"");
  const header = field(r.header || "Authorization", "Authorization");
  const prefix = field(r.prefix || "Bearer ", "Bearer ");
  const lab = (k, el) => h("label", { class: "flabel" }, t(k), el);
  const ok = await wdDialog(t("wd.sessTitle"), [
    h("p", { class: "soft" }, t("wd.sessHelp")),
    h("label", { class: "chk" }, on, t("wd.sessOn")),
    lab("wd.sessLogin", login), lab("wd.sessTarget", target),
    lab("wd.sessPattern", pat), lab("wd.sessHeader", header), lab("wd.sessPrefix", prefix),
    h("p", { class: "note" }, t("wd.sessNote"))],
    [{ label: t("common.cancel"), value: false }, { label: t("wd.save"), pri: true, value: true }]);
  if (!ok) return;
  const rule = { on: on.checked, login: login.value, target: target.value, pattern: pat.value, header: header.value, prefix: prefix.value };
  try { await wd.SetSessionRule(rule); W.sessOn = rule.on; setStatus(t(rule.on ? "wd.sessSaved" : "wd.sessOff")); render(); }
  catch (e) { setStatus(errText(e), true); }
}

function markPosition(ed) {
  const s = ed.selectionStart, e = ed.selectionEnd;
  if (s === e) { setStatus(t("wd.atkSelectFirst"), true); return; }
  const v = ed.value;
  W.atk.raw = v.slice(0, s) + "§" + v.slice(s, e) + "§" + v.slice(e);
  render();
}

function countPayloads(text) {
  return (text || "").split("\n").filter(l => l.trim() !== "").length;
}

function attackTable(a) {
  if (!a.results.length) return h("div", { class: "empty sm" }, t("wd.atkNoResults"));
  const rows = a.results.slice();
  const key = a.sort;
  rows.sort((x, y) => key === "status" ? x.status - y.status : key === "length" ? x.length - y.length : x.n - y.n);
  const head = (k, label) => h("th", { onclick: () => { a.sort = k; render(); }, class: "sortable" + (a.sort === k ? " on" : "") }, label);
  const tbl = h("table", { class: "atk-tbl" },
    h("thead", {}, h("tr", {}, head("n", "#"), h("th", {}, t("wd.atkColPayload")), head("status", t("wd.atkColStatus")), head("length", t("wd.atkColLength")), h("th", {}, "ms"), h("th", {}, ""))),
    h("tbody", {}, rows.map(r => h("tr", { class: r.error ? "err" : (r.note === "reflected" ? "hit" : ""), onclick: () => { if (r.id) pick(r.id); } },
      h("td", {}, String(r.n)),
      h("td", { class: "mono ell", title: r.payload }, r.payload),
      h("td", {}, r.error ? "—" : String(r.status)),
      h("td", {}, r.error ? "" : size(r.length)),
      h("td", {}, r.error ? "" : String(Math.round(r.ms))),
      h("td", { class: "rp-meta" }, r.error ? r.error : (r.note === "reflected" ? t("wd.atkReflected") : ""))))));
  return h("div", { class: "atk-results" }, tbl);
}

async function startAttack() {
  const a = W.atk;
  const cfg = { raw: a.raw, target: a.target, payloads: a.payloads.split("\n"), rate: a.rate };
  let plan;
  try { plan = await wd.AttackPreview(cfg); } catch (e) { setStatus(errText(e), true); return; }
  const ok = await wdDialog(t("wd.atkConfirmTitle"), [
    h("p", { class: "soft" }, t("wd.atkConfirm", { n: plan.requests, host: plan.host, pos: plan.positions })),
    h("p", { class: "note" }, t("wd.atkConfirmRate", { r: plan.rate, s: plan.seconds })),
    h("p", { class: "note" }, t("wd.atkConfirmScope"))],
    [{ label: t("common.cancel"), value: false }, { label: t("wd.atkRunN", { n: plan.requests }), pri: true, value: true }]);
  if (!ok) return;
  a.results = [];
  try { await wd.StartAttack(cfg); a.running = true; render(); }
  catch (e) { setStatus(errText(e), true); }
}

function attackResult(r) {
  if (!W.atk.running) W.atk.running = true;
  W.atk.results.push(r);
  if (W.tab === "attack") render();
}

function attackDone(err, stopped) {
  W.atk.running = false; W.atk.prog = null;
  if (err) setStatus(errText(err), true);
  else setStatus(t(stopped ? "wd.atkStopped" : "wd.atkFinished", { n: W.atk.results.length }));
  if (W.tab === "attack") render();
}

// ---- comparer ---------------------------------------------------------------

// toComparer fills A, then B (a third pick starts again at A).
function toComparer(id) {
  const c = W.cmp;
  if (!c.a || (c.a && c.b)) { c.a = id; c.b = 0; c.diff = null; setStatus(t("wd.cmpSetA", { n: id })); }
  else { c.b = id; c.diff = null; showTab("comparer"); runCompare(); }
}

async function runCompare() {
  const c = W.cmp;
  if (!c.a || !c.b) return;
  try { c.diff = await wd.CompareEntries(c.a, c.b, c.side); } catch (e) { c.diff = null; setStatus(errText(e), true); }
  if (W.tab === "comparer") render();
}

function rowLabel(id) {
  const s = W.byId.get(id);
  return s ? s.method + " " + s.host + s.path + (s.status ? " · " + s.status : "") : "";
}

function renderComparer(pane) {
  const c = W.cmp;
  const slot = (name, key) => {
    const inp = h("input", { class: "field mono num", type: "number", min: "1", value: c[key] || "", placeholder: "#",
      onchange: e => { c[key] = Number(e.target.value) || 0; c.diff = null; render(); } });
    return h("div", { class: "cmp-slot" }, h("b", {}, name), inp, h("span", { class: "rp-meta ell", title: rowLabel(c[key]) }, c[key] ? rowLabel(c[key]) || t("wd.gone") : t("wd.cmpPick")));
  };
  const side = h("div", { class: "seg2" },
    h("button", { type: "button", "aria-pressed": String(c.side === "req"), onclick: () => { c.side = "req"; c.diff = null; runCompare(); render(); } }, t("wd.request")),
    h("button", { type: "button", "aria-pressed": String(c.side === "resp"), onclick: () => { c.side = "resp"; c.diff = null; runCompare(); render(); } }, t("wd.response")));
  pane.appendChild(h("div", { class: "cmp-top" }, slot("A", "a"), slot("B", "b"),
    h("div", { class: "hbar" }, side,
      h("button", { type: "button", class: "pill sm", onclick: () => { [c.a, c.b] = [c.b, c.a]; c.diff = null; runCompare(); render(); } }, t("wd.swap")),
      h("button", { type: "button", class: "pill sm pri", disabled: !(c.a && c.b), onclick: runCompare }, t("wd.compare")))));
  if (!c.diff) { pane.appendChild(h("div", { class: "empty" }, t("wd.cmpHelp"))); return; }
  const d = c.diff;
  pane.appendChild(h("div", { class: "dbar" }, h("span", { class: "rp-meta" },
    d.same ? t("wd.cmpSame") : t("wd.cmpCounts", { a: d.added, r: d.removed }) + (d.rough ? " · " + t("wd.cmpRough") : ""))));
  const pre = h("pre", { class: "view diff" });
  let shown = 0;
  for (const l of d.lines) {
    if (shown > SHOW_MAX) { pre.appendChild(h("span", { class: "note" }, t("wd.cutShown", { n: d.lines.length + " lines" }))); break; }
    shown += l.text.length + 1;
    pre.appendChild(h("span", { class: "d" + (l.op === "+" ? " add" : l.op === "-" ? " del" : "") }, (l.op === "=" ? "  " : l.op + " ") + l.text + "\n"));
  }
  pane.appendChild(pre);
}

// ---- decoder ----------------------------------------------------------------

const DEC_OPS = [["Base64", "b64-enc", "b64-dec"], ["URL", "url-enc", "url-dec"], ["HTML", "html-enc", "html-dec"], ["Hex", "hex-enc", "hex-dec"]];

function toDecoder(text) {
  if (!text) { setStatus(t("wd.decSelect"), true); return; }
  W.dec.input = text; W.dec.out = null;
  showTab("decoder");
}

function renderDecoder(pane) {
  const D = W.dec;
  const ed = h("textarea", { class: "code dec-in", spellcheck: "false", placeholder: t("wd.decHint"), oninput: e => { D.input = e.target.value; } });
  ed.value = D.input;
  pane.appendChild(ed);
  const run = op => async () => {
    try { D.out = await wd.Decode(op, D.input); D.op = op; } catch (e) { D.out = null; setStatus(errText(e), true); }
    render();
  };
  const ops = h("div", { class: "dec-ops" });
  for (const [name, enc, dec] of DEC_OPS) {
    ops.appendChild(h("span", { class: "dec-grp" }, h("b", {}, name),
      h("button", { type: "button", class: "pill sm", onclick: run(enc) }, t("wd.encode")),
      h("button", { type: "button", class: "pill sm", onclick: run(dec) }, t("wd.decode"))));
  }
  ops.appendChild(h("span", { class: "dec-grp" }, h("b", {}, "JWT"), h("button", { type: "button", class: "pill sm", onclick: run("jwt") }, t("wd.decode"))));
  ops.appendChild(h("span", { class: "dec-grp rel" }, payloadButton(() => ed)));
  pane.appendChild(ops);
  if (!D.out) { pane.appendChild(h("div", { class: "empty" }, t("wd.decHelp"))); return; }
  const notes = (D.out.notes || []).map(n => h("span", { class: "mark" + (n === "alg-none" || n === "unsigned" ? " bad" : "") }, t("wd.decNote." + n)));
  pane.appendChild(h("div", { class: "dbar" }, ...notes, h("span", { class: "grow" }),
    h("button", { type: "button", class: "pill sm", onclick: () => { D.input = D.out.text; D.out = null; render(); } }, t("wd.decAgain")),
    h("button", { type: "button", class: "pill sm", onclick: () => navigator.clipboard.writeText(D.out.text).then(() => setStatus(t("wd.copied"))) }, t("wd.copy"))));
  pane.appendChild(h("pre", { class: "view" }, D.out.text));
}

// ---- site map ---------------------------------------------------------------

function siteTree() {
  const hosts = new Map();
  for (const s of W.rows) {
    if (!visible(s, true)) continue;
    const key = s.scheme + "://" + s.host;
    let node = hosts.get(key);
    if (!node) { node = { name: key, kids: new Map(), n: 0, last: 0, filter: s.host }; hosts.set(key, node); }
    node.n++;
    const path = s.path.split(/[?#]/)[0];
    let prefix = s.host;
    for (const part of path.split("/").filter(Boolean)) {
      prefix += "/" + part;
      let kid = node.kids.get(part);
      if (!kid) { kid = { name: part, kids: new Map(), n: 0, last: 0, filter: prefix }; node.kids.set(part, kid); }
      kid.n++; kid.last = s.id;
      node = kid;
    }
  }
  return hosts;
}

function renderSiteMap(pane) {
  const hosts = siteTree();
  pane.appendChild(h("div", { class: "hbar" }, h("span", { class: "rp-meta" }, t("wd.mapHelp"))));
  if (!hosts.size) { pane.appendChild(h("div", { class: "empty" }, t("wd.noRows"))); return; }
  const draw = (node, depth) => {
    const label = h("span", { class: "map-name", title: node.filter, onclick: e => {
      e.preventDefault();
      W.filter = node.filter; showTab("history");
      if (node.last) pick(node.last);
    } }, node.name, h("span", { class: "map-n" }, String(node.n)));
    if (!node.kids.size) return h("div", { class: "map-leaf" }, label);
    const open = W.mapOpen.has(node.filter) || depth === 0;
    const det = h("details", { open, ontoggle: e => { e.target.open ? W.mapOpen.add(node.filter) : W.mapOpen.delete(node.filter); } }, h("summary", {}, label));
    for (const kid of [...node.kids.values()].sort((a, b) => a.name.localeCompare(b.name))) det.appendChild(draw(kid, depth + 1));
    return det;
  };
  const box = h("div", { class: "map-tree" });
  for (const node of [...hosts.values()].sort((a, b) => a.name.localeCompare(b.name))) box.appendChild(draw(node, 0));
  pane.appendChild(box);
}

// ---- passive findings -------------------------------------------------------

function issuesArrived(list) {
  W.issues.push(...list);
  if (W.tab === "issues") render(); else tabBadges();
}

function renderIssues(pane) {
  const top = h("div", { class: "hbar" }, h("span", { class: "scope-help thin", style: { flex: "1" } }, t("wd.issHelp")));
  if (W.issues.length) top.appendChild(h("button", { type: "button", class: "pill sm", onclick: () => saveReport() }, t("wd.issReport")));
  pane.appendChild(top);
  if (!W.issues.length) { pane.appendChild(h("div", { class: "empty" }, t("wd.issNone"))); return; }
  const rank = { medium: 0, low: 1, info: 2 };
  const list = [...W.issues].sort((a, b) => rank[a.level] - rank[b.level] || a.id - b.id);
  const box = h("div", { class: "iss-list" });
  for (const f of list) {
    box.appendChild(h("div", { class: "iss" },
      h("span", { class: "lvl " + f.level }, t("wd.lvl." + f.level)),
      h("div", { class: "iss-main" },
        h("div", {}, h("b", {}, t("wd.iss." + f.kind)), f.kind === "idor" ? h("span", { class: "iss-hint", title: t("wd.issHintTip") }, t("wd.issHint")) : null, f.detail ? h("code", {}, f.detail) : null),
        h("div", { class: "rp-meta" }, t("wd.iss." + f.kind + ".d")),
        h("div", { class: "rp-meta ell" }, f.host + f.path.split("?")[0] + (f.count > 1 ? " · " + t("wd.issCount", { n: f.count }) : ""))),
      h("button", { type: "button", class: "pill sm", onclick: () => { W.filter = ""; showTab("history"); pick(f.entry); } }, t("wd.issShow"))));
  }
  pane.appendChild(box);
}

async function saveReport() {
  try {
    const name = await wd.ExportReport();
    if (name) setStatus(t("wd.issReportSaved", { n: name }));
  } catch (e) { setStatus(errText(e), true); }
}

// ---- HAR --------------------------------------------------------------------

function harMenu(bar) {
  const btn = h("button", { type: "button", class: "pill sm" }, "HAR ▾");
  btn.onclick = e => {
    e.stopPropagation();
    const old = bar.querySelector(".menu");
    if (old) { old.remove(); return; }
    const save = hide => async () => {
      menu.remove();
      const ids = W.rows.filter(s => visible(s)).map(s => s.id);
      if (!ids.length) { setStatus(t("wd.noRows"), true); return; }
      try { const p = await wd.ExportHAR(ids, hide); if (p) setStatus(t("wd.harSaved", { n: ids.length, p })); } catch (err) { setStatus(errText(err), true); }
    };
    const menu = h("div", { class: "menu top" },
      h("button", { type: "button", onclick: save(true) }, t("wd.harHidden"), h("small", {}, t("wd.harHiddenD"))),
      h("button", { type: "button", onclick: save(false) }, t("wd.harFull"), h("small", {}, t("wd.harFullD"))));
    bar.appendChild(menu);
    setTimeout(() => document.addEventListener("click", () => menu.remove(), { once: true }));
  };
  return btn;
}

// ---- dialogs (the browser is hidden while one is open: it is drawn on top) --

async function wdDialog(title, body, buttons) {
  W.modal = true; placeBrowser();
  try { return await dialog(title, body, buttons); } finally { W.modal = false; placeBrowser(); }
}

// ---- projects ---------------------------------------------------------------

function projectMenu(e) {
  e.stopPropagation();
  const top = document.querySelector(".wtop");
  const old = top.querySelector(".menu");
  if (old) { old.remove(); return; }
  const r = e.currentTarget.getBoundingClientRect();
  const menu = h("div", { class: "menu drop", style: { left: Math.max(8, r.left - 180) + "px" } },
    h("button", { type: "button", onclick: () => { menu.remove(); saveProject(); } }, t("wd.projSave"), h("small", {}, t("wd.projSaveD"))),
    h("button", { type: "button", onclick: () => { menu.remove(); openProject(); } }, t("wd.projOpen"), h("small", {}, t("wd.projOpenD"))));
  top.appendChild(menu);
  setTimeout(() => document.addEventListener("click", () => menu.remove(), { once: true }));
}

function pwField(label, auto) {
  const inp = h("input", { class: "field wide", type: "password", autocomplete: auto, spellcheck: "false" });
  return [h("label", { class: "flabel" }, label, inp), inp];
}

async function saveProject() {
  const [l1, p1] = pwField(t("wd.pw"), "new-password");
  const [l2, p2] = pwField(t("wd.pwAgain"), "new-password");
  const ok = await wdDialog(t("wd.projSave"), [h("p", { class: "soft" }, t("wd.projSaveText")), l1, l2, h("p", { class: "note" }, t("wd.projPwNote"))],
    [{ label: t("common.cancel"), value: false }, { label: t("wd.save"), pri: true, value: true }]);
  if (!ok) return;
  if (p1.value !== p2.value) { setStatus(t("wd.pwMismatch"), true); return; }
  if (p1.value && p1.value.length < 8) { setStatus(t("wd.pwShort"), true); return; }
  const ui = JSON.stringify({ reps: W.reps.map(r => ({ raw: r.raw, target: r.target })), cmp: { a: W.cmp.a, b: W.cmp.b, side: W.cmp.side } });
  try {
    const name = await wd.SaveProject(p1.value, ui);
    if (name) { W.project = name; setStatus(t(p1.value ? "wd.projSavedSealed" : "wd.projSaved", { n: name })); }
  } catch (e) { setStatus(errText(e), true); }
}

async function openProject() {
  if (W.rows.length) {
    const ok = await wdDialog(t("wd.projOpen"), h("p", { class: "soft" }, t("wd.projReplace", { n: W.rows.length })),
      [{ label: t("common.cancel"), value: false }, { label: t("wd.projOpen"), pri: true, value: true }]);
    if (!ok) return;
  }
  try {
    let r = await wd.OpenProject();
    while (r && r.needPassword) {
      const [l, p] = pwField(t("wd.pw"), "current-password");
      const ok = await wdDialog(t("wd.projLocked", { n: r.name }), [l], [{ label: t("common.cancel"), value: false }, { label: t("wd.projOpen"), pri: true, value: true }]);
      if (!ok) return;
      try { r = await wd.OpenProjectPassword(p.value); } catch (e) { setStatus(errText(e), true); }
    }
    if (!r || !r.name) return;
    await reloadSession(r.ui);
    W.project = r.name;
    setStatus(t("wd.projOpened", { n: r.name, c: r.entries }));
  } catch (e) { setStatus(errText(e), true); }
}

async function reloadSession(ui) {
  W.rows = []; W.byId.clear(); W.cur = 0; W.detail = null; W.held = []; W.intercept = false;
  W.cmp = { a: 0, b: 0, side: "resp", diff: null };
  const list = await wd.History();
  for (const s of list) { W.rows.push(s); W.byId.set(s.id, s); }
  W.issues = await wd.Issues();
  W.scope = await wd.Scope();
  W.rules = await wd.Rules(); W.rulesEdit = null;
  W.trusted = await wd.Trusted();
  if (ui && Array.isArray(ui.reps)) {
    W.reps = ui.reps.filter(r => r && typeof r.raw === "string").slice(0, 50).map(r => ({ n: W.repNext++, raw: r.raw, target: String(r.target || ""), resp: null, busy: false }));
    W.repCur = W.reps.length ? W.reps[0].n : 0;
  }
  if (ui && ui.cmp) Object.assign(W.cmp, { a: Number(ui.cmp.a) || 0, b: Number(ui.cmp.b) || 0, side: ui.cmp.side === "req" ? "req" : "resp" });
  render();
}

// ---- match and replace ------------------------------------------------------

const RULE_WHERE = ["req-head", "req-body", "resp-head", "resp-body"];

function renderRules(pane) {
  if (!W.rulesEdit) W.rulesEdit = W.rules.map(r => Object.assign({}, r));
  const list = W.rulesEdit;
  pane.appendChild(h("div", { class: "scope-help" }, t("wd.rulesHelp")));
  const box = h("div", { class: "rules" });
  if (!list.length) box.appendChild(h("div", { class: "empty sm" }, t("wd.rulesNone")));
  list.forEach((r, i) => {
    const where = h("select", { class: "field", onchange: e => { r.where = e.target.value; } },
      RULE_WHERE.map(w => h("option", { value: w, selected: r.where === w }, t("wd.where." + w))));
    box.appendChild(h("div", { class: "rule" },
      h("label", { class: "chk", title: t("wd.ruleOn") }, h("input", { type: "checkbox", checked: r.on, onchange: e => { r.on = e.target.checked; } })),
      where,
      h("input", { class: "field mono", value: r.match, placeholder: t("wd.ruleMatch"), spellcheck: "false", oninput: e => { r.match = e.target.value; } }),
      h("input", { class: "field mono", value: r.replace, placeholder: t("wd.ruleReplace"), spellcheck: "false", oninput: e => { r.replace = e.target.value; } }),
      h("label", { class: "chk", title: t("wd.ruleRegexD") }, h("input", { type: "checkbox", checked: r.regex, onchange: e => { r.regex = e.target.checked; } }), "RE2"),
      h("button", { type: "button", class: "ib sm", title: t("wd.ruleDel"), onclick: () => { list.splice(i, 1); render(); } }, "×")));
  });
  pane.appendChild(box);
  const changed = JSON.stringify(list) !== JSON.stringify(W.rules);
  pane.appendChild(h("div", { class: "acts" },
    h("button", { type: "button", class: "pill sm", onclick: () => { list.push({ on: true, where: "req-head", match: "", replace: "", regex: false, comment: "" }); render(); } }, t("wd.ruleAdd")),
    h("button", { type: "button", class: "pill sm pri", onclick: async () => {
      try { await wd.SetRules(list); W.rules = await wd.Rules(); W.rulesEdit = null; setStatus(t("wd.rulesSaved", { n: W.rules.filter(r => r.on).length })); render(); }
      catch (e) { setStatus(errText(e), true); }
    } }, t("wd.save")),
    changed ? h("button", { type: "button", class: "pill sm", onclick: () => { W.rulesEdit = null; render(); } }, t("wd.undo")) : null));
}

// ---- device certificates ----------------------------------------------------

function fpText(fp) { return (fp || "").toUpperCase().match(/.{2}/g)?.join(":") || ""; }

function certArrived(c) {
  if (!c || W.certs.some(x => x.host === c.host && x.fingerprint === c.fingerprint)) return;
  W.certs.push(c);
  renderCerts();
}

function renderCerts() {
  const bar = clear(document.getElementById("certBar"));
  for (const c of W.certs.slice(-3)) {
    const drop = () => { W.certs = W.certs.filter(x => x !== c); renderCerts(); };
    bar.appendChild(h("div", { class: "cert" },
      h("div", {}, h("b", {}, t("wd.certTitle", { h: c.host })), " ", h("span", { class: "rp-meta" }, c.reason)),
      h("div", { class: "rp-meta" }, t("wd.certFp"), " ", h("code", { class: "fp" }, fpText(c.fingerprint))),
      h("div", { class: "rp-meta ell", title: c.subject + " / " + c.issuer }, t("wd.certWho", { s: c.subject || "—", i: c.issuer || "—", d: new Date(c.notAfter).toISOString().slice(0, 10) })),
      h("div", { class: "acts flat" },
        h("button", { type: "button", class: "pill sm", onclick: () => trustCert(c, drop) }, t("wd.trust")),
        h("button", { type: "button", class: "pill sm", onclick: drop }, t("wd.dismiss")))));
  }
  setTimeout(placeBrowser, 0);
}

async function trustCert(c, drop) {
  const ok = await wdDialog(t("wd.trustTitle", { h: c.host }), [
    h("p", { class: "soft" }, t("wd.trustText")), h("div", { class: "fp" }, fpText(c.fingerprint)), h("p", { class: "note" }, t("wd.trustNote"))],
    [{ label: t("common.cancel"), value: false }, { label: t("wd.trust"), pri: true, value: true }]);
  if (!ok) return;
  try {
    await wd.TrustCert(c.host, c.fingerprint);
    W.trusted = await wd.Trusted();
    drop();
    setStatus(t("wd.trusted", { h: c.host }));
    wd.Reload();
  } catch (e) { setStatus(errText(e), true); }
}

// ---- WebSocket messages -----------------------------------------------------

function framesView(id) {
  const box = h("div", { class: "view frames" }, h("span", { class: "note" }, "…"));
  wd.Frames(id).then(list => {
    clear(box);
    const fs = list.frames || [];
    if (!fs.length) { box.appendChild(h("span", { class: "note" }, t("wd.noMessages"))); return; }
    if (list.count > fs.length) box.appendChild(h("div", { class: "note" }, t("wd.moreMessages", { n: list.count, k: fs.length })));
    for (const f of fs) {
      const tm = new Date(f.time).toTimeString().slice(0, 8);
      box.appendChild(h("div", { class: "frame" + (f.out ? " out" : " in") },
        h("span", { class: "fmeta" }, tm + " " + (f.out ? "→" : "←") + " " + f.op + " · " + size(f.len) + (f.cut ? " · " + t("wd.cut") : "")),
        h("span", { class: "ftext" + (f.binary ? " bin" : "") }, f.text)));
    }
  }).catch(e => { clear(box); box.appendChild(h("span", { class: "note" }, errText(e))); });
  return box;
}

const framesArrived = (() => {
  const timers = new Map();
  return (id, n) => {
    const s = W.byId.get(id);
    if (s) s.frames = n;
    if (!W.detail || W.detail.id !== id || W.side !== "ws" || timers.has(id)) return;
    timers.set(id, setTimeout(() => { timers.delete(id); if (W.detail && W.detail.id === id && W.side === "ws") renderDetail(); }, 500));
  };
})();

// ---- payloads from Cmdex's library -------------------------------------------

function payloadButton(getField) {
  const btn = h("button", { type: "button", class: "pill sm", title: t("wd.payloadsD"), onmousedown: e => e.preventDefault() }, t("wd.payloads") + " ▾");
  btn.onclick = async e => {
    e.stopPropagation();
    const holder = btn.parentElement;
    const old = holder.querySelector(".menu.pay");
    if (old) { old.remove(); return; }
    let list = [];
    try { list = (await cmdex("WebdexPayloads")) || []; } catch (err) { setStatus(errText(err), true); return; }
    const items = h("div", { class: "pay-list" });
    const fill = q => {
      clear(items);
      const f = q.toLowerCase();
      const shown = list.filter(p => !f || (p.name + " " + p.text + " " + (p.tags || []).join(" ")).toLowerCase().includes(f)).slice(0, 200);
      if (!list.length) { items.appendChild(h("div", { class: "note pad" }, t("wd.payloadsNone"))); return; }
      if (!shown.length) { items.appendChild(h("div", { class: "note pad" }, t("wd.payloadsNoMatch"))); return; }
      for (const p of shown) items.appendChild(h("button", { type: "button", onmousedown: ev => ev.preventDefault(), onclick: () => {
        const ta = getField();
        ta.focus();
        ta.setRangeText(p.text, ta.selectionStart, ta.selectionEnd, "end");
        ta.dispatchEvent(new Event("input"));
        menu.remove();
      } }, p.name, h("small", { class: "mono" }, p.text)));
    };
    const search = h("input", { class: "field", type: "search", placeholder: t("wd.payloadsFind"), spellcheck: "false", oninput: e2 => fill(e2.target.value.trim()) });
    const menu = h("div", { class: "menu pay", onclick: ev => ev.stopPropagation() }, search, items);
    fill("");
    holder.appendChild(menu);
    search.focus();
    setTimeout(() => document.addEventListener("click", () => menu.remove(), { once: true }));
  };
  return btn;
}

// ---- scope ------------------------------------------------------------------

function renderScope(pane) {
  pane.appendChild(h("div", { class: "scope-help" }, t("wd.scopeHelp1"), " ", h("code", {}, "example.com"), ", ", h("code", {}, "*.example.com"), ". ", t("wd.scopeHelp2")));
  const ed = h("textarea", { class: "code scope-ed", spellcheck: "false", placeholder: "app.lab.local\n*.example.com" });
  ed.value = W.scope.join("\n");
  pane.appendChild(ed);
  const save = async list => {
    try { await wd.SetScope(list); W.scope = await wd.Scope(); setStatus(t("wd.scopeSaved")); render(); } catch (e) { setStatus(errText(e), true); }
  };
  pane.appendChild(h("div", { class: "acts" },
    h("button", { type: "button", class: "pill sm pri", onclick: () => save(ed.value.split(/\s+/).filter(Boolean)) }, t("wd.save")),
    h("button", { type: "button", class: "pill sm", onclick: () => {
      try { const u = new URL(document.getElementById("addr").value); ed.value = (ed.value.trim() + "\n" + u.hostname).trim(); } catch (e) { setStatus(t("wd.noSite"), true); }
    } }, t("wd.addSite")),
    h("button", { type: "button", class: "pill sm", onclick: () => save([]) }, t("wd.recordAll"))));
  const hosts = Object.keys(W.trusted).sort();
  pane.appendChild(h("div", { class: "scope-help" }, h("b", {}, t("wd.trustedTitle")), " ", t("wd.trustedHelp")));
  if (!hosts.length) { pane.appendChild(h("div", { class: "empty sm" }, t("wd.trustedNone"))); return; }
  pane.appendChild(h("div", { class: "iss-list" }, hosts.map(host => h("div", { class: "iss" },
    h("div", { class: "iss-main" }, h("b", {}, host), h("code", { class: "fp" }, fpText(W.trusted[host]))),
    h("button", { type: "button", class: "pill sm", onclick: async () => {
      await wd.Untrust(host); W.trusted = await wd.Trusted(); setStatus(t("wd.untrusted", { h: host })); render();
    } }, t("wd.untrust"))))));
}
