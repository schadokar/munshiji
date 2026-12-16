// Added to every page of the static /demo export: nothing is written, everything else works.
(() => {
  const toast = document.createElement('div');
  toast.className = 'demo-toast';
  toast.setAttribute('role', 'status');
  toast.textContent = "Demo: changes aren't saved";
  document.addEventListener('DOMContentLoaded', () => document.body.appendChild(toast));
  let timer;
  const say = () => {
    toast.classList.add('on');
    clearTimeout(timer);
    timer = setTimeout(() => toast.classList.remove('on'), 3000);
  };
  // htmx writes (drawer saves, the live panel's preview) never leave the page
  document.addEventListener('htmx:beforeRequest', (e) => {
    if (e.detail.requestConfig.verb !== 'get') {
      e.preventDefault();
      say();
    }
  });
  // capture phase: stops plain form posts before htmx or the browser sees them
  document.addEventListener('submit', (e) => { e.preventDefault(); e.stopImmediatePropagation(); say(); }, true);
  // links to files only the real app can make
  document.addEventListener('click', (e) => {
    const a = e.target.closest && e.target.closest('a[href*="/settings/backup/"], a[href$="/logout"]');
    if (a) { e.preventDefault(); say(); }
  }, true);
})();
