
import nodeTest from 'node:test';
import assert from 'node:assert/strict';
import { currentAppLanguage, setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { installDom } from './for-you-fake-dom.mjs';

let dom, onDocument, store, told, view, setCurrent, FY, ptState, drawCard, drawFilter, paintStack, dragRows, wheelCard, armCard, dressCard, fitCard;

function test(name, fn) {
  return nodeTest(name, async (t) => {
    const extraKeys = ['matchMedia', 'addEventListener', 'Element', 'CustomEvent', 'ResizeObserver', 'MutationObserver', 'sessionStorage', 'fetch'];
    const saved = Object.fromEntries(extraKeys.map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]));
    const installed = installDom();
    dom = installed.dom;
    const flat = () => ({ matches: false, addEventListener() {}, removeEventListener() {} });
    onDocument = {};
    store = new Map();
    told = [];
    globalThis.window.matchMedia = flat;
    globalThis.matchMedia = flat;
    globalThis.window.innerHeight = 844;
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

    view = dom.makeEl('div');
    view.id = 'view-pourtoi';
    const proto = Object.getPrototypeOf(view);
    proto.insertBefore = function insertBefore(node, ref) {
      if (node.parentNode) node.parentNode.removeChild(node);
      node.parentNode = this;
      const at = ref ? this.children.indexOf(ref) : -1;
      if (at < 0) this.children.push(node); else this.children.splice(at, 0, node);
      return node;
    };
    proto.value = '';
    Object.defineProperty(proto, 'firstChild', {
      get() { return this.children[0] || null; },
      configurable: true,
    });
    Object.defineProperty(proto, 'isConnected', {
      get() {
        let n = this;
        while (n) { if (n === view) return true; n = n.parentNode; }
        return false;
      },
      configurable: true,
    });
    const app = dom.makeEl('div');
    app.hidden = false;
    globalThis.document.querySelector = (sel) => (sel === '#view-pourtoi' ? view : sel === '#app' ? app
      : sel.startsWith('#view-pourtoi ') ? view.querySelector(sel.slice('#view-pourtoi '.length)) : null);

    ({ setCurrent } = await import('../../../web/js/shell/state.ts'));
    FY = await import('../../../web/js/for-you/for-you.ts');
    ({ ptState } = await import('../../../web/js/for-you/for-you-shared.ts'));
    ({ drawCard } = await import('../../../web/js/for-you/for-you-card.ts'));
    ({ drawFilter } = await import('../../../web/js/for-you/for-you-filter.ts'));
    ({ paintStack, dragRows, wheelCard } = await import('../../../web/js/for-you/for-you-motion.ts'));
    ({ armCard, dressCard, fitCard } = await import('../../../web/js/for-you/for-you-card-dress.ts'));

    try {
      return await fn(t);
    } finally {
      for (let i = 0; i < 20; i++) await Promise.resolve();
      FY.forgetForYou();
      installed.restore();
      for (const k of extraKeys) {
        if (saved[k]) Object.defineProperty(globalThis, k, saved[k]);
        else delete globalThis[k];
      }
    }
  });
}

const question = (id) => ({ request_id: id, thread_id: 3, thread_subject: 'S', author_handle: 'a@host',
  content: `Question ${id}?`, options: ['Yes', 'No'], created_at: `2026-01-0${id % 9}T00:00:00Z` });
const press = (el) => el.dispatchEvent({ type: 'click', currentTarget: el, target: el, preventDefault() {}, stopPropagation() {} });
const reset = (questions) => {
  store.clear();
  ptState.done.clear();
  ptState.failed.clear();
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

test('"•••" holds the thread and the gestures of the form, and each entry runs its own', () => {
  reset([question(1)]);
  const zone = dom.makeEl('section');
  dom.makeEl('div').appendChild(zone);
  drawCard(zone, question(1));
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
  drawFilter(bar, 2, 0, [{ name: 'Demo', color: null, count: 2 }], 'Demo', { width: 374, menu: true }, (n) => chosen.push(n));
  assert.equal(bar.querySelector('summary').textContent, 'Demo');
  const chips = bar.querySelectorAll('.pt-fr-chip');
  assert.equal(chips.length, 2);
  press(chips[0]);
  assert.deepEqual(chosen, [null]);
});

test('the tab gets the hour of its row, once however often the card is dressed', () => {
  reset([question(1)]);
  const zone = dom.makeEl('section');
  drawCard(zone, question(1));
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
  drawCard(zone, question(1));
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
  dom.makeEl('div').appendChild(card).className = 'pt-p2';
  card.parentNode.className = 'pt-p2';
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

test('empty queue shows calm end card without open past card, and History button opens history list', async () => {
  setCurrent('pourtoi');
  reset([]);
  view.children.length = 0;
  const savedFetch = globalThis.fetch;
  globalThis.fetch = async (url) => {
    if (String(url).includes('/history')) {
      return new Response(JSON.stringify({
        items: [{
          request_id: 2, thread_id: 3, thread_subject: 'Past thread', author_handle: 'a@host',
          content: 'Settled question?', options: ['Yes', 'No'], answer_options: [0],
          answered_at: '2026-01-01T09:00:00Z', answered_by_name: 'Louis',
          created_at: '2026-01-01T08:00:00Z', waiting: false, all_spaces: false, spaces: null,
        }, {
          request_id: 1, thread_id: 4, thread_subject: 'Older thread', author_handle: 'b@host',
          content: 'Earlier question?', options: ['Yes', 'No'], answer_options: [1],
          answered_at: '2026-01-01T07:00:00Z', answered_by_name: 'Louis',
          created_at: '2026-01-01T06:00:00Z', waiting: false, all_spaces: false, spaces: null,
        }],
        entries: [], next_cursor: null, previous_cursor: null,
      }), { status: 200, headers: { 'Content-Type': 'application/json' } });
    }
    return new Response('{}', { status: 200, headers: { 'Content-Type': 'application/json' } });
  };
  try {
    await FY.refreshForYou(true, undefined, Promise.resolve({ questions: [], decks: [], threads: [] }));
    await new Promise((r) => setTimeout(r, 20));
    const stage = view.querySelector('.p2-carousel-stage');
    const historyPanel = view.querySelector('.p2-history-panel');
    const histBtn = view.querySelector('.p2-hist-btn');
    assert.equal(stage.hidden, false, 'carousel stage remains visible with calm end card');
    assert.ok(stage.querySelector('.p2-end-card'), 'calm end card is rendered');
    assert.equal(historyPanel.hidden, true, 'history list stays hidden by default');
    assert.equal(view.querySelector('.pt-fr-past'), null, 'no past card open by default');
    assert.equal(view.querySelector('.pt-stack .pt-end'), null, 'no .pt-end card stacked');
    assert.ok(histBtn && !histBtn.hidden, 'History button stays accessible when queue is empty');
    histBtn.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });
    assert.equal(historyPanel.hidden, false, 'clicking History opens the list');
    assert.equal(historyPanel.querySelectorAll('.p2-hist-row.past').length, 2, 'all history rows rendered in history panel');
    const pastRow = historyPanel.querySelector('.p2-hist-row.past');
    assert.ok(pastRow, 'history row is shown in the list');
    pastRow.dispatchEvent({ type: 'click', target: pastRow, currentTarget: pastRow, preventDefault() {}, stopPropagation() {} });
    assert.equal(historyPanel.hidden, true, 'clicking a history row hides the list');
    assert.ok(view.querySelector('.pt-fr-past'), 'clicking a history row opens its card');
  } finally {
    globalThis.fetch = savedFetch;
    FY.forgetForYou();
  }
});

test('answering the last waiting question removes it from ptData.questions, keeps it at -1 in history, and lands on calm end card', async (t) => {
  setCurrent('pourtoi');
  reset([]);
  view.children.length = 0;
  t.mock.timers.enable({ apis: ['setTimeout'] });
  try {
    await FY.refreshForYou(true, undefined, Promise.resolve({ questions: [question(10)], decks: [], threads: [], badge: 1 }));
    assert.ok(view.querySelector('.pt-card.above'), 'waiting card is open');
    ptState.callbacks.ptWithdrawnHere(10, 10, {
      answer_options: [0], answered_at: '2026-01-02T10:00:00Z', answered_by_name: 'Louis',
    });
    assert.equal(FY.ptData.questions.length, 0, 'answered rid removed from ptData.questions');
    t.mock.timers.tick(500);
    for (let i = 0; i < 10; i++) await new Promise((r) => setImmediate(r));
    assert.equal(view.querySelector('.pt-card.above'), null, 'waiting card cleared');
    assert.equal(view.querySelector('.pt-fr-past'), null, 'does not jump to a past card');
    assert.equal(view.querySelector('.pt-stack .pt-end'), null, 'does not stack .pt-end');
    assert.ok(view.querySelector('.p2-end-card'), 'lands on calm end card');
    const historyPanel = view.querySelector('.p2-history-panel');
    assert.equal(historyPanel.hidden, true, 'history list remains hidden until clicked');
    view.querySelector('.p2-hist-btn').dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });
    assert.equal(historyPanel.hidden, false, 'opening History reveals settled question');
    assert.ok(historyPanel.querySelector('.p2-hist-row.past'), 'answered question stays in history list');
  } finally {
    t.mock.timers.reset();
    FY.forgetForYou();
  }
});

test('wheelCard scrolls .pt-oc-text in stacked mode when wheeling outside .pt-oc-text', () => {
  const layout = dom.makeEl('div');
  const card = dom.makeEl('article');
  card.className = 'pt-oc';
  const head = dom.makeEl('div');
  head.className = 'pt-cwho';
  const text = dom.makeEl('div');
  text.className = 'pt-oc-text';
  text.scrollTop = 10;
  text.scrollHeight = 400;
  text.clientHeight = 150;
  const cbody = dom.makeEl('div');
  cbody.className = 'pt-cbody';
  cbody.scrollHeight = 0;
  cbody.clientHeight = 0;
  text.appendChild(cbody);
  card.append(head, text);
  layout.appendChild(card);
  wheelCard(layout);

  let prevented = false;
  layout.dispatchEvent({
    type: 'wheel', target: head, deltaY: 30, deltaMode: 0, wheelDeltaY: -30, deltaX: 0,
    preventDefault() { prevented = true; },
  });
  assert.equal(prevented, true);
  assert.equal(text.scrollTop, 40);

  let innerPrevented = false;
  layout.dispatchEvent({
    type: 'wheel', target: cbody, deltaY: 30, deltaMode: 0, wheelDeltaY: -30, deltaX: 0,
    preventDefault() { innerPrevented = true; },
  });
  assert.equal(innerPrevented, false, 'wheel inside .pt-oc-text uses native scroll');
});

test('the mobile filter renders all project chips in a scrollable bar without collapsing into .pt-fr-more', () => {
  const prev = currentAppLanguage();
  setAppLanguage('en');
  try {
    const bar = dom.makeEl('div');
    const chosen = [];
    drawFilter(bar, 3, 1, [
      { name: 'Alpha', color: null, count: 2 },
      { name: 'Beta', color: null, count: 1 },
      { name: 'Gamma', color: null, count: 3 },
    ], null, { width: 390, menu: false, scroll: true }, (n) => chosen.push(n));
    assert.equal(bar.querySelector('details.pt-fr-more'), null);
    const chips = bar.querySelectorAll('.pt-fr-chip');
    assert.equal(chips.length, 5);
    assert.equal(chips[0].textContent, 'All3');
    press(chips[2]);
    assert.deepEqual(chosen, ['Alpha']);
  } finally {
    setAppLanguage(prev);
  }
});
