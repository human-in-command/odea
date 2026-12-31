import { test } from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from '../for-you/for-you-fake-dom.mjs';
import { inResumption } from '../../../web/js/core/core.ts';

globalThis.addEventListener ??= () => {};

const settle = () => new Promise((resolve) => setTimeout(resolve, 30));
const press = (el) => el.dispatchEvent({ type: 'click', currentTarget: el, preventDefault() {}, stopPropagation() {} });

function fakeServer(routes) {
  globalThis.fetch = async (path, init) => {
    const key = `${init.method} ${String(path).split('?')[0]}`;
    const answer = routes[key];
    if (!answer || answer === 'down') throw new TypeError('network');
    const [status, body] = answer;
    return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
  };
}

async function healthyOnly(path) {
  if (String(path).split('?')[0] !== '/api/v3/health') throw new TypeError('network');
  return new Response('{"status":"ok"}', { status: 200, headers: { 'Content-Type': 'application/json' } });
}

const question = { request_id: 41, thread_id: 3, thread_subject: 'S', author_handle: 'a@host', content: 'Ok?',
  options: ['Yes', 'No'], created_at: '2026-01-01T00:00:00Z' };
const withId = (id) => ({ ...question, request_id: id });

function setup() {
  const base = installDom();
  const { dom } = base;
  const events = [];
  const frames = [];
  globalThis.window.dispatchEvent = (ev) => { events.push(ev.type); return true; };
  globalThis.requestAnimationFrame = (cb) => { frames.push(cb); return frames.length; };
  globalThis.document.activeElement = null;
  const makeEl = dom.makeEl;
  globalThis.document.createElement = (tag) => {
    const el = makeEl(tag);
    if (tag === 'input') el.value = '';
    return el;
  };
  dom.Node.prototype.contains = function contains(node) {
    for (let c = node; c; c = c.parentNode) if (c === this) return true;
    return false;
  };
  const flush = () => { while (frames.length) frames.shift()(); };
  const prevFetch = globalThis.fetch;
  const restore = async () => {
    await new Promise((resolve) => setTimeout(resolve, 120));
    globalThis.fetch = healthyOnly;
    for (let i = 0; i < 80 && inResumption(); i++) await new Promise((resolve) => setTimeout(resolve, 100));
    const ended = !inResumption();
    globalThis.fetch = prevFetch;
    base.restore();
    assert.equal(ended, true, 'the reconnection loop has ended');
  };
  return { dom, events, flush, restore };
}

async function modules() {
  const { ptState } = await import('../../../web/js/for-you/for-you-shared.ts');
  const { ptQuestion } = await import('../../../web/js/for-you/for-you-questions.ts');
  await import('../../../web/js/for-you/for-you.ts');
  const { createThreadQuestions } = await import('../../../web/js/threads/thread-questions.ts');
  const withdrawnHere = ptState.callbacks.ptWithdrawnHere;
  ptState.done.clear();
  ptState.failed.clear();
  ptState.inFlight.clear();
  ptState.sends.clear();
  Object.assign(ptState.callbacks, { ptQuestion, ptWithdrawnHere: (rid) => ptState.done.add(rid),
    followingRow: () => null, leaveFor: () => {} });
  return { ptState, ptQuestion, withdrawnHere, createThreadQuestions };
}

function card(dom, mid, classes = ['msg', 'request', 'attend']) {
  const el = dom.makeEl('div');
  for (const c of classes) el.classList.add(c);
  el.dataset.mid = String(mid);
  el.getBoundingClientRect = () => ({ top: 100, bottom: 150, height: 50, left: 0, right: 500, width: 500 });
  return el;
}

test('withdrawing a question here tells the thread view at once', async () => {
  const { events, restore } = setup();
  try {
    const { ptState, withdrawnHere } = await modules();
    ptState.callbacks.followingRow = () => 'q42';
    ptState.callbacks.leaveFor = () => {};
    withdrawnHere(41);
    assert.equal(ptState.done.has(41), true);
    assert.deepEqual(events, ['odea:pourtoi']);
  } finally { await restore(); }
});

test('answered elsewhere in a thread: the card loses its bubble mark and the veil stays', async () => {
  const { dom, events, restore } = setup();
  try {
    const { ptState, ptQuestion } = await modules();
    fakeServer({ 'POST /api/v3/ui/answer': [409, { error: 'already_resolved', why: 'w', what_to_do: 'd' }] });
    const mid = card(dom, 41);
    const zone = ptQuestion(question, { inThread: true });
    mid.appendChild(zone);
    zone.querySelector('.pt-text').value = 'x';
    press(zone.querySelector('.pt-reply .btn.primary'));
    await settle();
    assert.equal(mid.classList.contains('attend'), false);
    assert.ok(zone.querySelector('.pt-resolved-bar'), 'the veil with its dismiss button stays');
    assert.ok(events.includes('odea:pourtoi'));
    assert.equal(ptState.done.has(41), false);
  } finally { await restore(); }
});

test('closing a thread question clears the mark, when it is closed or was settled elsewhere', async () => {
  const { dom, restore } = setup();
  try {
    const { ptQuestion } = await modules();
    for (const [answer, label] of [[[409, { error: 'already_resolved', why: 'w', what_to_do: 'd' }], 'settled elsewhere'],
      [[200, {}], 'closed here']]) {
      fakeServer({ 'POST /api/v3/ui/question/41/close': answer });
      const mid = card(dom, 41);
      const zone = ptQuestion(question, { inThread: true });
      mid.appendChild(zone);
      press(zone.querySelector('.pt-close'));
      await settle();
      assert.equal(mid.classList.contains('attend'), false, label);
      assert.ok(mid.querySelector('.pt-gone'), label);
      assert.equal(mid.querySelector('.pt-q-thread'), null, label);
    }
  } finally { await restore(); }
});

test('dismissing the veil clears the mark and leaves a settled line', async () => {
  const { dom, restore } = setup();
  try {
    const { ptQuestion } = await modules();
    fakeServer({ 'POST /api/v3/ui/answer': [409, { error: 'already_resolved', why: 'w', what_to_do: 'd' }] });
    const mid = card(dom, 41);
    const zone = ptQuestion(question, { inThread: true });
    mid.appendChild(zone);
    zone.querySelector('.pt-text').value = 'x';
    press(zone.querySelector('.pt-reply .btn.primary'));
    await settle();
    press(zone.querySelector('.pt-resolved-bar .btn.primary'));
    assert.equal(mid.classList.contains('attend'), false);
    assert.ok(mid.querySelector('.pt-gone'));
  } finally { await restore(); }
});

test('the thread view drops marks of questions no longer open, but not a card being sent or focused', async () => {
  const { dom, flush, restore } = setup();
  try {
    const { ptState, ptQuestion, createThreadQuestions } = await modules();
    const f = { id: 3, box: dom.makeEl('div'), stream: dom.makeEl('div'), bubbles: dom.makeEl('div'), col: dom.makeEl('div') };
    f.stream.isConnected = true;
    for (const el of [f.stream, f.col, f.box]) el.getBoundingClientRect = () => ({ top: 0, bottom: 500, height: 500, left: 0, right: 500, width: 500 });
    f.stream.scrollTop = 0; f.stream.clientHeight = 500; f.stream.scrollHeight = 500;
    f.stream.offsetWidth = 500; f.stream.clientWidth = 500;

    const closed = card(dom, 41);
    closed.appendChild(ptQuestion(withId(41), { inThread: true }));
    const settled = card(dom, 42);
    settled.appendChild(dom.makeEl('div')).classList.add('pt-gone');
    const focused = card(dom, 43);
    const focusedZone = ptQuestion(withId(43), { inThread: true });
    focused.appendChild(focusedZone);
    globalThis.document.activeElement = focusedZone.querySelector('.pt-close');
    const sending = card(dom, 44);
    const sendingZone = ptQuestion(withId(44), { inThread: true });
    sending.appendChild(sendingZone);
    sendingZone.classList.add('envoi');
    const open = card(dom, 45);
    open.appendChild(ptQuestion(withId(45), { inThread: true }));
    for (const c of [closed, settled, focused, sending, open]) f.box.appendChild(c);

    ptState.data = { all_questions: [withId(45)] };
    const { followQuestions } = createThreadQuestions({ getTrackingThread: () => f, skipA: () => {} });
    followQuestions(f);
    flush();

    assert.equal(closed.classList.contains('attend'), false);
    assert.equal(closed.querySelector('.pt-q-thread'), null);
    assert.equal(settled.classList.contains('attend'), false);
    assert.equal(focused.classList.contains('attend'), false);
    assert.ok(focused.querySelector('.pt-q-thread'), 'the focused zone is kept while the user is in it');
    assert.equal(sending.classList.contains('attend'), true);
    assert.equal(open.classList.contains('attend'), true);
    assert.ok(open.querySelector('.pt-q-thread'));
  } finally { await restore(); }
});

test('under the veil no relaunch chip stays, and the typed answer does', async () => {
  const env = setup();
  const { ptState, ptQuestion } = await modules();
  ptState.callbacks.forgetCard = () => {};
  const zone = ptQuestion(question, { inThread: true, rows: '2' });
  zone.querySelector('.pt-text').value = 'long answer';
  assert.equal(zone.querySelectorAll('.pt-relance').length, 2);
  fakeServer({ 'POST /api/v3/ui/answer': [409, { error: 'already_resolved' }] });
  press(zone.querySelector('.pt-reply .btn'));
  await settle();
  assert.equal(zone.querySelectorAll('.pt-relance').length, 0);
  assert.equal(zone.querySelector('.pt-text').value, 'long answer');
  await env.restore();
});
