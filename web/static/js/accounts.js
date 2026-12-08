// The drawer is filled by htmx; this opens and closes it, keeps keyboard focus inside while it is
// open, gives focus back to what opened it, and handles the catalogue picks.
(function () {
  let opener = null;
  let typing = ""; // the field the user was in when the drawer reloaded itself
  const drawer = () => document.getElementById("drawer");
  const isOpen = () => document.body.classList.contains("open");
  const focusables = () =>
    [...drawer().querySelectorAll('a[href], button:not([disabled]), input:not([type=hidden]):not([disabled]), select:not([disabled]), textarea:not([disabled]), summary')];

  function open() {
    const first = !isOpen();
    if (first) opener = document.activeElement;
    document.body.classList.add("open");
    const again = typing && drawer().querySelector('[name="' + CSS.escape(typing) + '"]');
    const items = focusables();
    (again || items.find((e) => e.matches("input, select, textarea")) || items[0])?.focus();
    typing = "";
  }
  function close() {
    document.body.classList.remove("open");
    document.getElementById("drawer-body").innerHTML = "";
    if (opener && document.contains(opener)) opener.focus();
    opener = null;
  }

  document.body.addEventListener("htmx:beforeSwap", (e) => {
    if (e.target.id === "drawer-body" && isOpen() && drawer().contains(document.activeElement)) typing = document.activeElement.name || "";
  });
  document.body.addEventListener("htmx:afterSwap", (e) => { if (e.target.id === "drawer-body" && e.target.innerHTML.trim()) open(); });

  document.addEventListener("keydown", (e) => {
    if (!isOpen()) return;
    if (e.key === "Escape") { close(); return; }
    if (e.key !== "Tab") return;
    const items = focusables();
    if (!items.length) return;
    const first = items[0], last = items[items.length - 1];
    if (!drawer().contains(document.activeElement)) { first.focus(); e.preventDefault(); }
    else if (e.shiftKey && document.activeElement === first) { last.focus(); e.preventDefault(); }
    else if (!e.shiftKey && document.activeElement === last) { first.focus(); e.preventDefault(); }
  });

  document.addEventListener("click", (e) => {
    if (e.target.closest("[data-close]") || e.target.id === "scrim") close();

    const li = e.target.closest("#catres li[data-id]");
    if (li) {
      document.getElementById("name").value = li.dataset.name;
      document.getElementById("catalogue_id").value = li.dataset.id;
      document.getElementById("q").value = li.dataset.name;
      document.getElementById("catres").innerHTML = "";
      const p = document.getElementById("picked");
      p.hidden = false;
      p.textContent = "✓ Linked to the catalogue";
    }
    if (e.target.id === "typeit") {
      document.getElementById("catalogue_id").value = "";
      document.getElementById("catres").innerHTML = "";
      document.getElementById("q").value = "";
      const p = document.getElementById("picked");
      p.hidden = false;
      p.textContent = "Typed by hand: the account will show an “unlinked” badge.";
      document.getElementById("name").focus();
    }
  });
  // once the bank's EMI is typed, the formula stops overwriting it
  document.addEventListener("input", (e) => { if (e.target.id === "emi") document.getElementById("emi_touched").value = "1"; });
})();
