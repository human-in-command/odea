import { test } from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

const press = (el) => el.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });
const settle = async () => { for (let i = 0; i < 10; i++) await new Promise((resolve) => setImmediate(resolve)); };
const held = (sessions) => [{ crew_id: 1, crew_name: 'Shop', seats: [{ key: 'dev', name: 'Developer', sessions }] }];
const request = (sessions) => ({ id: 3, gesture: 'remove', structure_id: 5, structure_name: 'Support', reason: 'Closing',
  created_at: '2027-01-04T09:00:00Z', comparison: { effect: '', changes: [], ready: [] }, sessions_before: 2,
  sessions_after: 2, crews: [{ id: 1, name: 'Shop' }], held_seats: held(sessions), open_threads: [] });

test('when the held seats moved, the card says it once rebuilt and nothing stays chosen', async () => {
  const prevFetch = Object.getOwnPropertyDescriptor(globalThis, 'fetch');
  const { dom, restore } = installDom();
  globalThis.addEventListener ??= () => {};
  window.dispatchEvent = () => true;
  const { chooseLanguage } = await import('../../../web/js/i18n/i18n.ts');
  const { ptState } = await import('../../../web/js/for-you/for-you-shared.ts');
  const { systemPane } = await import('../../../web/js/for-you/for-you-system-card.ts');
  const saved = { ...ptState.callbacks };
  const posted = [];
  try {
    await chooseLanguage('en');
    ptState.callbacks.refreshForYou = () => { ptState.data = { questions: [], structure_requests: [request(3)] }; };
    globalThis.fetch = async (path, init) => {
      posted.push(JSON.parse(init.body));
      return new Response(JSON.stringify({ error: 'confirmation_required', details: { held_seats: held(3) } }),
        { status: 409, headers: { 'Content-Type': 'application/json' } });
    };
    ptState.sysSettled.clear();
    ptState.data = { questions: [], structure_requests: [request(2)] };
    const row = { key: 'sys-structure-3', kind: 'structure', card: true, rid: null };
    const pane = systemPane({ open: () => row, nextFrom: () => null, leave: () => {}, update: () => {}, show: () => {}, resized: () => {} });
    const main = dom.makeEl('div');
    const zone = dom.makeEl('section');
    main.appendChild(zone);
    pane.show(main, zone, row);
    const before = main.querySelector('.pt-fr-sys');
    press(before.querySelectorAll('.pt-copt')[0]);
    press(before.querySelector('.pt-reply .btn.primary'));
    await settle();
    pane.show(main, zone, row);
    const after = main.querySelector('.pt-fr-sys');
    assert.notEqual(after, before);
    assert.match(after.querySelector('.pt-structure-note').textContent, /held seats have changed/);
    assert.equal(after.querySelector('.pt-reply .btn.primary').disabled, true);
    assert.equal(posted.length, 1);
    pane.reset();
  } finally {
    for (const key of Object.keys(ptState.callbacks)) delete ptState.callbacks[key];
    Object.assign(ptState.callbacks, saved);
    await chooseLanguage('fr');
    restore();
    if (prevFetch) Object.defineProperty(globalThis, 'fetch', prevFetch);
    else delete globalThis.fetch;
  }
});
