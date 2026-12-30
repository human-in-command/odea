import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';
import { withoutGone } from '../../../web/js/for-you/for-you-sections-pure.ts';

const question = (id, over = {}) => ({ request_id: id, thread_id: 3, thread_subject: 'S', author_handle: 'a@host',
  content: 'Ok?', options: ['Yes'], created_at: '2026-01-01T00:00:00Z', ...over });
const deck = (id) => ({ id, thread_id: 3, origin_thread_id: 3, title: `deck ${id}`, thread_subject: 'S', decisions: 1,
  created_at: '2026-01-01T00:00:00Z', reader: { state: 'to_answer', remaining: 1, unread: false } });
const read = () => ({ questions: [question(1)], decks: [deck(8), deck(9)],
  permissions: [], threads: [], badge: 4 });

test('a card the server confirmed gone leaves an older read and its badge', () => {
  const data = read();
  const left = withoutGone(data, (id) => id === 1);
  assert.deepEqual([left.questions.length, left.decks.length, left.badge], [0, 2, 3]);
  assert.deepEqual([withoutGone(data, (id) => id === -8).badge, withoutGone(data, () => false).badge], [3, 4]);
  const departing = { ...data, questions: [question(1, { auto_departs_at: '2026-01-01T00:02:00Z' })] };
  assert.equal(withoutGone(departing, (id) => id === 1).badge, 4, 'it was never counted');
});

test('the badge and the page title follow each confirmed gesture, and a late read does not undo it', async () => {
  const listeners = {};
  const prevAdd = Object.getOwnPropertyDescriptor(globalThis, 'addEventListener');
  globalThis.addEventListener = (type, run) => { listeners[type] = run; };
  const { dom, restore } = installDom();
  try {
    const badge = { textContent: '', hidden: false, hasAttribute: () => false, getAttribute: () => null, setAttribute() {}, removeAttribute() {} };
    const events = [];
    document.querySelectorAll = (sel) => (sel === '[data-qt-badge]' ? [badge] : []);
    document.querySelector = () => dom.makeEl('div');
    window.dispatchEvent = (ev) => { events.push(ev.type); return true; };
    const { ptState } = await import('../../../web/js/for-you/for-you-shared.ts');
    const savedCallbacks = { ...ptState.callbacks };
    const FY = await import('../../../web/js/for-you/for-you.ts?world=for-you-badge');
    try {
    const shown = () => [badge.textContent, document.title.match(/\d+/)?.[0]];
    let answer;
    const slow = () => new Promise((resolve) => { answer = resolve; });

    await FY.refreshForYou(undefined, undefined, Promise.resolve(read()));
    assert.deepEqual(shown(), ['4', '4']);

    const late = FY.refreshForYou('geste', undefined, slow());
    ptState.callbacks.ptWithdrawnHere(1, 1);
    assert.deepEqual(shown(), ['3', '3'], 'the answer takes one off at once');
    listeners['odea:decks-gone']({ detail: [{ id: 8, thread: 3 }] });
    assert.deepEqual(shown(), ['2', '2'], 'so does the answer of a deck');
    assert.deepEqual(FY.ptData.decks.map((d) => d.id), [9]);
    answer(read());
    await late;
    assert.deepEqual(shown(), ['2', '2'], 'a read started before does not bring them back');
    assert.deepEqual(FY.ptData.decks.map((d) => d.id), [9]);

    ptState.sigRendered = { top: 'keep', threads: '' };
    events.length = 0;
    listeners['odea:decks-gone']({ detail: [{ id: 9, thread: 5 }] });
    assert.deepEqual(shown(), ['2', '2'], 'an answer from a thread that does not hold the deck waits for the read');
    assert.equal(ptState.sigRendered.top, 'keep');
    assert.deepEqual(events, []);

    ptState.callbacks.forgetCard(-9);
    await FY.refreshForYou('geste', undefined, Promise.resolve({ ...read(), questions: [], badge: 2 }));
    assert.deepEqual(shown(), ['2', '2'], 'a read started after is the server\'s own value: the deck is back');
    assert.deepEqual(FY.ptData.decks.map((d) => d.id), [8, 9]);
    FY.forgetForYou();
    for (let i = 0; i < 20; i++) await Promise.resolve();
    } finally {
      for (const k of Object.keys(ptState.callbacks)) delete ptState.callbacks[k];
      Object.assign(ptState.callbacks, savedCallbacks);
    }
  } finally {
    restore();
    if (prevAdd) Object.defineProperty(globalThis, 'addEventListener', prevAdd);
    else delete globalThis.addEventListener;
  }
});
