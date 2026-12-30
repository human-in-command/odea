
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const CHEMIN_MESSAGES = fileURLToPath(
  new URL('../../../web/js/messages/messages.ts', import.meta.url));
const KATEX_JS = '/static/vendor/katex/katex.min.js';
const KATEX_CSS = '/static/vendor/katex/katex.min.css';

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) {
    echecs += 1;
    console.error(`ÉCHEC : ${nom}\n  ${e.message}`);
    if (process.env.DEBUG_KATEX) console.error(e.stack);
  }
}
async function casAsync(nom, f) {
  n += 1;
  try { await f(); } catch (e) {
    echecs += 1;
    console.error(`ÉCHEC : ${nom}\n  ${e.message}`);
    if (process.env.DEBUG_KATEX) console.error(e.stack);
  }
}

// Fake KaTeX HTML becomes a text node in <template> fragment (pass only reads mounted nodes).
class NoeudFaux {
  constructor(tag) {
    this.tagName = String(tag).toUpperCase();
    this.children = [];
    this.dataset = {};
    this.className = '';
    this.classList = {
      add: (...cls) => { for (const c of cls) this.classList.contenus.add(c); },
      contains: (c) => this.classList.contenus.has(c),
      remove: (c) => this.classList.contenus.delete(c),
      contenus: new Set(),
    };
    this.style = { setProperty() {}, zoom: '' };
    this.isConnected = true;
    this.texte = '';
  }
  get firstChild() { return this.children[0] || null; }
  get textContent() {
    return this.children.length
      ? this.children.map((c) => c.textContent).join('') : this.texte;
  }
  set textContent(v) { this.children = []; this.texte = String(v); }
  appendChild(n) { this.children.push(n); return n; }
  insertBefore(n, ref) {
    const i = this.children.indexOf(ref);
    if (i < 0) this.children.push(n); else this.children.splice(i, 0, n);
    return n;
  }
  removeChild(n) {
    const i = this.children.indexOf(n);
    if (i >= 0) this.children.splice(i, 1);
    return n;
  }
  addEventListener() {}
  setAttribute(k, v) { (this.attributs ||= {})[k] = String(v); }
  getAttribute(k) { return (this.attributs || {})[k] ?? null; }
  removeAttribute(k) { delete this.attributs[k]; }
  after() {} before() {} append() {} prepend() {}
  closest() { return null; }
  querySelector() { return null; }
  querySelectorAll() { return []; }
}

// Fake DOM cannot query text runs automatically; carriers are registered manually.
let porteursDuMonde = [];
let injectionsKatex = [];

function mondeNeuf() {
  porteursDuMonde = [];
  injectionsKatex = [];
  globalThis.window = globalThis;
  delete globalThis.window.katex;

  const documentFaux = {
    head: new NoeudFaux('head'),
    documentElement: new NoeudFaux('html'),
    createElement(tag) {
      const el = new NoeudFaux(tag);
      if (tag === 'template') {
        el.content = new NoeudFaux('#document-fragment');
        // No style attribute in fake KaTeX HTML: pass has nothing to replay.
        let html = '';
        Object.defineProperty(el, 'innerHTML', {
          set(v) { html = String(v); el.content.appendChild(
            documentFaux.createTextNode(html)); },
          get() { return html; },
        });
      }
      return el;
    },
    createElementNS: (_ns, tag) => documentFaux.createElement(tag),
    createTextNode(v) { const t = new NoeudFaux('#text'); t.texte = String(v); return t; },
    createDocumentFragment() { return new NoeudFaux('#document-fragment'); },
    querySelector: () => new NoeudFaux('div'),
    querySelectorAll(sel) {
      return String(sel).includes('data-kmath') ? [...porteursDuMonde] : [];
    },
    addEventListener() {},
    dispatchEvent() {},
  };
  documentFaux.head.appendChild = (n) => {
    if ((n.tagName === 'SCRIPT' || n.tagName === 'LINK')
      && String(n.src || n.href || '').includes('/katex')) injectionsKatex.push(n);
    return NoeudFaux.prototype.appendChild.call(documentFaux.head, n);
  };

  globalThis.document = documentFaux;
  globalThis.Node = NoeudFaux;
  globalThis.addEventListener = () => {};
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, addListener() {} });
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
  // app.js start() stalls on hanging /api/ui/session fetch so boot has no side effects.
  globalThis.location = { hash: '', pathname: '/', href: 'http://odea.test/' };
  globalThis.history = { replaceState() {}, pushState() {} };
  globalThis.fetch = () => new Promise(() => {});
  globalThis.localStorage = { getItem: () => null, setItem() {}, removeItem() {} };
  globalThis.CustomEvent = class CustomEvent { constructor(type, opts) {
    this.type = type; Object.assign(this, opts); } };
}

// Fresh messages.js per world (holds loader/pass state); app.js imported first without query
// so app <-> core cycle resolves ($ TDZ).
const CHEMIN_APP = fileURLToPath(
  new URL('../../../web/js/app.ts', import.meta.url));
const intervals = new Set();
const realSetInterval = globalThis.setInterval;
globalThis.setInterval = (...args) => {
  const id = realSetInterval(...args);
  intervals.add(id);
  return id;
};

let mondes = 0;
async function monterMessages() {
  if (mondes === 0) await import(CHEMIN_APP);
  return import(`${CHEMIN_MESSAGES}?monde=${++mondes}`);
}

function porteursDe(noeuds) {
  const trouves = [];
  const cherche = (el) => {
    if (!el || typeof el !== 'object') return;
    if (el.dataset && el.dataset.kmath !== undefined) trouves.push(el);
    for (const c of el.children || []) cherche(c);
  };
  for (const el of noeuds) cherche(el);
  return trouves;
}
const scriptsKatex = () => injectionsKatex.filter((x) => x.tagName === 'SCRIPT');
const feuillesKatex = () => injectionsKatex.filter((x) => x.tagName === 'LINK');
const laissePasser = () => new Promise((res) => setTimeout(res, 0));

// Shared messages.js instance across burst tests to exercise single-promise/pass state.
let Mrafale = null;

await casAsync('un message sans maths ne déclenche aucun chargement', async () => {
  mondeNeuf();
  const M = await monterMessages();
  M.renderText('Bonjour.\n\nDu texte sans formule, du **gras**, du `code`, '
    + 'un [lien](https://exemple.test) et des dollars orphelins : 10$ et 20$.');
  await laissePasser();
  assert.deepEqual(injectionsKatex, []);
});

await casAsync('un message avec maths déclenche le chargement une seule fois, '
  + 'même pour plusieurs messages simultanés', async () => {
  mondeNeuf();
  Mrafale = await monterMessages();
  const r1 = Mrafale.renderText('Regarde :\n\n```math\nE=mc^2\n```\n');
  const r2 = Mrafale.renderText('$$a + b$$');
  const r3 = Mrafale.renderText('En ligne : $x_1 + x_2$ dans la phrase.');
  const porteurs = [...porteursDe(r1), ...porteursDe(r2), ...porteursDe(r3)];
  porteursDuMonde.push(...porteurs);
  await laissePasser();
  assert.equal(feuillesKatex().length, 1, 'une seule feuille katex.min.css');
  assert.equal(scriptsKatex().length, 1, 'un seul script katex.min.js');
  assert.equal(scriptsKatex()[0].src, KATEX_JS);
  assert.equal(feuillesKatex()[0].href, KATEX_CSS);
  assert.equal(porteurs.length, 3, 'un porteur par formule');
  assert.equal(porteurs[0].children[0].children[0].texte, 'E=mc^2');
  assert.equal(porteurs[1].children[0].children[0].texte, 'a + b');
  assert.equal(porteurs[2].textContent, '$x_1 + x_2$');
});

await casAsync('la première formule se rend au passage du bundle, sans geste', async () => {
  const M = Mrafale;
  globalThis.window.katex = {
    renderToString: (src, opts) =>
      '<span class="katex">«' + src + (opts && opts.displayMode ? '·bloc' : '')
        + '»</span>',
  };
  scriptsKatex()[0].onload();
  feuillesKatex()[0].onload();
  await M.renderMaths();
  for (const porteur of porteursDuMonde) {
    assert.equal(porteur.dataset.kmath, undefined, 'source consommée');
    assert.ok(porteur.textContent.includes('«'), 'rendu posé : ' + porteur.textContent);
    assert.ok(!porteur.textContent.includes('$x_1'), 'dollars partis au rendu');
  }
  assert.ok(porteursDuMonde[0].classList.contains('math-block'));
  assert.ok(porteursDuMonde[2].classList.contains('math-inline'));
  assert.ok(!porteursDuMonde[0].children.some((c) => c.tagName === 'PRE'),
    'le repli code a laissé place au rendu');
});

await casAsync('les suivantes se rendent tout de suite, sans re-chargement', async () => {
  const M = Mrafale;
  const avant = injectionsKatex.length;
  const r = M.renderText('Encore : $y = 2x$, rendu direct.');
  assert.equal(injectionsKatex.length, avant, 'aucune injection de plus');
  assert.deepEqual(porteursDe(r), [], 'aucun porteur : rendu synchrone');
  assert.ok(r[0].children.some((c) => c.textContent.includes('«y = 2x»')),
    'la formule est rendue dans le paragraphe');
});

await casAsync('un porteur monté pendant le chargement est pris au retour du bundle', async () => {
  mondeNeuf();
  const M = await monterMessages();
  // Carrier omitted from porteursDuMonde initially to simulate late DOM attachment after render.
  const [porteur] = porteursDe(M.renderText('$$a_1 + a_2$$'));
  await laissePasser();
  porteursDuMonde.push(porteur);
  globalThis.window.katex = {
    renderToString: (src) => '<span class="katex">«' + src + '»</span>',
  };
  scriptsKatex()[0].onload();
  feuillesKatex()[0].onload();
  await laissePasser();
  assert.equal(porteur.dataset.kmath, undefined, 'rendu malgré le montage tardif');
  assert.ok(porteur.textContent.includes('«a_1 + a_2»'), 'formule rendue');
  assert.ok(porteur.classList.contains('math-block'));
});

await casAsync('un chargement raté : la formule reste brute, sans erreur ni boucle ; '
  + 'le message suivant retente une fois', async () => {
  mondeNeuf();
  const M = await monterMessages();
  const r = M.renderText('```math\nx + y\n```');
  const [porteur] = porteursDe(r);
  porteursDuMonde.push(porteur);
  await laissePasser();
  scriptsKatex()[0].onerror();
  await laissePasser();
  assert.equal(porteur.dataset.kmath, 'x + y', 'la source attend toujours');
  assert.equal(porteur.children[0].children[0].texte, 'x + y', 'repli intact');
  assert.ok(!porteur.textContent.includes('non rendu'), 'aucune erreur visible');
  await laissePasser();
  await laissePasser();
  assert.equal(scriptsKatex().length, 1, 'aucune nouvelle tentative spontanée');
  M.renderText('Puis : $z$.');
  await laissePasser();
  assert.equal(scriptsKatex().length, 2, 'une seule nouvelle tentative');
  assert.equal(feuillesKatex().length, 2);
});

await casAsync('le chargement passe par createElement, src same-origin, sans inline', async () => {
  mondeNeuf();
  const M = await monterMessages();
  porteursDuMonde.push(...porteursDe(M.renderText('Une formule : $a$.')));
  await laissePasser();
  const [script, feuille] = [scriptsKatex()[0], feuillesKatex()[0]];
  assert.equal(script.tagName, 'SCRIPT');
  assert.equal(script.src, KATEX_JS);
  assert.deepEqual(script.children, [], 'aucun code inline dans le script');
  assert.equal(feuille.tagName, 'LINK');
  assert.equal(feuille.rel, 'stylesheet');
  assert.equal(feuille.href, KATEX_CSS);
});

for (const id of intervals) clearInterval(id);
globalThis.setInterval = realSetInterval;
console.log(`katex-60 : ${n - echecs}/${n} cas verts`);
if (echecs) throw new Error(`${echecs} failure(s)`);
