
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const dossier = '../../../web/js/';
const N = await import(fileURLToPath(new URL(dossier + 'core/core-pure.js', import.meta.url)));
const R = await import(fileURLToPath(new URL(dossier + 'core/reconnect-pure.js', import.meta.url)));
const P = await import(fileURLToPath(new URL(dossier + 'for-you/for-you-pure.js', import.meta.url)));
const RP = await import(fileURLToPath(new URL(dossier + 'network/network-pure.js', import.meta.url)));

class ApiError extends Error {
  constructor(status, body) {
    super((body && body.why) || `Erreur ${status}`);
    this.status = status;
    this.body = body || {};
  }
}

const OK = (corps, etag) => ({ ok: true, status: 200,
  headers: { get: (n) => (String(n).toLowerCase() === 'etag' ? etag : null) },
  json: async () => corps });

const INCHANGE = () => ({ ok: false, status: 304,
  headers: { get: () => null }, json: async () => null });

function serveurFaux(reponses) {
  const appels = [];
  const fetch = (chemin, requete) => {
    appels.push({ chemin, requete });
    const suivante = reponses[Math.min(appels.length - 1, reponses.length - 1)];
    return suivante(chemin, requete);
  };
  return { fetch, appels };
}

function lecteur(serveur) {
  let reprises = 0;
  const call = N.createReader({
    fetch: serveur.fetch,
    unavailable: R.unavailable,
    actionFailure: R.actionFailure,
    awaitResume: () => { reprises += 1; return Promise.resolve(); },
    ApiError,
    recordDate: N.recordServerClock,
  });
  return { call, reprises: () => reprises };
}

const siNoneMatch = (requete) => requete.headers['If-None-Match'];

test('a 304 returns the memorized data: the same object, never the resume banner', async () => {
  const s = serveurFaux([() => OK({ v: 7 }, '"e1"'), () => INCHANGE(), () => INCHANGE()]);
  const { call, reprises } = lecteur(s);
  const premier = await call('GET', '/api/ui/pour-toi');
  assert.equal(siNoneMatch(s.appels[0].requete), undefined);
  const second = await call('GET', '/api/ui/pour-toi');
  assert.equal(siNoneMatch(s.appels[1].requete), '"e1"');
  assert.equal(second, premier);
  const troisieme = await call('GET', '/api/ui/pour-toi', undefined, { delayMs: 20000 });
  assert.equal(troisieme, premier);
  assert.equal(reprises(), 0);
});

test('changed data: 200, new ETag, memory updates', async () => {
  const s = serveurFaux([() => OK({ v: 1 }, '"e1"'), () => OK({ v: 2 }, '"e2"')]);
  const { call } = lecteur(s);
  assert.deepEqual(await call('GET', '/api/pulse'), { v: 1 });
  assert.deepEqual(await call('GET', '/api/pulse'), { v: 2 });
  assert.equal(siNoneMatch(s.appels[1].requete), '"e1"');
});

test('without an ETag in the response, nothing is memorized or conditioned', async () => {
  const s = serveurFaux([() => OK({ v: 1 }), () => OK({ v: 1 })]);
  const { call } = lecteur(s);
  await call('GET', '/api/threads/7');
  await call('GET', '/api/threads/7');
  assert.equal(siNoneMatch(s.appels[1].requete), undefined);
});

test('memory is bounded: the last 200 paths, oldest evicted', async () => {
  const reponses = [];
  for (let i = 0; i <= N.MEMORY_MAX + 1; i++) reponses.push(() => OK({}, `"e${i}"`));
  const s = serveurFaux(reponses);
  const { call } = lecteur(s);
  for (let i = 0; i <= N.MEMORY_MAX + 1; i++) await call('GET', `/api/x/${i}`);
  await call('GET', '/api/x/0');
  assert.equal(siNoneMatch(s.appels[N.MEMORY_MAX + 2].requete), undefined);
  await call('GET', `/api/x/${N.MEMORY_MAX + 1}`);
  const dernier = s.appels[s.appels.length - 1];
  assert.equal(dernier.chemin, `/api/x/${N.MEMORY_MAX + 1}`);
  assert.equal(siNoneMatch(dernier.requete), `"e${N.MEMORY_MAX + 1}"`);
});

test('a POST is never memorized: the next GET starts bare', async () => {
  const s = serveurFaux([() => OK({ ok: true }, '"e1"'), () => OK({ ok: true }, '"e1"'),
    () => OK({ v: 1 }, '"e2"')]);
  const { call } = lecteur(s);
  await call('POST', '/api/ui/threads/7/messages', { texte: 'a' });
  await call('POST', '/api/ui/threads/7/messages', { texte: 'a' });
  assert.equal(siNoneMatch(s.appels[1].requete), undefined);
  await call('GET', '/api/ui/threads/7/messages');
  assert.equal(siNoneMatch(s.appels[2].requete), undefined);
});

test('a GET with a body is not memorized (its coalescing key stays separate)', async () => {
  const s = serveurFaux([() => OK({ v: 1 }, '"e1"'), () => OK({ v: 1 }, '"e1"'),
    () => OK({ v: 1 }, '"e1"')]);
  const { call } = lecteur(s);
  await call('GET', '/api/threads/7/messages', { q: 1 });
  await call('GET', '/api/threads/7/messages', { q: 1 });
  assert.equal(siNoneMatch(s.appels[1].requete), undefined);
  await call('GET', '/api/threads/7/messages');
  assert.equal(siNoneMatch(s.appels[2].requete), undefined);
});

test('an ordinary error (404) does not overwrite memory: the next request reconditions', async () => {
  const s = serveurFaux([() => OK({ v: 1 }, '"e1"'), () => ({ ok: false, status: 404,
    headers: { get: () => null }, json: async () => null }), () => INCHANGE()]);
  const { call, reprises } = lecteur(s);
  const premier = await call('GET', '/api/threads/7');
  await assert.rejects(call('GET', '/api/threads/7'), (e) => e.status === 404);
  assert.equal(await call('GET', '/api/threads/7'), premier);
  const dernier = s.appels[s.appels.length - 1];
  assert.equal(siNoneMatch(dernier.requete), '"e1"');
  assert.equal(reprises(), 0);
});

const avecDate = (corps, etag, dateServeur) => ({ ok: true, status: 200,
  headers: { get: (n) => (String(n).toLowerCase() === 'etag' ? etag
    : String(n).toLowerCase() === 'date' ? dateServeur : null) },
  json: async () => corps });

test('the Date header of each response sets the server clock, including 304', async () => {
  N.clock.offsetMs = 0;
  const dateServeur = new Date(Date.now() + 5000).toUTCString();
  const attendu = Date.parse(dateServeur); // HTTP Date has 1 s precision; 50 ms covers sub-second jitter
  const s = serveurFaux([() => avecDate({ v: 1 }, '"e1"', dateServeur), () => INCHANGE()]);
  const { call } = lecteur(s);
  await call('GET', '/api/ui/pour-toi');
  assert.ok(Math.abs(N.now() - attendu) < 50);
  const decalage = N.clock.offsetMs;
  await call('GET', '/api/ui/pour-toi');
  assert.ok(Math.abs(N.clock.offsetMs - decalage) < 50);
});

test('without a Date header, the known offset stays', async () => {
  N.clock.offsetMs = 7000;
  const s = serveurFaux([() => OK({ v: 1 }, '"e1"')]);
  const { call } = lecteur(s);
  await call('GET', '/api/threads/7');
  assert.equal(N.clock.offsetMs, 7000);
  N.clock.offsetMs = 0;
});

test('ageMinute: full minutes elapsed', () => {
  const mtn = Date.parse('2026-10-20T10:05:30Z');
  assert.equal(P.ageMinute('2026-10-20T10:00:00Z', mtn), 5);
  assert.equal(P.ageMinute('2026-10-20T10:05:00Z', mtn), 0);
  assert.equal(P.ageMinute('2026-10-20T10:06:00Z', mtn), 0);
  assert.equal(P.ageMinute('illisible', mtn), null);
});

test('sinceWindow: server since for day periods, otherwise bucket grid', () => {
  const mtn = Date.parse('2026-10-20T10:03:27Z');
  // 10:03:27 → 5 min grid = 10:00; the 3 h period (36 × 5) starts at 10:00 - 175 min,
  // its last slot [10:00, 10:05) is partial and contains now.
  assert.equal(RP.sinceWindow({ h: 3, bucket_min: 5, buckets: 36 }, mtn),
    Date.parse('2026-10-20T07:05:00Z'));
  assert.equal(RP.sinceWindow({ h: 3, bucket_min: 5, buckets: 36 },
    Date.parse('2026-10-20T10:00:00Z')), Date.parse('2026-10-20T07:05:00Z'));
  assert.equal(RP.sinceWindow({ h: 3, bucket_min: 5, buckets: 36 },
    Date.parse('2026-10-20T10:05:00Z')), Date.parse('2026-10-20T07:10:00Z'));
  // Server since is authoritative for day periods (microseconds trimmed).
  assert.equal(RP.sinceWindow({ h: 720, bucket_min: 1440, buckets: 30,
    since: '2026-09-21T00:00:00.123456Z' }, mtn), Date.parse('2026-09-21T00:00:00.123Z'));
  assert.equal(RP.sinceWindow({ h: 3, since: 'x' }, mtn), NaN);
  assert.equal(RP.sinceRecent(mtn), Date.parse('2026-10-20T08:05:00Z'));
});
