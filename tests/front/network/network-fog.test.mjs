// the fog of the Network view clears when the camera backs away — zooming out to see
// everything no longer veils the scene.
import assert from 'node:assert/strict';

const R = await import(new URL('../../../web/js/network/network-pure.js', import.meta.url));

let n = 0, echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.log(`# ÉCHEC : ${nom}\n#   ${e.message.split('\n')[0]}`); }
}

// The FogExp2 veil on an object at `d` from the camera.
const voile = (densite, d) => 1 - Math.exp(-((densite * d) ** 2));
const BASE = 0.0011;

cas('within usual distance, fog does not change', () => {
  assert.equal(R.fogDensity(BASE, 200), BASE);
  assert.equal(R.fogDensity(BASE, R.FOG_DISTANCE_REF), BASE);
});

cas('zoomed out, scene center keeps the veil of usual distance', () => {
  const habituel = voile(BASE, R.FOG_DISTANCE_REF);
  for (const recul of [700, 1500, 4000]) {
    const v = voile(R.fogDensity(BASE, recul), recul);
    assert.ok(Math.abs(v - habituel) < 1e-9, `recul ${recul} : voile ${v.toFixed(3)} au lieu de ${habituel.toFixed(3)}`);
  }
  // What the user saw: at fixed density, 93 % veil at 1,500.
  assert.ok(voile(BASE, 1500) > 0.9);
});

cas('depth remains legible: farther means more veiled', () => {
  const d = R.fogDensity(BASE, 1500);
  assert.ok(voile(d, 2000) > voile(d, 1500));
});

cas('without fog, zero density', () => {
  assert.equal(R.fogDensity(0, 1500), 0);
  assert.equal(R.fogDensity(undefined, 1500), 0);
});

console.log(`${n - echecs}/${n} cas verts`);
process.exit(echecs ? 1 : 0);
