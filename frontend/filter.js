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

  document.getElementById("saveBtn").addEventListener("click", save);
  document.getElementById("copyBtn").addEventListener("click", copy);
  document.getElementById("cats").addEventListener("click", catsPopover);
  document.getElementById("showOrig").addEventListener("change", e => {
    document.getElementById("panes").classList.toggle("one", !e.target.checked);
  });

  // "mask this too": select text in the original pane, a button appears
  document.getElementById("orig").addEventListener("mouseup", maskSelection);
  document.getElementById("orig").addEventListener("keyup", maskSelection);
}

function readFile(file) {
  if (file.size > 8 << 20) { setStatus(t("flt.tooBig"), true); return; }
  const r = new FileReader();
  r.onerror = () => setStatus(t("flt.readFail"), true);
  r.onload = async () => {
    try {
      const res = await flt.Read(file.name, String(r.result || ""));
      F.name = res.name;
      F.orig = res.text;
      F.extra = [];
      document.getElementById("work").hidden = false;
      document.getElementById("fileName").textContent = res.name + (res.note === "truncated" ? " · " + t("flt.truncated") : "");
      await refilter();
    } catch (e) {
      setStatus(errText(e), true);
    }
  };
  r.readAsText(file);
}

async function refilter() {
  if (F.busy) return;
  F.busy = true;
  try {
    const res = await flt.Filter(F.orig, [...F.off], F.extra);
    F.masked = res.masked;
    renderText("orig", F.orig);
    renderText("masked", res.masked);
    renderStats(res.stats, res.total);
    const has = F.orig.length > 0;
    document.getElementById("saveBtn").disabled = !has;
    document.getElementById("copyBtn").disabled = !has;
  } catch (e) {
    setStatus(errText(e), true);
  } finally {
    F.busy = false;
  }
}

// renderText fills a <pre> with text as text nodes only (never HTML).
function renderText(id, text) {
  const pre = document.getElementById(id);
  pre.textContent = text;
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

function maskSelection() {
  const sel = window.getSelection();
  const text = sel ? String(sel).trim() : "";
  removeMaskBtn();
  if (!text || text.length < 2 || text.length > 200 || /[\r\n]/.test(text)) return;
  const range = sel.getRangeAt(0).getBoundingClientRect();
  const btn = h("button", { type: "button", class: "maskbtn", id: "maskBtn" }, t("flt.maskThis"));
  btn.style.left = Math.max(8, range.left) + "px";
  btn.style.top = (range.top - 34) + "px";
  btn.addEventListener("mousedown", e => e.preventDefault());
  btn.addEventListener("click", () => {
    if (!F.extra.includes(text)) F.extra.push(text);
    removeMaskBtn();
    window.getSelection().removeAllRanges();
    refilter();
  });
  document.body.appendChild(btn);
}

function removeMaskBtn() {
  const b = document.getElementById("maskBtn");
  if (b) b.remove();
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

async function copy() {
  try {
    await navigator.clipboard.writeText(F.masked);
    setStatus(t("flt.copied"));
  } catch {
    // fallback: a hidden textarea
    const ta = h("textarea", { style: { position: "fixed", opacity: "0" } });
    ta.value = F.masked;
    document.body.appendChild(ta);
    ta.select();
    try { document.execCommand("copy"); setStatus(t("flt.copied")); } catch { setStatus(t("flt.copyFail"), true); }
    ta.remove();
  }
}
