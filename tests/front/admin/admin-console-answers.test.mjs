// The administration console reads the answers under the names the contract sends (#2219):
// (a) the functional telemetry rows come from `endpoints`, and an absent list hides the section;
// (b) a null `identities` list is an empty list; (c) the merge notice reads `machine` and `merged_into`.
// (b) and (c) live in machines-withdraw-pure.js, which the administration screen already loads at boot;
// (a) lives in admin-console-pure.js, loaded with the deferred console. Pure logic, no DOM.
//
// COMMAND (from the repository root):
//   node --test tests/front/admin/admin-console-answers.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';

const CONSOLE = await import(fileURLToPath(new URL('../../../web/js/admin/admin-console-pure.js', import.meta.url)));
const MACHINES = await import(fileURLToPath(new URL('../../../web/js/machines/machines-withdraw-pure.js', import.meta.url)));
const P = { functionalRows: CONSOLE.functionalRows, consoleMachine: MACHINES.consoleMachine, mergeNames: MACHINES.mergeNames };

test('(a) the functional telemetry rows are read from `endpoints`, the name the server sends', () => {
  const answer = {
    server_time: '2026-12-23T10:00:00Z',
    endpoints: [{ route: '/api/v3/ui/x', method: 'GET', count: 12, ok_count: 10, err_4xx: 1, err_5xx: 1, p50_ms: 3, p95_ms: 41.6 }],
  };
  setAppLanguage('en');
  assert.deepEqual(P.functionalRows(answer), [{ name: 'GET /api/v3/ui/x', summary: '12 calls', detail: 'p95 latency 42 ms' }]);
  setAppLanguage('fr');
  assert.deepEqual(P.functionalRows(answer), [{ name: 'GET /api/v3/ui/x', summary: '12 appels', detail: 'latence p95 42 ms' }]);
});

test('(a) one call reads in the singular, FR and EN, and many in the plural', () => {
  const one = { endpoints: [{ route: '/api/v3/ui/x', method: 'GET', count: 1, p95_ms: 3 }] };
  setAppLanguage('en');
  assert.equal(P.functionalRows(one)[0].summary, '1 call');
  setAppLanguage('fr');
  assert.equal(P.functionalRows(one)[0].summary, '1 appel');
  const many = { endpoints: [{ route: '/api/v3/ui/x', method: 'GET', count: 2, p95_ms: 3 }] };
  setAppLanguage('en');
  assert.equal(P.functionalRows(many)[0].summary, '2 calls');
  setAppLanguage('fr');
  assert.equal(P.functionalRows(many)[0].summary, '2 appels');
});

test('(a) an answer without tracked endpoints gives no row, so the section is hidden', () => {
  assert.deepEqual(P.functionalRows({ items: [{ name: 'a name the server does not send' }] }), []);
  assert.deepEqual(P.functionalRows({ endpoints: null }), []);
  assert.deepEqual(P.functionalRows({ endpoints: [] }), []);
  assert.deepEqual(P.functionalRows(null), []);
});

test('(b) a null `identities` list is shown as an empty list; a list is kept as it is', () => {
  assert.deepEqual(P.consoleMachine({ id: 1, identities: null }).identities, []);
  assert.deepEqual(P.consoleMachine({ id: 2 }).identities, []);
  const identities = [{ sessions_open: 1 }];
  assert.equal(P.consoleMachine({ id: 3, identities }).identities, identities);
});

test('(c) the merge notice names the machine and merged_into the server sends', () => {
  const answer = { ok: true, machine: 'srv-source', merged_into: 'srv-target', sessions_ended: 0 };
  assert.deepEqual(P.mergeNames(answer, 'local-source', 'local-target'), { source: 'srv-source', target: 'srv-target' });
});

test('(c) without those names, the notice falls back to the names the screen holds', () => {
  assert.deepEqual(P.mergeNames({ ok: true }, 'local-source', 'local-target'), { source: 'local-source', target: 'local-target' });
  assert.deepEqual(P.mergeNames(null, 'local-source', 'local-target'), { source: 'local-source', target: 'local-target' });
});
