import { test as nodeTest, mock } from 'node:test';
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
    ptState.callbacks.refreshForYou = () => {};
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
const signalled = () => new Promise((resolve) => setTimeout(resolve, 100));
const press = (el) => el.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });

const request = (more = {}) => ({ id: 7, type: 'permission_request', session_id: 3, session_role: 'Analyst', repo: 'ledger',
  machine: 'desk', tool: 'Bash', command: 'rm -r drafts', input: '{"command":"rm -r drafts"}', input_sha256: 'a'.repeat(64),
  options: ['allow', 'deny'], since: '2026-01-01T10:00:00Z', ...more });
const row = (p) => ({ key: `sys-permission-${p.id}`, kind: 'permission', rid: null });

async function show(dom, p, routes = {}) {
  const posted = [];
  globalThis.fetch = async (path, init) => {
    posted.push({ path: String(path), body: init.body ? JSON.parse(init.body) : null });
    const [status, body] = routes[String(path)] || [200, { ok: true }];
    return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
  };
  const { ptState } = await import('../../../web/js/for-you/for-you-shared.ts');
  const { systemPane } = await import('../../../web/js/for-you/for-you-system-card.ts');
  ptState.sysSettled.clear();
  ptState.data = { questions: [], permissions: [p] };
  const moves = [];
  let open = row(p);
  const pane = systemPane({
    open: () => open, nextFrom: () => 'q4', leave: (key, wait) => moves.push([key, wait]),
    update: () => moves.push(['update']), show: () => {}, resized: () => {},
  });
  const main = dom.makeEl('div');
  const zone = dom.makeEl('section');
  main.appendChild(zone);
  pane.show(main, zone, row(p));
  const card = main.querySelector('.pt-fr-perm');
  const [allow, deny] = card.querySelectorAll('.pt-copt');
  return { card, allow, deny, send: card.querySelector('.pt-reply .btn.primary'), posted, moves, pane, ptState };
}

function environment() {
  const env = installDom();
  const store = new Map();
  window.dispatchEvent = () => true;
  globalThis.sessionStorage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v) };
  return { dom: env.dom, restore: () => { delete globalThis.sessionStorage; env.restore(); } };
}

test('a press chooses, "Send" answers, then the next one opens', async () => {
  const { dom, restore } = environment();
  try {
    const { allow, send, posted, moves, ptState } = await show(dom, request());
    assert.equal(send.disabled, true, 'nothing to send before a choice');
    press(allow);
    await settle();
    assert.equal(posted.length, 0, 'choosing sends nothing');
    assert.equal(allow.getAttribute('aria-pressed'), 'true');
    assert.equal(send.disabled, false);
    press(send);
    assert.ok(ptState.sends.has('sys-permission-7'), 'in flight');
    await settle();
    assert.deepEqual(posted.map((c) => c.body), [{ decision: 'allow', input_sha256: 'a'.repeat(64) }]);
    assert.ok(ptState.sysSettled.has('sys-permission-7'));
    assert.deepEqual(moves, [['q4', 450]]);
    await signalled();
  } finally { restore(); }
});

test('the choice and the reason survive a redraw, and Escape takes the choice back', async () => {
  const { dom, restore } = environment();
  try {
    const first = await show(dom, request({ id: 8 }));
    press(first.deny);
    const reason = first.card.querySelector('.pt-permission-reason');
    reason.value = 'not today';
    reason.dispatchEvent({ type: 'input' });
    const again = await show(dom, request({ id: 8 }));
    assert.equal(again.deny.getAttribute('aria-pressed'), 'true');
    assert.equal(again.card.querySelector('.pt-permission-reason').value, 'not today');
    again.deny.click = () => press(again.deny);
    again.card.dispatchEvent({ type: 'keydown', key: 'Enter' });
    assert.equal(again.posted.length, 0, 'the Enter key alone sends nothing');
    again.card.dispatchEvent({ type: 'keydown', key: 'Escape', preventDefault() {}, stopPropagation() {} });
    assert.equal(again.deny.getAttribute('aria-pressed'), 'false');
    const changed = await show(dom, request({ id: 8, input_sha256: 'b'.repeat(64) }));
    assert.equal(changed.card.querySelector('.pt-permission-reason').value, '', 'another input is another decision');
  } finally { restore(); }
});

test('a cut command is read whole before "Allow" can be chosen', async () => {
  const { dom, restore } = environment();
  try {
    const { card, allow, send, posted } = await show(dom, request({ id: 9, command_truncated: true }));
    assert.match(allow.textContent, /Read full command/);
    const detail = card.querySelector('.pt-copt-d');
    assert.equal(detail.hidden, true, 'unfolding is not allowing');
    const details = card.querySelector('.pt-permission-entry');
    details.scrollIntoView = () => {};
    press(allow);
    assert.equal(send.disabled, true);
    assert.equal(details.open, true, 'the press unfolds');
    details.dispatchEvent({ type: 'toggle' });
    assert.equal(detail.hidden, false);
    press(allow);
    assert.equal(send.disabled, false);
    details.open = false;
    details.dispatchEvent({ type: 'toggle' });
    assert.equal(send.disabled, true, 'folded again, the choice can no longer leave');
    press(send);
    await settle();
    assert.equal(posted.length, 0);
  } finally { restore(); }
});

test('an input that cannot be shown whole has a notice in place of "Allow"', async () => {
  const { dom, restore } = environment();
  try {
    const { card, allow } = await show(dom, request({ id: 10, input_truncated: true }));
    assert.equal(allow.hidden, true);
    assert.equal(card.querySelector('.pt-permission-notice').hidden, false);
  } finally { restore(); }
});

test('over while open: said, nothing can be pressed, then the next one opens', async () => {
  const { dom, restore } = environment();
  mock.timers.enable({ apis: ['setTimeout'] });
  try {
    const p = request({ id: 11 });
    const { card, allow, deny, send, pane, moves } = await show(dom, p);
    pane.watch(row(p), () => [row(p)]);
    assert.equal(pane.kept('sys-permission-11'), null, 'still read: nothing happens');
    pane.watch(row(p), () => []);
    const main = card.parentNode;
    pane.show(main, main.querySelector('section'), pane.kept('sys-permission-11'));
    assert.match(card.textContent, /no longer waiting/);
    const details = card.querySelector('.pt-permission-entry');
    details.open = true;
    details.dispatchEvent({ type: 'toggle' });
    for (const el of [allow, deny, send]) assert.equal(el.disabled, true, 'a redraw keeps it over');
    mock.timers.tick(2999);
    assert.deepEqual(moves, []);
    mock.timers.tick(1);
    assert.deepEqual(moves, [['q4', undefined]]);
  } finally { mock.timers.reset(); restore(); }
});

test('over with nothing to move to: said once, never again', async () => {
  const { dom, restore } = environment();
  mock.timers.enable({ apis: ['setTimeout'] });
  try {
    const p = request({ id: 14 });
    const { card, ptState } = await show(dom, p);
    const { systemPane } = await import('../../../web/js/for-you/for-you-system-card.ts');
    const updates = [];
    const pane = systemPane({ open: () => row(p), nextFrom: () => null, leave: () => {},
      update: () => updates.push(1), show: () => {}, resized: () => {} });
    pane.watch(row(p), () => []);
    pane.watch(row(p), () => []);
    mock.timers.tick(3000);
    pane.watch(row(p), () => []);
    mock.timers.tick(3000);
    assert.equal(updates.length, 1);
    assert.ok(ptState.sysSettled.has('sys-permission-14') && card);
  } finally { mock.timers.reset(); restore(); }
});

test('an expired request refused by the server is over too', async () => {
  const { dom, restore } = environment();
  mock.timers.enable({ apis: ['setTimeout'] });
  try {
    const { card, deny, send, posted, pane, moves } = await show(dom, request({ id: 12 }),
      { '/api/v3/ui/permissions/12/answer': [409, { error: 'expired', why: 'w', what_to_do: 'd' }] });
    press(deny);
    press(send);
    await settle();
    assert.ok(pane.kept('sys-permission-12'));
    pane.show(card.parentNode, card.parentNode.querySelector('section'), pane.kept('sys-permission-12'));
    for (const el of [deny, send, card.querySelector('.pt-permission-reason')]) assert.equal(el.disabled, true);
    assert.equal(posted.length, 1);
    mock.timers.tick(3000);
    assert.deepEqual(moves, [['q4', undefined]]);
  } finally { mock.timers.reset(); restore(); }
});

test('a wait this screen cannot answer keeps its instruction and "Seen"', async () => {
  const { dom, restore } = environment();
  try {
    const p = { id: 13, type: 'permission_wait', tool: 'Bash', description: 'touch x', instruction: 'Reply in the terminal.',
      session_role: 'Analyst' };
    const { ptState } = await import('../../../web/js/for-you/for-you-shared.ts');
    const posted = [];
    globalThis.fetch = async (path) => { posted.push(String(path)); return new Response('{}', { status: 200 }); };
    const { systemPane } = await import('../../../web/js/for-you/for-you-system-card.ts');
    ptState.sysSettled.clear();
    ptState.data = { questions: [], permissions: [p] };
    const moves = [];
    const pane = systemPane({ open: () => row(p), nextFrom: () => null, leave: () => {},
      update: () => moves.push('update'), show: () => {}, resized: () => {} });
    const main = dom.makeEl('div');
    const zone = dom.makeEl('section');
    main.appendChild(zone);
    pane.show(main, zone, row(p));
    assert.match(main.textContent, /Reply in the terminal\./);
    press(main.querySelector('.pt-sys-seen button'));
    await settle();
    assert.deepEqual(posted, ['/api/v3/ui/actions/13/close']);
    assert.deepEqual(moves, ['update']);
    await signalled();
  } finally { restore(); }
});

test('the card names its space, and a wait is titled as a sentence', async () => {
  const { dom, restore } = environment();
  try {
    const { card } = await show(dom, request({ id: 15, all_spaces: true }));
    assert.ok(card.querySelector('.pt-space-badge'));
    const wait = await show(dom, { id: 16, type: 'permission_wait', tool: 'Bash', instruction: 'Reply there.' });
    assert.equal(wait.card.querySelector('.pt-ctitle').textContent, 'Permission needed for Bash');
    await signalled();
  } finally { restore(); }
});
