// Подсказки к столбикам графиков: показывают data-tip при наведении и фокусе с клавиатуры.
(function () {
  "use strict";
  let tip;
  function show(el, x, y) {
    if (!tip) { tip = document.createElement("div"); tip.className = "chart-tip"; tip.setAttribute("aria-hidden", "true"); document.body.appendChild(tip); }
    tip.textContent = el.dataset.tip;
    tip.style.left = x + "px";
    tip.style.top = y + "px";
    tip.hidden = false;
  }
  function hide() { if (tip) tip.hidden = true; }
  document.addEventListener("mousemove", (e) => {
    const bar = e.target.closest && e.target.closest(".chart .bar[data-tip]");
    if (bar) show(bar, e.clientX, e.clientY); else hide();
  });
  document.addEventListener("focusin", (e) => {
    const bar = e.target.closest && e.target.closest(".chart .bar[data-tip]");
    if (!bar) return hide();
    const r = bar.getBoundingClientRect();
    show(bar, r.left + r.width / 2, r.top);
  });
  document.addEventListener("focusout", hide);
  document.addEventListener("scroll", hide, true);
})();
