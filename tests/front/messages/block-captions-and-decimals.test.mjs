
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

let n = 0; let echecs = 0;
function egal(nom, f) {
  n += 1;
  try { f(); } catch (e) {
    echecs += 1;
    console.error(`ÉCHEC : ${nom}\n  ${e.message}`);
  }
}
async function egalAsync(nom, f) {
  n += 1;
  try { await f(); } catch (e) {
    echecs += 1;
    console.error(`ÉCHEC : ${nom}\n  ${e.message}`);
    if (process.env.DEBUG_LEGENDES) console.error(e.stack);
  }
}

const CHEMIN_MESSAGES = fileURLToPath(
  new URL('../../../web/js/messages/messages.ts', import.meta.url));
const CHEMIN_APP = fileURLToPath(
  new URL('../../../web/js/app.ts', import.meta.url));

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
  removeAttribute() { delete this.attributs; }
  after() {} before() {} append() {} prepend() {}
  closest() { return null; }
  querySelector() { return null; }
  querySelectorAll() { return []; }
}

function mondeNeuf() {
  globalThis.window = globalThis;
  delete globalThis.window.katex;
  const documentFaux = {
    head: new NoeudFaux('head'),
    documentElement: new NoeudFaux('html'),
    createElement: (tag) => new NoeudFaux(tag),
    createElementNS: (_ns, tag) => new NoeudFaux(tag),
    createTextNode(v) { const t = new NoeudFaux('#text'); t.texte = String(v); return t; },
    createDocumentFragment: () => new NoeudFaux('#document-fragment'),
    querySelector: () => new NoeudFaux('div'),
    querySelectorAll: () => [],
    addEventListener() {},
    dispatchEvent() {},
  };
  globalThis.document = documentFaux;
  globalThis.Node = NoeudFaux;
  globalThis.addEventListener = () => {};
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, addListener() {} });
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
  globalThis.location = { hash: '', pathname: '/', href: 'http://odea.test/' };
  globalThis.history = { replaceState() {}, pushState() {} };
  globalThis.fetch = () => new Promise(() => {});
  globalThis.localStorage = { getItem: () => null, setItem() {}, removeItem() {} };
  globalThis.CustomEvent = class CustomEvent { constructor(type, opts) {
    this.type = type; Object.assign(this, opts); } };
}

// app.js boot stops on /api/ui/session fetch that never answers; fresh messages.js per world.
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

// inline returns nested arrays of text runs; flatten to inspect tags and text.
function aplati(noeuds) {
  const aplat = (x) => (Array.isArray(x) ? x.flatMap(aplat) : [x]);
  const tags = [];
  const visite = (el) => {
    if (!el || typeof el !== 'object') return;
    if (el.tagName.startsWith('#')) return;
    tags.push(el.tagName.toLowerCase());
    for (const c of el.children || []) visite(c);
  };
  for (const el of aplat(noeuds)) visite(el);
  return { tags, texte: aplat(noeuds).map((n) => n.textContent).join('') };
}

let M = null;
await egalAsync('légende : gras, italique et code en ligne rendus, le reste reste du texte', async () => {
  mondeNeuf();
  M = await monterMessages();
  const v = aplati(M.renderInline('Vue de **la cour** avant `refonte`, vue *échelle 1/200*'));
  assert.equal(v.texte, 'Vue de la cour avant refonte, vue échelle 1/200');
  assert.deepEqual(v.tags, ['strong', 'code', 'em']);
});

await egalAsync('légende : un lien http(s) devient une ancre sûre', async () => {
  const v = aplati(M.renderInline('Voir [le plan](https://exemple.test/plan.pdf) en PDF'));
  assert.equal(v.texte, 'Voir le plan en PDF');
  assert.deepEqual(v.tags, ['a']);
  const a = M.renderInline('[x](https://exemple.test)')[0];
  assert.equal(a.getAttribute('href'), 'https://exemple.test/');
  assert.equal(a.getAttribute('rel'), 'noopener noreferrer');
});

await egalAsync('légende : un schéma refusé (javascript:) laisse le crochet en texte', async () => {
  const v = aplati(M.renderInline('Faux [lien](javascript:alert(1))'));
  assert.equal(v.texte, 'Faux [lien](javascript:alert(1))');
  assert.deepEqual(v.tags, []);
});

await egalAsync('légende : astérisque orphelin et chaîne vide ne lèvent pas', async () => {
  assert.equal(aplati(M.renderInline('Un * seul astérisque')).texte, 'Un * seul astérisque');
  assert.deepEqual(M.renderInline(''), []);
  assert.deepEqual(M.renderInline(null), []);
});

const A = await import(fileURLToPath(
  new URL('../../../web/js/activity/activity-pure.ts', import.meta.url)));
const S = await import(fileURLToPath(
  new URL('../../../web/js/sessions/sessions-pure.ts', import.meta.url)));
const F = await import(fileURLToPath(
  new URL('../../../web/js/core/formats-pure.ts', import.meta.url)));
const I = await import(fileURLToPath(
  new URL('../../../web/js/i18n/i18n-pure.ts', import.meta.url)));

egal('nombres courts : la virgule décimale suit la langue', () => {
  // Set FR explicitly: app.js boot above may have changed the shared i18n language.
  I.setAppLanguage('fr');
  assert.equal(A.kTokens(9400), '9,4 k');
  assert.equal(S.maxText(1_500_000), '1,5 M');
  assert.equal(F.decimalMark('9.4'), '9,4');
  I.setAppLanguage('en');
  try {
    assert.equal(A.kTokens(9400), '9.4 k');
    assert.equal(A.kTokens(9_900_000), '9.9 M');
    assert.equal(S.maxText(1_500_000), '1.5 M');
    assert.equal(F.decimalMark('9.4'), '9.4');
  } finally {
    I.setAppLanguage('fr');
  }
});

for (const id of intervals) clearInterval(id);
globalThis.setInterval = realSetInterval;
console.log(`legendes-373 : ${n - echecs}/${n} cas verts`);
if (echecs) throw new Error(`${echecs} failure(s)`);
