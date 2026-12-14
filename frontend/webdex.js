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
  scope: [],
};

const SECRET_HEADERS = new Set(["cookie", "set-cookie", "authorization", "proxy-authorization", "x-api-key", "x-auth-token", "x-csrf-token", "x-xsrf-token", "api-key"]);
const TABS = ["history", "intercept", "repeater", "scope"];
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
    const box = W.detached ? [0, 0, 0, 0] : [Math.round(r.left * k), Math.round(r.top * k), Math.round(r.width * k), Math.round(r.height * k)];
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
    const b = h("button", { type: "button", class: "wtab", role: "tab", "aria-selected": String(W.tab === name), onclick: () => showTab(name) },
      t("wd.tab." + name));
    if (name === "intercept") b.appendChild(h("span", { class: "n" }, W.held.length ? String(W.held.length) : ""));
    tabs.appendChild(b);
  }
  const pane = clear(document.getElementById("pane"));
  ({ history: renderHistory, intercept: renderIntercept, repeater: renderRepeater, scope: renderScope })[W.tab](pane);
  statusBar();
  document.getElementById("icBtn").classList.toggle("on", W.intercept);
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

function visible(s) {
  if (W.hideStatic && ["image", "style", "font"].includes(s.resource)) return false;
  if (!W.filter) return true;
  const f = W.filter.toLowerCase();
  return (s.method + " " + s.host + s.path + " " + s.status + " " + (s.note || "")).toLowerCase().includes(f);
}

function renderHistory(pane) {
  const filter = h("input", { class: "field", type: "search", value: W.filter, placeholder: t("wd.filter"), spellcheck: "false",
    oninput: debounce(e => { W.filter = e.target.value.trim(); fillRows(); }, 150) });
  const hide = h("label", { class: "chk" }, h("input", { type: "checkbox", checked: W.hideStatic, onchange: e => { W.hideStatic = e.target.checked; fillRows(); } }), t("wd.hideStatic"));
  const clr = h("button", { type: "button", class: "pill sm", onclick: async () => {
    await wd.ClearHistory(); W.rows = []; W.byId.clear(); W.cur = 0; W.detail = null; render();
  } }, t("wd.clear"));
  pane.appendChild(h("div", { class: "hbar" }, filter, hide, clr));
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
  try { W.detail = await wd.Detail(id); } catch (e) { W.detail = null; setStatus(errText(e), true); }
  renderDetail();
}

function renderDetail() {
  const box = document.getElementById("detail");
  if (!box) return;
  clear(box);
  const d = W.detail;
  if (!d) { box.appendChild(h("div", { class: "empty" }, W.rows.length ? t("wd.pickRow") : t("wd.noRows"))); return; }
  const seg = h("div", { class: "seg2" },
    h("button", { type: "button", "aria-pressed": String(W.side === "req"), onclick: () => { W.side = "req"; renderDetail(); } }, t("wd.request")),
    h("button", { type: "button", "aria-pressed": String(W.side === "resp"), onclick: () => { W.side = "resp"; renderDetail(); } }, t("wd.response")));
  const pretty = h("label", { class: "chk" }, h("input", { type: "checkbox", checked: W.pretty, onchange: e => { W.pretty = e.target.checked; renderDetail(); } }), t("wd.pretty"));
  box.appendChild(h("div", { class: "dbar" }, seg, h("span", { class: "grow" }), d.note ? h("span", { class: "rp-meta" }, d.note) : null, pretty));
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
  if (ids) bar.appendChild(h("button", { type: "button", class: "pill sm", onclick: async () => {
    try { await cmdex("WebdexLog", await wd.LogLines(ids)); setStatus(t("wd.logged")); } catch (err) { setStatus(errText(err), true); }
  } }, t("wd.toLog")));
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
  pane.appendChild(h("div", { class: "hbar" }, h("span", { class: "rp-meta" }, t("wd.target")), target, send));
  const ed = h("textarea", { class: "code", spellcheck: "false", oninput: e => { cur.raw = e.target.value; } });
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

// ---- scope ------------------------------------------------------------------

function renderScope(pane) {
  pane.appendChild(h("div", { class: "scope-help" }, t("wd.scopeHelp1"), " ", h("code", {}, "example.com"), ", ", h("code", {}, "*.example.com"), ". ", t("wd.scopeHelp2")));
  const ed = h("textarea", { class: "code", spellcheck: "false", placeholder: "app.lab.local\n*.example.com" });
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
}
