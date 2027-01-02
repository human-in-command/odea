import { test as nodeTest } from 'node:test';
import assert from 'node:assert/strict';
import { installDom as installFakeDom } from './for-you-fake-dom.mjs';
import { ptState } from '../../../web/js/for-you/for-you-shared.ts';

let activeTimers = null;

function test(name, fn) {
  return nodeTest(name, async (t) => {
    const prevAdd = Object.getOwnPropertyDescriptor(globalThis, 'addEventListener');
    const prevFetch = Object.getOwnPropertyDescriptor(globalThis, 'fetch');
    const savedCallbacks = { ...ptState.callbacks };
    globalThis.addEventListener ??= () => {};
    t.mock.timers.enable({ apis: ['setTimeout'] });
    activeTimers = t.mock.timers;
    try {
      return await fn(t);
    } finally {
      activeTimers = null;
      t.mock.timers.reset();
      for (const k of Object.keys(ptState.callbacks)) delete ptState.callbacks[k];
      Object.assign(ptState.callbacks, savedCallbacks);
      if (prevAdd) Object.defineProperty(globalThis, 'addEventListener', prevAdd);
      else delete globalThis.addEventListener;
      if (prevFetch) Object.defineProperty(globalThis, 'fetch', prevFetch);
      else delete globalThis.fetch;
    }
  });
}

function installDom() {
  const installed = installFakeDom();
  globalThis.window.dispatchEvent = () => true;
  return installed;
}

const tick = () => new Promise((resolve) => setImmediate(resolve));
const flush = async () => { for (let i = 0; i < 10; i++) await tick(); };
const settleSignal = async () => { activeTimers.tick(120); await flush(); };
const settle = async () => { await flush(); activeTimers.tick(20); await flush(); };
const press = (el) => el.dispatchEvent({ type: 'click', currentTarget: el, preventDefault() {}, stopPropagation() {} });
const key = (el, k, repeat = false) => el.dispatchEvent({ type: 'keydown', key: k, repeat, isComposing: false,
  preventDefault() {}, stopPropagation() {} });
const type = (el, value) => { el.value = value; el.dispatchEvent({ type: 'input' }); };

/**
 * @param {Array<[number, unknown] | 'down'>} answers
 */
function fakeClose(answers) {
  const sent = [];
  globalThis.fetch = async (path, init) => {
    if (!String(path).endsWith('/close')) throw new TypeError('unexpected ' + path);
    sent.push(init.body === undefined ? null : JSON.parse(init.body));
    const answer = answers.length > 1 ? answers.shift() : answers[0];
    if (answer === 'down') throw new TypeError('network');
    const [status, body] = answer;
    return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
  };
  return sent;
}

const question = { request_id: 52, thread_id: 4, thread_subject: 'S', author_handle: 'a@host', content: 'Ok ?',
  options: ['Yes', 'No'], created_at: '2026-01-01T00:00:00Z' };

async function modules() {
  const { ptState, closeNoteOf } = await import('../../../web/js/for-you/for-you-shared.ts');
  const { ptQuestion } = await import('../../../web/js/for-you/for-you-questions.ts');
  ptState.done.clear();
  ptState.failed.clear();
  ptState.inFlight.clear();
  ptState.sends.clear();
  ptState.closeNotes.clear();
  Object.assign(ptState.callbacks, { ptQuestion, ptWithdrawnHere: (rid) => ptState.done.add(rid),
    followingRow: () => null, leaveFor: () => {} });
  return { ptState, ptQuestion, closeNoteOf };
}

function mount(dom, ptQuestion, q = question, settings = {}) {
  const holder = dom.makeEl('div');
  const form = ptQuestion(q, settings);
  holder.appendChild(form);
  return { holder, form };
}

test('the closing row is one place: a comment, the confirm and cancel buttons', async () => {
  const { dom, restore } = installDom();
  try {
    const { ptQuestion } = await modules();
    const { form } = mount(dom, ptQuestion);
    const row = form.querySelector('.pt-close-row');
    assert.ok(row, 'the closing row is part of the question block');
    assert.ok(row.querySelector('.pt-close-note'), 'the optional comment field');
    assert.ok(row.querySelector('.pt-close-go'), 'the confirm button');
    assert.ok(row.querySelector('.pt-close-cancel'), 'the cancel button');
  } finally { await settleSignal(); restore(); }
});

test('confirm with an empty comment closes the question and sends no comment', async () => {
  const { dom, restore } = installDom();
  try {
    const { ptState, ptQuestion } = await modules();
    const sent = fakeClose([[200, {}]]);
    const { form } = mount(dom, ptQuestion);
    press(form.querySelector('.pt-close-go'));
    await settle();
    assert.equal(sent.length, 1);
    assert.equal(sent[0], null);
    assert.ok(ptState.done.has(52));
  } finally { await settleSignal(); restore(); }
});

test('Enter sends the typed comment; a repeated or double Enter sends one request', async () => {
  const { dom, restore } = installDom();
  try {
    const { ptQuestion } = await modules();
    const sent = fakeClose([[200, {}]]);
    const { form } = mount(dom, ptQuestion);
    const field = form.querySelector('.pt-close-note');
    type(field, '  Plus besoin  ');
    key(field, 'Enter');
    key(field, 'Enter');
    key(field, 'Enter', true);
    await settle();
    assert.deepEqual(sent, [{ comment: 'Plus besoin' }]);
  } finally { await settleSignal(); restore(); }
});

test('Escape and Annuler fold the row without sending, and keep the comment', async () => {
  const { dom, restore } = installDom();
  try {
    const { ptState, ptQuestion, closeNoteOf } = await modules();
    const sent = fakeClose([[200, {}]]);
    const { form } = mount(dom, ptQuestion);
    const field = form.querySelector('.pt-close-note');
    type(field, 'Je reviens');
    key(field, 'Escape');
    assert.equal(closeNoteOf(52).open, false);
    assert.equal(closeNoteOf(52).text, 'Je reviens');
    press(form.querySelector('.pt-close-cancel'));
    await settle();
    assert.deepEqual(sent, []);
    assert.equal(ptState.done.has(52), false);
  } finally { await settleSignal(); restore(); }
});

test('a refusal stays on the card with the comment; the retry sends again', async () => {
  const { dom, restore } = installDom();
  try {
    const { ptQuestion } = await modules();
    const sent = fakeClose([[500, { error: 'boom', why: 'w', what_to_do: 'd' }], [200, {}]]);
    const { form } = mount(dom, ptQuestion);
    const field = form.querySelector('.pt-close-note');
    type(field, 'À réessayer');
    press(form.querySelector('.pt-close-go'));
    await settle();
    assert.equal(field.value, 'À réessayer');
    assert.equal(form.querySelector('.pt-close-go').disabled, false);
    assert.equal(form.querySelector('.pt-close-cancel').disabled, false);
    assert.ok(form.querySelector('.pt-qstat').children.length > 0, 'the refusal is shown on the card');
    press(form.querySelector('.pt-close-go'));
    await settle();
    assert.deepEqual(sent, [{ comment: 'À réessayer' }, { comment: 'À réessayer' }]);
  } finally { await settleSignal(); restore(); }
});

test('a redraw while writing keeps the open row and the comment', async () => {
  const { dom, restore } = installDom();
  try {
    const { ptQuestion, closeNoteOf } = await modules();
    const first = mount(dom, ptQuestion);
    type(first.form.querySelector('.pt-close-note'), 'En cours');
    closeNoteOf(52).open = true;
    const redrawn = mount(dom, ptQuestion);
    assert.equal(redrawn.form.querySelector('.pt-close-note').value, 'En cours');
    assert.equal(closeNoteOf(52).open, true);
  } finally { await settleSignal(); restore(); }
});

test('settled elsewhere meanwhile: the card says so and the question leaves the stack', async () => {
  const { dom, restore } = installDom();
  try {
    const { ptState, ptQuestion } = await modules();
    fakeClose([[409, { error: 'already_resolved', why: 'w', what_to_do: 'd' }]]);
    const { holder, form } = mount(dom, ptQuestion);
    press(form.querySelector('.pt-close-go'));
    await settle();
    assert.ok(ptState.done.has(52));
    assert.equal(holder.querySelector('.pt-close-row'), null);
    assert.ok(holder.querySelector('.pt-gone'));
  } finally { await settleSignal(); restore(); }
});

test('in the thread view there is no closing row, and one click still closes', async () => {
  const { dom, restore } = installDom();
  try {
    const { ptState, ptQuestion } = await modules();
    const sent = fakeClose([[200, {}]]);
    const { form } = mount(dom, ptQuestion, question, { inThread: true });
    assert.equal(form.querySelector('.pt-close-row'), null);
    press(form.querySelector('.pt-close'));
    await settle();
    assert.deepEqual(sent, [null]);
    assert.ok(ptState.done.has(52));
  } finally { await settleSignal(); restore(); }
});
