// the Network scene follows the size of its area (ResizeObserver on the host), not
// only that of the window — view hidden then shown again after a resize, growing
// column, scrollbar. The WebGL scene is not tested here: source guard.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { sceneSource } from './network-scene-source.mjs';

const src = sceneSource();   // the scene start (network-init.js) and the modules cut out of it

let echecs = 0;
function cas(nom, f) {
  try { f(); } catch (e) { echecs += 1; console.log(`# ÉCHEC : ${nom}\n#   ${e.message.split('\n')[0]}`); }
}

cas('a ResizeObserver observes the scene host', () => {
  assert.match(src, /new ResizeObserver\(adjust\)\.observe\(host\)/);
});

cas('size is not written when the area is hidden (0 x 0)', () => {
  assert.match(src, /if \(!w \|\| !hgt\) return;/);
});

cas('reframing follows the new size without taking control from the user', () => {
  const i = src.indexOf('const adjust');
  const bloc = src.slice(i, i + 1800);
  assert.match(bloc, /G\.width\(w\)\.height\(hgt\)/);
  assert.match(bloc, /frameView\(false, 150\)/);   // `false`: no force, userMoved respected
});

if (echecs) process.exit(1);
console.log('ok');
