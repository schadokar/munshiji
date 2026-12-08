// The drawer is filled by htmx; this opens and closes it and handles the catalogue picks.
(function () {
  const open = () => document.body.classList.add("open");
  const close = () => { document.body.classList.remove("open"); document.getElementById("drawer-body").innerHTML = ""; };

  document.body.addEventListener("htmx:afterSwap", (e) => { if (e.target.id === "drawer-body" && e.target.innerHTML.trim()) open(); });
  document.addEventListener("keydown", (e) => { if (e.key === "Escape") close(); });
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
