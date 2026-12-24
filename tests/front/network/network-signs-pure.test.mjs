import { test } from 'node:test';
import assert from 'node:assert/strict';
import { sessionSign } from '../../../web/js/network/network-signs-pure.js';

const NOW = Date.parse('2026-12-24T12:00:00Z');
const ago = (min) => new Date(NOW - min * 60_000).toISOString();

test('warm at 4 min 59 s, cold at 5 min 00 s and after, with a lifetime of 5 minutes', () => {
  assert.equal(sessionSign({ lastCallAt: new Date(NOW - 299_000).toISOString() }, 5, NOW), 'warm');
  assert.equal(sessionSign({ lastCallAt: new Date(NOW - 300_000).toISOString() }, 5, NOW), 'cold');
  assert.equal(sessionSign({ lastCallAt: new Date(NOW - 301_000).toISOString() }, 5, NOW), 'cold');
});

test('cold when the lifetime or the last call is unknown', () => {
  assert.equal(sessionSign({ lastCallAt: ago(1) }, null, NOW), 'cold');
  assert.equal(sessionSign({ lastCallAt: ago(1) }, undefined, NOW), 'cold');
  assert.equal(sessionSign({ lastCallAt: ago(1) }, 0, NOW), 'cold');
  assert.equal(sessionSign({ lastCallAt: null }, 5, NOW), 'cold');
  assert.equal(sessionSign({ lastCallAt: 'not a date' }, 5, NOW), 'cold');
  assert.equal(sessionSign({}, 5, NOW), 'cold');
  assert.equal(sessionSign(null, 5, NOW), 'cold');
});

test('hibernated wins over every other sign', () => {
  const s = { hibernated: true, working: true, handoffAwaitingNote: true, lastCallAt: ago(0) };
  assert.equal(sessionSign(s, 5, NOW), 'hibernated');
});

test('note needs a handoff waiting and a session at work; at rest it does not answer note', () => {
  assert.equal(sessionSign({ working: true, handoffAwaitingNote: true }, 5, NOW), 'note');
  assert.equal(sessionSign({ working: false, handoffAwaitingNote: true, lastCallAt: ago(1) }, 5, NOW), 'warm');
  assert.equal(sessionSign({ working: false, handoffAwaitingNote: true }, 5, NOW), 'cold');
  assert.equal(sessionSign({ working: true, handoffAwaitingNote: false }, 5, NOW), 'working');
  assert.equal(sessionSign({ working: true }, 5, NOW), 'working');
});

test('working wins over warm and cold', () => {
  assert.equal(sessionSign({ working: true, lastCallAt: ago(1) }, 5, NOW), 'working');
  assert.equal(sessionSign({ working: true }, null, NOW), 'working');
});
