import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/${f}`, import.meta.url));
let A;
try { A = await import(js('viewer/viewer-advice-pure.js')); } catch (e) { console.error(`FAIL: ${e.message}`); process.exit(1); }

let n = 0; let failures = 0;
function cas(name, f) {
  n += 1;
  try { f(); } catch (e) { failures += 1; console.error(`FAIL: ${name}\n  ${e.message}`); }
}

const panel = (id, text, extra = {}) => ({ id, type: 'text', content: text, status: 'to_review', ...extra });
const content = (id, panelId, extra = {}) => ({ id, type: 'attachment', panel: panelId, content: '', ...extra });

cas('an image of a panel: the panel is the one holding it', () => {
  const p = panel(10, '# Quelle palette ?\n\nUne seule sera gardée.');
  const c = content(11, 10);
  assert.equal(A.panelOfBlock([p, c], 11), p);
  assert.equal(A.panelOfBlock([p, c], 10), p);
});

cas('a block not in the list, or an unknown panel: none', () => {
  assert.equal(A.panelOfBlock([panel(1, '# T')], 2), null);
  assert.equal(A.panelOfBlock([content(3, 99)], 3), null);
  assert.equal(A.panelOfBlock(null, 3), null);
});

cas('question and advice: the heading, then what follows it', () => {
  const p = panel(1, '# Quelle palette pour le site ?\n\nUne seule sera gardée.');
  assert.equal(A.panelQuestion(p), 'Quelle palette pour le site ?');
  assert.equal(A.panelAdvice(p), 'Une seule sera gardée.');
});

cas('a panel without a title: no question, no advice (no empty line, no repeated text)', () => {
  const p = panel(1, 'Un texte sans titre.\n\nLa suite.');
  assert.equal(A.panelQuestion(p), '');
  assert.equal(A.panelAdvice(p), '');
  assert.equal(A.panelQuestion(null), '');
  assert.equal(A.panelAdvice(undefined), '');
});

cas('a title alone: a question with no advice', () => {
  const p = panel(1, '## Seulement une question');
  assert.equal(A.panelQuestion(p), 'Seulement une question');
  assert.equal(A.panelAdvice(p), '');
});

cas('remark subject: the caption of the image, else the rank of the panel', () => {
  assert.deepEqual(A.remarkSubject({ rank: 2, block: { caption: '  Glace, claire  ' } }), { kind: 'caption', text: 'Glace, claire' });
  assert.deepEqual(A.remarkSubject({ rank: 2, block: { caption: '   ' } }), { kind: 'rank', n: 2 });
  assert.deepEqual(A.remarkSubject({ rank: 3 }), { kind: 'rank', n: 3 });
  assert.equal(A.remarkSubject({ rank: null, block: null }), null);
  assert.equal(A.remarkSubject(null), null);
});

cas('slide advice: shows untitled parent body on child slide, never repeats on text-only slide', () => {
  const untitled = panel(10, '  Explication sans titre.\n\nSuite.  ');
  const titled = panel(20, '# Question ?\n\nConseil.');
  assert.equal(A.panelSlideAdvice(untitled, 11), 'Explication sans titre.\n\nSuite.');
  assert.equal(A.panelSlideAdvice(untitled, 10), '');
  assert.equal(A.panelSlideAdvice(titled, 21), 'Conseil.');
  assert.equal(A.panelSlideAdvice(titled, 20), 'Conseil.');
  assert.equal(A.panelSlideAdvice(null, 11), '');
});

console.log(`# ${failures ? 'FAIL' : 'ok'} : ${n} cases`);
if (failures) process.exit(1);
