// Small bits htmx does not cover: collapsing sections, tabs, number formatting, row removal.
(function () {
  // a new row needs a key no other row has. The page is served with a CSP that forbids eval, so htmx's
  // hx-vals="js:..." cannot do this; a request listener can.
  document.body.addEventListener("htmx:configRequest", (e) => {
    if (e.detail.elt.hasAttribute("data-newrow")) e.detail.parameters.k = Date.now().toString();
  });
  // leaving with unsaved changes asks first (the browser shows its own "Leave site?" box).
  // Saving is not leaving, and a form that came back with an error already holds typed values.
  const form = document.getElementById("checkin");
  if (form) {
    let dirty = !!form.querySelector('[data-testid="error"]');
    let saving = false;
    form.addEventListener("input", () => (dirty = true));
    form.addEventListener("change", () => (dirty = true));
    form.addEventListener("submit", () => (saving = true));
    document.addEventListener("htmx:afterRequest", (e) => {
      if (e.detail.successful && e.target.matches("[data-newrow], [data-remove]")) dirty = true;
    });
    window.addEventListener("beforeunload", (e) => {
      if (dirty && !saving) {
        e.preventDefault();
        e.returnValue = "";
      }
    });
  }
  // (i) popovers: a click pins one open; a second click, a click elsewhere or Esc closes it
  const closeInfo = (except) => document.querySelectorAll('.info[aria-expanded="true"]').forEach((b) => b !== except && b.setAttribute("aria-expanded", "false"));
  document.addEventListener("keydown", (e) => {
    if (e.key !== "Escape") return;
    closeInfo();
    document.activeElement.closest?.(".info")?.blur(); // focus would keep the popover showing
  });
  document.addEventListener("click", (e) => {
    const info = e.target.closest(".info");
    closeInfo(info);
    if (info) info.setAttribute("aria-expanded", String(info.getAttribute("aria-expanded") !== "true"));
    if (info || e.target.closest(".tip")) return; // the icon and its text never collapse the section
    const head = e.target.closest(".sec > header");
    if (head) head.parentElement.classList.toggle("closed");
    if (e.target.id === "expandAll") document.querySelectorAll(".sec").forEach((s) => s.classList.remove("closed"));
    const tab = e.target.closest("[data-tab]");
    if (tab) {
      document.querySelectorAll("[data-tab]").forEach((b) => b.classList.toggle("on", b === tab));
      ["exp", "wd"].forEach((t) => (document.getElementById("tab-" + t).hidden = t !== tab.dataset.tab));
    }
  });
  // a withdrawal between accounts in different currencies needs the amount received too
  function syncReceived(row) {
    const cur = (name) => row.querySelector('select[name$=".' + name + '"]')?.selectedOptions[0]?.dataset.cur;
    const from = cur("from"), to = cur("to");
    row.querySelector("[data-to-val]").hidden = !(from && to && from !== to);
  }
  document.addEventListener("change", (e) => { if (e.target.matches("select[data-wd]")) syncReceived(e.target.closest(".xrow")); });
  document.addEventListener("htmx:afterSwap", (e) => e.target.querySelectorAll?.(".xrow.wd").forEach(syncReceived));
  document.querySelectorAll(".xrow.wd").forEach(syncReceived);

  // 184200 or "1 84 200" shows as 1,84,200 when you leave the field
  document.addEventListener("focusout", (e) => {
    const el = e.target;
    if (!el.classList || !el.classList.contains("amt") || el.name.startsWith("fx.")) return;
    const raw = el.value.replace(/[,\s]/g, "");
    if (/^\d+(\.\d{1,2})?$/.test(raw)) el.value = Number(raw).toLocaleString("en-IN");
  });
  // the account subtotal under its contribution entries follows what is typed
  document.addEventListener("input", (e) => {
    const box = e.target.closest?.(".row.con");
    if (!box || !e.target.matches(".amt")) return;
    const sum = [...box.querySelectorAll(".amt")].reduce((t, i) => t + (parseFloat(i.value.replace(/[,\s]/g, "")) || 0), 0);
    box.querySelector("[data-sub]").textContent = "₹" + sum.toLocaleString("en-IN", { maximumFractionDigits: 2 });
  });
  // the server already left the row out of the Live panel; now take it off the page
  document.addEventListener("htmx:afterRequest", (e) => {
    if (e.detail.successful && e.target.hasAttribute("data-remove")) e.target.closest(".xrow, .row").remove();
  });
})();
