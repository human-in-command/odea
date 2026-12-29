/* Classic <head> script after odea.css: CSP forbids inline scripts and ES modules run
   after parse, which would flash the wrong theme. Mirrors web/js/shell/theme-pure.ts. */
(function () {
  var choice = 'systeme';
  var colorPalette = 'editorial';
  var style3d = 'g';
  var floor = 'aucun';
  try {
    var v = window.localStorage.getItem('odea.theme');
    if (v === 'sombre' || v === 'clair') choice = v;
    var p = window.localStorage.getItem('odea.palette');
    if (p === 'sideral' || p === 'emeraude' || p === 'forge' || p === 'obsidienne' || p === 'nocturne' || p === 'editorial') colorPalette = p;
    var s = window.localStorage.getItem('odea.style3d');
    if (s === 'g' || s === 'i' || s === 'j') style3d = s;
    var sl = window.localStorage.getItem('odea.sol');
    if (sl === 'radar' || sl === 'points' || sl === 'grille' || sl === 'aucun') floor = sl;
  } catch (e) {}
  var systemLight = !!(window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches);
  var light = choice === 'clair' || (choice === 'systeme' && systemLight);
  var root = document.documentElement;
  root.dataset.theme = light ? 'clair' : 'sombre';
  root.dataset.palette = colorPalette;
  root.dataset.style3d = style3d;
  root.dataset.sol = floor;
  var panel = getComputedStyle(root).getPropertyValue('--panel').trim();
  var metas = document.querySelectorAll('meta[name="theme-color"]');
  if (panel) for (var i = 0; i < metas.length; i++) metas[i].setAttribute('content', panel);
}());

/* Boot watchdog: lives here because module load failures never run app.ts; sessionStorage
   limits auto-reload to once (refused storage skips reload and shows #boot). */
(function () {
  var RETRIED = 'odea.boot_retry';
  var root = document.documentElement;
  try {
    var lang = window.localStorage.getItem('odea.lang') || window.navigator.language || '';
    var primary = String(lang).trim().replace('_', '-').split('-')[0].toLowerCase();
    if (/^[a-z]{2,3}$/.test(primary)) root.lang = primary;
  } catch (e) {}
  function failed() {
    var retried = true;
    try {
      retried = window.sessionStorage.getItem(RETRIED) !== null;
      if (!retried) window.sessionStorage.setItem(RETRIED, '1');
    } catch (e) { retried = true; }
    // Wait for transient network drop to settle before reloading.
    if (retried) root.classList.add('boot-failure');
    else window.setTimeout(function () { window.location.reload(); }, 1500);
  }
  function started() {
    try { window.sessionStorage.removeItem(RETRIED); } catch (e) {}
  }
  type BootWindow = Window & { odeaBoot?: { failed: () => void; started: () => void } };
  (window as BootWindow).odeaBoot = { failed: failed, started: started };
  // Reload via JS so URL fragments (e.g. #invitation=) are preserved.
  window.addEventListener('click', function (ev: Event) {
    var el = ev.target as Element | null;
    if (!el || !el.closest || !el.closest('.boot-retry')) return;
    ev.preventDefault();
    window.location.reload();
  });
  // Resource errors do not bubble; capture phase is required.
  window.addEventListener('error', function (ev: Event) {
    var el = ev.target as HTMLScriptElement | null;
    if (el && el.tagName === 'SCRIPT' && el.type === 'module') failed();
  }, true);
})();
