import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';
import {
  LEFT_EDGE_PX, RIGHT_SHIFT_MAX, BLOCKED_SHIFT_MAX,
  isLeftEdgeStart, canSwipeRight, gestureAxis, swipeFeedback, swipeOutcome,
} from '../../../web/js/for-you/for-you-swipe-pure.ts';
import { GESTURE_THRESHOLD, CLICK_THRESHOLD } from '../../../web/js/for-you/for-you-sections-pure.ts';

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

test('swipeFeedback tracks left displacement toward the next card, springs back without one, and caps right at 8 px', () => {
  const shortLeft = swipeFeedback({ dx: -30, dy: 0, traveled: 30, canRight: true });
  assert.equal(shortLeft.side, 'left');
  assert.equal(shortLeft.ready, false);
  assert.equal(shortLeft.cardX, -30);
  assert.equal(shortLeft.vers, 'presque-suiv');

  const blockedLeft = swipeFeedback({ dx: -104, dy: 0, traveled: 104, canRight: true, canLeft: false });
  assert.equal(blockedLeft.ready, false);
  assert.equal(blockedLeft.vers, '');
  assert.equal(blockedLeft.cardX, -BLOCKED_SHIFT_MAX);

  const readyLeft = swipeFeedback({ dx: -104, dy: 10, traveled: 104, canRight: true });
  assert.equal(readyLeft.ready, true);
  assert.equal(readyLeft.progress, 1);
  assert.equal(readyLeft.vers, 'suiv');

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
  assert.equal(swipeOutcome({ dx: -104, dy: 0, traveled: 104, canRight: true }), 'next');
  assert.equal(swipeOutcome({ dx: -104, dy: 0, traveled: 104, canRight: true, canLeft: false }), 'none');
  assert.equal(swipeOutcome({ dx: -50, dy: 0, traveled: 120, canRight: true }), 'none');
  assert.equal(swipeOutcome({ dx: 104, dy: 0, traveled: 104, canRight: true }), 'recommended');
  assert.equal(swipeOutcome({ dx: 40, dy: 0, traveled: 120, canRight: true }), 'none');
  assert.equal(swipeOutcome({ dx: 120, dy: 0, traveled: 120, canRight: false }), 'none');
  assert.equal(swipeOutcome({ dx: 120, dy: 0, traveled: 120, canRight: true, cancelled: true }), 'none');
});

test('armSwipe ticks recommended, moves shape, springs back on the last card, ignores multi/left-edge', async () => {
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
  const { ptState } = await import('../../../web/js/for-you/for-you-shared.ts');
  const savedCallbacks = { ...ptState.callbacks };
  try {
    const { ptQuestion } = await import('../../../web/js/for-you/for-you-questions.ts');
    const { drawCard } = await import('../../../web/js/for-you/for-you-card.ts');
    ptState.callbacks.ptQuestion = ptQuestion;
    ptState.callbacks.refreshForYou = () => {};
    ptState.done.clear();
    ptState.multi.clear();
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
    const steps = [];
    ptState.callbacks.stepPile = (step) => steps.push(step);
    drawCard(zone, ptState.data.questions[0]);
    const card = zone.querySelector('.pt-card');
    zone.querySelector('.pt-actions .pt-g.suiv').setAttribute('disabled', '');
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
      assert.equal(card.style.transform, 'translate3d(-12px, 0, 0)');
      assert.equal(shape.style.transform, 'translate3d(-12px, 0, 0)');
    });
    assert.equal(card.style.transform, '', 'the card is back in place');
    assert.equal(zone.querySelector('.pt-card.above'), card, 'no other card: the same card stays');
    assert.equal(zone.querySelector('.pt-swipe-later'), null, 'no Later indicator is drawn');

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
    assert.equal(card.style.transform, '', 'a left swipe on the last card springs back');
    assert.equal(zone.querySelector('.pt-card.above'), card);
    assert.equal(field.value, 'keep these words', 'the draft is kept');
  } finally {
    for (const k of Object.keys(ptState.callbacks)) delete ptState.callbacks[k];
    Object.assign(ptState.callbacks, savedCallbacks);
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

test('a left swipe follows the displayed Next: a disabled Next springs the card back and keeps it open', async () => {
  const { dom, restore } = installDom();
  const prevMatch = globalThis.window.matchMedia;
  const prevStorage = globalThis.localStorage;
  const store = new Map();
  globalThis.localStorage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v), removeItem: (k) => store.delete(k), get length() { return store.size; }, key: (i) => [...store.keys()][i] };
  globalThis.window.matchMedia = (q) => ({ get matches() { return q === '(min-width: 1024px)' ? false : true; }, addEventListener() {}, removeEventListener() {} });
  globalThis.matchMedia = globalThis.window.matchMedia;
  const { ptState } = await import('../../../web/js/for-you/for-you-shared.ts');
  const savedCallbacks = { ...ptState.callbacks };
  try {
    const { ptQuestion } = await import('../../../web/js/for-you/for-you-questions.ts');
    const { drawCard } = await import('../../../web/js/for-you/for-you-card.ts');
    ptState.callbacks.ptQuestion = ptQuestion;
    ptState.callbacks.refreshForYou = () => {};
    ptState.done.clear();
    ptState.multi.clear();
    const mk = (id, day) => ({ request_id: id, thread_id: id, thread_subject: 'T', author_handle: 'a@b',
      content: `Question ${id}?`, options: ['Yes', 'No'], recommended: 0, created_at: `2026-12-${day}T09:00:00Z` });
    ptState.data = { questions: [mk(921, '20'), mk(922, '21')] };
    const frise = dom.makeEl('div');
    frise.className = 'pt-frise';
    const shape = dom.makeEl('div');
    shape.className = 'pt-os';
    const zone = dom.makeEl('div');
    frise.append(shape, zone);
    const swipeLeft = (card) => {
      card.dispatchEvent({ type: 'pointerdown', pointerType: 'touch', pointerId: 1, clientX: 220, clientY: 300, target: card });
      card.dispatchEvent({ type: 'pointermove', pointerType: 'touch', pointerId: 1, clientX: 100, clientY: 300, target: card });
      card.dispatchEvent({ type: 'pointerup', pointerType: 'touch', pointerId: 1, clientX: 100, clientY: 300, target: card });
    };
    const steps = [];
    ptState.callbacks.stepPile = (step) => steps.push(step);
    drawCard(zone, ptState.data.questions[0]);
    const first = zone.querySelector('.pt-card');
    assert.equal(first.dataset.rid, '921');
    assert.equal(zone.querySelector('.pt-actions .pt-g.suiv').getAttribute('disabled'), null, 'Next is enabled with two cards');
    swipeLeft(first);
    assert.deepEqual(steps, [1], 'an enabled Next: the left swipe goes to the next card');

    const zone2 = dom.makeEl('div');
    drawCard(zone2, ptState.data.questions[1]);
    const last = zone2.querySelector('.pt-card');
    assert.equal(last.dataset.rid, '922');
    zone2.querySelector('.pt-actions .pt-g.suiv').setAttribute('disabled', '');
    swipeLeft(last);
    assert.deepEqual(steps, [1], 'a disabled Next: the card stays open');
    assert.equal(last.style.transform, '', 'and springs back');
  } finally {
    for (const k of Object.keys(ptState.callbacks)) delete ptState.callbacks[k];
    Object.assign(ptState.callbacks, savedCallbacks);
    globalThis.window.matchMedia = prevMatch;
    globalThis.matchMedia = prevMatch;
    globalThis.localStorage = prevStorage;
    restore();
  }
});

test('drawn For You screen: a left swipe opens the next card and keeps the draft; no Later control', async (t) => {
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
    const { setCurrent } = await import('../../../web/js/shell/state.ts');
    const FY = await import('../../../web/js/for-you/for-you.ts');
    const { ptState, ptSave } = await import('../../../web/js/for-you/for-you-shared.ts');
    setCurrent('pourtoi');
    ptState.done.clear();
    const q1 = mkQ(801, '01'), q2 = mkQ(802, '05');
    await FY.refreshForYou(true, undefined, Promise.resolve({ questions: [q2, q1], decks: [], threads: [] }));
    const card1 = view.querySelector('.pt-card.above');
    assert.equal(card1.dataset.rid, '801');
    assert.equal(view.querySelector('.pt-g.tard'), null, 'no Later button');
    press(card1.querySelector('.pt-copt[data-i="1"]'));
    const text1 = card1.querySelector('.pt-text');
    text1.value = 'saved words';
    text1.dispatchEvent({ type: 'input', target: text1, preventDefault() {}, stopPropagation() {} });
    card1.dispatchEvent({ type: 'pointerdown', pointerType: 'touch', pointerId: 1, clientX: 220, clientY: 300, target: card1 });
    card1.dispatchEvent({ type: 'pointermove', pointerType: 'touch', pointerId: 1, clientX: 100, clientY: 300, target: card1 });
    card1.dispatchEvent({ type: 'pointerup', pointerType: 'touch', pointerId: 1, clientX: 100, clientY: 300, target: card1 });
    await Promise.resolve();
    await Promise.resolve();
    ptSave(801, card1);
    assert.equal(view.querySelector('.pt-card.above').dataset.rid, '802', 'a left swipe opens the next card, as Next does');
    assert.equal(view.querySelector('.pt-fr-undo-bar'), null, 'no Undo bar any more');

    press(view.querySelector('.pt-actions .pt-g.prec'));
    assert.equal(view.querySelector('.pt-card.above').dataset.rid, '801');
    const back = view.querySelector('.pt-card.above');
    assert.equal(back.querySelector('.pt-copt[data-i="1"]').classList.contains('chosen'), true, 'the choice is kept');
    assert.equal(back.querySelector('.pt-text').value, 'saved words', 'the draft is kept');

    await FY.refreshForYou(false, undefined, Promise.resolve({ questions: [q1], decks: [], threads: [] }));
    const last = view.querySelector('.pt-card.above');
    last.dispatchEvent({ type: 'pointerdown', pointerType: 'touch', pointerId: 1, clientX: 220, clientY: 300, target: last });
    last.dispatchEvent({ type: 'pointermove', pointerType: 'touch', pointerId: 1, clientX: 100, clientY: 300, target: last });
    last.dispatchEvent({ type: 'pointerup', pointerType: 'touch', pointerId: 1, clientX: 100, clientY: 300, target: last });
    await Promise.resolve();
    assert.equal(view.querySelector('.pt-card.above').dataset.rid, '801', 'the last card stays open');
    assert.equal(last.style.transform, '', 'and springs back');

    desktop = true; phone = false;
    await FY.refreshForYou(true, undefined, Promise.resolve({ questions: [q2, q1], decks: [], threads: [] }));
    assert.equal(view.querySelector('.pt-g.tard'), null, 'no Later button on a computer either');
    assert.equal(view.querySelector('.pt-fr-undo-bar'), null, 'no Undo bar on a computer');
    FY.forgetForYou();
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
