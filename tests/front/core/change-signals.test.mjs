
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/core/change-pure.ts', import.meta.url));
const P = await import(chemin);

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const p = (m, chemin_, corps) => P.actionScope(m, chemin_, corps);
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
    assert.equal(x.threads, true);
    assert.equal(x.pourtoi, true);
    assert.equal(x.thread, null);
  }
});

cas('leave, join: list, For You, and this thread', () => {
  for (const g of ['leave', 'join']) {
    const x = p('POST', `/api/v3/ui/threads/12/${g}`, {});
    assert.deepEqual([x.threads, x.pourtoi, x.thread], [true, true, 12], g);
  }
});

cas('close, reopen, rename, set or confirm goal: list, For You, and this thread', () => {
  for (const g of ['close', 'reopen', 'rename', 'goal', 'goal/confirm']) {
    const x = p('POST', `/api/v3/admin/threads/30/${g}`, {});
    assert.deepEqual([x.threads, x.pourtoi, x.thread], [true, true, 30], g);
  }
});

cas('invite, add, remove, launch: this thread, list, For You (join requests)', () => {
  for (const s of ['/api/v3/ui/threads/5/participants', '/api/v3/ui/threads/5/participants/removal',
    '/api/v3/ui/threads/5/launch']) {
    const x = p('POST', s, { participant: 'a@b#c' });
    assert.equal(x.thread, 5, s);
    assert.equal(x.threads, true, s);
    assert.equal(x.pourtoi, true, s);
  }
  assert.equal(p('POST', '/api/v3/ui/threads/5/launch', {}).sessions, true);
});

cas('open to team: this thread and the list', () => {
  const x = p('POST', '/api/v3/ui/threads/9/open-to-team', { confirm: true });
  assert.deepEqual([x.thread, x.threads], [9, true]);
});

cas('replace thread steps: this thread and the list', () => {
  const x = p('PUT', '/api/v3/ui/threads/9/steps', { version: 'v1', steps: [] });
  assert.deepEqual([x.thread, x.threads, x.pourtoi], [9, true, false]);
});

cas('create a thread: list, For You, Network', () => {
  const x = p('POST', '/api/v3/ui/threads', { subject: 'x' });
  assert.deepEqual([x.threads, x.pourtoi, x.network], [true, true, true]);
});

cas('dismiss a join request, close a compaction request: For You only', () => {
  for (const c of ['/api/v3/ui/join-requests/4/dismiss', '/api/v3/ui/join-requests/4/reject',
    '/api/v3/ui/actions/8/close']) {
    const x = p('POST', c, {});
    assert.equal(x.pourtoi, true, c);
    assert.equal(x.threads, false, c);
    assert.equal(x.thread, null, c);
  }
});

cas('answer, close a question: For You and whichever thread is open', () => {
  for (const c of ['/api/v3/ui/answer', '/api/v3/ui/question/77/close']) {
    const x = p('POST', c, { request_id: 77 });
    assert.equal(x.pourtoi, true, c);
    assert.equal(x.thread, '*', c);
  }
});

cas('write a message: its thread (body), list (activity), For You', () => {
  const x = p('POST', '/api/v3/ui/message', { thread_id: 41, content: 'x' });
  assert.deepEqual([x.thread, x.threads, x.pourtoi], [41, true, true]);
  assert.equal(p('POST', '/api/v3/ui/message', {}).thread, '*');
});

cas('attach a file: its thread (route), list, For You', () => {
  const x = p('POST', '/api/v3/ui/threads/41/attachments?nom=capture.png');
  assert.deepEqual(x, { threads: true, pourtoi: true, sessions: false, network: false, thread: 41 });
  assert.deepEqual(vues(x, { vue: 'threads', filOuvert: 41 }), ['fil', 'liste', 'pourtoi']);
  assert.equal(p('GET', '/api/v3/threads/41/attachments/3'), null);
});

cas('delete a document or attachment: its thread, list, For You', () => {
  for (const c of ['v3/ui/threads/41/documents/12', 'v3/ui/threads/41/attachments/3']) {
    const x = p('DELETE', `/api/${c}`);
    assert.deepEqual(x, { threads: true, pourtoi: true, sessions: false, network: false, thread: 41 }, c);
    assert.deepEqual(vues(x, { vue: 'threads', filOuvert: 41 }), ['fil', 'liste', 'pourtoi'], c);
  }
});

cas('delete a message: its thread', () => {
  const x = p('DELETE', '/api/v3/threads/3/messages/99?reason=doublon');
  assert.equal(x.thread, 3);
});

cas('terminate, rename, hand off a session: Sessions, Network, open thread, For You', () => {
  for (const c of ['/api/v3/ui/sessions/3/terminate', '/api/v3/ui/sessions/terminate',
    '/api/v3/ui/sessions/3/role', '/api/v3/ui/sessions/3/handoffs', '/api/v3/ui/sessions/handoffs']) {
    const x = p('POST', c, {});
    assert.equal(x.sessions, true, c);
    assert.equal(x.thread, '*', c);
    assert.equal(x.pourtoi, true, c);
  }
});

cas('repository color: Network only', () => {
  const x = p('PUT', '/api/v3/ui/network/color', { repo: 'r', slot: 1 });
  assert.deepEqual([x.network, x.threads, x.pourtoi, x.thread], [true, false, false, null]);
});

cas('self-refreshing screens (People, enrollments...): no shared scope', () => {
  assert.equal(p('POST', '/api/ui/organizations', { name: 'x' }), null);
  assert.equal(p('PATCH', '/api/admin/presets/3', {}), null);
});

cas('approve or deny an enrollment: For You only (alert drops)', () => {
  for (const g of ['approve', 'deny']) {
    const x = p('POST', `/api/v3/admin/enrollments/AB-12/${g}`, {});
    assert.deepEqual([x.pourtoi, x.threads, x.sessions, x.network, x.thread], [true, false, false, false, null], g);
  }
  assert.equal(p('GET', '/api/v3/admin/enrollments', null), null);
});

cas('merge: booleans OR together, two different threads become "*"', () => {
  const a = p('POST', '/api/v3/ui/join-requests/4/dismiss', {});
  const b = p('POST', '/api/v3/ui/threads/5/leave', {});
  const f = P.mergeScopes(a, b);
  assert.deepEqual([f.threads, f.pourtoi, f.thread], [true, true, 5]);
  assert.equal(P.mergeScopes(f, p('POST', '/api/v3/ui/threads/6/join', {})).thread, '*');
  assert.equal(P.mergeScopes(null, b).thread, 5);
  assert.equal(P.mergeScopes(b, null).thread, 5);
});

cas('merge: two partial scopes complete to booleans, as `signal()` hands them over', () => {
  const f = P.mergeScopes({ pourtoi: true }, { sessions: true });
  assert.deepEqual(f, { threads: false, pourtoi: true, sessions: true, network: false, thread: null });
  assert.deepEqual(P.mergeScopes({ network: true, stream: true }, { network: true, stream: true }).stream, true);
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
    assert.equal(x.thread, Number(route.split('/')[5]), route);
    assert.equal(x.threads, false, route);
    assert.equal(x.pourtoi, false, route);
  }
  assert.equal(p('GET', '/api/v3/ui/threads/88/documents/41/archive'), null);
});

const routes = (familles) => [...P.threadRoutes(familles)];
const SEVEN = ['messages', 'thread', 'documents', 'attachments', 'decks', 'permissions', 'secrets'];

cas('routes: a message reads messages and thread', () => {
  assert.deepEqual(routes(['message']), ['messages', 'thread']);
});

cas('routes: a permission reads the permissions', () => {
  assert.deepEqual(routes(['permission']), ['permissions']);
});

cas('routes: a secret reads the secrets', () => {
  assert.deepEqual(routes(['secret']), ['secrets']);
});

cas('routes: a deck reads the documents panel', () => {
  assert.deepEqual(routes(['deck']), ['documents', 'attachments', 'decks']);
});

cas('routes: a session reads the thread and the permissions', () => {
  assert.deepEqual(routes(['session']), ['thread', 'permissions']);
});

cas('routes: families add up; unknown, empty or absent reads the seven', () => {
  assert.deepEqual(routes(['message', 'secret']), ['messages', 'thread', 'secrets']);
  for (const familles of [['message', 'autre'], ['toString'], [], null, undefined]) {
    assert.deepEqual(routes(familles), SEVEN, String(familles));
  }
});

cas('routes: new system lines and files bring the panels not read yet', () => {
  const done = new Set(['messages', 'thread']);
  assert.deepEqual(P.messageRoutes([{ kind: 'message', files: [] }], done), []);
  assert.deepEqual(P.messageRoutes([{ kind: 'message', files: [{ name: 'a' }] }], done), ['attachments']);
  assert.deepEqual(P.messageRoutes([{ kind: 'system' }], done), ['documents', 'attachments', 'decks']);
  assert.deepEqual(P.messageRoutes([{ kind: 'system' }], new Set(SEVEN)), []);
});

cas('merge: families add up; a side without them asks for all routes', () => {
  const s = (thread, families) => ({ threads: false, pourtoi: false, sessions: false, network: false, thread,
    ...(families ? { families } : {}) });
  assert.deepEqual(P.mergeScopes(s(4, ['message']), s(4, ['secret'])).families, ['message', 'secret']);
  assert.deepEqual(P.mergeScopes(s(null), s(4, ['secret'])).families, ['secret']);
  assert.deepEqual(P.mergeScopes(null, s(4, ['secret'])).families, ['secret']);
  assert.equal(P.mergeScopes(s(4, ['message']), s(4)).families, undefined);
});

cas('views: no scope, no view', () => {
  assert.deepEqual(vues(null, FILS), []);
});

async function casAsync(nom, f) {
  n += 1;
  try { await f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

await casAsync('reader: routes asked for during a read are read right after, once', async () => {
  const lus = [];
  let lacher;
  const porte = new Promise((r) => { lacher = r; });
  const lire = P.createRouteReader(async (voulues, parUsager) => {
    lus.push([[...voulues], parUsager]);
    if (lus.length === 1) await porte;
  });
  const course = lire(['messages', 'thread']);
  assert.equal(lire(['secrets']), null);
  assert.equal(lire(['permissions', 'secrets'], true), null);
  lacher();
  await course;
  assert.deepEqual(lus, [[['messages', 'thread'], false], [['secrets', 'permissions'], true]]);
});

await casAsync('reader: an empty request leaves no user flag to the next read', async () => {
  const lus = [];
  const lire = P.createRouteReader((voulues, parUsager) => {
    lus.push(parUsager);
    if (lus.length === 1) lire([], parUsager);
  });
  await lire(['messages'], true);
  await lire(['messages']);
  assert.deepEqual(lus, [true, false]);
});

await casAsync('reader: a failed read frees the reader', async () => {
  let appels = 0;
  const lire = P.createRouteReader(async () => { appels += 1; if (appels === 1) throw new Error('x'); });
  await assert.rejects(lire(['thread']));
  await lire(['thread']);
  assert.equal(appels, 2);
});

await casAsync('merge: receiptUpdated scopes preserve urgency across merges and bypass reread throttling via isUrgent', async () => {
  const receipt = { threads: true, pourtoi: false, sessions: false, network: true, thread: 7, stream: true, receiptUpdated: true };
  const msg = { threads: true, pourtoi: true, sessions: false, network: true, thread: 7, stream: true };
  assert.equal(P.mergeScopes(msg, receipt).receiptUpdated, true);
  assert.equal(P.mergeScopes(receipt, msg).receiptUpdated, true);
  assert.equal(P.mergeScopes(msg, msg).receiptUpdated, undefined);

  let runs = 0;
  let now = 1000;
  const timers = [];
  const gate = P.createRereadGate({
    run: () => { runs += 1; },
    now: () => now,
    setTimer: (fn, ms) => timers.push({ fn, ms }),
    isUrgent: (s) => Boolean(s && (s.newMessage || s.receiptUpdated)),
  });
  await gate.request({ threads: true, pourtoi: true, sessions: false, network: true, thread: 7, stream: true });
  assert.equal(runs, 1);
  now = 1100;
  await gate.request(receipt);
  assert.equal(runs, 2);
  assert.equal(timers.length, 0);
});

await casAsync('merge: receiptUpdated still respects deferred and inFlight while stream stays true', async () => {
  const receipt = { threads: true, pourtoi: false, sessions: false, network: true, thread: 7, stream: true, receiptUpdated: true };
  let runs = 0;
  let release = () => {};
  let hidden = true;
  const timers = [];
  const gate = P.createRereadGate({
    run: () => {
      runs += 1;
      return new Promise((resolve) => { release = resolve; });
    },
    now: () => 1000,
    setTimer: (fn, ms) => timers.push({ fn, ms }),
    isUrgent: (s) => Boolean(s && (s.newMessage || s.receiptUpdated)),
    deferred: () => hidden,
  });
  gate.request(receipt);
  assert.equal(runs, 0);
  hidden = false;
  const p = gate.request(receipt);
  assert.equal(runs, 1);
  gate.request(receipt);
  assert.equal(runs, 1);
  assert.equal(timers.length, 1);
  release();
  await p;
});

cas('a reminder, a filing, a take-out and a deck answer read For You', () => {
  for (const path of ['/api/v3/ui/remind', '/api/v3/ui/documents/file', '/api/v3/ui/documents/unfile',
    '/api/v3/ui/documents/file?version=2', '/api/v3/ui/threads/3/decks/8/feedback']) {
    assert.equal(p('POST', path).pourtoi, true, path);
  }
});

cas('a confirmed answer or filing names the decks that leave the pile', () => {
  assert.deepEqual(P.goneDecks('POST', '/api/v3/ui/threads/3/decks/8/feedback?version=2', { action: 'send' }, {}),
    [{ id: 8, thread: 3 }]);
  assert.deepEqual(P.goneDecks('POST', '/api/v3/ui/documents/file', { ids: [1, 2, 4] },
    { filed: 1, newer: [2], unknown: [4] }), [{ id: 1 }]);
  for (const path of ['/api/v3/ui/documents/unfile', '/api/v3/ui/threads/3/decks/8/verdicts']) {
    assert.deepEqual(P.goneDecks('POST', path, { ids: [1] }, {}), [], path);
  }
});

cas('merged scopes keep the sessions they name, unless a side concerns every view', () => {
  const named = (id) => ({ threads: true, pourtoi: true, sessions: true, network: true, thread: '*', only: [id] });
  const heartbeat = { threads: false, pourtoi: false, sessions: true, network: true, thread: null };
  assert.deepEqual(P.mergeScopes(named(1), named(2)).only, [1, 2]);
  assert.deepEqual(P.mergeScopes(named(1), heartbeat).only, [1]);
  assert.equal(P.mergeScopes(named(1), { ...heartbeat, pourtoi: true }).only, undefined);
});

console.log(`${n - echecs}/${n} cas`);
if (echecs) throw new Error(`${echecs} failure(s)`);
