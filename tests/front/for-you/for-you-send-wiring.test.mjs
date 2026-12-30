import { test as nodeTest } from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

function test(name, fn) {
  return nodeTest(name, async (t) => {
    const prevAdd = Object.getOwnPropertyDescriptor(globalThis, 'addEventListener');
    const prevFetch = Object.getOwnPropertyDescriptor(globalThis, 'fetch');
    const { restore } = installDom();
    globalThis.addEventListener ??= () => {};
    const { chooseLanguage } = await import('../../../web/js/i18n/i18n.ts');
    const { ptState } = await import('../../../web/js/for-you/for-you-shared.ts');
    const savedCallbacks = { ...ptState.callbacks };
    await chooseLanguage('en');
    try {
      return await fn(t);
    } finally {
      for (const k of Object.keys(ptState.callbacks)) delete ptState.callbacks[k];
      Object.assign(ptState.callbacks, savedCallbacks);
      await chooseLanguage('fr');
      restore();
      if (prevAdd) Object.defineProperty(globalThis, 'addEventListener', prevAdd);
      else delete globalThis.addEventListener;
      if (prevFetch) Object.defineProperty(globalThis, 'fetch', prevFetch);
      else delete globalThis.fetch;
    }
  });
}

const tick = () => new Promise((resolve) => setImmediate(resolve));
const settle = async () => { for (let i = 0; i < 10; i++) await tick(); };
const press = (el) => el.dispatchEvent({ type: 'click', currentTarget: el, preventDefault() {}, stopPropagation() {} });

function fakeServer(routes) {
  const seen = [];
  globalThis.fetch = async (path, init) => {
    const key = `${init.method} ${String(path).split('?')[0]}`;
    seen.push(key);
    const answer = routes[key];
    if (!answer || answer === 'down') throw new TypeError('network');
    const [status, body] = answer;
    return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
  };
  return seen;
}

const question = { request_id: 41, thread_id: 3, thread_subject: 'S', author_handle: 'a@host', content: 'Ok?',
  options: ['Yes', 'No'], created_at: '2026-01-01T00:00:00Z' };

async function modules() {
  const { ptState } = await import('../../../web/js/for-you/for-you-shared.ts');
  const { ptQuestion } = await import('../../../web/js/for-you/for-you-questions.ts');
  const { drawCard } = await import('../../../web/js/for-you/for-you-card.ts');
  ptState.done.clear();
  ptState.failed.clear();
  ptState.inFlight.clear();
  ptState.sends.clear();
  Object.assign(ptState.callbacks, { ptQuestion, ptWithdrawnHere: (rid) => ptState.done.add(rid),
    followingRow: () => null, leaveFor: () => {} });
  return { ptState, ptQuestion, drawCard };
}

test('a failed send keeps the words and says "Retry"; the retry reads first', async () => {
  const { dom, restore } = installDom();
  try {
    const { ptState, ptQuestion } = await modules();
    const seen = fakeServer({ 'POST /api/v3/ui/answer': 'down', 'GET /api/v3/ui/requests/41': 'down' });
    const form = ptQuestion(question);
    dom.makeEl('div').appendChild(form);
    const field = form.querySelector('.pt-text');
    field.value = 'mes mots';
    const send = form.querySelector('.pt-reply .btn.primary');
    press(send);
    await settle();
    assert.equal(send.textContent, 'Retry');
    assert.match(form.querySelector('.pt-qstat').textContent, /Sending not confirmed: Odea does not answer/);
    assert.equal(field.value, 'mes mots');
    assert.equal(ptState.sends.size, 0);

    const redrawn = ptQuestion(question);
    assert.equal(redrawn.querySelector('.pt-reply .btn.primary').textContent, 'Retry');

    seen.length = 0;
    press(send);
    await settle();
    assert.deepEqual(seen, ['GET /api/v3/ui/requests/41'], 'nothing leaves while the server is silent');
  } finally { restore(); }
});

test('already answered: "For You" moves on, the thread keeps the question under its veil', async () => {
  const { dom, restore } = installDom();
  try {
    const { ptState, ptQuestion } = await modules();
    fakeServer({ 'POST /api/v3/ui/answer': [409, { error: 'already_resolved', why: 'w', what_to_do: 'd' }] });
    for (const inThread of [false, true]) {
      ptState.done.clear();
      const form = ptQuestion(question, { inThread });
      const holder = dom.makeEl('div');
      holder.appendChild(form);
      form.querySelector('.pt-text').value = 'x';
      press(form.querySelector('.pt-reply .btn.primary'));
      await settle();
      assert.equal(holder.querySelector('.pt-resolved-bar') !== null, inThread);
      assert.equal(ptState.done.has(41), !inThread);
    }
  } finally { restore(); }
});

test('"Next" and a failed card go through the frieze and its label; no Later control (#2820)', async () => {
  const { dom, restore } = installDom();
  try {
    const { ptState, drawCard } = await modules();
    const steps = [];
    Object.assign(ptState.callbacks, { stepPile: (step) => steps.push(step) });
    ptState.data = { questions: [question, { ...question, request_id: 42 }] };
    ptState.failed.set(42, { kind: 'not_sent', error: null });
    const zone = dom.makeEl('div');
    drawCard(zone, ptState.data.questions[1]);
    const card = zone.querySelector('.pt-card.above');
    assert.equal(card.querySelector('.pt-reply .btn.primary span').textContent, 'Retry');
    assert.equal(zone.querySelector('.pt-g.tard'), null, 'no Later button');
    press(zone.querySelector('.pt-g.suiv'));
    assert.deepEqual(steps, [1], 'Next walks the carousel track');
  } finally { restore(); }
});

test('what follows an answer is asked before the question leaves, and opened by the list', async () => {
  const { restore } = installDom();
  try {
    const { ptState } = await import('../../../web/js/for-you/for-you-shared.ts');
    await import('../../../web/js/for-you/for-you.ts?world=for-you-send-wiring');
    ptState.done.clear();
    ptState.sigRendered = null;
    const asked = [];
    const opened = [];
    Object.assign(ptState.callbacks, {
      followingRow: (rid) => { asked.push([rid, ptState.done.has(rid)]); return 'q42'; },
      leaveFor: (key, wait) => opened.push([key, wait]),
    });
    ptState.callbacks.ptWithdrawnHere(41);
    assert.deepEqual([asked, opened], [[[41, false]], [['q42', 450]]]);
  } finally { restore(); }
});

test('ptQuestion omits stakes when stakes is none or absent and renders real stakes', async () => {
  const { restore } = installDom();
  try {
    const { ptQuestion } = await modules();
    assert.equal(ptQuestion({ ...question, stakes: 'none' }).querySelector('.pt-stakes'), null);
    assert.equal(ptQuestion({ ...question }).querySelector('.pt-stakes'), null);
    assert.ok(ptQuestion({ ...question, stakes: 'deletion' }).querySelector('.pt-stakes'));
  } finally { restore(); }
});
