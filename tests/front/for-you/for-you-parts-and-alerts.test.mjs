// Pure unit tests: "Pour toi" as cards, the user's feedback — the whole question on
// desktop, an unfold that stays on the phone, a re-read that only redraws the part
// that changed, and the login alert without "(undefined)".
//
// COMMAND (from the repository root):
//   node tests/front/for-you/for-you-parts-and-alerts.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/${f}`, import.meta.url));
let P, C;
try {
  P = await import(js('for-you/for-you-pure.js'));
  C = await import(js('admin/logins-pure.js'));
} catch (e) { console.error(`FAILED: ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`FAILED: ${nom}\n  ${e.message}`); }
}

// -- the body of a question ------------------------------------------------------

cas('on desktop, the question is shown in full, even when long or unfolded', () => {
  assert.equal(P.bodyMode(false, false, true), 'entier');
  assert.equal(P.bodyMode(false, true, true), 'entier');
});

cas('on a phone, an overflowing body folds; otherwise it stays in full', () => {
  assert.equal(P.bodyMode(true, false, true), 'replie');
  assert.equal(P.bodyMode(true, false, false), 'entier');
});

cas('on a phone, an unfolded body stays open whether it overflows or not', () => {
  assert.equal(P.bodyMode(true, true, true), 'deplie');
  assert.equal(P.bodyMode(true, true, false), 'deplie');
});

// -- the parts of the view --------------------------------------------------------

const q = (id, age) => ({ request_id: id, content: `Question ${id}`, options: ['oui', 'non'], age_min: age });
const fil = (id, quand, extrait) => ({ thread_id: id, subject: `fil ${id}`, last_activity_at: quand,
  excerpts: [{ excerpt: extrait, age_min: 3 }] });
const base = () => ({ questions: [q(1, 10), q(2, 4)], threads: [fil(7, '2026-10-10T10:00:00Z', 'bonjour')],
  documents: [], compactions: [], context_sessions: [] });

cas('a thread that moves only changes the threads part', () => {
  const a = P.forYouParts(base(), new Set());
  const d = base();
  d.threads = [fil(7, '2026-10-10T10:05:00Z', 'nouveau message')];
  const b = P.forYouParts(d, new Set());
  assert.equal(b.top, a.top);
  assert.notEqual(b.threads, a.threads);
});

cas('passing ages change nothing', () => {
  const a = P.forYouParts(base(), new Set());
  const d = base();
  d.questions = [q(1, 11), q(2, 5)];
  d.threads[0].excerpts[0].age_min = 9;
  assert.deepEqual(P.forYouParts(d, new Set()), a);
});

cas('a resolved deck block changes the top part', () => {
  const avec = (n) => ({ ...base(), decks: [{ id: 5, thread_id: 7, to_review: n, activity_at: '2026-10-20T08:00:00Z' }] });
  const a = P.forYouParts(avec(3), new Set());
  assert.notEqual(P.forYouParts(avec(2), new Set()).top, a.top);
  assert.equal(P.forYouParts(avec(3), new Set()).top, a.top);
});

cas('a new question changes the top part, not the threads part', () => {
  const a = P.forYouParts(base(), new Set());
  const d = base();
  d.questions.push(q(3, 0));
  const b = P.forYouParts(d, new Set());
  assert.notEqual(b.top, a.top);
  assert.equal(b.threads, a.threads);
});

cas('a question answered here no longer counts', () => {
  const d = base();
  const seule = { ...d, questions: [q(2, 4)] };
  assert.equal(P.forYouParts(d, new Set([1])).top, P.forYouParts(seule, new Set()).top);
});

cas('a gauge below the threshold changes nothing; above it, the top part changes', () => {
  const a = P.forYouParts(base(), new Set());
  const sous = { ...base(), context_sessions: [{ session_id: 5, metrics: { percent: 40 } }] };
  assert.equal(P.forYouParts(sous, new Set()).top, a.top);
  const sur = { ...base(), context_sessions: [{ session_id: 5, metrics: { percent: 95 } }] };
  assert.notEqual(P.forYouParts(sur, new Set()).top, a.top);
});

cas('missing data yields two empty parts without error', () => {
  const v = P.forYouParts(null, null);
  assert.equal(typeof v.top, 'string');
  assert.equal(v.threads, '[]');
});

// -- the rest, on the phone ------------------------------------------------------

cas('The rest without threads is empty: Your threads is right below', () => {
  assert.equal(P.remainderSummary({ access: 0, requests: 0, sessions: 0, documents: 0 }), '');
  assert.equal(P.remainderSummary({ access: 1, requests: 0, sessions: 0, documents: 2 }),
    '1 alerte d’accès · 2 documents modifiés');
});

// -- the login alert -------------------------------------------------------------------

cas('alert: missing origin, neither "(undefined)" nor empty parentheses', () => {
  const t = C.alertText({ ip: '82.64.10.1', browser: 'curl/8.5.0' });
  assert.equal(t, 'Connexion depuis une adresse jamais vue : 82.64.10.1, curl/8.5.0.');
});

cas('alert: null origin, missing browser', () => {
  assert.equal(C.alertText({ ip: '10.0.0.4', origin: null, browser: null }),
    'Connexion depuis une adresse jamais vue : 10.0.0.4.');
});

cas('alert: missing address, known origin', () => {
  assert.equal(C.alertText({ origin: 'lan' }),
    'Connexion depuis une adresse jamais vue : adresse inconnue (réseau local).');
});

cas('alert: nothing at all, never "undefined" or "null"', () => {
  for (const l of [{}, null, undefined, { ip: null, origin: undefined, browser: '' }]) {
    assert.doesNotMatch(C.alertText(l), /undefined|null/);
  }
});

cas('complete alert: unchanged', () => {
  assert.equal(C.alertText({ ip: '82.64.10.1', origin: 'public', browser: 'curl/8.5.0' }),
    'Connexion depuis une adresse jamais vue : 82.64.10.1 (Internet), curl/8.5.0.');
});

console.log(`${n - echecs}/${n} cas`);
process.exit(echecs ? 1 : 0);
