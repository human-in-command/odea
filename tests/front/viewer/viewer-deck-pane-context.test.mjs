// Pure unit tests: the viewer of an image of a review deck — what the side panel shows
// (the section of the block, its already written remarks, in order) and the margin
// around the fitted image.
//
// COMMAND (from the repository root):
//   node tests/front/viewer/viewer-deck-pane-context.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const js = (f) => fileURLToPath(new URL(`../../../web/js/${f}`, import.meta.url));
let V;
try { V = await import(js('viewer/viewer-pure.js')); } catch (e) { console.error(`FAIL: ${e.message}`); process.exit(1); }

let n = 0; let failures = 0;
function cas(name, f) {
  n += 1;
  try { f(); } catch (e) { failures += 1; console.error(`FAIL: ${name}\n  ${e.message}`); }
}

const sec = (id, extra = {}) => ({ id, type: 'section', archived: false, heading: `S ${id}`, description: `texte ${id}`, ...extra });
const img = (id, extra = {}) => ({ id, type: 'attachment', archived: false, ...extra });

cas('block section: the last live section before it', () => {
  const blocs = [sec(1), img(2), sec(3), img(4), sec(5, { archived: true }), img(6)];
  assert.deepEqual(V.blockContext(blocs, [], 2).section, { titre: 'S 1', texte: 'texte 1' });
  assert.deepEqual(V.blockContext(blocs, [], 4).section, { titre: 'S 3', texte: 'texte 3' });
  // an archived section does not count: block 6 stays in section 3
  assert.deepEqual(V.blockContext(blocs, [], 6).section, { titre: 'S 3', texte: 'texte 3' });
});

cas('outside a section: no section; an image-bearing section: itself', () => {
  assert.equal(V.blockContext([img(1), sec(2)], [], 1).section, null);
  assert.deepEqual(V.blockContext([img(1), sec(2)], [], 2).section, { titre: 'S 2', texte: 'texte 2' });
  assert.equal(V.blockContext([sec(1, { heading: ' ', description: '' }), img(2)], [], 2).section, null);
});

cas('only the block remarks, from oldest to newest', () => {
  const rs = [
    { id: 3, block: 2, body: 'deux', created_at: '2026-11-12T10:00:00Z' },
    { id: 1, block: 9, body: 'ailleurs', created_at: '2026-11-12T08:00:00Z' },
    { id: 2, block: 2, body: 'un', created_at: '2026-11-12T09:00:00Z' },
    { id: 4, block: 2, body: '  ', created_at: '2026-11-12T11:00:00Z' },
  ];
  assert.deepEqual(V.blockContext([img(2)], rs, 2).remarques.map((r) => r.body), ['un', 'deux']);
  assert.equal(rs[0].id, 3, 'the screen list is not reordered');
});

cas('margin: the fitted image does not touch the edge, arrows have room', () => {
  const t = V.sizeWithMargins(1920, 1080, 1500, 900, V.margins(true));
  assert.ok(t.w <= 1500 - 2 * 76 + 1e-6 && t.h <= 900 - 2 * 20 + 1e-6);
  const m = V.sizeWithMargins(390, 800, 390, 800, V.margins(false));
  assert.ok(m.w <= 390 - 24 + 1e-6);
});

console.log(`# ${failures ? 'FAIL' : 'ok'} : ${n} cases`);
if (failures) process.exit(1);
