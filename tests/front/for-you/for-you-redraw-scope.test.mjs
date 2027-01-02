import nodeTest from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

let dom, isWide = true, store, mainEl, view, proto, setCurrent, FY, ptState;
const flush = async () => { for (let i = 0; i < 10; i++) await new Promise((r) => setImmediate(r)); };

function test(name, fn) {
  return nodeTest(name, async (t) => {
    const extraKeys = ['matchMedia', 'addEventListener', 'Element', 'CustomEvent', 'ResizeObserver', 'MutationObserver', 'sessionStorage', 'fetch'];
    const saved = Object.fromEntries(extraKeys.map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]));
    const installed = installDom();
    dom = installed.dom;
    isWide = true;
    const makeMatchMedia = (q = '') => ({
      matches: String(q).includes('min-width: 1024px') ? isWide : false,
      addEventListener() {},
      removeEventListener() {},
    });
    globalThis.window.matchMedia = makeMatchMedia;
    globalThis.matchMedia = makeMatchMedia;
    globalThis.window.innerHeight = 900;
    globalThis.window.dispatchEvent = () => true;
    globalThis.addEventListener ??= () => {};
    globalThis.Element ??= globalThis.Node;
    globalThis.CustomEvent ??= class { constructor(type) { this.type = type; } };
    globalThis.ResizeObserver ??= class { observe() {} disconnect() {} };
    globalThis.MutationObserver ??= class { observe() {} disconnect() {} };
    store = new Map();
    globalThis.sessionStorage = { getItem: () => null, setItem() {} };
    globalThis.localStorage = {
      getItem: (k) => store.get(k) ?? null,
      setItem: (k, v) => store.set(k, v),
      removeItem: (k) => store.delete(k),
      get length() { return store.size; },
      key: (i) => [...store.keys()][i],
    };
    globalThis.fetch = async () => new Response('{"items":[]}', { status: 200, headers: { 'Content-Type': 'application/json' } });
    globalThis.document.documentElement = { clientWidth: 1440, classList: { add() {}, remove() {}, toggle() {} }, dataset: {} };

    mainEl = dom.makeEl('main');
    mainEl.scrollTop = 0;
    mainEl.getBoundingClientRect = () => ({ top: 0, bottom: 900 });
    view = dom.makeEl('div');
    view.id = 'view-pourtoi';
    mainEl.appendChild(view);

    proto = Object.getPrototypeOf(view);
    proto.insertBefore = function insertBefore(node, ref) {
      if (node.parentNode) node.parentNode.removeChild(node);
      node.parentNode = this;
      const at = ref ? this.children.indexOf(ref) : -1;
      if (at < 0) this.children.push(node); else this.children.splice(at, 0, node);
      return node;
    };
    proto.closest = function closest(sel) {
      for (let n = this; n && n.nodeType === 1; n = n.parentNode) if (n.matches(sel)) return n;
      return null;
    };
    proto.removeAttribute = function removeAttribute(k) { delete this.attrs[k]; };
    proto.contains = function contains(other) {
      for (let n = other; n; n = n.parentNode) if (n === this) return true;
      return false;
    };
    proto.cloneNode = function cloneNode() {
      const c = dom.makeEl(this.tagName.toLowerCase());
      c.attrs = { ...this.attrs };
      c.dataset = { ...this.dataset };
      return c;
    };
    proto.getBoundingClientRect = () => ({ top: 100, bottom: 200 });
    proto.value = '';
    Object.defineProperty(proto, 'firstChild', { get() { return this.children[0] || null; }, configurable: true });
    Object.defineProperty(proto, 'isConnected', {
      get() { for (let n = this; n; n = n.parentNode) if (n === mainEl) return true; return false; },
      configurable: true,
    });
    globalThis.window.requestAnimationFrame ??= () => 0;

    const app = dom.makeEl('div');
    app.hidden = false;
    globalThis.document.querySelector = (sel) => (sel === '#view-pourtoi' ? view
      : sel === '#view-pourtoi.on' ? (view.classList.contains('on') ? view : null)
      : sel === '#app' ? app
      : sel.startsWith('#view-pourtoi ') ? view.querySelector(sel.slice('#view-pourtoi '.length)) : null);

    const { chooseLanguage } = await import('../../../web/js/i18n/i18n.ts');
    await chooseLanguage('en');
    ({ setCurrent } = await import('../../../web/js/shell/state.ts'));
    FY = await import('../../../web/js/for-you/for-you.ts');
    ({ ptState } = await import('../../../web/js/for-you/for-you-shared.ts'));

    t.mock.timers.enable({ apis: ['setTimeout'] });
    try {
      return await fn(t);
    } finally {
      FY.forgetForYou();
      t.mock.timers.reset();
      await chooseLanguage('fr');
      installed.restore();
      for (const k of extraKeys) {
        if (saved[k]) Object.defineProperty(globalThis, k, saved[k]);
        else delete globalThis[k];
      }
    }
  });
}

const makeQuestion = (id) => ({
  request_id: id,
  thread_id: id,
  thread_subject: `Thread ${id}`,
  author_handle: 'claude@host',
  content: `Decision ${id}\nChoose an option.`,
  options: ['Option A — fast', 'Option B — safe'],
  created_at: `2026-12-25T10:${String(id).padStart(2, '0')}:00Z`,
});

const makeThread = (id) => ({
  thread_id: id,
  subject: `Thread ${id}`,
  last_activity_at: `2026-12-25T10:${String(id).padStart(2, '0')}:00Z`,
  me_participant: true,
  pinned: id === 1,
  excerpts: [{ author: 'claude@host', excerpt: `Update ${id}`, created_at: `2026-12-25T10:${String(id).padStart(2, '0')}:00Z` }],
});

test('For You does not render .pt-bottom / .pt-thread and keeps layout and card nodes when a new question arrives', async () => {
  isWide = true;
  setCurrent('pourtoi');
  store.clear();
  ptState.done.clear();
  const threads = Array.from({ length: 20 }, (_, i) => makeThread(i + 1));

  try {
    await FY.refreshForYou(true, undefined, Promise.resolve({
      questions: [makeQuestion(1)],
      decks: [],
      threads,
    }));

    const layoutBefore = view.querySelector('.pt-layout');
    const cardBefore = view.querySelector('.pt-card.above');
    assert.equal(view.querySelector('.pt-bottom'), null, 'no .pt-bottom thread grid on For You');
    assert.equal(view.querySelectorAll('.pt-thread').length, 0, 'no .pt-thread cards rendered on For You');

    const optBtn = cardBefore.querySelector('.pt-copt');
    globalThis.document.activeElement = optBtn;
    mainEl.scrollTop = 240;

    await FY.refreshForYou(undefined, undefined, Promise.resolve({
      questions: [makeQuestion(2), makeQuestion(1)],
      decks: [],
      threads,
    }));

    assert.equal(view.querySelector('.pt-layout'), layoutBefore, '.pt-layout node is preserved');
    assert.equal(view.querySelector('.pt-bottom'), null, '.pt-bottom stays absent after refresh');
    assert.equal(view.querySelector('.pt-card.above'), cardBefore, 'open question card node is preserved');
    assert.equal(globalThis.document.activeElement, optBtn, 'focus on open card option survives refresh');
    assert.equal(mainEl.scrollTop, 240, 'scroll position survives refresh');
  } finally {
    globalThis.document.activeElement = null;
    FY.forgetForYou();
  }
});

test('refresh never drops typed input, focus, or an open menu', async () => {
  isWide = false;
  setCurrent('pourtoi');
  store.clear();
  ptState.done.clear();
  const threads = [makeThread(1), makeThread(2)];

  try {
    await FY.refreshForYou(true, undefined, Promise.resolve({
      questions: [makeQuestion(1)],
      decks: [],
      threads,
    }));

    const textarea = view.querySelector('.pt-card.above .pt-text');
    textarea.tagName = 'TEXTAREA';
    textarea.value = 'Draft in progress';
    globalThis.document.activeElement = textarea;

    const menu = view.querySelector('.pt-card.above .pt-more-menu');
    delete menu.attrs.hidden;
    menu.hidden = false;
    mainEl.scrollTop = 180;

    await FY.refreshForYou(undefined, undefined, Promise.resolve({
      questions: [makeQuestion(2), makeQuestion(1)],
      decks: [],
      threads: [makeThread(1), { ...makeThread(2), excerpts: [{ author: 'claude@host', excerpt: 'Changed', created_at: '2026-12-25T11:00:00Z' }] }],
    }));

    assert.equal(view.querySelector('.pt-card.above .pt-text'), textarea, 'textarea node kept while typing');
    assert.equal(textarea.value, 'Draft in progress', 'typed text kept');
    assert.equal(globalThis.document.activeElement, textarea, 'focus kept');
    assert.equal(menu.hidden, false, 'open card menu kept');
    assert.equal(mainEl.scrollTop, 180, 'scroll kept');
  } finally {
    globalThis.document.activeElement = null;
    FY.forgetForYou();
  }
});

test('return navigation (renderForYou(true)) followed by refresh keeps a single .pt-stack and updates it', async () => {
  isWide = true;
  setCurrent('pourtoi');
  store.clear();
  ptState.done.clear();
  const threads = [makeThread(1), makeThread(2)];

  try {
    await FY.refreshForYou(true, undefined, Promise.resolve({
      questions: [makeQuestion(1), makeQuestion(2)],
      decks: [],
      threads,
    }));
    const firstStack = view.querySelector('.pt-stack');
    assert.ok(firstStack);

    await FY.refreshForYou(true, undefined, Promise.resolve({
      questions: [makeQuestion(1), makeQuestion(2)],
      decks: [],
      threads,
    }));
    const stacksAfterReturn = view.querySelectorAll('.pt-stack');
    assert.equal(stacksAfterReturn.length, 1, 'return navigation leaves strictly one .pt-stack');
    assert.notEqual(stacksAfterReturn[0], firstStack, 'old .pt-stack is not retained in .p2-carousel-stage');
    assert.equal(view.querySelectorAll('.p2-carousel-stage').length, 1);
    assert.equal(view.querySelectorAll('.p2-peeks').length, 1);
    assert.equal(view.querySelectorAll('.pt-fr-head-bar').length, 1);
    assert.equal(view.querySelectorAll('.p2-history-panel').length, 1);

    await FY.refreshForYou(false, undefined, Promise.resolve({
      questions: [makeQuestion(2)],
      decks: [],
      threads,
    }));
    assert.equal(view.querySelectorAll('.pt-stack').length, 1);
    const activeCard = view.querySelector('.pt-stack .pt-card.above');
    assert.ok(activeCard);
    assert.ok(activeCard.textContent.includes('Decision 2'), 'single stack shows updated Decision 2');
    assert.ok(!activeCard.textContent.includes('Decision 1'), 'stale Decision 1 is gone');
  } finally {
    FY.forgetForYou();
  }
});

test('the cadence ribbon stays on screen across an in-place refresh', async () => {
  isWide = true;
  setCurrent('pourtoi');
  store.clear();
  ptState.done.clear();
  const questions = [{ ...makeQuestion(1), tier: 'blocking' }, makeQuestion(2)];

  try {
    await FY.refreshForYou(true, undefined, Promise.resolve({ questions, decks: [], threads: [makeThread(1)] }));
    await FY.refreshForYou(false, undefined, Promise.resolve({ questions: [...questions, makeQuestion(3)], decks: [], threads: [makeThread(1)] }));
    const ribbons = view.querySelectorAll('.pt-fr-ribbon');
    assert.equal(ribbons.length, 1);
    assert.equal(ribbons[0].querySelectorAll('.pt-fr-level').length, 2);
  } finally {
    FY.forgetForYou();
  }
});

test('regression #2714: answering a question keeps the remaining 1/1 request or deck visible after transition and SSE refresh', async (t) => {
  isWide = true;
  setCurrent('pourtoi');
  store.clear();
  ptState.done.clear();
  view.className = 'on';
  const origDocQS = globalThis.document.querySelector;
  const matchesBareAttr = (el, sel) => {
    const fixed = sel.replace(/\[([a-zA-Z0-9_-]+)\]/g, (_full, attr) => {
      const k = attr.startsWith('data-') ? attr.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase()) : null;
      return k ? (el.dataset[k] !== undefined ? '' : '[data-__missing__="1"]') : (attr in el.attrs ? '' : '[__missing__="1"]');
    });
    if (!fixed) return true;
    const classes = [...fixed.matchAll(/\.([a-zA-Z0-9_-]+)/g)].map((m) => m[1]);
    return classes.every((c) => el.classList.contains(c)) && !fixed.includes('[data-__missing__="1"]') && !fixed.includes('[__missing__="1"]');
  };
  const closestWithSys = (el, sel) => {
    if (sel.includes('.pt-steps > *')) {
      for (let n = el; n && n.nodeType === 1; n = n.parentNode) {
        const p = n.parentNode;
        if (p && (p.classList.contains('pt-steps') || p.classList.contains('pt-sides'))) return n;
        if (n.classList.contains('pt-assemblages') || n.classList.contains('pt-pinv-list')) return n;
      }
      return null;
    }
    return proto.closest.call(el, sel);
  };
  globalThis.document.querySelector = (sel) => {
    if (sel.startsWith('#view-pourtoi ') && sel.includes('[data-')) {
      const last = sel.split(' ').at(-1);
      const classPrefix = sel.slice('#view-pourtoi '.length).split(' ').slice(0, -1).join(' ');
      const scope = classPrefix ? view.querySelector(classPrefix) : view;
      const stack = scope ? [scope] : [];
      while (stack.length) {
        const n = stack.shift();
        if (n !== view && n !== scope && n.nodeType === 1 && matchesBareAttr(n, last)) {
          n.closest = (s) => closestWithSys(n, s);
          return n;
        }
        if (n.children) stack.push(...n.children);
      }
      return null;
    }
    const found = origDocQS(sel);
    if (found && sel.startsWith('#view-pourtoi ')) found.closest = (s) => closestWithSys(found, s);
    return found;
  };
  try {
    await FY.refreshForYou(true, undefined, Promise.resolve({
      questions: [makeQuestion(1)],
      decks: [],
      join_requests: [{ id: 19, thread_id: 5, thread_subject: 'Join T', who: 'agent@host', reason: 'Help', requested_on: '2026-12-25T10:00:00Z', ref: 'agent@host' }],
      badge: 2,
      threads: [makeThread(1)],
    }));

    assert.equal(view.querySelector('.p2-queue-pos').textContent, '1 / 2');
    ptState.callbacks.ptWithdrawnHere(1, 1, { answer_options: [0], answered_at: '2026-12-25T10:02:00Z' });
    await FY.refreshForYou('geste', undefined, Promise.resolve({
      questions: [],
      decks: [],
      join_requests: [{ id: 19, thread_id: 5, thread_subject: 'Join T', who: 'agent@host', reason: 'Help', requested_on: '2026-12-25T10:00:00Z', ref: 'agent@host' }],
      badge: 1,
      threads: [makeThread(1)],
    }));
    await flush();
    t.mock.timers.tick(480);
    await flush();

    assert.equal(view.querySelector('.p2-queue-pos').textContent, '1 / 1');
    assert.ok(view.querySelector('.pt-fr-head-bar').textContent.includes('1'));
    const shownJoin = view.querySelector('.pt-fr-sys');
    assert.equal(shownJoin?.dataset.key, 'sys-join-19', 'the remaining join request has its card');

    FY.forgetForYou();
    ptState.done.clear();

    await FY.refreshForYou(true, undefined, Promise.resolve({
      questions: [makeQuestion(1)],
      decks: [{ id: 8, title: 'Review deck', author: 'dev', thread_id: 9, thread_subject: 'Deck thread', reader: { state: 'to_answer', remaining: 1, unread: false }, decisions: 1, created_at: '2026-12-25T09:00:00Z', ready_at: '2026-12-25T09:30:00Z' }],
      threads: [makeThread(1)],
    }));
    ptState.callbacks.ptWithdrawnHere(1, 1, { answer_options: [0], answered_at: '2026-12-25T10:02:00Z' });
    await FY.refreshForYou('geste', undefined, Promise.resolve({
      questions: [],
      decks: [{ id: 8, title: 'Review deck', author: 'dev', thread_id: 9, thread_subject: 'Deck thread', reader: { state: 'to_answer', remaining: 1, unread: false }, decisions: 1, created_at: '2026-12-25T09:00:00Z', ready_at: '2026-12-25T09:30:00Z' }],
      threads: [makeThread(1)],
    }));
    await flush();
    t.mock.timers.tick(480);
    await flush();

    assert.equal(view.querySelector('.p2-queue-pos').textContent, '1 / 1');
    assert.equal(view.querySelector('.p2-carousel-stage').hidden, false);
    assert.equal(view.querySelector('.pt-stack').hidden, false);
    const deckCard = view.querySelector('.pt-stack .pt-card.above.p2-card');
    assert.ok(deckCard && deckCard.textContent.includes('Review deck'), 'remaining deck card stays visible and dressed');

    const sysFixtures = [
      ['pending_agent_invites', [{ id: 1, requester_handle: 'a@b', target_agent_id: 2, target_agent_name: 'Helper', thread_id: 3, thread_subject: 'T', created_at: '2026-12-25T10:00:00Z' }]],
      ['gateway_proposals', [{ id: 2, requester_handle: 'a@b', thread_id: 3, thread_subject: 'T', name: 'gw', duration_h: 24, history_scope: 'since', created_at: '2026-12-25T10:00:00Z' }]],
      ['unapproved_repositories', [{ machine_id: 1, machine: 'box', key: '/repo', path: '/repo', name: 'repo', tools: ['claude'] }]],
      ['disconnections', [{ id: 'd1', tool_name: 'Claude', machine: 'box', since: '2026-12-25T10:00:00Z' }]],
      ['launch_consents', [{ machine_id: 1, machine: 'box', tool: 'claude', kind: 'first', request: {} }]],
      ['project_alerts', [{ id: 3, repository_id: 4, display_name: 'repo', kind: 'conflict', new_version: 2, created_at: '2026-12-25T10:00:00Z' }]],
      ['compactions', [{ id: 4, handle: 'a@b', session_code: 'x', requester: 'a@b', requested_on: '2026-12-25T10:00:00Z' }]],
      ['join_requests', [{ id: 5, thread_id: 6, thread_subject: 'T', who: 'a@b', reason: 'Help', requested_on: '2026-12-25T10:00:00Z', ref: 'a@b' }]],
      ['abandoned_handoffs', [{ id: 6, handle: 'a@b', session_code: 'x', requester: 'a@b', abandoned_at: '2026-12-25T10:00:00Z' }]],
      ['launch_refusals', [{ id: 12, kind: 'auto_launch', machine: 'box', machine_id: 1, session: null, reason: 'Refused', occurred_at: '2026-12-25T10:00:00Z', spaces: [], all_spaces: false, project_name: 'repo', color_slot: null, color_hex: null, thread_id: null, thread_subject: null }]],
      ['enrollments', [{ kind: 'machine', machine: 'box', user_code: 'ABCD', requested_at: '2026-12-25T10:00:00Z' }]],
      ['new_logins', [{ id: 7, ip: '203.0.113.1', at: '2026-12-25T10:00:00Z' }]],
      ['factor_changes', [{ id: 8, kind: 'passkey', action: 'added', origin: 'lan', at: '2026-12-25T10:00:00Z' }]],
    ];
    for (const [field, list] of sysFixtures) {
      FY.forgetForYou();
      ptState.done.clear();
      ptState.done.add(999);
      await FY.refreshForYou(true, undefined, Promise.resolve({ questions: [], decks: [], [field]: list, badge: 1, threads: [makeThread(1)] }));
      assert.equal(view.querySelector('.p2-queue-pos').textContent, '1 / 1', `${field}: queue pos is 1 / 1`);
      assert.equal(view.querySelector('.pt-stack').hidden, true, `${field}: .pt-stack is hidden`);
      assert.equal(view.querySelector('.pt-stack .pt-end'), null, `${field}: never shows .pt-end when pending > 0`);
      assert.equal(view.querySelector('.p2-end-card'), null, `${field}: never shows .p2-end-card when pending > 0`);
      const shown = view.querySelector('.pt-fr-sys');
      assert.ok(shown && shown.parentNode?.classList.contains('p2-carousel-stage'), `${field}: renders its card inside .p2-carousel-stage`);
      const reqChip = view.querySelectorAll('.pt-fr-chip')[1];
      assert.ok(reqChip, `${field}: requests filter chip is rendered`);
      reqChip.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });
      assert.equal(view.querySelector('.p2-queue-pos').textContent, '1 / 1', `${field} filtered: queue pos is 1 / 1`);
      assert.equal(view.querySelector('.pt-stack').hidden, true, `${field} filtered: .pt-stack is hidden`);
      assert.equal(view.querySelector('.pt-stack .pt-end'), null, `${field} filtered: never shows .pt-end`);
      assert.equal(view.querySelector('.p2-end-card'), null, `${field} filtered: never shows .p2-end-card`);
      const shownFiltered = view.querySelector('.pt-fr-sys');
      assert.ok(shownFiltered && shownFiltered.parentNode?.classList.contains('p2-carousel-stage'), `${field} filtered: keeps its card inside .p2-carousel-stage`);
    }
  } finally {
    globalThis.document.querySelector = origDocQS;
    view.className = '';
    FY.forgetForYou();
  }
});

test('a resolved system card leaves no ghost behind, and the next item takes its place', async (t) => {
  isWide = true;
  setCurrent('pourtoi');
  store.clear();
  ptState.done.clear();
  view.className = 'on';
  const invite = (id) => ({ id, requester_handle: 'a@b', target_agent_id: 2, target_agent_name: `Helper ${id}`, thread_id: 3, thread_subject: 'T', created_at: '2026-12-25T10:00:00Z' });
  const read = (extra) => Promise.resolve({ questions: [], decks: [], threads: [makeThread(1)], ...extra });
  try {
    await FY.refreshForYou(true, undefined, read({ pending_agent_invites: [invite(1)], badge: 1 }));
    assert.equal(view.querySelectorAll('.pt-fr-sys').length, 1);

    await FY.refreshForYou('geste', undefined, read({ pending_agent_invites: [invite(2)], badge: 1 }));
    assert.equal(view.querySelectorAll('.pt-fr-sys').length, 1, 'the card is replaced, never doubled');

    await FY.refreshForYou('geste', undefined, read({ pending_agent_invites: [], badge: 0 }));
    assert.equal(view.querySelectorAll('.pt-fr-sys').length, 1, 'the settled card stays to be read, alone');
    assert.ok(view.querySelector('.pt-fr-sys').textContent.includes('Settled elsewhere.'));
    await flush();
    t.mock.timers.tick(3100);
    await flush();
    assert.equal(view.querySelectorAll('.pt-fr-sys').length, 0, 'then it leaves no ghost');
    assert.ok(view.querySelector('.p2-end-card'), 'the calm end card is shown');
  } finally {
    view.className = '';
    FY.forgetForYou();
  }
});

test('the screen title follows the cards: one fewer decision, then a settled card read as information', async (t) => {
  isWide = true;
  setCurrent('pourtoi');
  store.clear();
  ptState.done.clear();
  ptState.sysSettled.clear();
  view.className = 'on';
  const invite = (id) => ({ id, requester_handle: 'a@b', target_agent_id: 2, target_agent_name: `Helper ${id}`, thread_id: 3, thread_subject: 'T', created_at: `2026-12-25T10:0${id}:00Z` });
  const read = (list) => Promise.resolve({ questions: [], decks: [], threads: [makeThread(1)], pending_agent_invites: list, badge: list.length });
  const title = () => view.querySelector('.pt-h1').textContent;
  try {
    await FY.refreshForYou(true, undefined, read([invite(1), invite(2), invite(3)]));
    assert.match(title(), /\b3\b/);

    const shown = view.querySelector('.pt-fr-sys').dataset.key;
    const savedFetch = globalThis.fetch;
    const rest = () => [invite(1), invite(2), invite(3)].filter((i) => `sys-invite-${i.id}` !== shown);
    globalThis.fetch = async (path, init) => new Response(JSON.stringify(init?.method === 'POST' ? { ok: true }
      : { questions: [], decks: [], threads: [makeThread(1)], pending_agent_invites: rest(), badge: 2, items: [] }),
    { status: 200, headers: { 'Content-Type': 'application/json' } });
    const press = (el) => el.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });
    globalThis.document.body ??= globalThis.document.createElement('body');
    press(view.querySelector('.pt-fr-sys').querySelectorAll('.pt-copt')[2]);
    press(view.querySelector('.pt-fr-sys').querySelector('.pt-reply .btn.primary'));
    await flush();
    t.mock.timers.tick(700);
    await flush();
    globalThis.fetch = savedFetch;
    assert.match(title(), /\b2\b/, 'the refused one no longer counts');

    await FY.refreshForYou('geste', undefined, read([]));
    assert.ok(view.querySelector('.pt-fr-sys').textContent.includes('Settled elsewhere.'));
    assert.equal(title(), 'For your information', 'never "nothing waits" above a card');
  } finally {
    view.className = '';
    FY.forgetForYou();
  }
});
