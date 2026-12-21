// Unit tests: on a weak network, reads no longer pile up. An identical GET (same
// path) already in flight returns the same promise — a single fetch; a POST always
// goes; a poll skips its tick if the previous read lags; the exceeded delay of a
// poll counts as a missed tick — never the resume banner (reserved for 502/503 and
// the outright network error, reconnect-pure.js). The former rules remain: Odea
// unavailable, a read waits for the resume and is replayed, an action fails and
// never restarts on its own.
//
// COMMAND (from the repository root):
//   node --test tests/front/core/get-coalescing-and-retry.test.mjs
//
// core-pure.js imports nothing: `fetch`, unavailability and resume are injected —
// the server here is a fake, the resume a spy.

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

/** A fake server: counts the calls; without a given response, it holds the
 *  request (`tenus`) until it is released — a stalled network. */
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

/** Odea's call, plugged into the fake server; `attendreReprise` is a spy: the
 *  resume banner must not light up here. */
function lecteur(serveur, reprise) {
  return N.createReader({
    fetch: serveur.fetch,
    indisponible: R.unavailable,
    echecGeste: R.actionFailure,
    attendreReprise: reprise || (() => Promise.resolve()),
    ApiError,
  });
}

/** A fetch that waits for the request to be aborted — a black-hole connection,
 *  which only the poll delay unties. */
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
  assert.equal(s.appels.length, 2); // not the same path: not merged
  await call('GET', '/api/ui/pour-toi');
  await call('GET', '/api/ui/pour-toi');
  assert.equal(s.appels.length, 4); // the flight empties: each read goes again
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
    call('GET', '/api/ui/pour-toi', undefined, { delaiMs: 20000 }),
  ]);
  assert.equal(s.appels.length, 2); // two reads, never delai_poll for the one without delay
  assert.deepEqual(sans, { v: 1 });
  assert.deepEqual(avec, { v: 1 });
  // same path, same delay: the merge does happen
  await Promise.all([
    call('GET', '/api/ui/pour-toi', undefined, { delaiMs: 20000 }),
    call('GET', '/api/ui/pour-toi', undefined, { delaiMs: 20000 }),
  ]);
  assert.equal(s.appels.length, 3);
});

test('together: both tick reads start in parallel, the guard waits for both', async () => {
  const s = serveurFaux(); // reads held: stalled network
  const call = lecteur(s);
  const garde = N.createGuard();
  const parties = [];
  const tick = N.set(
    () => { parties.push('pour-toi'); return call('GET', '/api/ui/pour-toi'); },
    () => { parties.push('fil'); return call('GET', '/api/threads/7'); });

  const premier = garde.passer(tick);
  assert.deepEqual(parties, ['pour-toi', 'fil']); // sent together, not in series
  assert.equal(s.appels.length, 2);
  assert.equal(garde.passer(tick), null);         // in flight: the next tick skips
  s.rendre();
  await premier;                                  // the guard waits for both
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
  const [a, b] = await tick(); // allSettled: the tick settles despite the failure
  assert.equal(a.status, 'rejected');
  assert.equal(a.reason.status, 404);
  assert.deepEqual(b.value, { v: 2 });
});

test('a tick during an in-flight read: skipped, no fetch; once returned, next tick runs', async () => {
  const s = serveurFaux(); // the reads wait: stalled network
  const call = lecteur(s);
  const garde = N.createGuard();
  const tick = () => garde.passer(() => call('GET', '/api/threads/7/messages'));

  const premier = tick();
  assert.equal(s.appels.length, 1);
  assert.equal(tick(), null);        // in flight: the next tick passes its turn
  assert.equal(tick(), null);
  assert.equal(s.appels.length, 1);  // no further fetch
  s.rendre();
  assert.deepEqual(await premier, { n: 1 });
  const dernier = tick();            // back: the following tick goes again
  assert.equal(s.appels.length, 2);
  s.rendre();
  assert.deepEqual(await dernier, { n: 1 });
});

test('poll timeout exceeded: a missed tick, never a recovery banner', async () => {
  let reprises = 0;
  const call = N.createReader({
    fetch: trouNoir,
    indisponible: R.unavailable,
    echecGeste: R.actionFailure,
    attendreReprise: () => { reprises += 1; return Promise.resolve(); },
    ApiError,
  });
  await assert.rejects(
    call('GET', '/api/ui/pour-toi', undefined, { delaiMs: 15 }),
    (e) => e instanceof ApiError && e.status === 0 && e.body.error === 'delai_poll');
  assert.equal(reprises, 0); // the banner stays reserved for 502/503 and the network
});

test('two identical GETs and a timeout exceeded: one fetch, both missed, no recovery', async () => {
  let reprises = 0;
  const call = N.createReader({
    fetch: trouNoir,
    indisponible: R.unavailable,
    echecGeste: R.actionFailure,
    attendreReprise: () => { reprises += 1; return Promise.resolve(); },
    ApiError,
  });
  const resultats = await Promise.allSettled([
    call('GET', '/api/pulse', undefined, { delaiMs: 15 }),
    call('GET', '/api/pulse', undefined, { delaiMs: 15 }),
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
    indisponible: R.unavailable,
    echecGeste: R.actionFailure,
    attendreReprise: () => { reprises += 1; coupure = false; return Promise.resolve(); },
    ApiError,
  });
  assert.deepEqual(await call('GET', '/api/threads/7'), { v: 1 });
  assert.equal(reprises, 1);
  assert.equal(s.appels.length, 2); // replayed once, after the resume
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
    indisponible: R.unavailable,
    echecGeste: R.actionFailure,
    attendreReprise: () => { reprises += 1; return Promise.resolve(); },
    noterAppel: (info) => recorded.push(info),
    ApiError,
  });
  const ac = new AbortController();
  const pending = call('GET', '/api/v3/ui/usage?window=7d', undefined, { signal: ac.signal, delaiMs: 5000 });
  ac.abort();
  await assert.rejects(pending, (e) => N.isAbortError(e));
  assert.equal(reprises, 0, 'caller abort must never trigger recovery banner');
  assert.equal(recorded.length, 0, 'caller abort must not pollute telemetry with errors or poll delays');

  // Pre-aborted signal rejects before calling fetch.
  let fetchCount = 0;
  const callPre = N.createReader({
    fetch: () => { fetchCount += 1; return Promise.resolve(OK({})); },
    indisponible: R.unavailable,
    echecGeste: R.actionFailure,
    attendreReprise: () => { reprises += 1; return Promise.resolve(); },
    ApiError,
  });
  await assert.rejects(
    callPre('GET', '/api/v3/ui/usage', undefined, { signal: ac.signal }),
    (e) => N.isAbortError(e),
  );
  assert.equal(fetchCount, 0);
});
