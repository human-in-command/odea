// Pure unit tests: emoji reactions on a message — the palette, the "who reacted"
// text, the action of a click on a pill, what can receive a reaction, the path of the
// action and the pills to redraw on the thread heartbeat.
//
// COMMAND (from the repository root):
//   node --test tests/front/

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const charger = (f) => import(fileURLToPath(new URL(
  `../../../web/js/${f}`, import.meta.url)));
let R;
try {
  R = await charger('messages/reactions-pure.js');
} catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const p = (emoji, who, extra) => ({ emoji, libelle: R.LABELS[emoji] || emoji, count: who.length,
  mine: who.some((w) => w.me), who, ...extra });
const moi = { name: 'Emma', me: true };
const cam = { name: 'Camille', me: false };
const ana = { name: 'Ana', me: false };

cas('palette: twelve emojis in order with their labels', () => {
  assert.deepEqual(R.SET.map(([e]) => e),
    ['👍', '❤️', '🎉', '👏', '🙏', '✅', '👀', '🤔', '🚀', '⚠️', '😕', '👎']);
  assert.equal(R.LABELS['👎'], 'Pas d’accord');
  assert.equal(R.LABELS['❤️'], 'J’adore');
  assert.equal(R.LABELS['⚠️'], 'Attention');
});

cas('reaction path encodes variation selector (❤️, ⚠️)', () => {
  assert.equal(R.reactionPath(253, 7, '❤️'), '/api/v3/ui/threads/253/messages/7/reactions/%E2%9D%A4%EF%B8%8F');
  assert.equal(decodeURIComponent(R.reactionPath(253, 7, '⚠️').split('/').pop()), '⚠️');
});

cas('who: "Toi" in place of own name, in reaction order', () => {
  assert.equal(R.whoText(p('👍', [moi])), 'Toi');
  assert.equal(R.whoText(p('👍', [cam, moi])), 'Camille et toi');
  assert.equal(R.whoText(p('👍', [moi, cam])), 'Toi et Camille');
  assert.equal(R.whoText(p('👍', [moi, cam, ana])), 'Toi, Camille et Ana');
  assert.equal(R.whoText(p('👍', [])), '');
});

cas('bubble: who · label, and click action', () => {
  assert.deepEqual(R.bubble(p('👍', [moi, cam])),
    { qui: 'Toi et Camille', libelle: 'D’accord', aide: 'Clic : retirer ta réaction' });
  assert.deepEqual(R.bubble(p('👏', [cam])),
    { qui: 'Camille', libelle: 'Bravo', aide: 'Clic : réagir aussi' });
  assert.equal(R.tagLabel(p('👏', [cam])), 'Bravo, 1 : Camille. Clic : réagir aussi');
});

cas('click: removes own reaction if present, otherwise adds', () => {
  const ps = [p('👍', [moi, cam]), p('👏', [cam])];
  assert.equal(R.action(ps, '👍'), 'retirer');
  assert.equal(R.action(ps, '👏'), 'poser');
  assert.equal(R.action(ps, '🎉'), 'poser');
  assert.equal(R.action(undefined, '🎉'), 'poser');
});

cas('emojis already set by self (highlighted in palette)', () => {
  assert.deepEqual(R.setOnes([p('👍', [moi, cam]), p('👏', [cam]), p('😕', [moi])]), ['👍', '😕']);
  assert.deepEqual(R.setOnes(null), []);
});

cas('what can receive a reaction: authored message, neither deleted nor hidden', () => {
  const a = { agent_type: 'claude', handle: 'x@s' };
  assert.equal(R.canReact({ id: 1, thread_id: 3, kind: 'message', author: a }), true);
  assert.equal(R.canReact({ id: 1, thread_id: 3, kind: 'request', author: { agent_type: 'humain' } }), true);
  assert.equal(R.canReact({ id: 1, thread_id: 3, kind: 'system', author: null }), false);
  assert.equal(R.canReact({ id: 1, thread_id: 3, kind: 'message', author: null }), false);
  assert.equal(R.canReact({ id: 1, thread_id: 3, kind: 'message', author: a, deleted: true }), false);
  assert.equal(R.canReact({ id: 1, thread_id: 3, kind: 'message', author: a, hidden: true }), false);
  assert.equal(R.canReact({ id: 1, kind: 'message', author: a }), false);
});

cas('reaction path: emoji encoded in route', () => {
  assert.equal(R.reactionPath(253, 14301, '👍'),
    '/api/v3/ui/threads/253/messages/14301/reactions/%F0%9F%91%8D');
});

cas('pill fingerprint: changes with count, mine, and who', () => {
  const a = [p('👍', [moi, cam])];
  assert.equal(R.fingerprint(a), R.fingerprint([p('👍', [moi, cam])]));
  assert.notEqual(R.fingerprint(a), R.fingerprint([p('👍', [moi])]));
  assert.notEqual(R.fingerprint(a), R.fingerprint([p('👍', [cam, moi])]));
  assert.equal(R.fingerprint(undefined), '');
  assert.equal(R.fingerprint([]), '');
});

cas('on heartbeat: only messages whose pills changed', () => {
  const affiches = new Map([[1, R.fingerprint([p('👍', [moi])])], [2, ''], [3, R.fingerprint([p('🙏', [cam])])]]);
  const carte = { 1: [p('👍', [moi])], 2: [p('🎉', [cam])] };
  // 1: identical; 2: appears; 3: disappeared from the map, hence emptied.
  assert.deepEqual(R.toRedraw(affiches, carte), [2, 3]);
  // a message out of view is not redrawn
  assert.deepEqual(R.toRedraw(new Map(), { 9: [p('👍', [moi])] }), []);
});

console.log(`${n - echecs}/${n} cas passent`);
process.exit(echecs ? 1 : 0);
