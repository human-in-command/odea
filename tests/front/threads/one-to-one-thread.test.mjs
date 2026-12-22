// Pure unit tests: the 1-1 thread between liaisons in the interface
// (one-to-one-thread-pure.js — no import, neither DOM nor network).
//
// COMMAND (from the repository root):
//   node tests/front/threads/one-to-one-thread.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/threads/one-to-one-thread-pure.js', import.meta.url));
let P;
try { P = await import(chemin); } catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const fil = (id, extra) => ({ id, scope: 'team', team_visibility: 'team', refers_to: null, ...extra });
const cache = (id, under) => fil(id, { team_visibility: 'participants', refers_to: under });

cas('isHidden: only a team thread with participants visibility', () => {
  assert.equal(P.isHidden(cache(2, 1)), true);
  assert.equal(P.isHidden(fil(1)), false);
  assert.equal(P.isHidden({ id: 3, scope: 'personal', team_visibility: null }), false);
});

cas('fileUnderAnnouncement: the 1-1 follows its announcement thread, marked "nested"', () => {
  const r = P.fileUnderAnnouncement([cache(5, 1), fil(4), fil(1)]);
  assert.deepEqual(r.map((t) => [t.id, !!t.nested]), [[4, false], [1, false], [5, true]]);
});

cas('fileUnderAnnouncement: multiple 1-1s under the same announcement keep their order', () => {
  const r = P.fileUnderAnnouncement([cache(6, 1), cache(5, 1), fil(1)]);
  assert.deepEqual(r.map((t) => t.id), [1, 6, 5]);
});

cas('fileUnderAnnouncement: announcement absent from the list, the 1-1 stays in place', () => {
  const r = P.fileUnderAnnouncement([cache(5, 99), fil(4)]);
  assert.deepEqual(r.map((t) => [t.id, !!t.nested]), [[5, false], [4, false]]);
});

cas('fileUnderAnnouncement: an ordinary thread referring to another does not move', () => {
  const r = P.fileUnderAnnouncement([fil(5, { refers_to: 1 }), fil(1)]);
  assert.deepEqual(r.map((t) => t.id), [5, 1]);
});

cas('fileUnderAnnouncement: does not mutate received objects', () => {
  const t = cache(5, 1);
  P.fileUnderAnnouncement([t, fil(1)]);
  assert.equal(t.nested, undefined);
});

cas('visibilityLine: "Visible de : …" for a hidden thread, null otherwise', () => {
  assert.equal(P.visibilityLine({ ...cache(5, 1), visible_to: ['Essai', 'Emma'] }),
    'Visible de : Essai, Emma');
  assert.equal(P.visibilityLine({ ...cache(5, 1), visible_to: [] }), 'Visible de : personne');
  assert.equal(P.visibilityLine(fil(1)), null);
});

cas('openLabel: "Ouvrir à <team>"', () => {
  assert.equal(P.openLabel({ team: { name: 'Recette' } }), 'Ouvrir à Recette');
  assert.equal(P.openLabel({ team: null }), 'Ouvrir à l’équipe');
});

// -- the open thread, the message first ------------------------------------------------

cas('chronological: pages from newest to oldest -> single stream, oldest to newest', () => {
  const pages = [{ items: [{ id: 5 }, { id: 6 }] }, { items: [{ id: 3 }, { id: 4 }] }, { items: [{ id: 1 }] }];
  assert.deepEqual(P.chronological(pages).map((m) => m.id), [1, 3, 4, 5, 6]);
  assert.equal(pages[0].items[0].id, 5, 'les pages reçues ne bougent pas');
  assert.deepEqual(P.chronological([{ items: [] }, null]), []);
});

cas('atBottom: read end within 80 px, false otherwise', () => {
  assert.equal(P.atBottom(920, 500, 1500), true);
  assert.equal(P.atBottom(900, 500, 1500), false);
  assert.equal(P.atBottom(0, 600, 400), true, 'un fil plus court que la fenêtre est au bas');
  assert.equal(P.atBottom(0, 500, 520, 10), false);
});

cas('topAfterAppend: older messages prepended at top do not shift reading position', () => {
  assert.equal(P.topAfterAppend(0, 2000, 3500), 1500);
  assert.equal(P.topAfterAppend(40, 2000, 2000), 40);
  assert.equal(P.topAfterAppend(40, 2000, 1800), 40, 'jamais vers le haut');
});

cas('initials: two letters from the first two words, or from a single word', () => {
  assert.equal(P.initials('Expert UX UI Odea'), 'EU');
  assert.equal(P.initials('nexus'), 'NE');
  assert.equal(P.initials('Emma'), 'EM');
  assert.equal(P.initials('demo-ops-claude'), 'DO');
  assert.equal(P.initials('Lot 613'), 'L6');
  assert.equal(P.initials('élise'), 'ÉL');
  assert.equal(P.initials(''), '?');
  assert.equal(P.initials(null), '?');
});

cas('whoLabel: singular and plural', () => {
  assert.equal(P.whoLabel(1), '1 participant');
  assert.equal(P.whoLabel(3), '3 participants');
  assert.equal(P.whoLabel(0), '0 participant');
});

cas('newOnesLabel: marker for messages arriving while reading higher up', () => {
  assert.equal(P.newOnesLabel(1), '1 nouveau message');
  assert.equal(P.newOnesLabel(4), '4 nouveaux messages');
});

cas('guestsLabel : counts only active and to_activate, ignores expired and revoked, handles all and tout', () => {
  assert.equal(P.guestsLabel([]), null);
  assert.equal(P.guestsLabel([{ name: 'Old', state: 'expired', history: 'all' }, { name: 'Rev', state: 'revoked', history: 'tout' }]), null);
  const res = P.guestsLabel([
    { name: 'ActiveGuest', state: 'active', history: 'all' },
    { name: 'PendingGuest', state: 'to_activate', history: 'tout' },
    { name: 'ExpiredGuest', state: 'expired', history: 'since' },
    { name: 'RevokedGuest', state: 'revoked', history: 'all' },
  ]);
  assert.ok(res);
  assert.equal(res.entered, 1);
  assert.match(res.text, /1 invité/);
  assert.match(res.text, /1 code en attente/);
  assert.match(res.title, /ActiveGuest — entré, lit tout l'historique/);
  assert.match(res.title, /PendingGuest — code pas encore utilisé, lit tout l'historique/);
});

console.log(`${n - echecs}/${n} cas`);
process.exit(echecs ? 1 : 0);
