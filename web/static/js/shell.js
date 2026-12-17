// Sidebar toggle. Loaded in <head> without defer so the saved state applies before first paint.
// Wide screens: the sidebar collapses to an icon rail (remembered). Narrow: the menu is hidden until opened.
(function () {
  const root = document.documentElement;
  if (localStorage.getItem("munshiji.nav") === "1") root.classList.add("collapsed");
  const narrowNow = () => matchMedia("(max-width:1023px)").matches;
  document.addEventListener("DOMContentLoaded", () => {
    const b = document.querySelector("[data-testid=nav-toggle]");
    if (b) b.setAttribute("aria-expanded", narrowNow() ? root.classList.contains("nav-open") : !root.classList.contains("collapsed"));
  });
  document.addEventListener("click", (e) => {
    const b = e.target.closest("[data-testid=nav-toggle]");
    if (!b) return;
    const narrow = narrowNow();
    const on = root.classList.toggle(narrow ? "nav-open" : "collapsed");
    b.setAttribute("aria-expanded", narrow ? on : !on);
    if (!narrow) localStorage.setItem("munshiji.nav", on ? "1" : "0");
  });
})();
