import { test } from 'node:test';
import assert from 'node:assert/strict';
import { cacheLifetimeMinutes, sessionSign, signFactsOf } from '../../../web/js/network/network-signs-pure.ts';

const NOW = Date.parse('2026-12-24T12:00:00Z');
const ago = (min) => new Date(NOW - min * 60_000).toISOString();

test('warm at 4 min 59 s, cold at 5 min 00 s and after, with a lifetime of 5 minutes', () => {
  assert.equal(sessionSign({ lastCallAt: new Date(NOW - 299_000).toISOString() }, 5, NOW), 'warm');
  assert.equal(sessionSign({ lastCallAt: new Date(NOW - 300_000).toISOString() }, 5, NOW), 'cold');
  assert.equal(sessionSign({ lastCallAt: new Date(NOW - 301_000).toISOString() }, 5, NOW), 'cold');
});

test('an unknown lifetime keeps a resting session warm, however old its last call (#2497)', () => {
  assert.equal(sessionSign({ lastCallAt: ago(1) }, null, NOW), 'warm');
  assert.equal(sessionSign({ lastCallAt: ago(1) }, undefined, NOW), 'warm');
  assert.equal(sessionSign({ lastCallAt: ago(1) }, 0, NOW), 'warm');
  assert.equal(sessionSign({ lastCallAt: ago(1) }, -5, NOW), 'warm');
  assert.equal(sessionSign({ lastCallAt: ago(1) }, Number.NaN, NOW), 'warm');
  assert.equal(sessionSign({ lastCallAt: ago(600) }, null, NOW), 'warm');
});

test('a missing or unreadable last call keeps a resting session warm, with or without a lifetime (#2497)', () => {
  assert.equal(sessionSign({ lastCallAt: null }, 5, NOW), 'warm');
  assert.equal(sessionSign({ lastCallAt: 'not a date' }, 5, NOW), 'warm');
  assert.equal(sessionSign({}, 5, NOW), 'warm');
  assert.equal(sessionSign({}, null, NOW), 'warm');
  assert.equal(sessionSign(null, 5, NOW), 'warm');
  assert.equal(sessionSign(null, null, NOW), 'warm');
});

test('a known lifetime and a measured last call are the only way to cold, and it is confirmed expiry', () => {
  assert.equal(sessionSign({ lastCallAt: ago(600) }, 5, NOW), 'cold');
  assert.equal(sessionSign({ lastCallAt: ago(1) }, 5, NOW), 'warm');
});

test('hibernated wins over every other sign', () => {
  const s = { hibernated: true, working: true, handoffAwaitingNote: true, lastCallAt: ago(0) };
  assert.equal(sessionSign(s, 5, NOW), 'hibernated');
});

test('note needs a handoff waiting and a session at work; at rest it does not answer note', () => {
  assert.equal(sessionSign({ working: true, handoffAwaitingNote: true }, 5, NOW), 'note');
  assert.equal(sessionSign({ working: false, handoffAwaitingNote: true, lastCallAt: ago(1) }, 5, NOW), 'warm');
  assert.equal(sessionSign({ working: false, handoffAwaitingNote: true }, 5, NOW), 'warm');
  assert.equal(sessionSign({ working: true, handoffAwaitingNote: false }, 5, NOW), 'working');
  assert.equal(sessionSign({ working: true }, 5, NOW), 'working');
});

test('working wins over warm and cold', () => {
  assert.equal(sessionSign({ working: true, lastCallAt: ago(1) }, 5, NOW), 'working');
  assert.equal(sessionSign({ working: true }, null, NOW), 'working');
});

const served = (over = {}) => ({
  agent_type: 'claude_code', state: 'busy', hibernated: false, hibernated_at: null, handoff_note_chars: null,
  waiting: null, started_at: '2026-12-24T10:00:00Z', ended_at: null, last_pulse_at: null, last_seen_at: ago(0),
  messages: 3, recent: 1, handed_off: 0, chain: '', handoff_codes: null, spaces: null, all_spaces: false,
  metrics: {
    model: 'm', nature: 'session', state: 'measured', reason: null, context_used: 10, context_max: 100,
    context_max_source: null, context_max_reliability: null, context_max_note: null, percent: 10,
    in_turn_measured: null, in_turn: null, measured_at: ago(1), measured_for: ago(1), age_s: 60, stale: false, value_stale: false,
  },
  ...over,
});

test('a served session at work is never cold', () => {
  assert.equal(sessionSign(signFactsOf(served(), true), 5, NOW), 'working');
  assert.equal(sessionSign(signFactsOf(served({ state: 'listening', metrics: { ...served().metrics, measured_for: ago(30) } }), true), 5, NOW), 'working');
});

test('a served session at rest is warm or cold by its last call', () => {
  assert.equal(sessionSign(signFactsOf(served(), false), 5, NOW), 'warm');
  assert.equal(sessionSign(signFactsOf(served({ metrics: { ...served().metrics, measured_for: ago(5) } }), false), 5, NOW), 'cold');
});

test('a served hibernated session is hibernated, as the Circuit draws it, whatever its state', () => {
  assert.equal(sessionSign(signFactsOf(served({ state: 'hibernated', hibernated: true }), false), 5, NOW), 'hibernated');
  assert.equal(sessionSign(signFactsOf(served({ state: 'will_not_answer', hibernated: true }), false), 5, NOW), 'hibernated');
  assert.equal(sessionSign(signFactsOf(served({ state: 'hibernated', hibernated: false }), false), 5, NOW), 'hibernated');
});

test('a served session with a failed measure falls back to its measured_at, and none stays warm (#2497)', () => {
  const failed = served({ metrics: { model: null, nature: 'session', state: 'failed', reason: 'x', measured_at: ago(1), context_used: null, context_max: null, percent: null } });
  assert.equal(sessionSign(signFactsOf(failed, false), 5, NOW), 'warm');
  assert.equal(sessionSign(signFactsOf(served({ metrics: null }), false), 5, NOW), 'warm');
  assert.equal(sessionSign(signFactsOf(null, false), 5, NOW), 'warm');
});

test('a served session on a provider-managed cache (no lifetime) stays warm at rest, long after its last call (#2497)', () => {
  const longAgo = served({ metrics: { ...served().metrics, measured_for: ago(90), measured_at: ago(90) } });
  assert.equal(sessionSign(signFactsOf(longAgo, false), null, NOW), 'warm');
  assert.equal(sessionSign(signFactsOf(longAgo, false), undefined, NOW), 'warm');
});

test('a handoff never waits for its note in the served shape yet (#2393)', () => {
  assert.equal(signFactsOf(served(), true).handoffAwaitingNote, false);
  assert.equal(sessionSign(signFactsOf(served({ state: 'handoff_note' }), true), 5, NOW), 'working');
  assert.equal(signFactsOf(served({ handing_over: true }), true).handoffAwaitingNote, true);
  assert.equal(sessionSign(signFactsOf(served({ handoff: { state: 'handoff_note' } }), true), 5, NOW), 'note');
  assert.equal(sessionSign(signFactsOf(served({ handoff: { state: 'launch' } }), true), 5, NOW), 'note');
});

test('the cache lifetime is read in one place, from the session, and turns cold at the later threshold', () => {
  const fixed = { cache_lifetime: { origin: 'usual', lifetime: { precision: 'fixed', minutes: 5 } } };
  const loose = { cache_lifetime: { origin: 'usual', lifetime: { precision: 'approximate', minutes: 30, cold_after_minutes: 75 } } };
  assert.equal(cacheLifetimeMinutes(fixed), 5);
  assert.equal(cacheLifetimeMinutes(loose), 75);
  for (const none of [{ cache_lifetime: { origin: 'unknown' } }, {}, null]) assert.equal(cacheLifetimeMinutes(none), null);
  const facts = signFactsOf(served({ metrics: { ...served().metrics, measured_for: ago(40) } }), false);
  assert.equal(sessionSign(facts, cacheLifetimeMinutes(loose), NOW), 'warm');
  assert.equal(sessionSign(facts, cacheLifetimeMinutes(fixed), NOW), 'cold');
  assert.equal(sessionSign(facts, cacheLifetimeMinutes({}), NOW), 'warm');
});

test('background task sign table: background is distinct from working, warm, cold and hibernated, and cleared by work, hibernation or end', () => {
  const cases = [
    ['background alone', { working: false, background: true, lastCallAt: ago(1) }, 5, 'background'],
    ['background with expired cache stays background', { working: false, background: true, lastCallAt: ago(60) }, 5, 'background'],
    ['working wins over background', { working: true, background: true, lastCallAt: ago(1) }, 5, 'working'],
    ['note wins over background', { working: true, background: true, handoffAwaitingNote: true }, 5, 'note'],
    ['hibernated wins over background', { hibernated: true, background: true, lastCallAt: ago(0) }, 5, 'hibernated'],
    ['background cleared -> warm', { working: false, background: false, lastCallAt: ago(1) }, 5, 'warm'],
    ['background cleared with expired cache -> cold', { working: false, background: false, lastCallAt: ago(10) }, 5, 'cold'],
  ];
  for (const [label, facts, lifetime, expected] of cases) {
    assert.equal(sessionSign(facts, lifetime, NOW), expected, label);
  }
  assert.equal(sessionSign(signFactsOf(served({ state: 'ended', ended_at: ago(0) }), false, true), 5, NOW), 'warm');
  assert.equal(sessionSign(signFactsOf(served({ state: 'hibernated', hibernated: true }), false, true), 5, NOW), 'hibernated');
  assert.equal(sessionSign(signFactsOf(served({ state: 'active' }), false, true), 5, NOW), 'background');
});
