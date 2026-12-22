// Pure unit tests: after a successful action, the page updates without reloading.
// `api()` (core.js) emits "odea:change" with the scope of the action, read in a
// pure table (change-pure.js — no import, neither DOM nor network); each view
// decides, through the same table, whether it re-reads itself.
//
// COMMAND (from the repository root):
//   node tests/front/core/change-signals.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/core/change-pure.js', import.meta.url));
let P;
try { P = await import(chemin); } catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const p = (m, chemin_, corps) => P.actionScope(m, chemin_, corps);
// The views re-read for a scope, sorted (order does not matter).
const vues = (portee, ctx) => [...P.affectedViews(portee, ctx)].sort();
const FILS = { vue: 'threads', filOuvert: 7 };

cas('a read changes nothing', () => {
  assert.equal(p('GET', '/api/threads/7'), null);
  assert.equal(p('get', '/api/v3/ui/for-you'), null);
});

cas('browsing a machine (read POST) changes nothing', () => {
  assert.equal(p('POST', '/api/ui/postes/parcourir', { machine: 'm' }), null);
});

cas('pin, unpin: Threads list and For You, not the thread page', () => {
  for (const m of ['PUT', 'DELETE', 'POST']) {
    const x = p(m, '/api/v3/ui/threads/12/pin', { kind: 'attente', note: 'VPN' });
    assert.ok(x, m);
    assert.equal(x.fils, true);
    assert.equal(x.pourtoi, true);
    assert.equal(x.fil, null);
  }
});

cas('leave, join: list, For You, and this thread', () => {
  for (const g of ['leave', 'join']) {
    const x = p('POST', `/api/v3/ui/threads/12/${g}`, {});
    assert.deepEqual([x.fils, x.pourtoi, x.fil], [true, true, 12], g);
  }
});

cas('close, reopen, rename, set or confirm goal: list, For You, and this thread', () => {
  for (const g of ['close', 'reopen', 'rename', 'goal', 'goal/confirm']) {
    const x = p('POST', `/api/v3/admin/threads/30/${g}`, {});
    assert.deepEqual([x.fils, x.pourtoi, x.fil], [true, true, 30], g);
  }
});

cas('invite, add, remove, launch: this thread, list, For You (join requests)', () => {
  for (const s of ['/api/v3/ui/threads/5/participants', '/api/v3/ui/threads/5/participants/removal',
    '/api/v3/ui/threads/5/launch']) {
    const x = p('POST', s, { participant: 'a@b#c' });
    assert.equal(x.fil, 5, s);
    assert.equal(x.fils, true, s);
    assert.equal(x.pourtoi, true, s);
  }
  assert.equal(p('POST', '/api/v3/ui/threads/5/launch', {}).sessions, true);
});

cas('open to team: this thread and the list', () => {
  const x = p('POST', '/api/v3/ui/threads/9/open-to-team', { confirm: true });
  assert.deepEqual([x.fil, x.fils], [9, true]);
});

cas('create a thread: list, For You, Network', () => {
  const x = p('POST', '/api/v3/ui/threads', { subject: 'x' });
  assert.deepEqual([x.fils, x.pourtoi, x.reseau], [true, true, true]);
});

cas('dismiss a join request, close a compaction request: For You only', () => {
  for (const c of ['/api/v3/ui/join-requests/4/dismiss', '/api/v3/ui/join-requests/4/reject',
    '/api/v3/ui/actions/8/close']) {
    const x = p('POST', c, {});
    assert.equal(x.pourtoi, true, c);
    assert.equal(x.fils, false, c);
    assert.equal(x.fil, null, c);
  }
});

cas('answer, close a question: For You and whichever thread is open', () => {
  for (const c of ['/api/v3/ui/answer', '/api/v3/ui/question/77/close']) {
    const x = p('POST', c, { request_id: 77 });
    assert.equal(x.pourtoi, true, c);
    assert.equal(x.fil, '*', c);
  }
});

cas('write a message: its thread (body), list (activity), For You', () => {
  const x = p('POST', '/api/v3/ui/message', { thread_id: 41, content: 'x' });
  assert.deepEqual([x.fil, x.fils, x.pourtoi], [41, true, true]);
  assert.equal(p('POST', '/api/v3/ui/message', {}).fil, '*');
});

cas('attach a file: its thread (route), list, For You', () => {
  const x = p('POST', '/api/v3/ui/threads/41/attachments?nom=capture.png');
  assert.deepEqual(x, { fils: true, pourtoi: true, sessions: false, reseau: false, fil: 41 });
  assert.deepEqual(vues(x, { vue: 'threads', filOuvert: 41 }), ['fil', 'liste', 'pourtoi']);
  assert.equal(p('GET', '/api/v3/threads/41/attachments/3'), null);
});

cas('delete a document or attachment: its thread, list, For You', () => {
  for (const c of ['v3/ui/threads/41/documents/12', 'v3/ui/threads/41/attachments/3']) {
    const x = p('DELETE', `/api/${c}`);
    assert.deepEqual(x, { fils: true, pourtoi: true, sessions: false, reseau: false, fil: 41 }, c);
    assert.deepEqual(vues(x, { vue: 'threads', filOuvert: 41 }), ['fil', 'liste', 'pourtoi'], c);
  }
});

cas('delete a message: its thread', () => {
  const x = p('DELETE', '/api/v3/threads/3/messages/99?reason=doublon');
  assert.equal(x.fil, 3);
});

cas('take, release a request: the open thread', () => {
  assert.equal(p('POST', '/api/v3/ui/requests/12/take').fil, '*');
  assert.equal(p('POST', '/api/v3/ui/requests/12/release').fil, '*');
});

cas('terminate, rename, hand off a session: Sessions, Network, open thread, For You', () => {
  for (const c of ['/api/v3/ui/sessions/3/terminate', '/api/v3/ui/sessions/terminate',
    '/api/v3/ui/sessions/3/role', '/api/v3/ui/sessions/3/handoffs', '/api/v3/ui/sessions/handoffs']) {
    const x = p('POST', c, {});
    assert.equal(x.sessions, true, c);
    assert.equal(x.fil, '*', c);
    assert.equal(x.pourtoi, true, c);
  }
});

cas('repository color: Network only', () => {
  const x = p('PUT', '/api/v3/ui/network/color', { repo: 'r', slot: 1 });
  assert.deepEqual([x.reseau, x.fils, x.pourtoi, x.fil], [true, false, false, null]);
});

cas('self-refreshing screens (People, enrollments...): no shared scope', () => {
  assert.equal(p('POST', '/api/ui/organizations', { name: 'x' }), null);
  assert.equal(p('PATCH', '/api/admin/presets/3', {}), null);
});

cas('approve or deny an enrollment: For You only (alert drops)', () => {
  for (const g of ['approve', 'deny']) {
    const x = p('POST', `/api/v3/admin/enrollments/AB-12/${g}`, {});
    assert.deepEqual([x.pourtoi, x.fils, x.sessions, x.reseau, x.fil], [true, false, false, false, null], g);
  }
  assert.equal(p('GET', '/api/v3/admin/enrollments', null), null);
});

cas('merge: booleans OR together, two different threads become "*"', () => {
  const a = p('POST', '/api/v3/ui/join-requests/4/dismiss', {});
  const b = p('POST', '/api/v3/ui/threads/5/leave', {});
  const f = P.mergeScopes(a, b);
  assert.deepEqual([f.fils, f.pourtoi, f.fil], [true, true, 5]);
  assert.equal(P.mergeScopes(f, p('POST', '/api/v3/ui/threads/6/join', {})).fil, '*');
  assert.equal(P.mergeScopes(null, b).fil, 5);
  assert.equal(P.mergeScopes(b, null).fil, 5);
});

cas('merge: two partial scopes complete to booleans, as `signal()` hands them over', () => {
  const f = P.mergeScopes({ pourtoi: true }, { sessions: true });
  assert.deepEqual(f, { fils: false, pourtoi: true, sessions: true, reseau: false, fil: null });
  assert.deepEqual(P.mergeScopes({ reseau: true, stream: true }, { reseau: true, stream: true }).stream, true);
});

cas('views: pinning from Threads refreshes list and For You (badge), not the thread', () => {
  assert.deepEqual(vues(p('PUT', '/api/v3/ui/threads/12/pin', {}), FILS), ['liste', 'pourtoi']);
});

cas('views: leaving the open thread refreshes list, thread, and For You', () => {
  assert.deepEqual(vues(p('POST', '/api/v3/ui/threads/7/leave', {}), FILS), ['fil', 'liste', 'pourtoi']);
});

cas('views: an action on another thread does not refresh the open thread', () => {
  assert.deepEqual(vues(p('POST', '/api/v3/ui/threads/8/leave', {}), FILS), ['liste', 'pourtoi']);
});

cas('views: "*" refreshes the open thread, and nothing when no thread is open', () => {
  const r = p('POST', '/api/v3/ui/answer', {});
  assert.deepEqual(vues(r, FILS), ['fil', 'pourtoi']);
  assert.deepEqual(vues(r, { vue: 'threads', filOuvert: null }), ['pourtoi']);
});

cas('views: from For You, only For You refreshes (other views refresh on navigation)', () => {
  assert.deepEqual(vues(p('POST', '/api/v3/ui/threads/7/leave', {}), { vue: 'pourtoi', filOuvert: null }), ['pourtoi']);
  assert.deepEqual(vues(p('POST', '/api/v3/ui/join-requests/4/dismiss', {}), { vue: 'pourtoi' }), ['pourtoi']);
});

cas('views: Sessions and Network refresh only if currently displayed', () => {
  const t = p('POST', '/api/v3/ui/sessions/3/terminate', {});
  assert.deepEqual(vues(t, { vue: 'sessions' }), ['pourtoi', 'sessions']);
  assert.deepEqual(vues(t, { vue: 'reseau' }), ['pourtoi', 'reseau']);
  assert.deepEqual(vues(t, FILS), ['fil', 'pourtoi']);
  assert.deepEqual(vues(p('PUT', '/api/v3/ui/network/color', {}), { vue: 'reseau' }), ['reseau']);
  assert.deepEqual(vues(p('PUT', '/api/v3/ui/network/color', {}), FILS), []);
});

cas('views: a remark on a document refreshes its remarks', () => {
  const m = p('POST', '/api/v3/ui/message', { thread_id: 41, viewed_doc: 2 });
  assert.deepEqual(vues(m, { vue: 'document', docFil: 41 }), ['document', 'pourtoi']);
  assert.deepEqual(vues(m, { vue: 'document', docFil: 40 }), ['pourtoi']);
});

cas('archive or restore a document: the thread refreshes, not the list', () => {
  for (const route of [
    '/api/v3/ui/threads/88/documents/41/archive',
    '/api/v3/ui/threads/88/documents/41/restore',
    '/api/v3/ui/threads/140/decks/6/archive',
    '/api/v3/ui/threads/140/decks/6/restore',
  ]) {
    const x = p('POST', route, undefined);
    assert.equal(x.fil, Number(route.split('/')[5]), route);
    assert.equal(x.fils, false, route);
    assert.equal(x.pourtoi, false, route);
  }
  assert.equal(p('GET', '/api/v3/ui/threads/88/documents/41/archive'), null);
});

cas('views: no scope, no view', () => {
  assert.deepEqual(vues(null, FILS), []);
});

console.log(`${n - echecs}/${n} cas`);
process.exit(echecs ? 1 : 0);
