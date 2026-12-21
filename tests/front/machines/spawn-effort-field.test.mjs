// the effort at spawn in the New session window — the pure logic of
// machines-pure.js: which field per tool (select for claude-code, free field for
// zcode, nothing for cursor), the options, the prefill with Odea's default, and
// what the body of POST …/lancer carries. Neither DOM nor network.
//
// COMMAND (from the repository root):
//   node tests/front/machines/spawn-effort-field.test.mjs

import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL(
  '../../../web/js/machines/machines-pure.js', import.meta.url)));

const CLAUDE = { tool: 'claude-code', efforts: ['low', 'medium', 'high', 'xhigh', 'max'],
  default_effort: 'medium' };
const ZCODE = { tool: 'zcode', efforts: null, default_effort: 'high' };
const CURSOR = { tool: 'cursor-agent', efforts: [], default_effort: null };

// -- champEffort: which field per tool --------------------------------------------------

test('effortField: claude-code, a select of levels, Odea default preselected', () => {
  const c = P.effortField(CLAUDE);
  assert.deepEqual(c, { genre: 'liste', options: ['low', 'medium', 'high', 'xhigh', 'max'],
    defaut: 'medium' });
});

test('effortField: zcode, a free-text field prefilled with default', () => {
  assert.deepEqual(P.effortField(ZCODE), { genre: 'libre', defaut: 'high' });
});

test('effortField: cursor (and older server), no field', () => {
  assert.equal(P.effortField(CURSOR), null);
  assert.equal(P.effortField({}), null);
  assert.equal(P.effortField(null), null);
});

test('effortField: without Odea default, preselected value falls back to tool default', () => {
  const c = P.effortField({ tool: 'claude-code',
    efforts: ['low', 'medium', 'high', 'xhigh', 'max'], default_effort: null });
  assert.equal(c.defaut, '');
  assert.deepEqual(P.effortField({ tool: 'zcode', efforts: null, default_effort: null }),
    { genre: 'libre', defaut: '' });
});

test('effortField: default outside served levels preselects nothing', () => {
  const c = P.effortField({ tool: 'claude-code', efforts: ['low', 'high'],
    default_effort: '  medium ' });
  assert.deepEqual(c, { genre: 'liste', options: ['low', 'high'], defaut: '' });
});

test('effortField: malformed levels and defaults are discarded, not served', () => {
  // The server's form (`RE_RAISONNEMENT`): a "two words" level, empty or with a
  // character outside the dialect, offers nothing — no field.
  assert.equal(P.effortField({ tool: 'claude-code', efforts: ['deux mots', '', 'high!'],
    default_effort: 'high' }), null);
  const z = P.effortField({ tool: 'zcode', efforts: null, default_effort: ' pas bien ' });
  assert.deepEqual(z, { genre: 'libre', defaut: '' });
  assert.deepEqual(P.effortField({ tool: 'zcode', efforts: null, default_effort: 'high_2-x' }),
    { genre: 'libre', defaut: 'high_2-x' });
});

// -- effortCorps: what POST …/lancer carries ---------------------------------------------

test('effortBody: set value is sent, empty or blank sends nothing (default applies)', () => {
  assert.deepEqual(P.bodyEffort('high'), { reasoning: 'high' });
  assert.deepEqual(P.bodyEffort('  xhigh '), { reasoning: 'xhigh' });
  assert.deepEqual(P.bodyEffort(''), {});
  assert.deepEqual(P.bodyEffort('   '), {});
  assert.deepEqual(P.bodyEffort(null), {});
  assert.deepEqual(P.bodyEffort(undefined), {});
});

test('effortBody: malformed value is sent as-is — server rejects it', () => {
  assert.deepEqual(P.bodyEffort('deux mots'), { reasoning: 'deux mots' });
});

test('effortBody: trimmed to the max length accepted by server (40)', () => {
  assert.deepEqual(P.bodyEffort('x'.repeat(41)), { reasoning: 'x'.repeat(40) });
  assert.deepEqual(P.bodyEffort('x'.repeat(40)), { reasoning: 'x'.repeat(40) });
  assert.equal(P.EFFORT_MAX, 40);
});
