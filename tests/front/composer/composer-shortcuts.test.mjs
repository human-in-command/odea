// Pure unit tests: the row of shortcuts above the writing area of a thread — "Où ça
// en est ?", the user's presets, "+" — shortcuts-pure.js (no import, neither DOM nor
// network).
//
// COMMAND (from the repository root):
//   node tests/front/composer/composer-shortcuts.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const dossier = '../../../web/js/composer/';
let R;
try {
  R = await import(fileURLToPath(new URL(dossier + 'shortcuts-pure.js', import.meta.url)));
} catch (e) { console.error(`FAIL: ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`FAIL: ${nom}\n  ${e.message}`); }
}

const P = (id, title, content = 'corps ' + id) => ({ id, title, content });

cas('without presets: only "+" is shown (no default shortcut)', () => {
  const r = R.shortcutRow([]);
  assert.deepEqual(r.map((x) => x.type), ['plus']);
  assert.equal(r[0].libelle, '+');
});

cas('with presets: presets in received order, "+" last', () => {
  const r = R.shortcutRow([P(3, 'Point'), P(1, 'Bloqué ?'), P(2, 'Merci')]);
  assert.deepEqual(r.map((x) => x.type), ['preset', 'preset', 'preset', 'plus']);
  assert.deepEqual(r.filter((x) => x.type === 'preset').map((x) => x.libelle), ['Point', 'Bloqué ?', 'Merci']);
});

cas('a preset sends its content, not its title', () => {
  const r = R.shortcutRow([P(7, 'Point', 'Fais-moi un point précis')]);
  assert.equal(r[0].contenu, 'Fais-moi un point précis');
  assert.equal(r[0].id, 7);
});

cas('unusable entries are ignored (empty title or content, non-object, missing items)', () => {
  const r = R.shortcutRow([P(1, '  '), P(2, 'ok', '   '), null, 'x', P(3, 'bon')]);
  assert.deepEqual(r.filter((x) => x.type === 'preset').map((x) => x.id), [3]);
  assert.deepEqual(R.shortcutRow(undefined).map((x) => x.type), ['plus']);
  assert.deepEqual(R.shortcutRow(null).map((x) => x.type), ['plus']);
});

cas('title is trimmed, content is sent as-is', () => {
  const r = R.shortcutRow([P(1, '  Point  ', '  texte \n')]);
  assert.equal(r[0].libelle, 'Point');
  assert.equal(r[0].contenu, '  texte \n');
});

cas('a preset with any custom title is preserved as a user preset', () => {
  const r = R.shortcutRow([P(1, 'Status check', 'custom body')]);
  assert.equal(r.filter((x) => x.type === 'preset').length, 1);
  assert.equal(r[0].libelle, 'Status check');
});

cas('signature: unchanged if nothing changed, changes on create, delete, or edit', () => {
  const a = [P(1, 'A'), P(2, 'B')];
  const s = R.rowSignature(R.shortcutRow(a));
  assert.equal(s, R.rowSignature(R.shortcutRow([P(1, 'A'), P(2, 'B')])));
  assert.notEqual(s, R.rowSignature(R.shortcutRow([...a, P(3, 'C')])));
  assert.notEqual(s, R.rowSignature(R.shortcutRow([P(1, 'A')])));
  assert.notEqual(s, R.rowSignature(R.shortcutRow([P(1, 'A2'), P(2, 'B')])));
  assert.notEqual(s, R.rowSignature(R.shortcutRow([P(1, 'A', 'autre'), P(2, 'B')])));
});

cas('a shortcut never clears the composer draft', () => {
  for (const it of R.shortcutRow([P(1, 'A')])) assert.equal(R.clearDraftAfter(it), false);
});

cas('selected "For" target applies: value passed as-is, empty = all', () => {
  assert.equal(R.shortcutFor('sess-1'), 'sess-1');
  assert.equal(R.shortcutFor(''), '');
  assert.equal(R.shortcutFor(undefined), '');
});

cas('preset bus: subscribers notified, unsubscribe works, throwing subscriber does not block others', () => {
  const b = R.presetBus();
  const vus = [];
  const off = b.abonner((items) => vus.push(['a', items.length]));
  b.abonner(() => { throw new Error('x'); });
  b.abonner((items) => vus.push(['c', items.length]));
  b.emettre([P(1, 'A')]);
  assert.deepEqual(vus, [['a', 1], ['c', 1]]);
  off();
  b.emettre([]);
  assert.deepEqual(vus, [['a', 1], ['c', 1], ['c', 0]]);
});

cas('place: each location only shows its own presets; unset defaults to thread', () => {
  const l = [P(1, 'ancien'), { ...P(2, 'fil'), place: 'thread' }, { ...P(3, 'toi'), place: 'for_you' },
    { ...P(4, 'deux'), place: 'both' }, { ...P(5, 'inconnu'), place: 'x' }];
  assert.deepEqual(R.placePresets(l, 'thread').map((x) => x.id), [1, 2, 4, 5]);
  assert.deepEqual(R.placePresets(l, 'for_you').map((x) => x.id), [3, 4]);
  assert.deepEqual(R.shortcutRow(l).filter((x) => x.type === 'preset').map((x) => x.id), [1, 2, 4, 5]);
});

console.log(`${n - echecs}/${n} green cases`);
if (echecs) process.exit(1);
