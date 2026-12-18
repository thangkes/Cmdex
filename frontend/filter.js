// The file-filter window (filter.html): drag in a text file, see it masked
// next to the original, save the masked text or copy it.
//
// flt.X(...) calls this window's own service (masking in this process; the
// original text stays here, in memory). cmdex(...) asks the Cmdex that
// opened the window for the masking configuration, once.
//
// The original text is shown only in this window and never saved. Only the
// masked text is written to a file or copied.

const flt = new Proxy({}, { get: (_, name) => (...args) => window.go.filter.Service[name](...args) });

async function cmdex(method, ...args) {
  const r = await window.go.viewer.Bridge.Call(method, JSON.stringify(args));
  return r === "" ? null : JSON.parse(r);
}

const F = {
  started: false,
  name: "",       // original file base name
  orig: "",       // original text (memory only)
  masked: "",     // last masked result
  cats: [],       // [{cat, on}] defaults from the main window
  off: new Set(), // categories turned off here (temporary)
  extra: [],      // exact strings the user asked to "mask too"
  busy: false,
};

const CAT_ORDER = ["secret", "key", "ip", "mac", "email", "serial", "user", "host", "domain"];

// reMasked finds the masked parts of a line so they can be highlighted: the
// hidden mark (••••••) and pseudonyms like IP-1, HOST-2, SN-3. Same shapes as
// the shared log window.
const reMasked = /(••••••|\b[A-Z][A-Z0-9]*(?:-[A-Z0-9]+)*-\d+\b)/g;

window.addEventListener("DOMContentLoaded", () => {
  applyTheme("graphite");
  window.runtime.EventsOn("view", m => { if (m.t === "hello") hello(m); if (m.t === "focus") window.focus(); });
  wire();
  window.go.viewer.Bridge.Ready();
});

async function hello(m) {
  App.theme = m.theme || "graphite";
  applyTheme(App.theme);
  const lang = m.lang === "vi" ? "vi" : "en";
  if (lang !== App.lang || !Object.keys(App.dict || {}).length) await loadLang(lang);
  if (F.started) return;
  F.started = true;
  try {
    const cfg = await cmdex("FilterConfig");
    await flt.Load(cfg); // hands the config to the service
    F.cats = (cfg.cats || []).slice();
  } catch (e) {
    setStatus(errText(e), true);
  }
}

function wire() {
  const drop = document.getElementById("drop");
  const fileInput = document.getElementById("file");
  document.getElementById("openBtn").addEventListener("click", () => fileInput.click());
  fileInput.addEventListener("change", () => { if (fileInput.files[0]) readFile(fileInput.files[0]); fileInput.value = ""; });

  // drag-and-drop anywhere on the window
  ["dragenter", "dragover"].forEach(ev => document.addEventListener(ev, e => {
    e.preventDefault(); drop.classList.add("over");
  }));
  ["dragleave", "drop"].forEach(ev => document.addEventListener(ev, e => {
    e.preventDefault();
    if (ev === "dragleave" && e.relatedTarget) return;
    drop.classList.remove("over");
  }));
  document.addEventListener("drop", e => {
    const f = e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files[0];
    if (f) readFile(f);
  });

  // paste text: as the box gets content, hide the file drop zone (and vice
  // versa), so only the way being used is shown
  const paste = document.getElementById("pasteText");
  const pasteBtn = document.getElementById("pasteBtn");
  paste.addEventListener("input", () => {
    const has = paste.value.trim().length > 0;
    pasteBtn.disabled = !has;
    document.getElementById("intake").classList.toggle("pasting", has);
  });
  paste.addEventListener("keydown", e => {
    if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) { e.preventDefault(); filterPasted(); }
  });
  pasteBtn.addEventListener("click", filterPasted);

  document.getElementById("saveBtn").addEventListener("click", save);
  document.getElementById("copyBtn").addEventListener("click", copy);
  document.getElementById("cats").addEventListener("click", catsPopover);
  document.getElementById("clearBtn").addEventListener("click", clearSession);
  document.getElementById("showOrig").addEventListener("change", e => {
    document.getElementById("panes").classList.toggle("one", !e.target.checked);
  });

  // right-click a selection in either pane: Copy or Masking
  for (const id of ["orig", "masked"]) {
    document.getElementById(id).addEventListener("contextmenu", onContext);
  }
  // close the menu on any click elsewhere or on Escape
  document.addEventListener("mousedown", e => { if (!e.target.closest(".selmenu")) closeMenu(); });
  document.addEventListener("keydown", e => { if (e.key === "Escape") closeMenu(); });
}

function readFile(file) {
  if (file.size > 8 << 20) { setStatus(t("flt.tooBig"), true); return; }
  const r = new FileReader();
  r.onerror = () => setStatus(t("flt.readFail"), true);
  r.onload = () => loadText(file.name, String(r.result || ""));
  r.readAsText(file);
}

// filterPasted takes the text pasted into the box and masks it like a file.
function filterPasted() {
  const text = document.getElementById("pasteText").value;
  if (!text.trim()) return;
  loadText("pasted.txt", text);
}

// loadText checks a piece of text (from a file or pasted) and shows it masked.
// A new input drops everything from the previous one.
async function loadText(name, text) {
  try {
    const res = await flt.Read(name, text);
    F.name = res.name;
    F.orig = res.text;
    F.extra = [];
    F.off = new Set();
    closeMenu();
    document.body.classList.add("has-file");
    document.getElementById("work").hidden = false;
    document.getElementById("clearBtn").hidden = false;
    document.getElementById("fileName").textContent = res.name + (res.note === "truncated" ? " · " + t("flt.truncated") : "");
    await refilter();
  } catch (e) {
    setStatus(errText(e), true);
  }
}

// clearSession forgets the loaded file and returns to the empty state, so a
// different file can be dropped cleanly.
function clearSession() {
  F.name = ""; F.orig = ""; F.masked = ""; F.extra = []; F.off = new Set();
  closeMenu();
  document.body.classList.remove("has-file");
  document.getElementById("work").hidden = true;
  document.getElementById("clearBtn").hidden = true;
  document.getElementById("fileName").textContent = "";
  renderText("orig", "");
  clear(document.getElementById("masked"));
  document.getElementById("stats").textContent = "";
  // reset the paste box and show both intake options again
  const paste = document.getElementById("pasteText");
  paste.value = "";
  document.getElementById("pasteBtn").disabled = true;
  document.getElementById("intake").classList.remove("pasting");
}

async function refilter() {
  if (F.busy) { F.pending = true; return; }
  F.busy = true;
  try {
    const res = await flt.Filter(F.orig, [...F.off], F.extra);
    F.masked = res.masked;
    renderText("orig", F.orig);
    renderMasked(res.masked);
    renderStats(res.stats, res.total);
    const has = F.orig.length > 0;
    document.getElementById("saveBtn").disabled = !has;
    document.getElementById("copyBtn").disabled = !has;
  } catch (e) {
    setStatus(errText(e), true);
  } finally {
    F.busy = false;
    if (F.pending) { F.pending = false; refilter(); }
  }
}

// renderText fills a <pre> with text as text nodes only (never HTML).
function renderText(id, text) {
  document.getElementById(id).textContent = text;
}

// renderMasked fills the masked pane, wrapping each masked part in a
// highlighted span. Everything is added as text nodes or plain spans, never
// as HTML, so file content cannot inject markup.
function renderMasked(text) {
  const pre = clear(document.getElementById("masked"));
  let last = 0;
  reMasked.lastIndex = 0;
  for (const m of text.matchAll(reMasked)) {
    if (m.index > last) pre.appendChild(document.createTextNode(text.slice(last, m.index)));
    pre.appendChild(h("span", { class: "mk" }, m[0]));
    last = m.index + m[0].length;
  }
  if (last < text.length) pre.appendChild(document.createTextNode(text.slice(last)));
}

function renderStats(stats, total) {
  const el = document.getElementById("stats");
  clear(el);
  if (!total) { el.textContent = t("flt.nothing"); return; }
  const parts = [];
  for (const cat of CAT_ORDER) {
    if (stats[cat]) parts.push(stats[cat] + " " + t("mask.cat." + cat));
  }
  // any category not in the fixed order (user rule labels), and "text"
  for (const k of Object.keys(stats)) {
    if (!CAT_ORDER.includes(k)) parts.push(stats[k] + " " + (k === "text" ? t("mask.cat.text") : k));
  }
  el.textContent = t("flt.hid", { n: total }) + (parts.length ? " — " + parts.join(", ") : "");
}

// ---- right-click menu (Copy / Masking) --------------------------------------

function onContext(e) {
  const sel = window.getSelection();
  const text = sel ? String(sel) : "";
  if (!text.trim()) { closeMenu(); return; } // no selection: let the default menu be
  e.preventDefault();
  const trimmed = text.trim();
  const canMask = trimmed.length >= 2 && trimmed.length <= 2000 && !/[\r\n]/.test(trimmed);
  showMenu(e.clientX, e.clientY, text, trimmed, canMask);
}

function showMenu(x, y, raw, trimmed, canMask) {
  closeMenu();
  const menu = h("div", { class: "selmenu", id: "selMenu" });
  const copyItem = h("button", { type: "button", class: "selitem" }, t("flt.copySel"));
  copyItem.addEventListener("click", async () => { closeMenu(); await copyText(raw); });
  menu.appendChild(copyItem);
  const maskItem = h("button", { type: "button", class: "selitem" + (canMask ? "" : " off") }, t("flt.maskThis"));
  if (canMask) {
    maskItem.addEventListener("click", () => {
      closeMenu();
      if (!F.extra.includes(trimmed)) F.extra.push(trimmed);
      window.getSelection().removeAllRanges();
      refilter();
    });
  }
  menu.appendChild(maskItem);
  document.body.appendChild(menu);
  // keep the menu on screen
  const r = menu.getBoundingClientRect();
  menu.style.left = Math.min(x, window.innerWidth - r.width - 8) + "px";
  menu.style.top = Math.min(y, window.innerHeight - r.height - 8) + "px";
}

function closeMenu() {
  const m = document.getElementById("selMenu");
  if (m) m.remove();
}

function catsPopover() {
  if (document.getElementById("catsPop")) { closePop(); return; }
  const list = h("div", { class: "catspop", id: "catsPop" });
  for (const c of F.cats) {
    const cb = h("input", { type: "checkbox", checked: !F.off.has(c.cat) && c.on });
    cb.addEventListener("change", () => {
      // off = turned off here; a category off by default stays off
      if (cb.checked) F.off.delete(c.cat); else F.off.add(c.cat);
      refilter();
    });
    list.appendChild(h("label", { class: "catrow" }, cb, h("span", {}, t("mask.cat." + c.cat))));
  }
  if (F.extra.length) {
    const clearEx = h("button", { type: "button", class: "linkbtn" }, t("flt.clearExtra", { n: F.extra.length }));
    clearEx.addEventListener("click", () => { F.extra = []; closePop(); refilter(); });
    list.appendChild(h("div", { class: "catsep" }));
    list.appendChild(clearEx);
  }
  document.body.appendChild(list);
  const r = document.getElementById("cats").getBoundingClientRect();
  list.style.right = Math.max(8, window.innerWidth - r.right) + "px";
  list.style.top = (r.bottom + 6) + "px";
  setTimeout(() => document.addEventListener("mousedown", popOutside), 0);
}

function popOutside(e) {
  const pop = document.getElementById("catsPop");
  if (pop && !pop.contains(e.target) && e.target.id !== "cats") closePop();
}

function closePop() {
  const pop = document.getElementById("catsPop");
  if (pop) pop.remove();
  document.removeEventListener("mousedown", popOutside);
}

async function save() {
  try {
    const name = await nameFor();
    const path = await flt.Save(name, F.masked);
    if (path) setStatus(t("flt.saved", { path }));
  } catch (e) {
    setStatus(errText(e), true);
  }
}

// nameFor builds the suggested save name server-side (base.masked.ext).
async function nameFor() {
  try { return await flt.SaveNameFor(F.name); } catch { return (F.name || "filtered") + ".masked.txt"; }
}

function copy() { copyText(F.masked).then(ok => { if (ok) setStatus(t("flt.copied")); }); }

// copyText copies text to the clipboard, with a textarea fallback. Returns
// whether it succeeded (and shows its own error toast if not).
async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    const ta = h("textarea", { style: { position: "fixed", opacity: "0" } });
    ta.value = text;
    document.body.appendChild(ta);
    ta.select();
    let ok = false;
    try { ok = document.execCommand("copy"); } catch { ok = false; }
    ta.remove();
    if (!ok) setStatus(t("flt.copyFail"), true);
    return ok;
  }
}
