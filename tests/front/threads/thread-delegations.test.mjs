import test from 'node:test';
import assert from 'node:assert/strict';

import { delegationLine, delegationSig, delegationStateLabel } from '../../../web/js/threads/delegations-pure.ts';
import * as I from '../../../web/js/i18n/i18n-pure.ts';

const withLang = (lang, f) => {
  I.setAppLanguage(lang);
  try { return f(); } finally { I.setAppLanguage('en'); }
};

const node = (session_id, extra = {}) => ({
  session_id, code: `c${session_id}`, handle: `h${session_id}`, role: null, tool: 'claude-code',
  state: 'listening', hibernated: false, work_thread: null, children: null, ...extra,
});

test('nothing delegated: no line at all', () => {
  assert.equal(delegationLine(null), null);
  assert.equal(delegationLine(undefined), null);
  assert.equal(delegationLine({ sessions: [], ended: 0, hidden: 0, omitted: 0 }), null);
  assert.equal(delegationLine({ sessions: null, ended: 0, hidden: 0, omitted: 0 }), null);
});

test('active sessions come first, the rest keep session_id order', () => {
  const line = delegationLine({ sessions: [
    node(12, { state: 'listening' }),
    node(7, { state: 'busy' }),
    node(3, { state: 'hibernated' }),
    node(9, { state: 'busy' }),
  ], ended: 0, hidden: 0, omitted: 0 });
  assert.deepEqual(line.rows.map((r) => [r.sessionId, r.busy]), [[7, true], [9, true], [3, false], [12, false]]);
});

test('children launched by a delegated session are named too, once each', () => {
  const line = delegationLine({ sessions: [
    node(2, { children: [node(4, { state: 'busy' }), node(5)] }),
    node(4, { state: 'busy' }),
  ], ended: 0, hidden: 0, omitted: 0 });
  assert.deepEqual(line.rows.map((r) => r.sessionId), [4, 2, 5]);
});

test('counts are tails, never names: finished, hidden, then more', () => {
  withLang('en', () => {
    const line = delegationLine({ sessions: [node(1)], ended: 2, hidden: 3, omitted: 4 });
    assert.equal(line.rows.length, 1);
    assert.deepEqual(line.tails, ['+2 finished', '+3 hidden', '+4 more']);
  });
});

test('only finished sessions: no line at all, even with a count of finished ones', () => {
  assert.equal(delegationLine({ sessions: [], ended: 1, hidden: 0, omitted: 0 }), null);
  assert.equal(delegationLine({ sessions: [], ended: 4, hidden: 0, omitted: 0 }), null);
});

test('a line signature changes with the content and is empty without a line', () => {
  const a = delegationLine({ sessions: [node(1, { state: 'busy' })], ended: 0, hidden: 0, omitted: 0 });
  const same = delegationLine({ sessions: [node(1, { state: 'busy' })], ended: 0, hidden: 0, omitted: 0 });
  const idle = delegationLine({ sessions: [node(1, { state: 'listening' })], ended: 0, hidden: 0, omitted: 0 });
  assert.equal(delegationSig(a), delegationSig(same));
  assert.notEqual(delegationSig(a), delegationSig(idle));
  assert.equal(delegationSig(null), '');
});

test('hidden sessions with finished ones: the line stays, with both counts', () => {
  withLang('en', () => {
    const line = delegationLine({ sessions: [], ended: 2, hidden: 1, omitted: 0 });
    assert.deepEqual(line.rows, []);
    assert.deepEqual(line.tails, ['+2 finished', '+1 hidden']);
  });
});

test('hidden sessions alone still give a line, with no name', () => {
  const line = delegationLine({ sessions: [], ended: 0, hidden: 2, omitted: 0 });
  assert.deepEqual(line.rows, []);
  assert.equal(line.tails.length, 1);
});

test('a successor in place of its predecessor: only the successor is named, nothing counted twice', () => {
  const line = delegationLine({ sessions: [node(20, { role: 'Builder', state: 'busy' })], ended: 0, hidden: 0, omitted: 0 });
  assert.deepEqual(line.rows.map((r) => r.sessionId), [20]);
  assert.deepEqual(line.tails, []);
});

test('a row without a tool name has no empty separator', () => withLang('en', () => {
  const [row] = delegationLine({ sessions: [node(1, { role: 'Builder', tool: '', state: 'busy' })], ended: 0, hidden: 0, omitted: 0 }).rows;
  assert.equal(row.tool, '');
  assert.equal(row.stateLabel, 'working');
}));

test('a row names the role, or the code without one; it carries tool and state text', () => withLang('en', () => {
  const [withRole, bare] = delegationLine({ sessions: [
    node(1, { role: 'Builder', tool: 'codex', state: 'busy' }),
    node(2, { role: null, code: 'x9' }),
  ], ended: 0, hidden: 0, omitted: 0 }).rows;
  assert.equal(withRole.name, 'Builder');
  assert.equal(withRole.tool, 'Codex');
  assert.equal(withRole.stateLabel, 'working');
  assert.equal(bare.name, 'x9');
}));

test('the tool is shown by its display name, not its raw identifier', () => {
  const [row] = delegationLine({ sessions: [node(1, { tool: 'claude-code' })], ended: 0, hidden: 0, omitted: 0 }).rows;
  assert.equal(row.tool, 'Claude Code');
});

test('a hibernated session says so, unless it is working: its state does not hide it', () => {
  withLang('en', () => {
    const rows = delegationLine({ sessions: [
      node(1, { state: 'listening', hibernated: true }),
      node(2, { state: 'busy', hibernated: true }),
    ], ended: 0, hidden: 0, omitted: 0 }).rows;
    const asleep = rows.find((r) => r.sessionId === 1);
    const busyAsleep = rows.find((r) => r.sessionId === 2);
    assert.equal(asleep.stateLabel, 'hibernated');
    assert.equal(asleep.busy, false);
    assert.equal(busyAsleep.stateLabel, 'working');
    assert.equal(busyAsleep.busy, true);
  });
});

test('a row opens its work thread when it has one', () => {
  const [linked, free] = delegationLine({ sessions: [
    node(1, { work_thread: { thread_id: 42, subject: 'Build' } }),
    node(2),
  ], ended: 0, hidden: 0, omitted: 0 }).rows;
  assert.deepEqual(linked.workThread, { id: 42, subject: 'Build' });
  assert.equal(free.workThread, null);
});

test('state labels: every state has a text, busy is "working"', () => {
  withLang('en', () => {
    assert.equal(delegationStateLabel('busy', false), 'working');
    assert.equal(delegationStateLabel('listening', false), 'listening');
    assert.equal(delegationStateLabel('unreachable', false), 'not receiving');
    assert.equal(delegationStateLabel('will_not_answer', false), 'will not answer for now');
    assert.equal(delegationStateLabel('hibernated', false), 'hibernated');
    assert.equal(delegationStateLabel('inactive', false), 'idle');
    assert.equal(delegationStateLabel('no_session', false), 'idle');
  });
});

test('labels in French', () => {
  withLang('fr', () => {
    assert.equal(delegationStateLabel('busy', false), 'en travail');
    assert.equal(delegationStateLabel('listening', true), 'en veille');
    const one = delegationLine({ sessions: [], ended: 1, hidden: 1, omitted: 1 });
    assert.deepEqual(one.tails, ['+1 terminée', '+1 masquée', '+1 de plus']);
    const many = delegationLine({ sessions: [], ended: 2, hidden: 3, omitted: 0 });
    assert.deepEqual(many.tails, ['+2 terminées', '+3 masquées']);
  });
});
