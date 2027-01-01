import nodeTest from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

let dom, ptState, ptQuestion, mountFrieze, refreshFrieze, forgetFrieze, openRow, move, leaveFor, settleQuestion, followingRow;
const handlers = {};

function test(name, fn) {
  return nodeTest(name, async (t) => {
    const extraKeys = ['matchMedia', 'addEventListener', 'Element', 'fetch'];
    const saved = Object.fromEntries(extraKeys.map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]));
    const installed = installDom();
    dom = installed.dom;
    const wide = (q = '') => ({ matches: !String(q).includes('reduced'), addEventListener() {}, removeEventListener() {} });
    globalThis.window.matchMedia = wide;
    globalThis.matchMedia = wide;
    globalThis.window.addEventListener = (type, fn) => { (handlers[type] ||= []).push(fn); };
    globalThis.addEventListener ??= () => {};
    globalThis.Element ??= globalThis.Node;
    globalThis.document.documentElement = { clientWidth: 1440 };
    globalThis.window.innerHeight = 900;
    globalThis.fetch = async () => new Response('{"items":[],"entries":[]}', { status: 200, headers: { 'Content-Type': 'application/json' } });
    const { chooseLanguage } = await import('../../../web/js/i18n/i18n.ts');
    await chooseLanguage('en');
    ({ ptState } = await import('../../../web/js/for-you/for-you-shared.ts'));
    ({ ptQuestion } = await import('../../../web/js/for-you/for-you-questions.ts'));
    ({ mountFrieze, refreshFrieze, forgetFrieze, openRow, move, leaveFor, settleQuestion, followingRow } = await import('../../../web/js/for-you/for-you-frieze.ts?world=for-you-frieze-redraw'));
    const savedCallbacks = { ...ptState.callbacks };
    ptState.callbacks.ptQuestion = ptQuestion;
    try {
      return await fn(t);
    } finally {
      for (const k of Object.keys(ptState.callbacks)) delete ptState.callbacks[k];
      Object.assign(ptState.callbacks, savedCallbacks);
      forgetFrieze();
      await chooseLanguage('fr');
      installed.restore();
      for (const k of extraKeys) {
        if (saved[k]) Object.defineProperty(globalThis, k, saved[k]);
        else delete globalThis[k];
      }
    }
  });
}

function makeMount() {
  const view = dom.makeEl('div');
  const proto = Object.getPrototypeOf(view);
  if (!Object.getOwnPropertyDescriptor(proto, 'firstChild')) {
    Object.defineProperty(proto, 'firstChild', { get() { return this.children[0] || null; }, configurable: true });
  }
  view.id = 'view-pourtoi';
  view.className = 'on';
  const layout = dom.makeEl('div');
  layout.dataset = {};
  const main = dom.makeEl('div');
  main.className = 'pt-main';
  const hero = dom.makeEl('div');
  hero.className = 'pt-hero';
  const pos = dom.makeEl('span');
  pos.className = 'p2-queue-pos';
  const slot = dom.makeEl('span');
  slot.className = 'p2-hist-slot';
  hero.append(pos, slot);
  const zone = dom.makeEl('section');
  zone.className = 'pt-stack';
  main.append(hero, zone);
  layout.appendChild(main);
  view.appendChild(layout);
  globalThis.document.querySelector = (s) => (s === '#view-pourtoi' ? view : s.startsWith('#view-pourtoi ') ? view.querySelector(s.slice('#view-pourtoi '.length)) : null);
  globalThis.document.querySelectorAll = (s) => (s.startsWith('#view-pourtoi ') ? view.querySelectorAll(s.slice('#view-pourtoi '.length)) : []);
  return { view, layout, main, zone, pos, slot };
}

test('Piste 2 linear chronological carousel renders peeks, keeps calm end card when empty, and opens past cards', async () => {
  const q = (id) => ({ request_id: id, thread_id: 1, thread_subject: `Fil ${id}`, author_handle: 'a@b', content: `Question ${id}?`, created_at: `2026-12-25T10:0${id}:00Z` });
  const pastItem = (id) => ({
    request_id: id, thread_id: 2, thread_subject: `Past ${id}`, author_handle: 'a@b',
    content: `Past question ${id}?`, options: ['Yes', 'No'], answer_options: [0],
    answered_at: `2026-12-25T09:${String(id).padStart(2, '0')}:00Z`, answered_by_name: 'Louis',
    created_at: `2026-12-25T08:${String(id).padStart(2, '0')}:00Z`, waiting: false, all_spaces: false, spaces: null,
  });
  const savedFetch = globalThis.fetch;
  globalThis.fetch = async () => new Response(JSON.stringify({ items: [pastItem(11), pastItem(10)], entries: [] }),
    { status: 200, headers: { 'Content-Type': 'application/json' } });
  try {
    const { layout, main, pos, slot } = makeMount();
    ptState.data = { questions: [1, 2, 3, 4].map(q), decks: [] };
    mountFrieze(layout, true);
    await new Promise((r) => setTimeout(r, 10));
    assert.ok(layout.classList.contains('pt-p2'), 'mounts .pt-p2 layout');
    const stage = main.querySelector('.p2-carousel-stage');
    assert.ok(stage && main.querySelector('.p2-history-panel'), 'mounts stage and history panel');
    assert.equal(stage.querySelectorAll('.p2-peek').length, 4, 'renders -2, -1, +1, +2 peeks around present');
    assert.equal(stage.querySelectorAll('.p2-peek-left.p2-peek-past').length, 2, 'left peeks are settled history');
    assert.equal(stage.querySelectorAll('.p2-peek-right.p2-peek-pending').length, 2, 'right peeks are waiting questions');
    assert.ok(stage.querySelector('.p2-peek-left.p2-peek-d1 .p2-peek-foot .p2-peek-pill'), 'past peek shows outcome pill footer');
    assert.ok(stage.querySelector('.p2-peek-right.p2-peek-d1 .p2-peek-foot'), 'pending peek renders footer preview');
    assert.equal(pos.textContent, '1 / 4');
    assert.equal(main.querySelector('.p2-history-panel').hidden, true);
    move(1);
    assert.equal(pos.textContent, '2 / 4', 'step forward updates carousel position');
    openRow('q11');
    assert.ok(stage.querySelector('.pt-fr-past'), 'navigating left into history opens full pastCard');
    assert.equal(main.querySelector('.p2-history-panel').hidden, true, 'carousel stays active when browsing past card');
    const presentBtn = slot.querySelector('.p2-present-btn');
    assert.ok(presentBtn && !presentBtn.hidden, 'back-to-present shortcut is visible while viewing past');
    presentBtn.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });
    assert.equal(pos.textContent, '1 / 4', 'back-to-present returns to first waiting card');
    forgetFrieze();

    ptState.data = { questions: [], decks: [] };
    mountFrieze(layout, true);
    await new Promise((r) => setTimeout(r, 10));
    const emptyStage = main.querySelector('.p2-carousel-stage');
    assert.equal(emptyStage.hidden, false, 'empty queue keeps stage visible with calm end card');
    assert.ok(emptyStage.querySelector('.p2-end-card'), 'renders calm Tout est tranché card');
    assert.equal(emptyStage.querySelectorAll('.p2-peek-left.p2-peek-past').length, 2, 'shows recent history on left');
    assert.equal(emptyStage.querySelectorAll('.p2-peek-right').length, 0, 'nothing on right when empty');
    assert.equal(main.querySelector('.p2-history-panel').hidden, true, 'history list stays hidden until clicked');
    const histBtn = main.querySelector('.p2-hist-btn');
    assert.ok(histBtn && !histBtn.hidden, 'History button stays accessible when pending === 0');
    histBtn.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });
    assert.equal(main.querySelector('.p2-history-panel').hidden, false, 'clicking History opens history list');
    histBtn.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });
    assert.equal(main.querySelector('.p2-history-panel').hidden, true, 'clicking History again returns to calm end card');
  } finally {
    globalThis.fetch = savedFetch;
    forgetFrieze();
    ptState.data = null;
  }
});

test('board-read and card-grew listeners remain registered for Piste 2 cards', () => {
  assert.ok(Array.isArray(handlers['pt-boards-read']) && handlers['pt-boards-read'].length > 0);
  assert.ok(Array.isArray(handlers['pt-card-grew']) && handlers['pt-card-grew'].length > 0);
});

test('ptQuestion hides stakes === "none" in For You while preserving it in threads', () => {
  const q = { request_id: 99, thread_id: 1, content: 'Question?', stakes: 'none', created_at: '2026-12-25T10:00:00Z' };
  assert.equal(ptQuestion(q).querySelector('.pt-stakes'), null);
  assert.ok(ptQuestion(q, { inThread: true }).querySelector('.pt-stakes'));
});

test('armCard auto-grows .pt-text up to options/open caps and resets cleanly when cleared', async () => {
  const { armCard } = await import('../../../web/js/for-you/for-you-card-dress.ts');
  const buildCard = (withOption) => {
    const card = dom.makeEl('article');
    card.dataset = { rid: '88' };
    if (withOption) {
      const opt = dom.makeEl('button');
      opt.className = 'pt-copt';
      card.append(opt);
    }
    const reply = dom.makeEl('div');
    reply.className = 'pt-reply';
    const field = dom.makeEl('textarea');
    field.className = 'pt-text';
    field.value = '';
    field.scrollHeight = 40;
    const send = dom.makeEl('button');
    send.className = 'btn primary';
    reply.append(field, send);
    card.append(reply);
    return { card, field, send };
  };

  const open = buildCard(false);
  armCard(open.card);
  assert.equal(open.field.style.height, '88px');
  assert.equal(open.field.style.overflowY, 'hidden');
  open.field.value = 'Ligne 1\nLigne 2\nLigne 3\nLigne 4\nLigne 5';
  open.field.scrollHeight = 165;
  open.card.dispatchEvent({ type: 'input', preventDefault() {}, stopPropagation() {} });
  assert.equal(open.field.style.height, '165px');
  assert.equal(open.field.style.overflowY, 'hidden');
  open.field.scrollHeight = 310;
  open.card.dispatchEvent({ type: 'input', preventDefault() {}, stopPropagation() {} });
  assert.equal(open.field.style.height, '240px');
  assert.equal(open.field.style.overflowY, 'auto');
  open.field.value = '';
  open.field.scrollHeight = 40;
  open.card.dispatchEvent({ type: 'reset', preventDefault() {}, stopPropagation() {} });
  assert.equal(open.field.style.height, '88px');

  const withOpts = buildCard(true);
  armCard(withOpts.card);
  assert.equal(withOpts.field.style.height, '44px');
  withOpts.field.value = 'Précision longue';
  withOpts.field.scrollHeight = 200;
  withOpts.card.dispatchEvent({ type: 'input', preventDefault() {}, stopPropagation() {} });
  assert.equal(withOpts.field.style.height, '160px');
  assert.equal(withOpts.field.style.overflowY, 'auto');
});

test('ptQuestion long titles receive .pt-fr-long and advice badge moves inline inside option label', () => {
  const q = {
    request_id: 97, thread_id: 1, author_handle: 'a@b', created_at: '2026-12-25T10:00:00Z',
    recommended: 0, confidences: [80, 20],
    content: `${'A'.repeat(100)}?\nContext paragraph.`,
    options: ['Option A — detail', 'Option B — other'],
  };
  ptState.data = { questions: [q], decks: [] };
  try {
    const { layout, main } = makeMount();
    mountFrieze(layout, true);
    const title = main.querySelector('.p2-card .pt-ctitle');
    assert.ok(title && title.classList.contains('pt-fr-long'));
    const label = main.querySelector('.p2-card .pt-copt.reco .pt-copt-l');
    assert.ok(label && label.querySelector('.pt-advice'));
  } finally {
    forgetFrieze();
    ptState.data = null;
  }
});

test('remounting mountFrieze after clear(el) replaces old .pt-stack and stale peeks without duplicating singletons', () => {
  const q = (id) => ({ request_id: id, thread_id: 1, thread_subject: `Fil ${id}`, author_handle: 'a@b', content: `Question ${id}?`, created_at: `2026-12-25T10:0${id}:00Z` });
  const buildShell = (view) => {
    const layout = dom.makeEl('div');
    layout.dataset = {};
    const main = dom.makeEl('div');
    main.className = 'pt-main';
    const hero = dom.makeEl('div');
    hero.className = 'pt-hero';
    const pos = dom.makeEl('span');
    pos.className = 'p2-queue-pos';
    const slot = dom.makeEl('span');
    slot.className = 'p2-hist-slot';
    hero.append(pos, slot);
    const zone = dom.makeEl('section');
    zone.className = 'pt-stack';
    main.append(hero, zone);
    layout.appendChild(main);
    view.appendChild(layout);
    return { layout, main, zone, pos, slot };
  };
  try {
    const { view, layout: l1, zone: z1 } = makeMount();
    ptState.data = { questions: [1, 2].map(q), decks: [] };
    mountFrieze(l1, true);
    assert.deepEqual(l1.querySelector('.p2-carousel-stage').querySelectorAll('.pt-stack'), [z1]);

    view.replaceChildren();
    const { layout: l2, main: m2, zone: z2, pos: p2, slot: s2 } = buildShell(view);
    mountFrieze(l2, true);

    const stage2 = m2.querySelector('.p2-carousel-stage');
    stage2.isConnected = true;
    assert.deepEqual(stage2.querySelectorAll('.pt-stack'), [z2], 'stage holds strictly the new .pt-stack');
    assert.equal(stage2.querySelectorAll('.p2-peeks').length, 1);
    assert.equal(m2.querySelectorAll('.pt-fr-head-bar').length, 1);
    assert.equal(m2.querySelectorAll('.p2-carousel-stage').length, 1);
    assert.equal(m2.querySelectorAll('.p2-history-panel').length, 1);
    assert.equal(s2.querySelectorAll('.p2-hist-btn').length, 1);

    ptState.data = { questions: [q(2)], decks: [] };
    refreshFrieze();
    assert.deepEqual(stage2.querySelectorAll('.pt-stack'), [z2]);
    assert.equal(p2.textContent, '1 / 1');
    assert.equal(stage2.querySelectorAll('.p2-peek').length, 0);
    assert.equal(z2.querySelector('.pt-card.above').dataset.rid, '2');

    view.replaceChildren();
    const { layout: l3, main: m3, zone: z3 } = buildShell(view);
    ptState.data = { questions: [], decks: [] };
    mountFrieze(l3, true);
    assert.deepEqual(m3.querySelector('.p2-carousel-stage').querySelectorAll('.pt-stack'), [z3]);
    assert.equal(m3.querySelector('.p2-peeks').children.length, 0);
    assert.equal(m3.querySelector('.p2-carousel-stage').hidden, false);
    assert.ok(m3.querySelector('.p2-end-card'));
    assert.equal(m3.querySelector('.p2-history-panel').hidden, true);
  } finally {
    forgetFrieze();
    ptState.data = null;
  }
});

test('attachAuxNav preserves .pt-fr-open on pastCard and pastEntryCard (deck) in carousel and History list', async () => {
  const navigated = [];
  const saved = { location: globalThis.location, history: globalThis.history, dispatchEvent: globalThis.dispatchEvent };
  globalThis.location = { pathname: '/', search: '', hash: '' };
  globalThis.history = {
    pushState: (_s, _t, p) => navigated.push(String(p)),
    replaceState: (_s, _t, p) => navigated.push(String(p)),
  };
  globalThis.dispatchEvent = () => true;
  const savedFetch = globalThis.fetch;
  globalThis.fetch = async () => new Response(JSON.stringify({
    items: [{
      request_id: 21, thread_id: 7, thread_subject: 'Fil question', author_handle: 'a@b',
      content: '**Question tranchée ?**\nDétail.', options: ['Oui', 'Non'], answer_options: [0],
      answered_at: '2026-12-25T10:00:00Z', answered_by_name: 'Louis',
      created_at: '2026-12-25T09:00:00Z', waiting: false, all_spaces: false, spaces: null,
    }],
    entries: [{
      kind: 'deck', id: 9, sub_state: 'decide', outcome: 'answered', title: 'Revue doc',
      summary: 'Résumé document.', actor_session_role: 'Arch', thread_id: 12, thread_subject: 'Architecture',
      deck_round: 1, deck_blocks_total: 2, deck_blocks_decided: 2,
      created_at: '2026-12-25T08:00:00Z', decided_at: '2026-12-25T11:00:00Z', all_spaces: false, spaces: null,
    }],
    refs: {},
  }), { status: 200, headers: { 'Content-Type': 'application/json' } });
  try {
    const { layout, main } = makeMount();
    ptState.data = { questions: [], decks: [] };
    mountFrieze(layout, true);
    await new Promise((r) => setTimeout(r, 15));

    openRow('e-deck-9');
    const deckCard = main.querySelector('.p2-carousel-stage .pt-fr-past-entry');
    assert.ok(deckCard, 'deck pastEntryCard opens in carousel');
    const topOpen = deckCard.querySelector('.pt-actions .pt-fr-open');
    const bodyOpen = deckCard.querySelector('.pt-oc-side .pt-fr-open-doc');
    assert.ok(topOpen, 'top bar keeps .pt-fr-open after attachAuxNav in carousel');
    assert.ok(bodyOpen, 'deck pastEntryCard pins CTA .pt-fr-open-doc in fixed bottom dock');
    assert.ok(deckCard.querySelector('.pt-actions .prec') && deckCard.querySelector('.pt-actions .suiv'));
    topOpen.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });
    assert.equal(navigated.at(-1), '/threads/12');
    bodyOpen.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });
    assert.equal(navigated.at(-1), '/threads/12/doc/t9');

    main.querySelector('.p2-hist-btn').dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });
    const qRow = [...main.querySelectorAll('.p2-hist-row')].find((r) => r.textContent.includes('Fil question'));
    assert.ok(qRow, 'question row appears in History list');
    qRow.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });
    const pastQ = main.querySelector('.p2-carousel-stage .pt-fr-past');
    assert.ok(pastQ.querySelector('.pt-actions .p2-back-list'), 'History mode keeps back-to-list button');
    const qOpen = pastQ.querySelector('.pt-actions .pt-fr-open');
    assert.ok(qOpen, 'History mode preserves .pt-fr-open alongside back-to-list');
    qOpen.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });
    assert.equal(navigated.at(-1), '/threads/7#m21');
  } finally {
    forgetFrieze();
    ptState.data = null;
    globalThis.fetch = savedFetch;
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k]; else globalThis[k] = v;
    }
  }
});

test('regression #2714: showSelected unhides zone after permission/past when a question arrives', () => {
  const q = (id) => ({ request_id: id, thread_id: 1, thread_subject: `Fil ${id}`, author_handle: 'a@b', content: `Question ${id}?`, created_at: `2026-12-25T10:${String(id).padStart(2, '0')}:00Z` });
  const permission = { id: 7, type: 'permission_request', tool: 'Bash', command: 'ls', options: ['allow', 'deny'] };
  try {
    const { layout, main, zone, pos } = makeMount();
    ptState.data = { questions: [], decks: [], permissions: [permission] };
    mountFrieze(layout, true);
    main.querySelector('.p2-carousel-stage').isConnected = true;
    assert.equal(zone.hidden, true, 'permission card hides question stack');
    assert.ok(main.querySelector('.pt-fr-perm'));

    ptState.sysSettled.add('sys-permission-7');
    ptState.data = { questions: [q(42)], decks: [], permissions: [] };
    refreshFrieze();

    assert.equal(zone.hidden, false, 'waiting question unhides .pt-stack');
    assert.equal(main.querySelector('.pt-fr-perm'), null, 'stale permission card is cleared');
    assert.equal(pos.textContent, '1 / 1');
    const card = zone.querySelector('.pt-card.above.p2-card');
    assert.ok(card && card.dataset.rid === '42', 'renders and dresses waiting question');
  } finally {
    ptState.sysSettled.clear();
    forgetFrieze();
    ptState.data = null;
  }
});

test('regression #2714: leaveFor flushes stale updates when target vanishes during 450ms and mountFrieze clears leaving', async () => {
  const q = (id) => ({ request_id: id, thread_id: 1, thread_subject: `Fil ${id}`, author_handle: 'a@b', content: `Question ${id}?`, created_at: `2026-12-25T10:0${id}:00Z` });
  try {
    const { layout, main, zone, pos } = makeMount();
    ptState.data = { questions: [q(1), q(2)], decks: [] };
    mountFrieze(layout, true);
    const stage = main.querySelector('.p2-carousel-stage');
    stage.isConnected = true;

    ptState.data = { questions: [q(2)], decks: [] };
    settleQuestion(q(1), { answer_options: [0], answered_at: '2026-12-25T10:05:00Z' });
    leaveFor('q2', 20);

    ptState.data = { questions: [q(3)], decks: [] };
    refreshFrieze();
    await new Promise((r) => setTimeout(r, 35));

    assert.equal(stage.hidden, false);
    assert.equal(zone.hidden, false);
    assert.equal(pos.textContent, '1 / 1');
    const card = zone.querySelector('.pt-card.above.p2-card');
    assert.ok(card, 'expected .pt-card.above.p2-card');
    assert.equal(card.dataset.rid, '3', 'falls back to remaining question when leave target disappeared');

    leaveFor('q3', 60);
    ptState.data = { questions: [q(4)], decks: [] };
    mountFrieze(layout, true);
    assert.equal(pos.textContent, '1 / 1');
    const remounted = zone.querySelector('.pt-card.above.p2-card');
    assert.ok(remounted && remounted.dataset.rid === '4', 'mountFrieze clears pending leaving timer');
  } finally {
    forgetFrieze();
    ptState.data = null;
  }
});

test('the card room is measured again when the quota ribbon or the content above arrives, and the card and its draft stay (#2777)', async () => {
  const q = (id) => ({ request_id: id, thread_id: 1, thread_subject: `Fil ${id}`, author_handle: 'a@b', content: `Question ${id}?`, created_at: `2026-12-25T10:0${id}:00Z` });
  const header = dom.makeEl('header');
  const ribbon = dom.makeEl('div');
  const observers = [];
  const savedRO = globalThis.ResizeObserver;
  globalThis.ResizeObserver = class {
    constructor(cb) { this.cb = cb; this.observed = []; this.disconnected = false; observers.push(this); }
    observe(el) { this.observed.push(el); }
    disconnect() { this.disconnected = true; }
  };
  const { view, layout, main, zone } = makeMount();
  const baseQuery = globalThis.document.querySelector;
  globalThis.document.querySelector = (s) => (s === '#app > header.top' ? header
    : s === '#forfaits' ? ribbon : s === '#view-pourtoi.on' ? view : baseQuery(s));
  try {
    ptState.data = { questions: [q(1)], decks: [] };
    mountFrieze(layout, true);
    await new Promise((r) => setTimeout(r, 10));
    const stage = main.querySelector('.p2-carousel-stage');
    stage.isConnected = true;
    assert.equal(observers.length, 1, 'one room observer while the screen is mounted');
    assert.deepEqual(observers[0].observed, [header, ribbon, main], 'watches the header, the ribbon and what stands above the stage');

    const vars = {};
    layout.style = { setProperty: (k, v) => { vars[k] = v; }, removeProperty: (k) => { delete vars[k]; } };
    let top = 142;
    stage.getBoundingClientRect = () => ({ top });
    observers[0].cb();
    assert.equal(vars['--p2-card-h'], '742px', 'card measured below the header');

    const card = zone.querySelector('.pt-card.above.p2-card');
    assert.ok(card, 'card drawn');
    const field = card.querySelector('.pt-text');
    assert.ok(field, 'card has a reply field');
    field.value = 'Brouillon en cours';

    top = 179;
    observers[0].cb();
    assert.equal(vars['--p2-card-h'], '705px', 'room computed again once the ribbon pushed the stage down');
    assert.equal(zone.querySelector('.pt-card.above.p2-card'), card, 'same card node, not redrawn');
    assert.equal(card.querySelector('.pt-text').value, 'Brouillon en cours', 'half-typed answer kept');

    top = 142;
    observers[0].cb();
    assert.equal(vars['--p2-card-h'], '742px', 'room comes back when the ribbon folds away');

    top = 425;
    observers[0].cb();
    top = 152;
    observers[0].cb();
    assert.equal(vars['--p2-card-h'], '732px', 'room comes back once a welcome card above the stage leaves');

    forgetFrieze();
    assert.equal(observers[0].disconnected, true, 'forgetFrieze disconnects the room observer');
  } finally {
    globalThis.ResizeObserver = savedRO;
    globalThis.document.querySelector = baseQuery;
    forgetFrieze();
    ptState.data = null;
  }
});

test('shortcuts, 3-section overview, reminded opening, and followingRow at track end (#2813, #2820)', async () => {
  const q = (id, subject = `Fil ${id}`) => ({
    request_id: id, thread_id: id, thread_subject: subject, author_handle: 'a@b',
    content: `**Question ${id}?**\nDetail ${id}`, created_at: `2026-12-27T10:0${id}:00Z`,
  });
  const { view, layout, main, slot, pos } = makeMount();
  const baseQuery = globalThis.document.querySelector;
  const savedFetch = globalThis.fetch;
  const savedStorage = globalThis.localStorage;
  const store = new Map();
  globalThis.localStorage = {
    getItem: (k) => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => { store.set(k, String(v)); },
    removeItem: (k) => { store.delete(k); },
  };
  globalThis.document.querySelector = (s) => (s === '#view-pourtoi.on' ? view : baseQuery(s));
  const click = { type: 'click', preventDefault() {}, stopPropagation() {} };
  try {
    globalThis.fetch = async () => new Response(JSON.stringify({
      items: [
        { ...q(9, 'Fil Rappel'), waiting: true },
        { ...q(8, 'Fil Passé'), waiting: false, answered_at: '2026-12-27T09:00:00Z', answered_by_name: 'Louis', answer_text: 'OK' },
      ],
      entries: [], refs: {}, next_cursor: null, previous_cursor: null,
    }), { status: 200, headers: { 'Content-Type': 'application/json' } });
    ptState.data = { questions: [q(1), q(2), q(3)], decks: [] };
    mountFrieze(layout, true);
    await new Promise((r) => setTimeout(r, 50));

    const stage = main.querySelector('.p2-carousel-stage');
    stage.isConnected = true;
    const asideBtn = slot.querySelector('.p2-aside-btn');
    assert.ok(asideBtn && !asideBtn.hidden, 'Set aside shortcut visible when pendingCount > 0');
    assert.equal(asideBtn.textContent, 'Set aside (1)', 'only the reminded card is set aside');
    assert.equal(pos.hidden, false);
    assert.equal(pos.textContent, '1 / 3');

    openRow('q1');
    assert.equal(followingRow(1), 'q2', 'answering/deferring lands on the next unanswered card');

    asideBtn.dispatchEvent(click);
    const historyBox = main.querySelector('.p2-history-panel');
    assert.equal(historyBox.hidden, false);
    const sections = [...historyBox.querySelectorAll('.p2-overview-section')].map((s) => s.dataset.overviewGroup);
    assert.deepEqual(sections, ['unanswered', 'aside', 'answered']);

    let scrollCalls = 0;
    const asideSec = historyBox.querySelector('[data-overview-group="aside"]');
    asideSec.scrollIntoView = () => { scrollCalls++; };
    asideBtn.dispatchEvent(click);
    assert.equal(scrollCalls, 1, 'clicking Set aside shortcut scrolls once to the section');
    refreshFrieze();
    assert.equal(scrollCalls, 1, 'subsequent refreshFrieze does not re-scroll');

    const remindedRow = historyBox.querySelector('.p2-hist-row.reminded');
    assert.ok(remindedRow, 'reminded row rendered in Set aside');
    remindedRow.dispatchEvent(click);
    const past = stage.querySelector('.pt-fr-past');
    assert.ok(past, 'reminded card opens in detail view');
    assert.ok(past.querySelector('.pt-fr-state.is-reminded'), 'shows reminded waiting state instead of closed');
    assert.ok(past.querySelector('.p2-back-list'), 'Back to list button attached');

    past.querySelector('.p2-back-list').dispatchEvent(click);
    assert.equal(historyBox.querySelector('.p2-hist-row.is-later'), null, 'no local later row any more');

    ptState.data = {
      questions: [q(1)], decks: [],
      permissions: [{ id: 7, type: 'permission_request', tool: 'Bash', command: 'ls', options: ['allow', 'deny'] }],
    };
    refreshFrieze();
    openRow('q1');
    assert.equal(followingRow(1), 'sys-permission-7', 'followingRow at track end falls back to remaining system/permission card');
  } finally {
    globalThis.document.querySelector = baseQuery;
    globalThis.fetch = savedFetch;
    globalThis.localStorage = savedStorage;
    forgetFrieze();
    ptState.data = null;
  }
});

test('returning to For You opens a remind_back card that arrived in background while away (#2821)', () => {
  const q = (id, over = {}) => ({
    request_id: id, thread_id: 1, thread_subject: `Fil ${id}`, author_handle: 'a@b',
    content: `Question ${id}?`, created_at: `2026-12-27T10:0${id}:00Z`, ...over,
  });
  try {
    const { layout, zone } = makeMount();
    ptState.data = { questions: [q(1), q(2)], decks: [] };
    mountFrieze(layout, true);
    openRow('q2');
    assert.equal(zone.querySelector('.pt-card.above.p2-card')?.dataset.rid, '2');

    ptState.data = { questions: [q(3, { remind_back: true }), q(1), q(2)], decks: [] };
    const next = makeMount();
    mountFrieze(next.layout, true);
        assert.equal(next.zone.querySelector('.pt-card.above.p2-card')?.dataset.rid, '3');

    ptState.data = { questions: [q(1), q(2)], decks: [] };
    const away = makeMount();
    mountFrieze(away.layout, true);
        assert.equal(away.zone.querySelector('.pt-card.above.p2-card')?.dataset.rid, '1');
  } finally {
    forgetFrieze();
    ptState.data = null;
  }
});
