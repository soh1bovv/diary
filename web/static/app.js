// Дневник жизни — небольшой vanilla JS: диалоги, тосты, формы и обновление без перезагрузки.
(function () {
  "use strict";

  const csrf = () => (document.querySelector('meta[name="csrf"]') || {}).content || "";
  const $ = (sel, root) => (root || document).querySelector(sel);
  const $$ = (sel, root) => Array.from((root || document).querySelectorAll(sel));

  // ---------- Запросы ----------
  async function post(url, body) {
    // Обычные формы отправляем как urlencoded; multipart — только если есть файлы.
    if (body instanceof FormData && !Array.from(body.values()).some((v) => v instanceof File)) {
      body = new URLSearchParams(body);
    }
    const res = await fetch(url, {
      method: "POST",
      headers: { "X-Requested-With": "fetch", "X-CSRF-Token": csrf() },
      body: body || new FormData(),
      credentials: "same-origin",
    });
    let data;
    try { data = await res.json(); } catch (e) { data = { ok: false, error: res.status === 403 ? "Форма устарела. Обновите страницу." : "Не удалось сохранить. Попробуйте ещё раз" }; }
    return data;
  }

  async function getFragment(url) {
    const res = await fetch(url, { headers: { "X-Requested-With": "fetch", "X-Partial": "1" }, credentials: "same-origin" });
    if (res.status === 401) { location.href = "/login"; return null; }
    if (!res.ok) throw new Error("HTTP " + res.status);
    return res.text();
  }

  // Обновляет основную часть страницы без перезагрузки.
  async function refresh(url) {
    const main = $("#main");
    if (!main) return;
    const target = url || location.pathname + location.search;
    try {
      const html = await getFragment(target);
      if (html == null) return;
      main.innerHTML = html;
      if (url && url !== location.pathname + location.search) history.pushState({}, "", url);
      const page = $(".page", main);
      if (page && page.dataset.title) document.title = page.dataset.title + " · Дневник жизни";
      init(main);
    } catch (e) {
      location.reload();
    }
  }

  // Обрабатывает ответ сервера на POST.
  async function handle(data, form) {
    if (!data.ok) {
      if (data.redirect) { location.href = data.redirect; return; }
      const box = form && $("[data-error]", form);
      if (box) { box.textContent = data.error || "Ошибка"; box.hidden = false; }
      else toast(data.error || "Ошибка");
      return;
    }
    if (data.dialog) { await openDialog(data.dialog); }
    else closeDialog();
    if (data.redirect) {
      if (data.toast) sessionStorage.setItem("diary-toast", JSON.stringify({ text: data.toast, undo: data.undo || "" }));
      location.href = data.redirect;
      return;
    }
    await refresh();
    if (data.toast) toast(data.toast, data.undo);
  }

  // ---------- Тост ----------
  let toastTimer;
  function toast(text, undoURL) {
    const box = $("#toast");
    if (!box) return;
    box.innerHTML = "";
    const el = document.createElement("div");
    el.className = "toast-x";
    const span = document.createElement("span");
    span.textContent = undoURL ? text + "." : text;
    el.appendChild(span);
    if (undoURL) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "btn";
      b.textContent = "Отменить";
      b.addEventListener("click", async () => {
        box.innerHTML = "";
        const d = await post(undoURL);
        if (d.ok) { await refresh(); toast(d.toast || "Запись восстановлена"); }
        else toast(d.error || "Не удалось отменить");
      });
      el.appendChild(b);
    }
    box.appendChild(el);
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { box.innerHTML = ""; }, 6000);
  }

  // ---------- Диалог ----------
  let opener = null;
  function dlg() { return $("#dlg"); }
  async function openDialog(url) {
    const d = dlg();
    if (!d) { location.href = url; return; }
    let html;
    try { html = await getFragment(url); } catch (e) { toast("Не удалось открыть форму"); return; }
    if (html == null) return;
    showDialogHTML(html);
  }
  function showDialogHTML(html) {
    const d = dlg();
    if (!d.open) opener = document.activeElement;
    $(".dlg-body", d).innerHTML = html;
    if (!d.open) d.showModal();
    init(d);
    const first = $("[autofocus]", d) || $("input:not([type=hidden]):not([type=radio]):not([type=checkbox]), textarea, select", d) || $("button", d);
    if (first) first.focus();
  }
  function closeDialog() {
    const d = dlg();
    if (d && d.open) d.close();
  }
  function onDialogClosed() {
    const d = dlg();
    $(".dlg-body", d).innerHTML = "";
    if (opener && document.contains(opener)) opener.focus();
    opener = null;
  }

  function confirmDialog(title, text, okLabel) {
    return new Promise((resolve) => {
      const wrap = document.createElement("div");
      wrap.innerHTML = '<div class="dlg-head"><h2 id="dlg-title"></h2></div><p class="confirm-text"></p>' +
        '<div class="btn-row"><button type="button" class="btn btn-danger" data-ok></button><button type="button" class="btn btn-outline-primary" data-cancel>Отмена</button></div>';
      $("h2", wrap).textContent = title;
      const p = $(".confirm-text", wrap);
      if (text) p.textContent = text; else p.remove();
      $("[data-ok]", wrap).textContent = okLabel || "Удалить";
      showDialogHTML(wrap.innerHTML);
      const d = dlg();
      let done = false;
      const finish = (v) => { if (done) return; done = true; d.removeEventListener("close", onClose); resolve(v); };
      const onClose = () => finish(false);
      d.addEventListener("close", onClose);
      $("[data-ok]", d).addEventListener("click", () => finish(true));
      $("[data-cancel]", d).addEventListener("click", () => { finish(false); closeDialog(); });
      $("[data-cancel]", d).focus();
    });
  }

  // ---------- Формы: подсказка «чего не хватает» ----------
  function joinRu(parts) {
    if (parts.length <= 1) return parts.join("");
    return parts.slice(0, -1).join(", ") + " и " + parts[parts.length - 1];
  }
  function filled(el) {
    if (el.matches("[data-group]")) return !!$("input:checked", el);
    if (el.type === "checkbox") return el.checked;
    return (el.value || "").trim() !== "";
  }
  function validate(form) {
    const missing = [];
    $$("[data-need]", form).forEach((el) => { if (!el.disabled && !filled(el)) missing.push(el.dataset.need); });
    const btn = $("[data-save]", form) || $("button[type=submit]", form);
    const hint = $("[data-hint]", form);
    if (btn) btn.disabled = missing.length > 0;
    if (hint) {
      const s = joinRu(missing);
      hint.textContent = s ? s.charAt(0).toUpperCase() + s.slice(1) : "";
    }
  }
  function initForms(root) {
    $$("form[data-validate]", root).forEach((f) => {
      if (f.dataset.bound) return;
      f.dataset.bound = "1";
      f.addEventListener("input", () => validate(f));
      f.addEventListener("change", () => validate(f));
      validate(f);
    });
  }

  // <select data-other="id">: при выборе «other» показывает и включает поле с ручным вводом.
  function initOther(root) {
    $$("select[data-other]", root).forEach((sel) => {
      const target = document.getElementById(sel.dataset.other);
      if (!target) return;
      const sync = () => {
        const on = sel.value === "other";
        target.hidden = !on;
        $$("input", target).forEach((i) => (i.disabled = !on));
      };
      if (!sel.dataset.bound) {
        sel.dataset.bound = "1";
        sel.addEventListener("change", () => { sync(); const f = sel.closest("form[data-validate]"); if (f) validate(f); });
      }
      sync();
    });
  }

  // Лента месяца: фильтр-чипы и «Показать ещё N».
  function applyFeed(box) {
    const kind = box.dataset.kind || "";
    const limit = parseInt(box.dataset.limit || "5", 10);
    const expanded = box.dataset.expanded === "1";
    const items = $$("[data-feed-list] > li", box).filter((li) => !kind || li.dataset.kind === kind);
    $$("[data-feed-list] > li", box).forEach((li) => (li.hidden = true));
    items.forEach((li, i) => (li.hidden = !expanded && i >= limit));
    const more = $("[data-feed-more]", box);
    const rest = items.length - limit;
    if (more) { more.hidden = expanded || rest <= 0; more.textContent = "Показать ещё " + rest; }
    const empty = $("[data-feed-empty]", box);
    if (empty) empty.hidden = items.length > 0;
  }
  function initFeed(root) {
    $$("[data-feed]", root).forEach((box) => {
      if (!box.dataset.bound) {
        box.dataset.bound = "1";
        box.addEventListener("click", (e) => {
          const chip = e.target.closest("[data-feed-filter]");
          if (chip) {
            box.dataset.kind = chip.dataset.feedFilter;
            box.dataset.expanded = "";
            $$("[data-feed-filter]", box).forEach((c) => { const on = c === chip; c.classList.toggle("on", on); c.setAttribute("aria-pressed", on ? "true" : "false"); });
            applyFeed(box);
          }
          if (e.target.closest("[data-feed-more]")) { box.dataset.expanded = "1"; applyFeed(box); }
        });
      }
      applyFeed(box);
    });
  }

  // ---------- Инициализация фрагментов ----------
  function init(root) {
    initFeed(root || document);
    initOther(root || document);
    initForms(root || document);
    $$("[data-autoclick]", root).forEach((el) => { el.removeAttribute("data-autoclick"); el.click(); });
    document.dispatchEvent(new CustomEvent("diary:init", { detail: root || document }));
  }

  // ---------- Делегированные события ----------
  document.addEventListener("submit", async (e) => {
    const f = e.target;
    if (!f.matches("form[data-ajax]")) return;
    e.preventDefault();
    if (f.matches("[data-validate]")) { validate(f); const b = $("[data-save]", f) || $("button[type=submit]", f); if (b && b.disabled) return; }
    const err = $("[data-error]", f);
    if (err) err.hidden = true;
    const btns = $$("button[type=submit]", f);
    btns.forEach((b) => (b.disabled = true));
    try {
      const data = await post(f.action, new FormData(f));
      await handle(data, f);
    } finally {
      btns.forEach((b) => (b.disabled = false));
      if (document.contains(f) && f.matches("[data-validate]")) validate(f);
    }
  });

  document.addEventListener("click", async (e) => {
    // Закрыть открытые меню <details> при клике вне.
    $$("details.menu-wrap[open], details.usermenu[open]").forEach((d) => { if (!d.contains(e.target)) d.open = false; });

    const t = e.target.closest("[data-dialog],[data-post],[data-close],[data-href],[data-tab],[data-more]");
    if (!t) return;
    if (t.matches("[data-close]")) { e.preventDefault(); closeDialog(); return; }
    if (t.matches("[data-dialog]")) {
      e.preventDefault();
      const menu = t.closest("details");
      if (menu) menu.open = false;
      await openDialog(t.dataset.dialog);
      return;
    }
    if (t.matches("[data-post]")) {
      e.preventDefault();
      const menu = t.closest("details");
      if (menu) menu.open = false;
      if (t.dataset.confirm) {
        const ok = await confirmDialog(t.dataset.confirm, t.dataset.confirmText, t.dataset.confirmOk);
        if (!ok) return;
      }
      const fd = new FormData();
      Object.keys(t.dataset).forEach((k) => { if (k.startsWith("field")) fd.append(k.slice(5).toLowerCase(), t.dataset[k]); });
      t.disabled = true;
      try { await handle(await post(t.dataset.post, fd)); } finally { t.disabled = false; }
      return;
    }
    if (t.matches("[data-tab]")) {
      // Клиентские переключатели: <div data-tabs> с кнопками data-tab="id" и панелями id.
      e.preventDefault();
      const group = t.closest("[data-tabs]");
      $$("[data-tab]", group).forEach((b) => {
        const on = b === t;
        b.setAttribute("aria-selected", on ? "true" : "false");
        b.classList.toggle("on", on);
        const panel = document.getElementById(b.dataset.tab);
        if (panel) panel.hidden = !on;
      });
      return;
    }
    if (t.matches("[data-more]")) {
      // «Показать ещё N»: раскрывает скрытые элементы списка.
      e.preventDefault();
      const list = document.getElementById(t.dataset.more);
      if (list) $$("[data-extra]", list).forEach((el) => el.removeAttribute("hidden"));
      list && list.classList.add("expanded");
      t.remove();
      return;
    }
    if (t.matches("[data-href]")) {
      // Кликабельная строка таблицы. Ссылки и кнопки внутри работают сами.
      if (e.target.closest("a,button,input,label")) return;
      location.href = t.dataset.href;
    }
  });

  document.addEventListener("keydown", (e) => {
    const t = e.target;
    if ((e.key === "Enter" || e.key === " ") && t.matches && t.matches("tr[data-href]")) {
      e.preventDefault();
      location.href = t.dataset.href;
    }
    if ((e.key === "Enter" || e.key === " ") && t.matches && t.matches("tr[data-dialog]")) {
      e.preventDefault();
      openDialog(t.dataset.dialog);
    }
    if (e.key === "Escape") $$("details.menu-wrap[open], details.usermenu[open]").forEach((d) => (d.open = false));
  });

  window.addEventListener("popstate", () => refresh());

  document.addEventListener("DOMContentLoaded", () => {
    const d = dlg();
    if (d) {
      d.addEventListener("close", onDialogClosed);
      // Клик по фону закрывает диалог.
      d.addEventListener("click", (e) => { if (e.target === d) closeDialog(); });
    }
    init(document);
    const saved = sessionStorage.getItem("diary-toast");
    if (saved) {
      sessionStorage.removeItem("diary-toast");
      try { const t = JSON.parse(saved); toast(t.text, t.undo); } catch (e) { /* пусто */ }
    }
  });

  window.Diary = { toast, refresh, openDialog, closeDialog, post, handle };
})();
