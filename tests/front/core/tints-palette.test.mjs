// Pure unit tests: the hue of a session in a thread is that of its repository in the
// Network view (tints-pure.js: no import, neither DOM nor network) — shades between
// sessions of the same repository, handoff = shade of the handed-off session, contrast
// on the CSS backgrounds.
//
// COMMAND (from the repository root):
//   node tests/front/core/tints-palette.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const dossier = '../../../web/js/';
let T;
try {
  T = await import(fileURLToPath(new URL(dossier + 'core/tints-pure.js', import.meta.url)));
} catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const repli = (i) => `repli${i}`;
const teintes = (cases, releves) => {
  const t = T.createTints(repli);
  t.poser({ slots: cases || {}, takeovers: releves || {} });
  return t;
};

cas('palette: fourteen slots like Network view, first six unchanged', () => {
  assert.equal(T.SLOT_COLORS.length, 14);
  assert.deepEqual(T.SLOT_COLORS.slice(0, 6), ['#79afff', '#fc8c45', '#1acaa4', '#c194ff', '#18c1e8', '#fa7fb3']);
});

cas('first session of a repository gets its slot tint (contrast already met)', () => {
  const t = teintes({ lien: 1 });
  assert.equal(t.couleur('aaa', 'lien'), '#fc8c45');
});

cas('same repository, same session: same tint on every call', () => {
  const t = teintes({ lien: 1 });
  assert.equal(t.couleur('aaa', 'lien'), t.couleur('aaa', 'lien'));
});

cas('two repositories: their two slots', () => {
  const t = teintes({ lien: 1, forge: 4 });
  assert.equal(t.couleur('a', 'lien'), '#fc8c45');
  assert.equal(t.couleur('b', 'forge'), '#18c1e8');
});

cas('multiple sessions of one repository: all distinct shades, same hue family', () => {
  const t = teintes({ lien: 4 });
  const cols = ['a', 'b', 'c', 'd', 'e'].map((c) => t.couleur(c, 'lien'));
  assert.equal(new Set(cols).size, 5);
  assert.equal(cols[0], '#18c1e8');
  const teinte0 = T.tintOk(cols[0]);
  for (const c of cols) assert.ok(Math.abs(T.tintOk(c) - teinte0) < 6, `${c} sort de la famille`);
});

cas('shades of two neighboring sessions are separable (OKLab dE >= 0.04)', () => {
  const t = teintes({ lien: 2 });
  const cols = ['a', 'b', 'c', 'd'].map((c) => t.couleur(c, 'lien'));
  for (let i = 0; i < cols.length; i += 1) {
    for (let j = i + 1; j < cols.length; j += 1) {
      assert.ok(T.gap(cols[i], cols[j]) >= 0.04, `${cols[i]} / ${cols[j]}`);
    }
  }
});

cas('contrast >= 4.5:1 on all three backgrounds, for all slots and twelve shades', () => {
  for (let slot = 0; slot < T.SLOT_COLORS.length; slot += 1) {
    const t = teintes({ r: slot });
    for (let k = 0; k < 12; k += 1) {
      const c = t.couleur(`s${k}`, 'r');
      for (const fond of T.BACKGROUNDS) {
        assert.ok(T.contrast(c, fond) >= 4.5 - 1e-9, `case ${slot} nuance ${k} ${c} sur ${fond}`);
      }
    }
  }
});

cas('a base below 4.5:1 is lightened minimally, its hue remains', () => {
  // the pink of the former palette: under 4.5:1 on the dark backgrounds
  const [c] = T.shades('#d6456b', 1);
  assert.notEqual(c, '#d6456b');
  for (const fond of T.BACKGROUNDS) assert.ok(T.contrast(c, fond) >= 4.5 - 1e-9, `${c} sur ${fond}`);
  assert.ok(Math.abs(T.tintOk(c) - T.tintOk('#d6456b')) < 6);
});

cas('handoff: exact tint of the handed-off session, without a new shade', () => {
  const t = teintes({ lien: 3 }, { rel: { de: 'ancienne', repo: 'lien' } });
  const a = t.couleur('ancienne', 'lien');
  const autre = t.couleur('voisine', 'lien');
  const r = t.couleur('rel', 'lien');
  assert.equal(r, a);
  assert.notEqual(autre, a);
  // the next one does not skip a shade: the handoff did not take one
  const t2 = teintes({ lien: 3 }, {});
  t2.couleur('ancienne', 'lien'); t2.couleur('voisine', 'lien');
  assert.equal(t.couleur('troisieme', 'lien'), t2.couleur('troisieme', 'lien'));
});

cas('handoff seen before the handed-off session: handed-off keeps the same shade', () => {
  const t = teintes({ lien: 3 }, { rel: { de: 'ancienne', repo: 'lien' } });
  const r = t.couleur('rel', 'lien');
  assert.equal(t.couleur('ancienne', 'lien'), r);
});

cas('handoff chain A <- B <- C: C gets the tint of A', () => {
  const t = teintes({ lien: 0 }, { b: { de: 'a', repo: 'lien' }, c: { de: 'b', repo: 'lien' } });
  t.couleur('x', 'lien');
  assert.equal(t.couleur('c', 'lien'), t.couleur('a', 'lien'));
});

cas('handoff whose handed-off session is in another repository: takes the handed-off tint', () => {
  const t = teintes({ a: 0, b: 2 }, { rel: { de: 'vieille', repo: 'a' } });
  assert.equal(t.couleur('rel', 'b'), t.couleur('vieille', 'a'));
});

cas('link cycle: neither infinite loop nor exception', () => {
  const t = teintes({ lien: 0 }, { a: { de: 'b', repo: 'lien' }, b: { de: 'a', repo: 'lien' } });
  assert.equal(typeof t.couleur('a', 'lien'), 'string');
});

cas('without repository, "none" repository, or repository without slot: fallback by order', () => {
  const t = teintes({ lien: 1 });
  assert.equal(t.couleur('p', null), 'repli0');
  assert.equal(t.couleur('q', 'aucun'), 'repli1');
  assert.equal(t.couleur('r', 'inconnu'), 'repli2');
  assert.equal(t.couleur('p', null), 'repli0');
});

cas('fallback does not consume a repository shade, nor vice versa', () => {
  const t = teintes({ lien: 1 });
  t.couleur('p', null);
  assert.equal(t.couleur('a', 'lien'), '#fc8c45');
  assert.equal(t.couleur('q', null), 'repli1');
});

cas('seed without field (legacy server): all in fallback', () => {
  const t = T.createTints(repli);
  t.poser(undefined);
  assert.equal(t.couleur('a', 'lien'), 'repli0');
});

cas('seed resets state (thread switch)', () => {
  const t = teintes({ lien: 1 });
  t.couleur('a', 'lien'); t.couleur('b', 'lien');
  t.poser({ slots: { lien: 1 }, takeovers: {} });
  assert.equal(t.couleur('b', 'lien'), '#fc8c45');
});

cas('slot beyond palette size: modulo, like Network view', () => {
  const t = teintes({ r: 15 });
  assert.equal(t.couleur('a', 'r'), t.couleur('a', 'r'));
  assert.equal(T.slotBase(15), T.SLOT_COLORS[1]);
});

console.log(`${n - echecs}/${n} cas verts`);
process.exit(echecs ? 1 : 0);
