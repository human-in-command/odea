
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const dossier = '../../../web/js/';
const N = await import(fileURLToPath(new URL(dossier + 'core/core-pure.js', import.meta.url)));
const R = await import(fileURLToPath(new URL(dossier + 'core/reconnect-pure.js', import.meta.url)));

class ApiError extends Error {
  constructor(status, body) {
    super((body && body.why) || `Erreur ${status}`);
    this.status = status;
    this.body = body || {};
  }
}

const OK = (corps) => ({ ok: true, status: 200, headers: { get: () => null },
  json: async () => corps });
const COUPURE = { ok: false, status: 502, json: async () => null };

function serveurFaux(reponse) {
  const appels = [];
  const tenus = [];
  const fetch = (chemin, requete) => {
    appels.push({ chemin, requete });
    if (reponse) return reponse(appels.length - 1, chemin, requete);
    return new Promise((resoudre, rejeter) => { tenus.push({ resoudre, rejeter }); });
  };
  return {
    fetch, appels, tenus,
    rendre: () => { while (tenus.length) tenus.shift().resoudre(OK({ n: 1 })); },
  };
}

function lecteur(serveur, reprise) {
  return N.createReader({
    fetch: serveur.fetch,
    unavailable: R.unavailable,
    actionFailure: R.actionFailure,
    awaitResume: reprise || (() => Promise.resolve()),
    ApiError,
  });
}

const trouNoir = (chemin, requete) => new Promise((resoudre, rejeter) => {
  requete.signal.addEventListener('abort', () => {
    const e = new Error('Abandonnée');
    e.name = 'AbortError';
    rejeter(e);
  });
});

test('two simultaneous identical GET calls: one fetch, the same promise', async () => {
  const s = serveurFaux(() => OK({ v: 7 }));
  const call = lecteur(s);
  const [a, b] = await Promise.all([
    call('GET', '/api/ui/pour-toi'),
    call('GET', '/api/ui/pour-toi'),
  ]);
  assert.equal(s.appels.length, 1);
  assert.deepEqual(a, { v: 7 });
  assert.equal(b, a);
});

test('two GETs on different paths, then an identical one after return: two then one', async () => {
  const s = serveurFaux(() => OK({}));
  const call = lecteur(s);
  await Promise.all([call('GET', '/api/ui/pour-toi'), call('GET', '/api/threads/7')]);
  assert.equal(s.appels.length, 2);
  await call('GET', '/api/ui/pour-toi');
  await call('GET', '/api/ui/pour-toi');
  assert.equal(s.appels.length, 4);
});

test('two simultaneous POSTs: two fetches — a mutation is never coalesced', async () => {
  const s = serveurFaux(() => OK({}));
  const call = lecteur(s);
  await Promise.all([
    call('POST', '/api/ui/threads/7/messages', { texte: 'a' }),
    call('POST', '/api/ui/threads/7/messages', { texte: 'a' }),
  ]);
  assert.equal(s.appels.length, 2);
});

test('coalescing key is path AND timeout: a GET without timeout does not merge into one with timeout', async () => {
  const s = serveurFaux(() => OK({ v: 1 }));
  const call = lecteur(s);
  const [sans, avec] = await Promise.all([
    call('GET', '/api/ui/pour-toi'),
    call('GET', '/api/ui/pour-toi', undefined, { delayMs: 20000 }),
  ]);
  assert.equal(s.appels.length, 2);
  assert.deepEqual(sans, { v: 1 });
  assert.deepEqual(avec, { v: 1 });
  await Promise.all([
    call('GET', '/api/ui/pour-toi', undefined, { delayMs: 20000 }),
    call('GET', '/api/ui/pour-toi', undefined, { delayMs: 20000 }),
  ]);
  assert.equal(s.appels.length, 3);
});

test('together: both tick reads start in parallel, the guard waits for both', async () => {
  const s = serveurFaux();
  const call = lecteur(s);
  const garde = N.createGuard();
  const parties = [];
  const tick = N.set(
    () => { parties.push('pour-toi'); return call('GET', '/api/ui/pour-toi'); },
    () => { parties.push('fil'); return call('GET', '/api/threads/7'); });

  const premier = garde.passer(tick);
  assert.deepEqual(parties, ['pour-toi', 'fil']);
  assert.equal(s.appels.length, 2);
  assert.equal(garde.passer(tick), null);
  s.rendre();
  await premier;
  const dernier = garde.passer(tick);
  assert.equal(s.appels.length, 4);
  s.rendre();
  const [a, b] = await dernier;
  assert.deepEqual(a.value, { n: 1 });
  assert.deepEqual(b.value, { n: 1 });
});

test('together: one failing read does not block the other, nothing shouts', async () => {
  // 404: an ordinary error, which does not wait for the resume (a 502 would be replayed
  // and succeed — existing rule).
  const s = serveurFaux((i) => (i === 0
    ? { ok: false, status: 404, json: async () => null } : OK({ v: 2 })));
  const call = lecteur(s);
  const tick = N.set(
    () => call('GET', '/api/ui/pour-toi'),
    () => call('GET', '/api/threads/7'));
  const [a, b] = await tick();
  assert.equal(a.status, 'rejected');
  assert.equal(a.reason.status, 404);
  assert.deepEqual(b.value, { v: 2 });
});

test('a tick during an in-flight read: skipped, no fetch; once returned, next tick runs', async () => {
  const s = serveurFaux();
  const call = lecteur(s);
  const garde = N.createGuard();
  const tick = () => garde.passer(() => call('GET', '/api/threads/7/messages'));

  const premier = tick();
  assert.equal(s.appels.length, 1);
  assert.equal(tick(), null);
  assert.equal(tick(), null);
  assert.equal(s.appels.length, 1);
  s.rendre();
  assert.deepEqual(await premier, { n: 1 });
  const dernier = tick();
  assert.equal(s.appels.length, 2);
  s.rendre();
  assert.deepEqual(await dernier, { n: 1 });
});

test('poll timeout exceeded: a missed tick, never a recovery banner', async () => {
  let reprises = 0;
  const call = N.createReader({
    fetch: trouNoir,
    unavailable: R.unavailable,
    actionFailure: R.actionFailure,
    awaitResume: () => { reprises += 1; return Promise.resolve(); },
    ApiError,
  });
  await assert.rejects(
    call('GET', '/api/ui/pour-toi', undefined, { delayMs: 15 }),
    (e) => e instanceof ApiError && e.status === 0 && e.body.error === 'delai_poll');
  assert.equal(reprises, 0);
});

test('two identical GETs and a timeout exceeded: one fetch, both missed, no recovery', async () => {
  let reprises = 0;
  const call = N.createReader({
    fetch: trouNoir,
    unavailable: R.unavailable,
    actionFailure: R.actionFailure,
    awaitResume: () => { reprises += 1; return Promise.resolve(); },
    ApiError,
  });
  const resultats = await Promise.allSettled([
    call('GET', '/api/pulse', undefined, { delayMs: 15 }),
    call('GET', '/api/pulse', undefined, { delayMs: 15 }),
  ]);
  assert.equal(resultats[0].status, 'rejected');
  assert.equal(resultats[1].status, 'rejected');
  assert.equal(resultats[1].reason.body.error, 'delai_poll');
  assert.equal(reprises, 0);
});

test('missedTick: recognizes the timeout-exceeded error and nothing else', () => {
  // The views use it to silence a missed tick; "Pour toi" says it in place — it does
  // not call it.
  assert.equal(N.missedTick(new ApiError(0, { error: 'delai_poll' })), true);
  assert.equal(N.missedTick(new ApiError(502, { error: 'agora_indisponible' })), false);
  assert.equal(N.missedTick(new ApiError(404, null)), false);
  assert.equal(N.missedTick(null), false);
  assert.equal(N.missedTick(new Error('autre')), false);
});

test('Odea unavailable (502): a read waits for recovery and replays (rule intact)', async () => {
  let coupure = true;
  const s = serveurFaux(() => (coupure ? COUPURE : OK({ v: 1 })));
  let reprises = 0;
  const call = N.createReader({
    fetch: s.fetch,
    unavailable: R.unavailable,
    actionFailure: R.actionFailure,
    awaitResume: () => { reprises += 1; coupure = false; return Promise.resolve(); },
    ApiError,
  });
  assert.deepEqual(await call('GET', '/api/threads/7'), { v: 1 });
  assert.equal(reprises, 1);
  assert.equal(s.appels.length, 2);
});

test('a mutation on 502: it fails and never retries on its own (rule intact)', async () => {
  const s = serveurFaux(() => COUPURE);
  const call = lecteur(s);
  await assert.rejects(
    call('POST', '/api/ui/threads/7/messages', { texte: 'x' }),
    (e) => e.status === 502 && e.body.error === 'agora_indisponible');
  assert.equal(s.appels.length, 1);
});

test('caller AbortSignal cancels an in-flight GET without triggering recovery or telemetry noise', async () => {
  let reprises = 0;
  const recorded = [];
  const call = N.createReader({
    fetch: trouNoir,
    unavailable: R.unavailable,
    actionFailure: R.actionFailure,
    awaitResume: () => { reprises += 1; return Promise.resolve(); },
    recordCall: (info) => recorded.push(info),
    ApiError,
  });
  const ac = new AbortController();
  const pending = call('GET', '/api/v3/ui/usage?window=7d', undefined, { signal: ac.signal, delayMs: 5000 });
  ac.abort();
  await assert.rejects(pending, (e) => N.isAbortError(e));
  assert.equal(reprises, 0, 'caller abort must never trigger recovery banner');
  assert.equal(recorded.length, 0, 'caller abort must not pollute telemetry with errors or poll delays');

  let fetchCount = 0;
  const callPre = N.createReader({
    fetch: () => { fetchCount += 1; return Promise.resolve(OK({})); },
    unavailable: R.unavailable,
    actionFailure: R.actionFailure,
    awaitResume: () => { reprises += 1; return Promise.resolve(); },
    ApiError,
  });
  await assert.rejects(
    callPre('GET', '/api/v3/ui/usage', undefined, { signal: ac.signal }),
    (e) => N.isAbortError(e),
  );
  assert.equal(fetchCount, 0);
});
