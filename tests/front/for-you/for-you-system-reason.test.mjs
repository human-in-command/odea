import { test as nodeTest } from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';
import { ptState } from '../../../web/js/for-you/for-you-shared.ts';
import { SYSTEM_REASON_MAX } from '../../../web/js/for-you/for-you-system-kinds-pure.ts';
import { messageTooLong } from '../../../web/js/composer/message-length-pure.ts';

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

const tick = () => new Promise((resolve) => setImmediate(resolve));
const settle = async () => { for (let i = 0; i < 10; i++) await tick(); };
const press = (el) => el.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });

function environment() {
  const env = installDom();
  window.dispatchEvent = () => true;
  document.body ??= env.dom.makeEl('body');
  const restore = async () => {
    activeTimers.tick(150);
    await settle();
    env.restore();
  };
  return { dom: env.dom, restore };
}

async function openJoinCard(dom, item = { id: 11, thread_id: 3, thread_subject: 'T', ref: 'a@b', who: 'a@b' }) {
  const posted = [];
  globalThis.fetch = async (path, init) => {
    posted.push({ path: String(path), body: init.body ? JSON.parse(init.body) : null });
    return new Response(JSON.stringify({ ok: true }), { status: 200, headers: { 'Content-Type': 'application/json' } });
  };
  const { systemPane, views } = await import('../../../web/js/for-you/for-you-system-card.ts');
  ptState.sysSettled.clear();
  ptState.data = { questions: [], join_requests: [item] };
  const key = views()[0].key;
  const row = { key, kind: 'system', card: true, rid: null };
  const pane = systemPane({
    open: () => row, nextFrom: () => 'next', leave: () => {},
    update: () => {}, show: () => {}, resized: () => {},
  });
  const main = dom.makeEl('div');
  const zone = dom.makeEl('section');
  main.appendChild(zone);
  pane.show(main, zone, row);
  const card = () => main.querySelector('.pt-fr-sys');
  return { main, zone, row, pane, card, posted, options: () => card().querySelectorAll('.pt-copt') };
}

test('SYSTEM_REASON_MAX is 4000 and messageTooLong enforces it', () => {
  assert.equal(SYSTEM_REASON_MAX, 4000);
  assert.equal(messageTooLong('x'.repeat(4000), SYSTEM_REASON_MAX).tooLong, false);
  assert.equal(messageTooLong('x'.repeat(4000), SYSTEM_REASON_MAX).text, '');
  assert.equal(messageTooLong('x'.repeat(4001), SYSTEM_REASON_MAX).tooLong, true);
  assert.ok(messageTooLong('x'.repeat(4001), SYSTEM_REASON_MAX).text.length > 0);
});

test('reason field is a textarea without maxlength and keeps > 200 chars', async () => {
  const { dom, restore } = environment();
  try {
    const shown = await openJoinCard(dom);
    press(shown.options()[1]);
    const reason = shown.card().querySelector('.pt-permission-reason');
    assert.equal(reason.tagName, 'TEXTAREA');
    assert.equal(reason.getAttribute('maxlength'), null);
    const longReason = `${'a'.repeat(210)}\nsecond line`;
    reason.value = longReason;
    reason.dispatchEvent({ type: 'input' });
    press(shown.card().querySelector('.pt-reply .btn.primary'));
    await settle();
    assert.deepEqual(shown.posted, [{ path: '/api/v3/ui/join-requests/11/reject', body: { reason: longReason } }]);
  } finally { await restore(); }
});

test('lengthWarning is hidden when reason is hidden, silent <= 4000, and visible > 4000', async () => {
  const { dom, restore } = environment();
  try {
    const shown = await openJoinCard(dom, { id: 12, thread_id: 3, thread_subject: 'T', ref: 'a@b', who: 'a@b' });
    const reason = shown.card().querySelector('.pt-permission-reason');
    const warning = shown.card().querySelector('.cmp-too-many');
    assert.equal(reason.hidden, true);
    assert.equal(warning.hidden, true);

    press(shown.options()[1]);
    assert.equal(reason.hidden, false);
    assert.equal(warning.hidden, false);
    assert.equal(warning.textContent, '');

    reason.value = 'x'.repeat(4000);
    reason.dispatchEvent({ type: 'input' });
    assert.equal(warning.textContent, '');

    reason.value = 'x'.repeat(4001);
    reason.dispatchEvent({ type: 'input' });
    assert.ok(warning.textContent.length > 0);

    press(shown.options()[0]);
    assert.equal(reason.hidden, true);
    assert.equal(warning.hidden, true);
  } finally { await restore(); }
});

test('Enter inserts newline (no submit); Ctrl+Enter and Cmd+Enter submit unless repeat', async () => {
  const { dom, restore } = environment();
  try {
    const shown = await openJoinCard(dom, { id: 13, thread_id: 3, thread_subject: 'T', ref: 'a@b', who: 'a@b' });
    press(shown.options()[1]);
    const reason = shown.card().querySelector('.pt-permission-reason');
    reason.value = 'line 1';
    reason.dispatchEvent({ type: 'input' });

    let plainPrevented = false;
    reason.dispatchEvent({ type: 'keydown', key: 'Enter', ctrlKey: false, metaKey: false, repeat: false,
      preventDefault() { plainPrevented = true; } });
    await settle();
    assert.equal(plainPrevented, false);
    assert.equal(shown.posted.length, 0);

    let repeatPrevented = false;
    reason.dispatchEvent({ type: 'keydown', key: 'Enter', ctrlKey: true, metaKey: false, repeat: true,
      preventDefault() { repeatPrevented = true; } });
    await settle();
    assert.equal(repeatPrevented, false);
    assert.equal(shown.posted.length, 0);

    let ctrlPrevented = false;
    reason.dispatchEvent({ type: 'keydown', key: 'Enter', ctrlKey: true, metaKey: false, repeat: false,
      preventDefault() { ctrlPrevented = true; } });
    await settle();
    assert.equal(ctrlPrevented, true);
    assert.equal(shown.posted.length, 1);

    const shown2 = await openJoinCard(dom, { id: 14, thread_id: 3, thread_subject: 'T', ref: 'a@b', who: 'a@b' });
    press(shown2.options()[1]);
    const reason2 = shown2.card().querySelector('.pt-permission-reason');
    let metaPrevented = false;
    reason2.dispatchEvent({ type: 'keydown', key: 'Enter', ctrlKey: false, metaKey: true, repeat: false,
      preventDefault() { metaPrevented = true; } });
    await settle();
    assert.equal(metaPrevented, true);
    assert.equal(shown2.posted.length, 1);
  } finally { await restore(); }
});

test('markOver disables the reason textarea', async () => {
  const { dom, restore } = environment();
  try {
    const shown = await openJoinCard(dom, { id: 15, thread_id: 3, thread_subject: 'T', ref: 'a@b', who: 'a@b' });
    press(shown.options()[1]);
    const reason = shown.card().querySelector('.pt-permission-reason');
    assert.equal(reason.disabled, false);

    ptState.data = { questions: [], join_requests: [] };
    shown.pane.watch(shown.row, () => []);
    shown.pane.show(shown.main, shown.zone, shown.pane.kept(shown.row.key));
    assert.equal(reason.disabled, true);
    assert.ok(shown.card().querySelector('.pt-perm-over'));
  } finally { await restore(); }
});
