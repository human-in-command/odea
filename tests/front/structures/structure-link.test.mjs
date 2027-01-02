import { test } from 'node:test';
import assert from 'node:assert/strict';
import { installFakeDom } from '../decks/fake-dom.mjs';

if (!globalThis.document) installFakeDom(() => ({ body: {} }));

const { loadStructures } = await import('../../../web/js/structures/structures.ts');
const { source } = await import('../../../web/js/structures/structure-source.ts');
const { server } = await import('./structure-memory.mjs');
const { linkable, linkApproval } = await import('../../../web/js/structures/structure-link-pure.ts');

const thread = (id, subject, extra = {}) => ({ id, subject, scope: 'personal', state: 'open', messages_count: id, last_activity_at: `2026-12-0${id}T10:00:00Z`, ...extra });
const card = { thread_id: 4, subject: 'Refunds', access: 'free', crew_id: 7, structure_id: 1, version: 1, key: 'money', lost_invitations: 2,
  readers: [{ party: 'seat', seat: 'billing', seat_name: 'Billing', entry: 'present', sessions: [] }, { party: 'outside', entry: 'may_enter', sessions: [] }],
  participants: [{ id: 11, handle: 'alice', party: 'outside', foreseen: true }] };
const tick = () => new Promise((done) => setImmediate(done));

test('only open personal threads are offered', () => {
  assert.deepEqual(linkable([thread(1, 'a'), thread(2, 'b', { scope: 'team' }), thread(3, 'c', { state: 'closed' })], '').map((found) => found.id), [1]);
  assert.deepEqual(linkable([thread(1, 'Alpha'), thread(2, 'Beta')], '#2').map((found) => found.id), [2]);
});

test('a standing thread takes an existing thread once its readers are approved', async () => {
  let view = document.querySelector('#view-structures');
  if (!view) {
    view = document.createElement('section');
    view.id = 'view-structures';
    document.body.appendChild(view);
  }
  const previousView = server.view;
  const { openThreads, linkCard, linkThread } = source;
  const sent = [];
  const asked = [];
  const act = (name) => view.querySelectorAll('button').find((button) => button.dataset.act === name);
  try {
    server.view = { ...previousView, crews: [{ id: 7, name: 'Support France', mode: 'block', version: 1, holders: {} }] };
    Object.assign(source, {
      openThreads: async () => [thread(4, 'Refunds'), thread(5, 'Shared', { scope: 'team' }), thread(6, 'Closed', { state: 'closed' })],
      linkCard: async (crew, key, id) => { asked.push(`${crew} ${key} ${id}`); return card; },
      linkThread: async (crew, key, approved) => { sent.push(linkApproval(approved)); },
    });
    await loadStructures();
    const stage = view.querySelector('.st-stage');
    const panel = view.querySelector('.st-panel');
    if (!stage.clientWidth) {
      Object.assign(stage, { clientWidth: 1600, clientHeight: 900, setPointerCapture() {}, getBoundingClientRect: () => ({ left: 0, top: 0 }) });
      Object.assign(panel, { offsetWidth: 360, offsetHeight: 0 });
      await loadStructures();
    }
    const node = view.querySelectorAll('.st-node').find((box) => box.dataset.node.startsWith('thread:'));
    const pointer = (type) => stage.dispatchEvent({ type, target: node, button: 0, pointerId: 1, clientX: 10, clientY: 10, preventDefault() {} });
    pointer('pointerdown');
    pointer('pointerup');
    act('link-thread').click();
    await tick();
    assert.ok(panel.querySelector('input[type="search"]').classList.contains('st-grow'));
    assert.match(panel.textContent, /Refunds/);
    assert.doesNotMatch(panel.textContent, /Shared|Closed/);
    panel.querySelectorAll('button').find((button) => button.dataset.thread === 4).click();
    await tick();
    assert.match(panel.textContent, /Qui pourra lire · 2/);
    assert.match(panel.textContent, /alice.*invité·e, reste/);
    assert.match(panel.textContent, /Il ne sera plus en accès libre\./);
    assert.match(panel.textContent, /2 invitations ne marcheront plus\./);
    assert.equal(sent.length, 0);
    act('link-confirm').click();
    await tick();
    await tick();
    assert.deepEqual(sent[0], { thread_id: 4, structure_id: 1, version: 1, readers: [{ party: 'seat', seat: 'billing' }, { party: 'outside' }], participants: [11], lost_invitations: 2 });
    assert.equal(asked.length, 1);
  } finally {
    view.querySelector('.st-close')?.click();
    server.view = previousView;
    Object.assign(source, { openThreads, linkCard, linkThread });
    await loadStructures();
  }
});
