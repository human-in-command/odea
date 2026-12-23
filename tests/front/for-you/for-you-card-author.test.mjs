// Pure unit tests: "Pour toi" says who asks the question or request (name of the
// session, then address and repository in small) and renders a pending enrollment
// request (for-you-pure.js — no import, neither DOM nor network).
//
// COMMAND (from the repository root):
//   node tests/front/for-you/for-you-card-author.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/for-you/for-you-pure.js', import.meta.url));
let P;
try { P = await import(chemin); } catch (e) { console.error(`FAILED: ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`FAILED: ${nom}\n  ${e.message}`); }
}

// -- the author of a card --------------------------------------------------

cas('own agent: plain role, full address and repository in small', () => {
  const a = P.cardAuthor({ handle: 'forge-demo-claude@host', session_code: 'zuduc',
    session_role: 'devops', repo: 'forge-demo' });
  assert.equal(a.name, 'devops');
  assert.equal(a.address, 'forge-demo-claude@host#zuduc');
  assert.equal(a.repo, 'forge-demo');
});

cas('without a role, the code names the session', () => {
  const a = P.cardAuthor({ handle: 'x-claude@host', session_code: 'k4f2' });
  assert.equal(a.name, 'k4f2');
  assert.equal(a.address, 'x-claude@host#k4f2');
});

cas('someone else’s agent: no machine or repository, nothing is invented', () => {
  const a = P.cardAuthor({ handle: 'forge-demo-claude', session_code: 'zuduc',
    session_role: 'devops', repo: null });
  assert.equal(a.name, 'devops');
  assert.equal(a.address, 'forge-demo-claude#zuduc');
  assert.equal(a.repo, null);
  assert.ok(!a.address.includes('@'));
});

cas('without a session: the agent name, address is the handle', () => {
  const a = P.cardAuthor({ handle: 'forge-demo-claude@host' });
  assert.equal(a.name, 'forge-demo-claude');
  assert.equal(a.address, 'forge-demo-claude@host');
});

cas('with nothing: "un agent", no address', () => {
  const a = P.cardAuthor({ handle: '' });
  assert.equal(a.name, 'un agent');
  assert.equal(a.address, '');
  assert.equal(a.repo, null);
});

cas('the small line: address alone (the repository is in the header)', () => {
  assert.equal(P.smallLine({ name: 'a', address: 'a@m#c', repo: 'dep' }), 'a@m#c');
  assert.equal(P.smallLine({ name: 'a', address: 'a#c', repo: null }), 'a#c');
  assert.equal(P.smallLine({ name: 'a', address: '', repo: null }), '');
});

cas('the header: the name, then the repository if there is one', () => {
  assert.deepEqual(P.cardHead('Expert Odea', { name: 'x', address: 'a', repo: 'demo-ops' }),
    { name: 'Expert Odea', repo: 'demo-ops' });
  assert.deepEqual(P.cardHead('Expert Odea', { name: 'x', address: 'a', repo: null }),
    { name: 'Expert Odea', repo: null });
  assert.deepEqual(P.cardHead('', { repo: 'd' }), { name: 'un agent', repo: 'd' });
});

cas('questionAuthor reads the server fields of a question', () => {
  const a = P.questionAuthor({ author_handle: 'x@m', author_session_code: 'c1',
    author_session_role: 'scribe', author_repo: 'dep' });
  assert.deepEqual(a, { name: 'scribe', address: 'x@m#c1', repo: 'dep' });
  assert.equal(P.questionAuthor({ author_handle: null }).name, 'un agent');
});

cas('requestAuthor reads a join request', () => {
  const a = P.requestAuthor({ agent: 'x-claude', who: 'x-claude@m', session_role: 'ops',
    session_code: 'zz', ref: 'x-claude@m#zz', repository: 'dep' });
  assert.deepEqual(a, { name: 'ops', address: 'x-claude@m#zz', repo: 'dep' });
  const autrui = P.requestAuthor({ agent: 'x-claude', who: 'x-claude', session_role: null,
    session_code: 'zz', ref: 'x-claude#zz', repository: null });
  assert.deepEqual(autrui, { name: 'zz', address: 'x-claude#zz', repo: null });
});

// -- an enrollment request -------------------------------------------------

// no more age nor countdown in the body — the absolute timestamp is enough, the age
// is computed client-side.
const ENROL = { user_code: 'ABC-234', machine: 'laptop-de-x', kind: 'machine',
  requested_ip: '203.0.113.9', requested_at: '2026-10-08T14:40:00Z',
  expires_at: '2026-10-08T15:10:00Z' };
const MONTRE = Date.parse('2026-10-08T15:00:00Z');

cas('the enrollment line says machine, kind, IP, code, age', () => {
  const t = P.enrollmentText(ENROL, MONTRE);
  assert.match(t, /laptop-de-x/);
  assert.match(t, /203\.0\.113\.9/);
  assert.match(t, /ABC-234/);
  assert.match(t, /20 min/);
});

cas('an application says application; missing IP: "adresse inconnue"', () => {
  assert.match(P.enrollmentText({ ...ENROL, kind: 'application' }, MONTRE), /application/);
  assert.match(P.enrollmentText({ ...ENROL, requested_ip: null }, MONTRE), /adresse inconnue/);
});

console.log(`${n - echecs}/${n} cas verts`);
process.exit(echecs ? 1 : 0);
