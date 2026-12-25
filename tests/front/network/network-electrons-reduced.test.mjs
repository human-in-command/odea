import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mountElectrons } from './network-electrons-wiring-helpers.mjs';
import { ELECTRONS } from '../../../web/js/network/network-electrons-pure.js';

const S = await mountElectrons({ reducedMotion: true });

test('the glow does not breathe in reduced motion', () => {
  S.reset();
  S.seat('a'); S.seat('b');
  S.read([S.message(101, 'a')]);
  const glow = (lights) => lights[0].geometry.attributes.position.array.join();
  const first = glow(S.frame(ELECTRONS.tripMs));
  for (let i = 0; i < 3; i++) assert.equal(glow(S.frame(ELECTRONS.battementMs / 4)), first);
});
