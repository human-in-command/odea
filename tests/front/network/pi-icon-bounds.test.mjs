import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { DRAWN_ICONS, icosaSign } from '../../../web/js/network/network-icons.js';

function measureIcosaBounds(tool) {
  let maxAbsX = 0;
  let maxAbsY = 0;
  const track = (x, y) => {
    maxAbsX = Math.max(maxAbsX, Math.abs(x));
    maxAbsY = Math.max(maxAbsY, Math.abs(y));
  };

  const g = {
    lineWidth: 0,
    beginPath() {},
    closePath() {},
    stroke() {},
    fill() {},
    moveTo(x, y) { track(x, y); },
    lineTo(x, y) { track(x, y); },
    quadraticCurveTo(cx, cy, x, y) { track(cx, cy); track(x, y); },
    bezierCurveTo(c1x, c1y, c2x, c2y, x, y) {
      track(c1x, c1y); track(c2x, c2y); track(x, y);
    },
    arc(x, y, r) {
      track(x - r, y - r);
      track(x + r, y + r);
    },
    rect(x, y, w, h) {
      track(x, y);
      track(x + w, y + h);
    },
    fillRect(x, y, w, h) {
      track(x, y);
      track(x + w, y + h);
    },
  };

  icosaSign(g, tool, 0);
  return { maxAbsX, maxAbsY };
}

describe('network-icons icosa bounds', () => {
  it('keeps every tool icosa within the hexagon template (±30)', () => {
    for (const tool of DRAWN_ICONS) {
      const { maxAbsX, maxAbsY } = measureIcosaBounds(tool);
      assert.ok(
        maxAbsX <= 30 && maxAbsY <= 30,
        `${tool}.icosa exceeds ±30 template: ±${maxAbsX} × ±${maxAbsY}`,
      );
    }
  });

  it('keeps pi.icosa within ±24', () => {
    const { maxAbsX, maxAbsY } = measureIcosaBounds('pi');
    assert.ok(
      maxAbsX <= 24 && maxAbsY <= 24,
      `pi.icosa exceeds ±24: ±${maxAbsX} × ±${maxAbsY}`,
    );
  });
});
