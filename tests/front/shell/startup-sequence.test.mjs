
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const dossier = '../../../web/js/shell/';
const D = await import(fileURLToPath(new URL(dossier + 'startup-pure.js', import.meta.url)));

const AUTHENTIFIEE = { authenticated: true, user: { login: 'emma' } };
const VISITEUR = { authenticated: false, login_required: false };

test('both reads start together without waiting for each other', () => {
  const parties = [];
  D.startUp(
    () => { parties.push('session'); return new Promise(() => {}); },
    () => { parties.push('pour-toi'); return new Promise(() => {}); },
    () => {});
  assert.deepEqual([...parties].sort(), ['pour-toi', 'session']);
});

test('leave starts both reads and returns their promises', async () => {
  let promessePourToi = null;
  const { session, pourToi } = D.leave(
    () => Promise.resolve(AUTHENTIFIEE),
    () => { promessePourToi = Promise.resolve({ questions: [1] }); return promessePourToi; });
  assert.equal(pourToi, promessePourToi);
  assert.equal((await session).authenticated, true);
  assert.deepEqual(await pourToi, { questions: [1] });
});

test('for-you arriving before session: displayed only after session confirms', async () => {
  let rendreSession = null;
  let rendrePourToi = null;
  let ouverte = null;
  const fini = D.startUp(
    () => new Promise((r) => { rendreSession = r; }),
    () => new Promise((r) => { rendrePourToi = r; }),
    (reponse, prete) => { ouverte = prete; });
  rendrePourToi({ questions: ['q1'] });
  await new Promise((r) => setTimeout(r, 0));
  assert.equal(ouverte, null);
  rendreSession(AUTHENTIFIEE);
  assert.deepEqual(await fini, AUTHENTIFIEE);
  assert.ok(ouverte);
  assert.deepEqual(await ouverte, { questions: ['q1'] });
});

test('confirmed session: open callback receives session answer and for-you promise', async () => {
  const recu = {};
  const reponse = await D.startUp(
    () => Promise.resolve(AUTHENTIFIEE),
    () => Promise.resolve({ questions: ['q1'] }),
    (s, prete) => { recu.session = s; recu.prete = prete; });
  assert.deepEqual(reponse, AUTHENTIFIEE);
  assert.equal(recu.session, reponse);
  assert.deepEqual(await recu.prete, { questions: ['q1'] });
});

test('401 on session: nothing from for-you is displayed, error propagates', async () => {
  let ouverte = 0;
  const refus = Object.assign(new Error('session refusée'), { status: 401, body: {} });
  await assert.rejects(
    D.startUp(
      () => Promise.reject(refus),
      () => Promise.resolve({ questions: ['q1'] }),
      () => { ouverte += 1; }),
    (e) => e.status === 401);
  await new Promise((r) => setTimeout(r, 0));
  assert.equal(ouverte, 0);
});

test('unauthenticated visitor: nothing from for-you is displayed', async () => {
  let ouverte = 0;
  const reponse = await D.startUp(
    () => Promise.resolve(VISITEUR),
    () => Promise.resolve({ questions: ['q1'] }),
    () => { ouverte += 1; });
  assert.equal(reponse.authenticated, false);
  assert.equal(ouverte, 0);
});

test('invitation (null open callback): authenticated session opens nothing on its own', async () => {
  let ouverte = 0;
  const reponse = await D.startUp(
    () => Promise.resolve(AUTHENTIFIEE),
    () => Promise.resolve({ questions: [] }),
    null);
  assert.equal(reponse.authenticated, true);
  assert.equal(ouverte, 0);
});

test('rejection of an unconsumed for-you read is caught, never unhandled', async () => {
  const criees = [];
  const ecoute = (e) => criees.push(e);
  process.on('unhandledRejection', ecoute);
  try {
    await D.startUp(
      () => Promise.resolve(VISITEUR),
      () => Promise.reject(Object.assign(new Error('session'), { status: 401 })),
      () => {});
    await new Promise((r) => setTimeout(r, 10));
    assert.deepEqual(criees, []);
  } finally {
    process.off('unhandledRejection', ecoute);
  }
});
