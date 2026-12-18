// Start-up: settings, language, theme, views, update offer.

function showView(view) {
  App.view = view;
  for (const v of ["work", "collect", "library"]) document.getElementById("view-" + v).hidden = v !== view;
  document.querySelectorAll(".nav button").forEach(b => b.setAttribute("aria-current", b.dataset.view === view ? "page" : "false"));
  if (view === "collect") renderCollect();
  if (view === "library") renderLibrary();
  if (view === "work") {
    const s = Work.sessions.get(Work.active);
    if (s) requestAnimationFrame(() => { try { s.fit.fit(); } catch (e) {} });
  }
}

function setTheme(id) {
  App.theme = id;
  App.termTheme = applyTheme(id);
  for (const s of Work.sessions.values()) s.term.options.theme = App.termTheme;
  const box = clear(document.getElementById("themes"));
  box.setAttribute("aria-label", t("theme.label"));
  for (const th of THEMES) {
    box.appendChild(h("button", { type: "button", "aria-pressed": String(th.id === id), title: th.name[App.lang] || th.name.en, "aria-label": th.name[App.lang] || th.name.en, onclick: () => { setTheme(th.id); api.SetSetting("theme", th.id); } },
      h("span", { style: { background: `linear-gradient(135deg, ${th.v.bg} 0 50%, ${th.v.accent} 50% 100%)`, border: "1px solid " + th.v["line-3"] } })));
  }
}

async function setLang(lang) {
  await loadLang(lang);
  document.querySelectorAll("#langSeg button").forEach(b => b.setAttribute("aria-pressed", String(b.dataset.lang === lang)));
  document.getElementById("langSeg").setAttribute("aria-label", t("lang.label"));
  document.getElementById("q").placeholder = t("ask.placeholder");
  const db = document.getElementById("dbPath");
  db.textContent = t("status.db", { p: App.info.dbPath });
  db.title = App.info.defaults ? t("status.defaults", { p: App.info.defaults }) : "";
  setTheme(App.theme); // theme names are translated
  refreshProtection();
  relabelWork();
  if (App.view === "collect") renderCollect();
  if (App.view === "library") renderLibrary();
  refreshCount();
  relabelNotes();
}

function offerUpdate(r) {
  const b = document.getElementById("updateBtn");
  b.hidden = false;
  b.textContent = t("update.button", { v: r.version });
  b.onclick = () => installUpdate(r);
}

// installUpdate shows what the release brings and, on OK, downloads
// (checksum-verified) and installs it; Cmdex restarts.
async function installUpdate(r) {
  const b = document.getElementById("updateBtn");
  const ok = await dialog(t("update.title", { v: r.version }), [
    h("p", { class: "soft" }, t("update.text", { cur: App.info.version, v: r.version })),
    r.notes ? h("pre", { class: "preview", style: { maxHeight: "240px", overflow: "auto", color: "var(--text-2)" } }, r.notes) : null,
  ], [{ label: t("common.later"), value: false }, { label: t("update.install"), pri: true, value: true }]);
  if (!ok) return;
  b.hidden = false;
  b.onclick = () => installUpdate(r);
  b.disabled = true;
  b.textContent = t("update.downloading");
  setStatus(t("update.downloading"));
  try { await api.ApplyUpdate(); }
  catch (e) { setStatus(t("update.fail", { err: errText(e) }), true); b.disabled = false; b.textContent = t("update.button", { v: r.version }); }
}

// unlockFlow asks what the locked database needs: a new master password
// (no keychain), the master password, or what to do with a lost key.
async function unlockFlow(state) {
  for (;;) {
    if (state === "lost") {
      const v = await dialog(t("lock.lostTitle"), h("p", { class: "soft" }, t("lock.lostText", { p: App.info.dbPath })),
        [{ label: t("lock.retry"), value: "retry" }, { label: t("lock.fresh"), danger: true, value: "fresh" }]);
      if (v !== "fresh") return;
      if (await confirmDialog(t("lock.fresh"), t("lock.freshQ"), t("lock.fresh"), true)) {
        await api.StartNewLibrary().catch(e => setStatus(errText(e), true));
        return;
      }
      continue;
    }
    if (state === "create") {
      await dialog(t("lock.createTitle"), h("p", { class: "soft" }, t("lock.createText")), [{ label: t("common.ok"), pri: true, value: true }]);
      const a = await secureInput(t("lock.createTitle"), t("lock.newPassword"));
      if (a === null) continue;
      const b = await secureInput(t("lock.createTitle"), t("lock.again"));
      if (b === null) continue;
      if (a !== b) { await dialog(t("lock.createTitle"), h("p", { class: "soft" }, t("lock.differ")), [{ label: t("common.ok"), pri: true, value: true }]); continue; }
      try { await api.UnlockDatabase(a); return; }
      catch (e) { await dialog(t("lock.createTitle"), h("p", { class: "soft" }, errText(e)), [{ label: t("common.ok"), pri: true, value: true }]); continue; }
    }
    // the master password
    const pw = await secureInput(t("lock.title"), t("lock.password"));
    if (pw === null) {
      const v = await dialog(t("lock.title"), h("p", { class: "soft" }, t("lock.forgot")),
        [{ label: t("lock.retry"), pri: true, value: "retry" }, { label: t("lock.fresh"), danger: true, value: "fresh" }]);
      if (v === "fresh" && await confirmDialog(t("lock.fresh"), t("lock.freshQ"), t("lock.fresh"), true)) {
        await api.StartNewLibrary().catch(e => setStatus(errText(e), true));
        return;
      }
      continue;
    }
    try { await api.UnlockDatabase(pw); return; }
    catch (e) { await dialog(t("lock.title"), h("p", { class: "soft" }, errText(e)), [{ label: t("common.ok"), pri: true, value: true }]); }
  }
}

async function start() {
  App.info = await api.Init();
  App.theme = App.info.theme || "graphite";
  App.termTheme = applyTheme(App.theme);
  await loadLang(App.info.lang || "en");
  document.getElementById("ver").textContent = App.info.version === "dev" ? "dev" : "v" + App.info.version;
  document.getElementById("env").textContent = `${App.info.hostname} · ${App.info.os === "windows" ? "Windows" : "Linux"}`;
  document.querySelectorAll(".nav button[data-view]").forEach(b => b.addEventListener("click", () => showView(b.dataset.view)));
  document.querySelectorAll("#langSeg button").forEach(b => b.addEventListener("click", async () => { await api.SetSetting("lang", b.dataset.lang).catch(e => setStatus(errText(e), true)); App.info = await api.Init().catch(() => App.info); setLang(b.dataset.lang); }));
  if (App.info.locked) { // the database waits for its key: nothing else starts before
    await unlockFlow(App.info.locked);
    location.reload();
    return;
  }
  if (App.info.dbError) {
    await dialog(t("db.errorTitle"), h("p", { class: "soft" }, t("db.errorText", { err: App.info.dbError, p: App.info.dbPath })), [{ label: t("common.ok"), pri: true, value: true }]);
  }
  initWork();
  initProtection();
  initNotes();
  initWebdex();
  initFilter();
  await setLang(App.lang);
  showView("work");
  refreshCollectBadge();
  window.runtime.EventsOn("collect:new", () => { refreshCollectBadge(); if (App.view === "collect") renderCollect(); });
  window.runtime.EventsOn("collect:merged", n => { setStatus(t("collect.autoMerged", { n })); refreshCollectBadge(); if (App.view === "collect") renderCollect(); });
  window.runtime.EventsOn("update:available", offerUpdate);
  openLocal(); // a ready shell, like any terminal
  offerToolPacks();
}

window.addEventListener("DOMContentLoaded", () => {
  start().catch(e => { document.body.textContent = "Cmdex failed to start: " + errText(e); });
});

// Webdex, the web testing window (cmdex --webdex), opens from the menu. It
// may paste a request into the terminal as a command (never pressing Enter)
// and add lines to the masked log; nothing else of Cmdex is open to it.
function initWebdex() {
  const b = document.getElementById("webdexBtn");
  if (App.info.os !== "windows") return; // its browser is Windows-only for now
  b.hidden = false;
  b.title = t("webdex.open");
  b.addEventListener("click", async () => {
    try { await api.OpenWebdex(); } catch (e) { setStatus(t("webdex.fail") + ": " + errText(e), true); }
  });
  window.runtime.EventsOn("webdex:state", (on, failed) => {
    b.classList.toggle("on", !!on);
    if (failed) setStatus(t("webdex.fail"), true);
  });
  window.runtime.EventsOn("webdex:paste", (line, secrets) => {
    showView("work");
    runLine(line, 0, Array.isArray(secrets) ? secrets : []);
  });
}

// The file-filter window (cmdex --filter): drag in a text file, mask it with
// the same rules as the terminal log, save or copy the masked copy. It works
// on Windows and Linux (no browser needed).
function initFilter() {
  const b = document.getElementById("filterBtn");
  b.hidden = false;
  b.title = t("filter.open");
  b.addEventListener("click", async () => {
    try { await api.OpenFilter(); } catch (e) { setStatus(t("filter.fail") + ": " + errText(e), true); }
  });
  window.runtime.EventsOn("filter:state", (on, failed) => {
    b.classList.toggle("on", !!on);
    if (failed) setStatus(t("filter.fail"), true);
  });
}
