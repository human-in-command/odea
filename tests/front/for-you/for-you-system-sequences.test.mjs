import { test as nodeTest } from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';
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

const tick = () => new Promise((resolve) => setImmediate(resolve));
const settle = async () => { for (let i = 0; i < 10; i++) await tick(); };
const press = (el) => el.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });

async function show(dom, list, item, answers = []) {
  const posted = [];
  globalThis.fetch = async (path, init) => {
    posted.push({ path: String(path), body: init.body ? JSON.parse(init.body) : null });
    const [status, body] = answers.shift() || [200, { ok: true }];
    return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
  };
  const { ptState } = await import('../../../web/js/for-you/for-you-shared.ts');
  const { systemPane, views } = await import('../../../web/js/for-you/for-you-system-card.ts');
  ptState.sysSettled.clear();
  ptState.data = { questions: [], [list]: [item] };
  const moves = [];
  const refreshed = [];
  ptState.callbacks.refreshForYou = () => refreshed.push(1);
  const key = views()[0].key;
  const row = { key, kind: 'system', card: true, rid: null };
  const pane = systemPane({
    open: () => row, nextFrom: () => 'next', leave: (from, wait) => moves.push([from, wait]),
    update: () => {}, show: () => {}, resized: () => {},
  });
  const main = dom.makeEl('div');
  const zone = dom.makeEl('section');
  main.appendChild(zone);
  pane.show(main, zone, row);
  const card = () => main.querySelector('.pt-fr-sys');
  const send = () => card().querySelector('.pt-reply .btn.primary');
  return { main, zone, row, pane, card, send, posted, moves, refreshed, ptState, key,
    options: () => card().querySelectorAll('.pt-copt') };
}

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

const invite = { id: 1, requester_handle: 'a@b', target_agent_name: 'helper', thread_id: 3, thread_subject: 'T', created_at: '2026-01-01T10:00:00Z' };

test('choosing sends nothing; "Send" answers and the next card opens', async () => {
  const { dom, restore } = environment();
  try {
    const card = await show(dom, 'pending_agent_invites', invite);
    assert.equal(card.send().disabled, true);
    press(card.options()[0]);
    await settle();
    assert.equal(card.posted.length, 0);
    press(card.send());
    await settle();
    assert.deepEqual(card.posted, [{ path: '/api/v3/ui/pending-invites/1/decide', body: { action: 'thread_only' } }]);
    assert.ok(card.ptState.sysSettled.has(card.key));
    assert.deepEqual(card.moves, [['next', 450]]);
  } finally { await restore(); }
});

test('a refused answer stays on the card and can be sent again', async () => {
  const { dom, restore } = environment();
  try {
    const card = await show(dom, 'pending_agent_invites', { ...invite, id: 2 }, [[500, { error: 'boom' }]]);
    press(card.options()[2]);
    press(card.send());
    await settle();
    assert.equal(card.moves.length, 0);
    assert.equal(card.send().disabled, false);
    press(card.send());
    await settle();
    assert.equal(card.posted.length, 2);
    assert.equal(card.moves.length, 1);
  } finally { await restore(); }
});

test('a typed refusal reason survives a redraw and leaves with the refusal', async () => {
  const { dom, restore } = environment();
  try {
    const item = { id: 3, thread_id: 3, thread_subject: 'T', ref: 'a@b', who: 'a@b' };
    const first = await show(dom, 'join_requests', item);
    press(first.options()[1]);
    const field = first.card().querySelector('.pt-permission-reason');
    assert.equal(field.hidden, false);
    field.value = 'later';
    field.dispatchEvent({ type: 'input' });
    const again = await show(dom, 'join_requests', item);
    assert.equal(again.options()[1].getAttribute('aria-pressed'), 'true');
    assert.equal(again.card().querySelector('.pt-permission-reason').value, 'later');
    press(again.send());
    await settle();
    assert.deepEqual(again.posted, [{ path: '/api/v3/ui/join-requests/3/reject', body: { reason: 'later' } }]);
  } finally { await restore(); }
});

test('"Seen" on an information card records it and moves on', async () => {
  const { dom, restore } = environment();
  try {
    const card = await show(dom, 'new_logins', { id: 4, ip: '203.0.113.1', at: '2026-01-01T10:00:00Z' });
    press(card.card().querySelector('.pt-sys-seen button'));
    await settle();
    assert.equal(card.posted[0].path, '/api/v3/ui/logins/4/seen');
    assert.ok(card.ptState.sysSettled.has(card.key));
    assert.equal(card.refreshed.length, 1);
  } finally { await restore(); }
});

test('"Seen" on a launch refusal card posts to its seen route and keeps the secondary screen link when tied to a thread', async () => {
  const { dom, restore } = environment();
  try {
    const item = {
      id: 42, kind: 'hibernate_wake', machine: 'workstation', machine_id: 10,
      session: { id: 5, code: 'ab12c', name: 'Analyst' }, reason: 'All tools refused.',
      tried_tools: ['claude-code'], occurred_at: '2027-01-02T10:00:00Z',
      thread_id: 40, thread_subject: 'Ops', project_name: 'Odea',
      color_slot: 1, color_hex: null, spaces: [], all_spaces: false,
    };
    const card = await show(dom, 'launch_refusals', item);
    const secondaryLink = card.card().querySelector('.pt-sys-seen a');
    assert.ok(secondaryLink, 'secondary screen link is shown when thread_id is set');
    assert.equal(secondaryLink.getAttribute('href'), '/sessions');
    press(card.card().querySelector('.pt-sys-seen button'));
    await settle();
    assert.deepEqual(card.posted, [{ path: '/api/v3/ui/launch-refusals/42/seen', body: {} }]);
    assert.ok(card.ptState.sysSettled.has('sys-launch_refusal-42'));
    assert.equal(card.refreshed.length, 1);
  } finally { await restore(); }
});

test('an approved gateway keeps its link and code on the card until "Done"', async () => {
  const { dom, restore } = environment();
  try {
    const item = { id: 5, requester_handle: 'a@b', thread_id: 3, thread_subject: 'T', name: 'auditor', duration_h: 24, created_at: '2026-01-01T10:00:00Z' };
    const gateway = { link: 'https://example.test/join', code: '123456', name: 'auditor' };
    const card = await show(dom, 'gateway_proposals', item, [[200, { gateway }]]);
    press(card.options()[0]);
    press(card.send());
    await settle();
    card.ptState.data = { questions: [], gateway_proposals: [] };
    card.pane.show(card.main, card.zone, card.pane.kept(card.key));
    assert.match(card.card().textContent, /123456/);
    assert.equal(card.moves.length, 0, 'the next card waits for the code to be read');
    const done = card.card().querySelectorAll('.pt-free button').at(-1);
    press(done);
    await settle();
    assert.equal(card.moves.length, 1);
  } finally { await restore(); }
});

test('a plan read late completes the card in place, its answers untouched', async () => {
  const { dom, restore } = environment();
  try {
    const request = { id: 9, gesture: 'replace', structure_name: 'Support', reason: 'Opening', crews: [{ id: 1, name: 'Shop' }],
      held_seats: [], open_threads: [], sessions_before: 1, sessions_after: 1, created_at: '2026-01-01T10:00:00Z',
      before: { structure_id: 5, version: 1 },
      comparison: { effect: '', ready: [], changes: [{ object: 'seat', key: 'dev', kind: 'removed' }] } };
    const shown = await show(dom, 'structure_requests', request);
    const card = shown.card();
    const answer = shown.send();
    card.dataset.height = '480';
    assert.doesNotMatch(card.textContent, /Developer/);
    request.plans = { before: { plan: { seats: [{ key: 'dev', name: 'Developer' }], threads: [], templates: [] }, documents: {} } };
    shown.pane.show(shown.main, shown.zone, shown.row);
    assert.equal(shown.card(), card);
    assert.equal(shown.send(), answer);
    assert.equal(card.dataset.frozen, '480');
    assert.match(card.textContent, /Developer/);
    assert.equal(card.dataset.partial, undefined);
  } finally { await restore(); }
});

test('two reads with an unreadable repository keep the same card element', async () => {
  const { dom, restore } = environment();
  try {
    const { attachStructurePlans } = await import('../../../web/js/for-you/for-you-structure-plans.ts');
    const makeRequest = () => ({ id: 10, gesture: 'install', structure_name: 'Support', reason: 'Opening', crews: [],
      held_seats: [], open_threads: [], sessions_before: 0, sessions_after: 1, created_at: '2026-01-01T10:00:00Z',
      setup: { name: 'Shop', repository_id: 99, mode: 'block' }, after: { structure_id: 6, version: 1 },
      comparison: { effect: '', ready: [], changes: [] } });
    const first = makeRequest();
    const shown = await show(dom, 'structure_requests', first);
    globalThis.fetch = async (path) => {
      const body = String(path).includes('/projects')
        ? { items: [] }
        : { structure: { name: 'Support', purpose: '', plan: { seats: [], threads: [], templates: [] } }, documents: {} };
      return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });
    };
    const card = shown.card();
    assert.doesNotMatch(card.textContent, /could not be read|pas pu être lu/);
    attachStructurePlans([first], () => shown.pane.show(shown.main, shown.zone, shown.row));
    await settle();
    assert.equal(shown.card(), card);
    assert.match(card.textContent, /could not be read|pas pu être lu/);
    const details = card.querySelector('.pt-sys-details');
    details.open = true;

    const second = makeRequest();
    attachStructurePlans([second], () => shown.pane.show(shown.main, shown.zone, shown.row));
    shown.ptState.data = { questions: [], structure_requests: [second] };
    shown.pane.show(shown.main, shown.zone, shown.row);
    assert.equal(shown.card(), card);
    assert.equal(card.querySelector('.pt-sys-details'), details);
    assert.equal(details.open, true);
    await settle();
    assert.equal(shown.card(), card);
    assert.equal(card.querySelector('.pt-sys-details'), details);
    assert.equal(details.open, true);
  } finally { await restore(); }
});

test('accepting an install structure request with fill seats shows a concise summary toast', async () => {
  const { dom, restore } = environment();
  try {
    const request = {
      id: 11, gesture: 'install', structure_name: 'Support', reason: 'Start crew', crews: [],
      held_seats: [], open_threads: [], sessions_before: 0, sessions_after: 2, created_at: '2026-01-01T10:00:00Z',
      setup: { name: 'Shop', mode: 'block' }, after: { structure_id: 6, version: 1 },
      plans: { after: { plan: { seats: [], threads: [], templates: [] }, name: 'Support', purpose: '', documents: {} } },
      comparison: { effect: '', ready: [], changes: [] },
    };
    const fill = {
      crew_id: 9,
      seats: [
        { seat: 'lead', seat_name: 'Lead', status: 'launched', machine: 'workstation', level: 'standard' },
        { seat: 'dev', seat_name: 'Dev', status: 'failed', reason: 'no_machine' },
      ],
    };
    const shown = await show(dom, 'structure_requests', request, [[200, { id: 6, fill }]]);
    press(shown.options()[0]);
    press(shown.send());
    await settle();
    assert.equal(shown.posted[0].path, '/api/v3/ui/structure-requests/11/accept');
    const toast = document.body.querySelector('.copy-notice');
    assert.ok(toast, 'expected a summary toast after install accept with fill seats');
    assert.match(toast.textContent, /1 agent lanc|1 agent launched/);
  } finally { await restore(); }
});

test('a remove structure request renders removal_preview and sends apply_now according to the chosen option', async () => {
  const { dom, restore } = environment();
  try {
    const request = {
      id: 12, gesture: 'remove', structure_name: 'Support', reason: 'Mission complete',
      crews: [{ id: 4, name: 'Shop' }],
      held_seats: [], open_threads: [], sessions_before: 1, sessions_after: 0,
      created_at: '2026-01-01T10:00:00Z',
      plans: {},
      comparison: { effect: '', ready: [], changes: [] },
      removal_preview: {
        crew_id: 4, crew_name: 'Shop', structure_id: 6, structure_name: 'Support',
        active_crew_count: 1, waiting_removal: false,
        stopping_sessions: [{ session_id: 7, seat_name: 'Billing', machine_name: 'workstation', state: 'active' }],
        freed_sessions: [],
        closing_threads: [{ thread_id: 9, subject: 'Billing thread', plan_object: 'thread', plan_key: 'billing' }],
        detached_threads: [],
        pending_agreements: 0, open_requests: 0, scheduled_wakeups: 1, offline_machines: [],
      },
    };
    const shown = await show(dom, 'structure_requests', request);
    const preview = shown.card().querySelector('.st-removal-preview');
    assert.ok(preview, 'expected removalPreviewNode inside the remove structure card');
    assert.match(preview.textContent, /Billing/);
    assert.match(preview.textContent, /workstation/);
    assert.match(preview.textContent, /Billing thread/);
    assert.match(preview.textContent, /fichiers locaux|unsaved local files/);
    assert.equal(shown.options().length, 3);

    press(shown.options()[1]);
    const reason = shown.card().querySelector('.pt-permission-reason');
    reason.value = 'Stop right away';
    reason.dispatchEvent({ type: 'input' });
    press(shown.send());
    await settle();
    assert.deepEqual(shown.posted, [{
      path: '/api/v3/ui/structure-requests/12/accept',
      body: { apply_now: true, reason: 'Stop right away' },
    }]);
  } finally { await restore(); }
});
