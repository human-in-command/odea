/*
 * Odea v2 — the user's interface, theme-boot.js: the theme, dark palette and 3D style set
 * BEFORE the first render. Classic, synchronous script of <head>, after odea.css (the CSP
 * allows no inline script): an ES module only runs once the page is parsed, too late, and
 * the page would have time to show in the wrong theme. Same keys and rules as theme-pure.js
 * (`odea.theme`, `odea.palette`, `odea.style3d`). theme.js takes over (⋯ menu, system
 * preference change, other tabs).
 */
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
  } catch (e) { /* storage refused: default values */ }
  var systemLight = !!(window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches);
  var light = choice === 'clair' || (choice === 'systeme' && systemLight);
  var root = document.documentElement;
  root.dataset.theme = light ? 'clair' : 'sombre';
  root.dataset.palette = colorPalette;
  root.dataset.style3d = style3d;
  root.dataset.sol = floor;
  // The browser bar (mobile): the header panel of the theme and palette.
  var panel = getComputedStyle(root).getPropertyValue('--panel').trim();
  var metas = document.querySelectorAll('meta[name="theme-color"]');
  if (panel) for (var i = 0; i < metas.length; i++) metas[i].setAttribute('content', panel);
}());

/*
 * The start watch, here because this script runs before the entry module: when a module of
 * the start is not loaded (network cut), nothing else runs. The page reloads by itself once,
 * then says it failed (#boot in index.html). The flag lives until a start succeeds
 * (`started`), so it never loops; with storage refused there is no automatic reload.
 */
(function () {
  var RETRIED = 'odea.boot_retry';
  var root = document.documentElement;
  try {
    var lang = window.localStorage.getItem('odea.lang') || window.navigator.language;
    if (/^en/i.test(lang)) root.lang = 'en';
  } catch (e) { /* storage refused: the page's own language */ }
  function failed() {
    var retried = true;
    try {
      retried = window.sessionStorage.getItem(RETRIED) !== null;
      if (!retried) window.sessionStorage.setItem(RETRIED, '1');
    } catch (e) { retried = true; }
    // a moment for the network to settle before the one reload
    if (retried) root.classList.add('boot-failure');
    else window.setTimeout(function () { window.location.reload(); }, 1500);
  }
  function started() {
    try { window.sessionStorage.removeItem(RETRIED); } catch (e) { /* nothing was stored */ }
  }
  /** @type {any} */ (window).odeaBoot = { failed: failed, started: started };
  // "Retry" reloads the address as it is: the link alone would drop an invitation's fragment.
  window.addEventListener('click', function (ev) {
    var el = /** @type {any} */ (ev.target);
    if (!el || !el.closest || !el.closest('.boot-retry')) return;
    ev.preventDefault();
    window.location.reload();
  });
  // A resource error does not bubble: it is caught on the way down.
  window.addEventListener('error', function (ev) {
    var el = /** @type {any} */ (ev.target);
    if (el && el.tagName === 'SCRIPT' && el.type === 'module') failed();
  }, true);
})();
