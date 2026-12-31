import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

const question = (id) => ({ request_id: id, thread_id: id, thread_subject: `S${id}`, author_handle: 'a@host',
  content: `Question ${id}?`, options: ['Yes', 'No'], created_at: `2026-12-25T09:0${id % 10}:00Z` });
const ALL = [1, 2, 3].map(question);
const event = (type, more = {}) => ({ type, preventDefault() {}, stopPropagation() {}, ...more });
const press = (el) => el.dispatchEvent(event('click', { target: el, currentTarget: el }));
const settle = async () => { for (let i = 0; i < 20; i++) await Promise.resolve(); };

let view, onDocument, store, history = [], setCurrent, FY, ptState, openRow;
const read = (questions, extra = {}, navigation = false) => FY.refreshForYou(navigation || undefined, undefined,
  Promise.resolve({ questions, decks: [], threads: [], ...extra }));
const opened = () => (view.querySelector('.pt-stack').hidden ? null : Number(view.querySelector('.pt-card.above')?.dataset.rid));

async function mount(questions = ALL) {
  setCurrent('pourtoi');
  store.clear();
  ptState.done.clear();
  ptState.gone.clear();
  view.replaceChildren();
  await read(questions, {}, true);
  await settle();
}

function screen(name, body) {
  test(name, async (t) => {
    const extraKeys = ['matchMedia', 'addEventListener', 'Element', 'CustomEvent', 'ResizeObserver', 'MutationObserver', 'sessionStorage', 'fetch'];
    const saved = Object.fromEntries(extraKeys.map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]));
    const { dom, restore } = installDom();
    const flat = (q = '') => ({ matches: String(q).includes('max-width: 640px'), addEventListener() {}, removeEventListener() {} });
    onDocument = {};
    store = new Map();
    history = [];
    globalThis.window.matchMedia = flat;
    globalThis.matchMedia = flat;
    globalThis.window.innerHeight = 844;
    globalThis.window.dispatchEvent = () => true;
    globalThis.window.requestAnimationFrame = () => 0;
    globalThis.addEventListener ??= () => {};
    globalThis.Element ??= globalThis.Node;
    globalThis.CustomEvent ??= class { constructor(type) { this.type = type; } };
    globalThis.ResizeObserver ??= class { observe() {} disconnect() {} };
    globalThis.MutationObserver ??= class { observe() {} disconnect() {} };
    globalThis.sessionStorage = { getItem: () => null, setItem() {} };
    globalThis.localStorage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v),
      removeItem: (k) => store.delete(k), get length() { return store.size; }, key: (i) => [...store.keys()][i] };
    globalThis.fetch = async () => new Response(JSON.stringify({ items: history, entries: [], refs: {}, next_cursor: null, previous_cursor: null }),
      { status: 200, headers: { 'Content-Type': 'application/json' } });
    globalThis.document.documentElement = { clientWidth: 1440, classList: { add() {}, remove() {}, toggle() {} }, dataset: {} };
    globalThis.document.addEventListener = (type, fn) => { (onDocument[type] ||= []).push(fn); };

    view = dom.makeEl('div');
    view.id = 'view-pourtoi';
    view.className = 'view on';
    const proto = Object.getPrototypeOf(view);
    proto.insertBefore = function insertBefore(node, ref) {
      if (node.parentNode) node.parentNode.removeChild(node);
      node.parentNode = this;
      const at = ref ? this.children.indexOf(ref) : -1;
      if (at < 0) this.children.push(node); else this.children.splice(at, 0, node);
      return node;
    };
    proto.value = '';
    Object.defineProperty(proto, 'firstChild', { get() { return this.children[0] || null; }, configurable: true });
    Object.defineProperty(proto, 'isConnected', {
      get() {
        for (let n = this; n; n = n.parentNode) if (n === view) return true;
        return false;
      },
      configurable: true,
    });
    const app = dom.makeEl('div');
    app.hidden = false;
    const inView = (sel) => sel.replace(/^#view-pourtoi(?:\.on)?\s*/, '');
    globalThis.document.querySelector = (sel) => (sel === '#view-pourtoi' || sel === '#view-pourtoi.on' ? view : sel === '#app' ? app
      : sel.startsWith('#view-pourtoi') ? view.querySelector(inView(sel)) : null);
    globalThis.document.querySelectorAll = (sel) => (sel.startsWith('#view-pourtoi') ? view.querySelectorAll(inView(sel)) : []);

    ({ setCurrent } = await import('../../../web/js/shell/state.ts'));
    FY = await import('../../../web/js/for-you/for-you.ts');
    ({ ptState } = await import('../../../web/js/for-you/for-you-shared.ts'));
    ({ openRow } = await import('../../../web/js/for-you/for-you-frieze.ts'));

    t.mock.timers.enable({ apis: ['setTimeout'] });
    try {
      await body(async () => { await settle(); t.mock.timers.tick(500); await settle(); });
    } finally {
      history = [];
      FY.forgetForYou();
      t.mock.timers.reset();
      restore();
      for (const k of extraKeys) {
        if (saved[k]) Object.defineProperty(globalThis, k, saved[k]);
        else delete globalThis[k];
      }
    }
  });
}

const GESTURES = {
  answer: (rid) => ptState.callbacks.ptWithdrawnHere(rid, rid, { answered_at: '2026-12-25T10:00:00Z' }),
  closing: (rid) => ptState.callbacks.ptWithdrawnHere(rid, rid, { withdrawn_at: '2026-12-25T10:00:00Z', withdrawn_by: 'reader' }),
  reminder: () => press(view.querySelector('.pt-remind .pt-remind-menu .btn')),
  'answer elsewhere': (rid) => read(ALL.filter((q) => q.request_id !== rid)),
};
const AFTER = { answer: [2, 3, 1], closing: [2, 3, 1], reminder: [2, 3, 1], 'answer elsewhere': [2, 1, 1] };

for (const [what, gesture] of Object.entries(GESTURES)) {
  screen(`the card opened after ${what} of the first, a middle and the last card`, async (elapse) => {
    for (const [i, rid] of [1, 2, 3].entries()) {
      await mount();
      openRow(`q${rid}`);
      await gesture(rid);
      await elapse();
      assert.equal(opened(), AFTER[what][i], `${what} on card ${rid}`);
      FY.forgetForYou();
    }
  });
}

screen('after the only card is answered, the end card takes its place and no card stays drawn', async (elapse) => {
  await mount([question(1)]);
  GESTURES.answer(1);
  await elapse();
  assert.ok(view.querySelector('.p2-end-card'));
  assert.equal(view.querySelector('.pt-stack .pt-card'), null);
});

screen('"Next", the right arrow and a swipe to the left open the same card', async () => {
  const gestures = {
    next: () => press(view.querySelector('.pt-card.above .pt-actions .pt-g.suiv')),
    arrow: () => { for (const fn of onDocument.keydown) fn(event('keydown', { key: 'ArrowRight', target: {} })); },
    swipe: () => {
      const card = view.querySelector('.pt-card.above');
      for (const [type, x] of [['pointerdown', 220], ['pointermove', 100], ['pointerup', 100]]) {
        card.dispatchEvent(event(type, { pointerType: 'touch', pointerId: 1, clientX: x, clientY: 300, target: card }));
      }
    },
  };
  for (const [name, gesture] of Object.entries(gestures)) {
    await mount();
    openRow('q2');
    gesture();
    await settle();
    assert.equal(opened(), 3, name);
    FY.forgetForYou();
  }
});

screen('a read keeps the open card, its draft and the scroll position', async () => {
  await mount();
  openRow('q2');
  const card = view.querySelector('.pt-card.above');
  const field = card.querySelector('.pt-text');
  field.value = 'half a sentence';
  view.scrollTop = 120;
  await read([...ALL, question(4)]);
  await settle();
  assert.equal(view.querySelector('.pt-card.above'), card);
  assert.equal(field.value, 'half a sentence');
  assert.equal(view.scrollTop, 120);
});

screen('a permission that arrives while a question is open does not take its place', async () => {
  await mount();
  openRow('q2');
  await read(ALL, { permissions: [{ id: 7, type: 'permission_request', tool: 'Bash', command: 'ls', options: ['allow', 'deny'] }] });
  await settle();
  assert.equal(opened(), 2);
  assert.equal(view.querySelector('.pt-fr-perm'), null);
});

screen('a question opened from "Set aside" or the history, then closed, leaves the same card as before', async () => {
  history = [{ ...question(8), waiting: false, answered_at: '2026-12-25T08:00:00Z', answer_text: 'ok' },
    { ...question(9), waiting: true }];
  for (const [button, row, after] of [['.p2-aside-btn', '.p2-hist-row.reminded', 1], ['.p2-hist-btn', '.p2-hist-row.past', null]]) {
    await mount();
    openRow('q2');
    press(view.querySelector(button));
    press(view.querySelector(row));
    assert.ok(view.querySelector('.pt-fr-past'), 'the card of the history is open');
    press(view.querySelector('.pt-fr-past .p2-back-list'));
    press(view.querySelector('.p2-hist-btn'));
    await settle();
    assert.equal(opened(), after, row);
    if (after === null) assert.ok(view.querySelector('.pt-fr-past'));
    FY.forgetForYou();
  }
});
