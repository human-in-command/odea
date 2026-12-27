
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

cas('palette: twenty slots, one dark column and one light column, display order a permutation', () => {
  assert.equal(T.SLOT_COLORS.length, 20);
  assert.equal(T.SLOT_COLORS_LIGHT.length, 20);
  assert.deepEqual(T.SLOT_COLORS.slice(0, 6), ['#78a6fd', '#b88dfe', '#ff6ea7', '#189d0a', '#09bae1', '#aed5ff']);
  assert.deepEqual([...T.SLOT_DISPLAY_ORDER].sort((a, b) => a - b), T.SLOT_COLORS.map((_, i) => i));
});

cas('first session of a repository gets its slot tint (contrast already met)', () => {
  const t = teintes({ lien: 1 });
  assert.equal(t.color('aaa', 'lien'), '#b88dfe');
});

cas('same repository, same session: same tint on every call', () => {
  const t = teintes({ lien: 1 });
  assert.equal(t.color('aaa', 'lien'), t.color('aaa', 'lien'));
});

cas('two repositories: their two slots', () => {
  const t = teintes({ lien: 1, forge: 4 });
  assert.equal(t.color('a', 'lien'), '#b88dfe');
  assert.equal(t.color('b', 'forge'), '#09bae1');
});

cas('multiple sessions of one repository: all distinct shades, same hue family', () => {
  const t = teintes({ lien: 4 });
  const cols = ['a', 'b', 'c', 'd', 'e'].map((c) => t.color(c, 'lien'));
  assert.equal(new Set(cols).size, 5);
  assert.equal(cols[0], '#09bae1');
  const teinte0 = T.tintOk(cols[0]);
  for (const c of cols) assert.ok(Math.abs(T.tintOk(c) - teinte0) < 6, `${c} sort de la famille`);
});

cas('shades of two neighboring sessions are separable (OKLab dE >= 0.04)', () => {
  const t = teintes({ lien: 2 });
  const cols = ['a', 'b', 'c', 'd'].map((c) => t.color(c, 'lien'));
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
      const c = t.color(`s${k}`, 'r');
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
  const t = teintes({ lien: 3 }, { rel: { from: 'ancienne', repo: 'lien' } });
  const a = t.color('ancienne', 'lien');
  const autre = t.color('voisine', 'lien');
  const r = t.color('rel', 'lien');
  assert.equal(r, a);
  assert.notEqual(autre, a);
  // the next one does not skip a shade: the handoff did not take one
  const t2 = teintes({ lien: 3 }, {});
  t2.color('ancienne', 'lien'); t2.color('voisine', 'lien');
  assert.equal(t.color('troisieme', 'lien'), t2.color('troisieme', 'lien'));
});

cas('handoff seen before the handed-off session: handed-off keeps the same shade', () => {
  const t = teintes({ lien: 3 }, { rel: { from: 'ancienne', repo: 'lien' } });
  const r = t.color('rel', 'lien');
  assert.equal(t.color('ancienne', 'lien'), r);
});

cas('handoff chain A <- B <- C: C gets the tint of A', () => {
  const t = teintes({ lien: 0 }, { b: { from: 'a', repo: 'lien' }, c: { from: 'b', repo: 'lien' } });
  t.color('x', 'lien');
  assert.equal(t.color('c', 'lien'), t.color('a', 'lien'));
});

cas('handoff whose handed-off session is in another repository: takes the handed-off tint', () => {
  const t = teintes({ a: 0, b: 2 }, { rel: { from: 'vieille', repo: 'a' } });
  assert.equal(t.color('rel', 'b'), t.color('vieille', 'a'));
});

cas('handoff chain of three: one shade, whatever the order on the page', () => {
  const links = { b: { from: 'a', repo: 'lien' }, c: { from: 'b', repo: 'lien' } };
  for (const order of [['a', 'b', 'c'], ['c', 'b', 'a'], ['b', 'c', 'a']]) {
    const t = teintes({ lien: 0 }, links);
    assert.equal(new Set(order.map((code) => t.color(code, 'lien'))).size, 1, order.join());
  }
});

cas('chain whose first sessions are not on the page: successors still share its shade', () => {
  const links = {};
  for (let i = 1; i <= 40; i += 1) links[`s${i}`] = { from: `s${i - 1}`, repo: 'lien' };
  const t = teintes({ lien: 0 }, links);
  assert.equal(t.color('s40', 'lien'), t.color('s20', 'lien'));
  assert.equal(t.color('s40', 'lien'), teintes({ lien: 0 }).color('s0', 'lien'));
});

cas('two sessions of one repository with no handoff keep distinct shades', () => {
  const t = teintes({ lien: 0 }, { b: { from: 'a', repo: 'lien' } });
  assert.notEqual(t.color('b', 'lien'), t.color('z', 'lien'));
});

cas('link cycle: one shade for the sessions of the cycle', () => {
  const t = teintes({ lien: 0 }, { a: { from: 'b', repo: 'lien' }, b: { from: 'a', repo: 'lien' } });
  assert.equal(t.color('a', 'lien'), t.color('b', 'lien'));
});

cas('without repository, "none" repository, or repository without slot: fallback by order', () => {
  const t = teintes({ lien: 1 });
  assert.equal(t.color('p', null), 'repli0');
  assert.equal(t.color('q', 'aucun'), 'repli1');
  assert.equal(t.color('r', 'inconnu'), 'repli2');
  assert.equal(t.color('p', null), 'repli0');
});

cas('fallback does not consume a repository shade, nor vice versa', () => {
  const t = teintes({ lien: 1 });
  t.color('p', null);
  assert.equal(t.color('a', 'lien'), '#b88dfe');
  assert.equal(t.color('q', null), 'repli1');
});

cas('seed without field (legacy server): all in fallback', () => {
  const t = T.createTints(repli);
  t.poser(undefined);
  assert.equal(t.color('a', 'lien'), 'repli0');
});

cas('seed resets state (thread switch)', () => {
  const t = teintes({ lien: 1 });
  t.color('a', 'lien'); t.color('b', 'lien');
  t.poser({ slots: { lien: 1 }, takeovers: {} });
  assert.equal(t.color('b', 'lien'), '#b88dfe');
});

cas('slot beyond palette size: modulo, like Network view', () => {
  const t = teintes({ r: 15 });
  assert.equal(t.color('a', 'r'), t.color('a', 'r'));
  assert.equal(T.slotBase(20), T.SLOT_COLORS[0]);
  assert.equal(T.slotBase(15), T.SLOT_COLORS[15]);
});

console.log(`${n - echecs}/${n} cas verts`);
process.exit(echecs ? 1 : 0);
