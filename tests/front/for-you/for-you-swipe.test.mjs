import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';
import {
  LEFT_EDGE_PX, RIGHT_SHIFT_MAX, LATER_REVEAL_PX,
  isLeftEdgeStart, canSwipeRight, gestureAxis, swipeFeedback, swipeOutcome,
} from '../../../web/js/for-you/for-you-swipe-pure.js';
import { GESTURE_THRESHOLD, CLICK_THRESHOLD } from '../../../web/js/for-you/for-you-sections-pure.js';

const press = (el) => { el.onclick?.(); el.dispatchEvent({ type: 'click', currentTarget: el, preventDefault() {}, stopPropagation() {} }); };

test('thresholds and left-edge guard', () => {
  assert.equal(GESTURE_THRESHOLD, 104);
  assert.equal(isLeftEdgeStart(0), true);
  assert.equal(isLeftEdgeStart(LEFT_EDGE_PX), true);
  assert.equal(isLeftEdgeStart(LEFT_EDGE_PX + 1), false);
});

test('canSwipeRight allows only single-choice un-answered question with recommended option', () => {
  assert.equal(canSwipeRight({ hasRecommended: true }), true);
  assert.equal(canSwipeRight({ hasRecommended: false }), false);
  assert.equal(canSwipeRight({ hasRecommended: true, isPermission: true }), false);
  assert.equal(canSwipeRight({ hasRecommended: true, isMulti: true }), false);
  assert.equal(canSwipeRight({ hasRecommended: true, isDeck: true }), false);
  assert.equal(canSwipeRight({ hasRecommended: true, isAnswered: true }), false);
});

test('gestureAxis separates tap, horizontal swipe, and vertical scroll', () => {
  assert.equal(gestureAxis(4, 5, 6), 'tap');
  assert.equal(gestureAxis(CLICK_THRESHOLD + 5, 3, 15), 'horizontal');
  assert.equal(gestureAxis(-20, 4, 20), 'horizontal');
  assert.equal(gestureAxis(6, 20, 21), 'vertical');
  assert.equal(gestureAxis(12, -12, 17), 'vertical');
});

test('swipeFeedback tracks left displacement, whole Later reveal, and right cap at 8 px', () => {
  const shortLeft = swipeFeedback({ dx: -30, dy: 0, traveled: 30, canRight: true });
  assert.equal(shortLeft.side, 'left');
  assert.equal(shortLeft.showLater, false);
  assert.equal(shortLeft.ready, false);
  assert.equal(shortLeft.cardX, -30);
  assert.equal(shortLeft.vers, 'presque-tard');

  const midLeft = swipeFeedback({ dx: -LATER_REVEAL_PX, dy: 0, traveled: LATER_REVEAL_PX, canRight: true });
  assert.equal(midLeft.showLater, true);
  assert.equal(midLeft.ready, false);
  assert.equal(midLeft.progress, LATER_REVEAL_PX / 104);

  const readyLeft = swipeFeedback({ dx: -104, dy: 10, traveled: 104, canRight: true });
  assert.equal(readyLeft.ready, true);
  assert.equal(readyLeft.progress, 1);
  assert.equal(readyLeft.vers, 'tard');

  const midRight = swipeFeedback({ dx: 52, dy: 0, traveled: 52, canRight: true });
  assert.equal(midRight.side, 'right');
  assert.equal(midRight.progress, 0.5);
  assert.equal(midRight.cardX, 4);
  assert.equal(midRight.ready, false);
  assert.equal(midRight.vers, 'presque-droite');

  const farRight = swipeFeedback({ dx: 180, dy: 0, traveled: 180, canRight: true });
  assert.equal(farRight.ready, true);
  assert.equal(farRight.progress, 1);
  assert.equal(farRight.cardX, RIGHT_SHIFT_MAX);
  assert.equal(farRight.vers, 'droite');

  const disabledRight = swipeFeedback({ dx: 150, dy: 0, traveled: 150, canRight: false });
  assert.equal(disabledRight.side, 'none');
  assert.equal(disabledRight.progress, 0);
  assert.equal(disabledRight.cardX, 0);
  assert.equal(disabledRight.vers, '');
});

test('swipeOutcome requires >= 104 px without cancellation or moving back', () => {
  assert.equal(swipeOutcome({ dx: -104, dy: 0, traveled: 104, canRight: true }), 'later');
  assert.equal(swipeOutcome({ dx: -50, dy: 0, traveled: 120, canRight: true }), 'none');
  assert.equal(swipeOutcome({ dx: 104, dy: 0, traveled: 104, canRight: true }), 'recommended');
  assert.equal(swipeOutcome({ dx: 40, dy: 0, traveled: 120, canRight: true }), 'none');
  assert.equal(swipeOutcome({ dx: 120, dy: 0, traveled: 120, canRight: false }), 'none');
  assert.equal(swipeOutcome({ dx: 120, dy: 0, traveled: 120, canRight: true, cancelled: true }), 'none');
});

test('armSwipe ticks recommended, moves shape, reveals Later, ignores multi/left-edge, and saves draft on left', async () => {
  const { dom, restore } = installDom();
  const prevMatch = globalThis.window.matchMedia;
  const prevFetch = globalThis.fetch;
  const prevAdd = globalThis.addEventListener;
  const prevStorage = globalThis.localStorage;
  const prevDocQuery = globalThis.document.querySelector;
  const store = new Map();
  const app = dom.makeEl('div');
  app.hidden = false;
  let fetchCalls = 0, phone = true, desktop = false;
  globalThis.addEventListener ??= () => {};
  globalThis.localStorage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v), removeItem: (k) => store.delete(k), get length() { return store.size; }, key: (i) => [...store.keys()][i] };
  globalThis.document.querySelector = (sel) => (sel === '#app' ? app : prevDocQuery(sel));
  globalThis.fetch = async () => { fetchCalls++; return new Response('{}', { status: 200 }); };
  globalThis.window.matchMedia = (q) => ({ get matches() { return q === '(min-width: 1024px)' ? desktop : phone; }, addEventListener() {}, removeEventListener() {} });
  globalThis.matchMedia = globalThis.window.matchMedia;
  try {
    const { ptState, ptReadDraft, readLater, writeLater } = await import('../../../web/js/for-you/for-you-shared.js');
    const { ptQuestion } = await import('../../../web/js/for-you/for-you-questions.js');
    const { drawCard } = await import('../../../web/js/for-you/for-you-card.js');
    writeLater([]);
    let offered = null;
    ptState.callbacks.ptQuestion = ptQuestion;
    ptState.callbacks.refreshForYou = () => {};
    ptState.callbacks.offerLaterUndo = (rid) => { offered = rid; };
    ptState.done.clear();
    ptState.multi.clear();
    ptState.current = null;
    ptState.data = {
      questions: [{
        request_id: 910, thread_id: 1, thread_subject: 'T', author_handle: 'a@b',
        content: 'Pick one?', options: ['Alpha', 'Beta'], recommended: 0,
        created_at: '2026-12-25T09:00:00Z',
      }],
    };
    const frise = dom.makeEl('div');
    frise.className = 'pt-frise';
    const shape = dom.makeEl('div');
    shape.className = 'pt-os';
    const zone = dom.makeEl('div');
    frise.append(shape, zone);
    drawCard(zone);
    const card = zone.querySelector('.pt-card');
    const optA = card.querySelector('.pt-copt[data-i="0"]');
    const optB = card.querySelector('.pt-copt[data-i="1"]');
    const field = card.querySelector('.pt-text');
    field.value = 'keep these words';
    press(optB);
    assert.equal(optB.classList.contains('chosen'), true);

    const drag = (x0, y0, x1, y1, midX = x1, target = optB, inspect = null) => {
      card.dispatchEvent({ type: 'pointerdown', pointerType: 'touch', pointerId: 1, clientX: x0, clientY: y0, target });
      card.dispatchEvent({ type: 'pointermove', pointerType: 'touch', pointerId: 1, clientX: midX, clientY: y1, target });
      if (midX !== x1) card.dispatchEvent({ type: 'pointermove', pointerType: 'touch', pointerId: 1, clientX: x1, clientY: y1, target });
      inspect?.();
      card.dispatchEvent({ type: 'pointerup', pointerType: 'touch', pointerId: 1, clientX: x1, clientY: y1, target });
    };

    drag(12, 300, 150, 300);
    assert.equal(optA.classList.contains('chosen'), false, 'left-edge start ignored');

    drag(100, 300, 108, 420);
    assert.equal(optA.classList.contains('chosen'), false, 'vertical gesture yields to scroll');

    drag(100, 300, 140, 300, 230);
    assert.equal(optA.classList.contains('chosen'), false, 'pull-back cancels');

    card.classList.add('multi');
    drag(100, 300, 230, 300, 230, optB, () => {
      assert.equal(card.dataset.vers || '', '', 'multi-choice must not light up during swipe');
      assert.equal(card.style.transform, '', 'multi-choice must not shift card');
      assert.equal(shape.style.transform, '', 'multi-choice must not shift shape');
    });
    assert.equal(optA.classList.contains('chosen'), false, 'multi-choice ignores right swipe');
    let clickBlocked = false;
    card.dispatchEvent({ type: 'click', target: optB, preventDefault() { clickBlocked = true; }, stopPropagation() {} });
    assert.equal(clickBlocked, true);
    card.classList.remove('multi');

    drag(200, 300, 140, 300, 170, optB, () => {
      assert.equal(card.style.transform, 'translate3d(-60px, 0, 0)');
      assert.equal(shape.style.transform, 'translate3d(-60px, 0, 0)');
      const ind = zone.querySelector('.pt-swipe-later');
      assert.equal(ind?.dataset.show, '1');
      assert.equal(ind?.dataset.vers, 'presque-tard');
    });
    assert.equal(zone.querySelector('.pt-swipe-later'), null);

    drag(100, 300, 220, 300, 220, optB, () => {
      assert.equal(card.dataset.vers, 'droite');
      assert.equal(card.style.transform, 'translate3d(8px, 0, 0)');
      assert.equal(shape.style.transform, 'translate3d(8px, 0, 0)');
    });
    assert.equal(optA.classList.contains('chosen'), true, 'right swipe ticks recommended');
    assert.equal(optB.classList.contains('chosen'), false);
    assert.equal(field.value, 'keep these words');
    assert.equal(fetchCalls, 0);

    drag(220, 300, 100, 300, 100, optA);
    assert.deepEqual(readLater(), [910]);
    assert.deepEqual(ptReadDraft(910), { o: [0], t: 'keep these words' });
    assert.equal(offered, 910);
  } finally {
    phone = true; desktop = false;
    globalThis.window.matchMedia = prevMatch;
    globalThis.matchMedia = prevMatch;
    globalThis.fetch = prevFetch;
    globalThis.localStorage = prevStorage;
    globalThis.document.querySelector = prevDocQuery;
    if (prevAdd === undefined) delete globalThis.addEventListener;
    else globalThis.addEventListener = prevAdd;
    restore();
  }
});

test('createLaterUndo honours stacked vs >=1280, timer expiry, and consumeOpening', async (t) => {
  const { dom, restore } = installDom();
  const prevAdd = globalThis.addEventListener;
  globalThis.addEventListener ??= () => {};
  t.mock.timers.enable({ apis: ['setTimeout'] });
  try {
    const { createLaterUndo } = await import('../../../web/js/for-you/for-you-rows.js');
    const layout = dom.makeEl('div');
    const list = dom.makeEl('div');
    const older = dom.makeEl('div');
    older.className = 'pt-fr-row pt-fr-older';
    list.appendChild(older);
    layout.appendChild(list);
    let below = 48, stacked = true, restored = null;
    const row = { key: 'q5', kind: 'waiting', rid: 5, title: 'Title', author: 'Dev', subject: 'Reader', at: '2026-12-25T09:00:00Z', color: '#4488cc' };
    const ctrl = createLaterUndo({
      geometry: () => ({ stacked, below, bottom: 660, stageTop: 56 }),
      list: () => list,
      openCard: () => dom.makeEl('article'),
      findRow: (rid) => (rid === 5 ? row : undefined),
      restore: (r) => { restored = r.rid; },
    });

    stacked = false;
    ctrl.offer(5);
    ctrl.paint();
    assert.equal(list.querySelector('.pt-fr-undo'), null, 'desktop >= 1280 shows no Undo row');
    assert.equal(layout.querySelector('.pt-fr-undo-bar'), null, 'desktop >= 1280 shows no Undo bar');

    stacked = true;
    ctrl.offer(5);
    ctrl.paint();
    assert.equal(older.hidden, true);
    assert.ok(list.querySelector('.pt-fr-undo'));
    ctrl.consumeOpening(false);
    assert.ok(list.querySelector('.pt-fr-undo'), 'passive refresh keeps Undo');
    ctrl.consumeOpening(true);
    assert.equal(list.querySelector('.pt-fr-undo'), null, 'explicit row switch clears Undo');

    ctrl.offer(5);
    ctrl.paint();
    assert.ok(list.querySelector('.pt-fr-undo'));
    t.mock.timers.tick(6000);
    assert.equal(list.querySelector('.pt-fr-undo'), null, '6s expiry removes Undo');

    below = 0;
    ctrl.offer(5);
    ctrl.paint();
    const bar = layout.querySelector('.pt-fr-undo-bar');
    assert.ok(bar, 'small phone / keyboard uses floating undo bar');
    press(bar.querySelector('.pt-fr-undo-btn'));
    assert.equal(restored, 5);
    assert.equal(layout.querySelector('.pt-fr-undo-bar'), null);
  } finally {
    t.mock.timers.reset();
    if (prevAdd === undefined) delete globalThis.addEventListener;
    else globalThis.addEventListener = prevAdd;
    restore();
  }
});

test('drawn For You screen keeps Undo across refreshes, restores choice/text, expires at 6s, and hides at >=1280', async (t) => {
  const { dom, restore } = installDom();
  const prevMatch = globalThis.window.matchMedia;
  const prevFetch = globalThis.fetch;
  const prevAdd = globalThis.addEventListener;
  const prevDocQuery = globalThis.document.querySelector;
  const prevDocAll = globalThis.document.querySelectorAll;
  const prevDocAdd = globalThis.document.addEventListener;
  const prevDocEl = globalThis.document.documentElement;
  const prevStorage = globalThis.localStorage;
  const prevDispatch = globalThis.window.dispatchEvent;
  const prevRaf = globalThis.window.requestAnimationFrame;
  const prevH = globalThis.window.innerHeight;
  const store = new Map();
  let desktop = false, phone = true;
  t.mock.timers.enable({ apis: ['setTimeout'] });
  const app = dom.makeEl('div');
  app.hidden = false;
  const view = dom.makeEl('div');
  view.id = 'view-pourtoi';
  view.className = 'view on';
  const proto = Object.getPrototypeOf(view);
  const prevInsertBefore = proto.insertBefore;
  const prevRemoveAttribute = proto.removeAttribute;
  const prevCloneNode = proto.cloneNode;
  const prevAnimate = proto.animate;
  const prevFirstChild = Object.getOwnPropertyDescriptor(proto, 'firstChild');
  const prevValue = proto.value;
  proto.value = '';
  proto.removeAttribute = function removeAttribute(k) { delete this.attrs[k]; };
  proto.cloneNode = function cloneNode() { return dom.makeEl(this.tagName); };
  proto.animate = function animate() { return { cancel() {}, pause() {}, play() {}, currentTime: 0, finished: Promise.resolve(), onfinish: null }; };
  Object.defineProperty(proto, 'firstChild', { configurable: true, get() { return this.children[0] || null; } });
  proto.insertBefore = function insertBefore(node, ref) {
    if (node.parentNode) node.parentNode.removeChild(node);
    node.parentNode = this;
    const at = ref ? this.children.indexOf(ref) : -1;
    if (at < 0) this.children.push(node); else this.children.splice(at, 0, node);
    return node;
  };
  app.appendChild(view);
  globalThis.Element ??= globalThis.Node;
  globalThis.CustomEvent ??= class { constructor(type) { this.type = type; } };
  globalThis.ResizeObserver ??= class { observe() {} disconnect() {} };
  globalThis.MutationObserver ??= class { observe() {} disconnect() {} };
  globalThis.addEventListener ??= () => {};
  globalThis.window.dispatchEvent = () => {};
  globalThis.window.requestAnimationFrame = () => 0;
  globalThis.localStorage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v), removeItem: (k) => store.delete(k), get length() { return store.size; }, key: (i) => [...store.keys()][i] };
  globalThis.document.addEventListener = () => {};
  globalThis.document.documentElement = { get clientWidth() { return desktop ? 1440 : 390; }, classList: { add() {}, remove() {}, toggle() {} }, dataset: {} };
  globalThis.document.querySelector = (sel) => (sel === '#view-pourtoi' || sel === '#view-pourtoi.on' ? view
    : sel === '#app' ? app : sel.startsWith('#view-pourtoi') ? view.querySelector(sel.replace(/^#view-pourtoi(?:\.on)?\s*/, '')) : null);
  globalThis.document.querySelectorAll = (sel) => (sel.startsWith('#view-pourtoi') ? view.querySelectorAll(sel.replace(/^#view-pourtoi(?:\.on)?\s*/, '')) : []);
  globalThis.window.innerHeight = 844;
  globalThis.window.matchMedia = (q) => ({ get matches() { return q === '(min-width: 1024px)' ? desktop : q === '(prefers-reduced-motion: reduce)' ? desktop : phone; }, addEventListener() {}, removeEventListener() {} });
  globalThis.matchMedia = globalThis.window.matchMedia;
  const bodyText = JSON.stringify({ items: [], next_cursor: null, previous_cursor: null, refs: {} });
  globalThis.fetch = async () => ({ ok: true, status: 200, headers: new Headers({ 'Content-Type': 'application/json' }), text: async () => bodyText, json: async () => JSON.parse(bodyText) });
  const mkQ = (id, min) => ({ request_id: id, thread_id: id, thread_subject: `S${id}`, author_handle: 'a@b',
    content: `Question ${id}?`, options: ['Yes', 'No'], recommended: 0, created_at: `2026-12-25T09:${min}:00Z` });
  try {
    const { setCurrent } = await import('../../../web/js/shell/state.js');
    const FY = await import('../../../web/js/for-you/for-you.js');
    const { ptState, readLater, writeLater } = await import('../../../web/js/for-you/for-you-shared.js');
    setCurrent('pourtoi');
    writeLater([]);
    ptState.done.clear();
    ptState.current = null;
    const q1 = mkQ(801, '01'), q2 = mkQ(802, '05'), q3 = mkQ(803, '09');
    await FY.refreshForYou(true, undefined, Promise.resolve({ questions: [q2, q1], decks: [], threads: [] }));
    const card1 = view.querySelector('.pt-card.above');
    assert.equal(card1.dataset.rid, '801');
    press(card1.querySelector('.pt-copt[data-i="1"]'));
    card1.querySelector('.pt-text').value = 'saved words';
    card1.dispatchEvent({ type: 'pointerdown', pointerType: 'touch', pointerId: 1, clientX: 220, clientY: 300, target: card1 });
    card1.dispatchEvent({ type: 'pointermove', pointerType: 'touch', pointerId: 1, clientX: 100, clientY: 300, target: card1 });
    card1.dispatchEvent({ type: 'pointerup', pointerType: 'touch', pointerId: 1, clientX: 100, clientY: 300, target: card1 });
    await Promise.resolve();
    await Promise.resolve();
    assert.equal(ptState.current, 802);
    assert.ok(view.querySelector('.pt-fr-undo-bar'), 'Undo bar appears after left swipe');

    await FY.refreshForYou(false, undefined, Promise.resolve({ questions: [q3, q2, q1], decks: [], threads: [] }));
    assert.ok(view.querySelector('.pt-fr-undo-bar'), 'Undo survives refresh bringing new question');

    press(view.querySelector('.pt-fr-undo-btn'));
    assert.equal(ptState.current, 801);
    const restored = view.querySelector('.pt-card.above');
    assert.equal(restored.querySelector('.pt-copt[data-i="1"]').classList.contains('chosen'), true);
    assert.equal(restored.querySelector('.pt-text').value, 'saved words');

    press(view.querySelector('.pt-actions .pt-g.tard'));
    assert.ok(view.querySelector('.pt-fr-undo-bar'), 'Undo bar appears after Later button');
    t.mock.timers.tick(6000);
    assert.equal(view.querySelector('.pt-fr-undo-bar'), null, 'Undo expires after 6s');
    assert.deepEqual(readLater(), [801]);

    desktop = true; phone = false;
    await FY.refreshForYou(true, undefined, Promise.resolve({ questions: [q3, q2], decks: [], threads: [] }));
    press(view.querySelector('.pt-actions .pt-g.tard'));
    assert.equal(view.querySelector('.pt-fr-undo'), null);
    assert.equal(view.querySelector('.pt-fr-undo-bar'), null, 'no Undo at >= 1280 px');
    FY.forgetForYou();
    for (let i = 0; i < 6; i++) await Promise.resolve();
    t.mock.timers.tick(2000);
    for (let i = 0; i < 6; i++) await Promise.resolve();
  } finally {
    t.mock.timers.reset();
    globalThis.window.innerHeight = prevH;
    globalThis.window.matchMedia = prevMatch;
    globalThis.matchMedia = prevMatch;
    globalThis.fetch = prevFetch;
    globalThis.document.querySelector = prevDocQuery;
    globalThis.document.querySelectorAll = prevDocAll;
    globalThis.document.addEventListener = prevDocAdd;
    globalThis.document.documentElement = prevDocEl;
    globalThis.localStorage = prevStorage;
    globalThis.window.dispatchEvent = prevDispatch;
    globalThis.window.requestAnimationFrame = prevRaf;
    proto.insertBefore = prevInsertBefore;
    if (prevAnimate === undefined) delete proto.animate;
    else proto.animate = prevAnimate;
    if (prevCloneNode === undefined) delete proto.cloneNode;
    else proto.cloneNode = prevCloneNode;
    if (prevRemoveAttribute === undefined) delete proto.removeAttribute;
    else proto.removeAttribute = prevRemoveAttribute;
    if (prevFirstChild) Object.defineProperty(proto, 'firstChild', prevFirstChild);
    else delete proto.firstChild;
    if (prevValue === undefined) delete proto.value;
    else proto.value = prevValue;
    if (prevAdd === undefined) delete globalThis.addEventListener;
    else globalThis.addEventListener = prevAdd;
    restore();
  }
});
