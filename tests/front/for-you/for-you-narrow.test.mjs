// "For You" under 1280 px (#2362): the card drawn by the screen, its end tick, the "•••" menu,
// the alerts that have no row, the rows placed around the card, a finger on them, the filter.
import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

const { dom } = installDom();
const flat = () => ({ matches: false, addEventListener() {}, removeEventListener() {} });
const onDocument = {};
const store = new Map();
globalThis.window.matchMedia = flat;
globalThis.matchMedia = flat;
globalThis.window.innerHeight = 844;
const told = [];
globalThis.window.dispatchEvent = (e) => told.push(e.type);
globalThis.addEventListener ??= () => {};
globalThis.Element ??= globalThis.Node;
globalThis.CustomEvent ??= class { constructor(type) { this.type = type; } };
globalThis.ResizeObserver ??= class { observe() {} disconnect() {} };
globalThis.MutationObserver ??= class { observe() {} disconnect() {} };
globalThis.sessionStorage = { getItem: () => null, setItem() {} };
globalThis.localStorage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v),
  removeItem: (k) => store.delete(k), get length() { return store.size; }, key: (i) => [...store.keys()][i] };
globalThis.fetch = async () => new Response('{}', { status: 200, headers: { 'Content-Type': 'application/json' } });
globalThis.document.documentElement = { clientWidth: 390, classList: { add() {}, remove() {}, toggle() {} }, dataset: {} };
globalThis.document.addEventListener = (type, fn) => { (onDocument[type] ||= []).push(fn); };

const view = dom.makeEl('div');
view.id = 'view-pourtoi';
const proto = Object.getPrototypeOf(view);
proto.insertBefore = function insertBefore(node, ref) {
  if (node.parentNode) node.parentNode.removeChild(node);
  node.parentNode = this;
  const at = ref ? this.children.indexOf(ref) : -1;
  if (at < 0) this.children.push(node); else this.children.splice(at, 0, node);
  return node;
};
proto.value = ''; // an empty field, for the draft the list looks for
const app = dom.makeEl('div');
app.hidden = false;
globalThis.document.querySelector = (sel) => (sel === '#view-pourtoi' ? view : sel === '#app' ? app
  : sel.startsWith('#view-pourtoi ') ? view.querySelector(sel.slice('#view-pourtoi '.length)) : null);

const { setCurrent } = await import('../../../web/js/shell/state.js');
const FY = await import('../../../web/js/for-you/for-you.js');
const { ptState, writeLater, readLater } = await import('../../../web/js/for-you/for-you-shared.js');
const { drawCard } = await import('../../../web/js/for-you/for-you-card.js');
const { drawFilter } = await import('../../../web/js/for-you/for-you-filter.js');
const { paintStack, dragRows } = await import('../../../web/js/for-you/for-you-motion.js');
const { armCard, dressCard, fitCard } = await import('../../../web/js/for-you/for-you-card-dress.js');

const question = (id) => ({ request_id: id, thread_id: 3, thread_subject: 'S', author_handle: 'a@host',
  content: `Question ${id}?`, options: ['Yes', 'No'], created_at: `2026-01-0${id % 9}T00:00:00Z` });
const press = (el) => el.dispatchEvent({ type: 'click', currentTarget: el, target: el, preventDefault() {}, stopPropagation() {} });
const reset = (questions) => {
  store.clear();
  ptState.done.clear();
  ptState.failed.clear();
  ptState.current = null;
  ptState.data = { questions, decks: [] };
};

test('the screen draws the card, and keeps a card for the alerts that have no row in the list', async () => {
  setCurrent('pourtoi');
  reset([]);
  try {
    await FY.refreshForYou(true, undefined, Promise.resolve({ questions: [question(1)], decks: [], threads: [], short_code: true,
      context_sessions: [{ session_id: 5, metrics: { percent: 99 } }] }));
    assert.ok(view.querySelector('.pt-stack .pt-card'), 'the card of the question');
    const unlisted = view.querySelectorAll('.pt-unlisted');
    assert.equal(unlisted.length, 2, 'the personal code and the context alert');
    assert.ok(view.querySelector('.pt-alert-ctx'));
  } finally {
    FY.forgetForYou();
  }
});

test('the screen draws the end tick itself, which no row of the list would draw', async () => {
  setCurrent('pourtoi');
  reset([]);
  writeLater([1]);
  try {
    await FY.refreshForYou(true, undefined, Promise.resolve({ questions: [question(1)], decks: [], threads: [] }));
    assert.ok(view.querySelector('.pt-stack .pt-end'));
  } finally {
    FY.forgetForYou();
  }
});

test('with everything put later, the end tick says so and takes it all back', () => {
  reset([question(1), question(2)]);
  writeLater([1, 2]);
  const zone = dom.makeEl('section');
  drawCard(zone);
  assert.equal(zone.querySelector('.pt-card'), null);
  assert.match(zone.querySelector('.pt-end').textContent, /2/);
  press(zone.querySelector('.pt-end-resume'));
  assert.deepEqual(readLater(), []);
  assert.ok(zone.querySelector('.pt-card'), 'a card again');
});

test('with everything decided here, the end tick has nothing to take back', () => {
  reset([question(1)]);
  ptState.done.add(1);
  const zone = dom.makeEl('section');
  drawCard(zone);
  assert.ok(zone.querySelector('.pt-end'));
  assert.equal(zone.querySelector('.pt-end-resume'), null);
});

test('"•••" holds the thread and the gestures of the form, and each entry runs its own', () => {
  reset([question(1)]);
  const zone = dom.makeEl('section');
  dom.makeEl('div').appendChild(zone);
  drawCard(zone);
  const card = zone.querySelector('.pt-card');
  const multi = card.querySelector('.pt-qhead .pt-multi-b');
  let pressed = 0;
  multi.click = () => { pressed += 1; };
  card.appendChild(zone.querySelector('.pt-actions'));
  const menu = zone.querySelector('.pt-more-menu');
  menu.hidden = true; // the property a browser sets from the attribute
  press(zone.querySelector('.pt-g.plus'));
  assert.equal(menu.hidden, false, 'open');
  const entries = menu.querySelectorAll('button');
  const gestures = card.querySelectorAll('.pt-qhead .pt-multi-b, .pt-qhead .pt-relance, .pt-qhead .pt-close');
  assert.equal(entries.length, gestures.length + 1);
  assert.ok(entries.length >= 4);
  press(entries.find((e) => e.textContent === multi.textContent));
  assert.deepEqual([pressed, menu.hidden], [1, true]);
});

const rows = [{ kind: 'head' }, { kind: 'waiting', key: 'a' }, { kind: 'waiting', key: 'b' }, { kind: 'waiting', key: 'c' },
  { kind: 'past', key: 'd' }, { kind: 'past', key: 'e' }];

test('stacked rows: the newer above the tab, the chosen one is the tab, one older below', () => {
  const list = dom.makeEl('div');
  list.replaceChildren = (...ns) => { list.children = ns; };
  const made = (row) => Object.assign(dom.makeEl('button'), { key: row.key });
  const g = { stageTop: 56, bottom: 660, below: 48 };
  paintStack(list, rows, [0, 100, 160, 220, 280, 340], { at: 3, tabTop: 300, g }, made);
  assert.deepEqual(list.children.map((n) => n.key), ['a', 'b', 'c', 'd']);
  const [a, b, tab, older] = list.children;
  assert.ok(Number(a.dataset.y) < Number(b.dataset.y));
  assert.ok(tab.classList.contains('pt-fr-tabbed'));
  assert.ok(older.classList.contains('pt-fr-older'));
  assert.equal(Number(older.dataset.y), 660 + 24 - 56);
});

test('a finger sliding on the tab goes through the questions and swallows the click that follows', () => {
  const layout = dom.makeEl('div');
  const moves = [];
  dragRows(layout, (steps) => moves.push(steps));
  const tab = { closest: () => tab };
  const real = layout.querySelector;
  layout.querySelector = () => ({});
  layout.dispatchEvent({ type: 'pointerdown', pointerType: 'touch', pointerId: 4, clientY: 300, target: tab });
  layout.querySelector = real;
  for (const fn of onDocument.pointermove) fn({ pointerId: 4, clientY: 170 });
  for (const fn of onDocument.pointerup) fn({ pointerId: 4 });
  assert.equal(moves.length, 1);
  assert.ok(moves[0] > 0, 'upward goes on');
  let swallowed = false;
  layout.dispatchEvent({ type: 'click', preventDefault() { swallowed = true; }, stopPropagation() {} });
  assert.ok(swallowed);
});

test('the filter is one button on a narrow screen, naming the chosen project', () => {
  const bar = dom.makeEl('div');
  const chosen = [];
  drawFilter(bar, 0, [{ name: 'Demo', color: null, count: 2 }], 'Demo', { width: 374, menu: true }, (n) => chosen.push(n));
  assert.equal(bar.querySelector('summary').textContent, 'Demo');
  const chips = bar.querySelectorAll('.pt-fr-chip');
  assert.equal(chips.length, 2);
  press(chips[0]);
  assert.deepEqual(chosen, [null]);
});

test('the tab gets the hour of its row, once however often the card is dressed', () => {
  reset([question(1)]);
  const zone = dom.makeEl('section');
  drawCard(zone);
  const card = zone.querySelector('.pt-card');
  const row = { at: '2026-01-01T09:30:00Z' };
  dressCard(card, row);
  dressCard(card, row);
  const hours = card.querySelectorAll('.pt-tab-time');
  assert.equal(hours.length, 1);
  assert.match(hours[0].textContent, /30/);
});

test('a refused send says that the card grew', async () => {
  reset([question(1)]);
  const zone = dom.makeEl('section');
  drawCard(zone);
  const ok = globalThis.fetch;
  globalThis.fetch = async () => new Response('{"error":"refused"}', { status: 400, headers: { 'Content-Type': 'application/json' } });
  told.length = 0;
  try {
    zone.querySelector('.pt-text').value = 'words';
    press(zone.querySelector('.pt-reply .btn.primary'));
    for (let i = 0; i < 50 && !told.includes('pt-card-grew'); i++) await new Promise((r) => setTimeout(r, 5));
    assert.ok(ptState.failed.has(1), 'the send was refused');
    assert.ok(told.includes('pt-card-grew'));
  } finally {
    globalThis.fetch = ok;
  }
});

test('the closing note says that the card grew, and the card is measured again for it', () => {
  const card = dom.makeEl('article');
  card.className = 'pt-card';
  dom.makeEl('div').appendChild(card).className = 'pt-frise';
  card.parentNode.className = 'pt-frise';
  const close = card.appendChild(dom.makeEl('button'));
  close.className = 'pt-close';
  armCard(card);
  const measured = { cardWidth: 374, zone: 600, stacked: true };
  card.dataset.height = '100';
  globalThis.requestAnimationFrame ??= () => 0;
  globalThis.document.fonts = { status: 'loaded' };
  const holds = () => { try { fitCard(card, measured); } catch { return card.dataset.holds; } return card.dataset.holds; };
  const before = holds();
  told.length = 0;
  press(close);
  card.dispatchEvent({ type: 'click', target: close, stopPropagation() {} });
  assert.ok(card.classList.contains('pt-fr-closing'));
  assert.ok(told.includes('pt-card-grew'));
  assert.notEqual(holds(), before);
});

test('on a phone the end tick takes the card\'s place, with every row above it', async () => {
  setCurrent('pourtoi');
  reset([]);
  view.children.length = 0;
  writeLater([1, 2, 3]);
  Object.defineProperty(proto, 'offsetHeight', { configurable: true,
    get() { return this.classList?.contains('pt-end') ? 300 : 0; } });
  try {
    await FY.refreshForYou(true, undefined, Promise.resolve({ questions: [1, 2, 3].map(question), decks: [], threads: [] }));
    const shown = view.querySelectorAll('.pt-fr-row').filter((r) => r.dataset.y !== undefined);
    assert.ok(shown.length >= 3, 'the three questions put later');
    const lowest = Math.max(...shown.map((r) => Number(r.dataset.y)));
    assert.ok(lowest <= 844 - 300 - 56 / 2, `lowest row at ${lowest}`);
    assert.equal(view.querySelectorAll('.pt-fr-tabbed, .pt-fr-older').length, 0, 'no tab and nothing below');
  } finally {
    delete proto.offsetHeight;
    FY.forgetForYou();
  }
});
