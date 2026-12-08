// Small bits htmx does not cover: collapsing sections, tabs, number formatting, row removal.
(function () {
  document.addEventListener("click", (e) => {
    const head = e.target.closest(".sec > header");
    if (head) head.parentElement.classList.toggle("closed");
    if (e.target.id === "expandAll") document.querySelectorAll(".sec").forEach((s) => s.classList.remove("closed"));
    const tab = e.target.closest("[data-tab]");
    if (tab) {
      document.querySelectorAll("[data-tab]").forEach((b) => b.classList.toggle("on", b === tab));
      ["exp", "wd"].forEach((t) => (document.getElementById("tab-" + t).hidden = t !== tab.dataset.tab));
    }
  });
  // 184200 or "1 84 200" shows as 1,84,200 when you leave the field
  document.addEventListener("focusout", (e) => {
    const el = e.target;
    if (!el.classList || !el.classList.contains("amt") || el.name.startsWith("fx.")) return;
    const raw = el.value.replace(/[,\s]/g, "");
    if (/^\d+(\.\d{1,2})?$/.test(raw)) el.value = Number(raw).toLocaleString("en-IN");
  });
  // the server already left the row out of the Live panel; now take it off the page
  document.addEventListener("htmx:afterRequest", (e) => {
    if (e.detail.successful && e.target.hasAttribute("data-remove")) e.target.closest(".xrow, .row").remove();
  });
})();
