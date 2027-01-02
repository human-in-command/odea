import test from 'node:test';
import assert from 'node:assert/strict';

import {
  SCALE_MAX_PASSES,
  SCALE_MIN,
  adjustScaleBatch,
  nextScaleZoom,
  scaleMinFor,
  widthUnchanged,
} from '../../../web/js/messages/messages-scale-pure.ts';
import { adjustScale, scaleWideBlocks } from '../../../web/js/messages/messages-scale.ts';

function legacyZoom(naturalWidth, clientWidth, min) {
  let z = 1;
  for (let i = 0; i < SCALE_MAX_PASSES; i++) {
    const sw = Math.ceil(naturalWidth * z);
    if (sw <= clientWidth + 1 || z <= min) break;
    z = Math.max(min, z * (clientWidth / sw) - 0.005);
  }
  return z === 1 ? '' : String(z);
}

function makeFakeBlock({ kind, naturalWidth, clientWidth, initialZoom = '', log }) {
  let zoom = initialZoom;
  const key = {};
  const currentZoom = () => {
    if (!zoom) return 1;
    const n = Number(zoom);
    return Number.isFinite(n) && n > 0 ? n : 1;
  };
  const item = {
    key,
    kind,
    get currentZoom() { return currentZoom(); },
    readClientWidth() {
      log?.push({ op: 'R', kind: 'cw', key });
      return clientWidth;
    },
    readScrollWidth() {
      log?.push({ op: 'R', kind: 'sw', key });
      return Math.ceil(naturalWidth * currentZoom());
    },
    writeZoom(next) {
      log?.push({ op: 'W', next, key });
      zoom = next;
    },
  };
  return {
    key,
    item,
    get zoom() { return zoom; },
    setClientWidth(w) { clientWidth = w; },
  };
}

function countReadWriteTransitions(log) {
  let transitions = 0;
  for (let i = 1; i < log.length; i++) {
    if (log[i - 1].op === 'W' && log[i].op === 'R') transitions += 1;
  }
  return transitions;
}

test('nextScaleZoom and adjustScaleBatch match legacy zoom values and bounds (0.55 / 0.45)', () => {
  assert.equal(scaleMinFor('table'), 0.55);
  assert.equal(scaleMinFor('figure'), 0.45);
  assert.equal(SCALE_MIN.table, 0.55);
  assert.equal(SCALE_MIN.figure, 0.45);
  assert.equal(nextScaleZoom(1, 600, 601, 0.55), null);
  assert.equal(widthUnchanged(600, 600), true);
  assert.equal(widthUnchanged(600, 640), false);
  assert.equal(widthUnchanged(undefined, 600), false);

  const cases = [
    { kind: 'table', naturalWidth: 500, clientWidth: 600 },
    { kind: 'table', naturalWidth: 800, clientWidth: 600 },
    { kind: 'table', naturalWidth: 2000, clientWidth: 600 },
    { kind: 'figure', naturalWidth: 900, clientWidth: 600 },
    { kind: 'figure', naturalWidth: 2400, clientWidth: 600 },
  ];
  for (const c of cases) {
    const block = makeFakeBlock(c);
    adjustScaleBatch([block.item]);
    assert.equal(block.zoom, legacyZoom(c.naturalWidth, c.clientWidth, scaleMinFor(c.kind)));
  }
});

test('adjustScaleBatch groups all reads before all writes across 30 blocks and skips height-only resizes', () => {
  const log = [];
  const lastWidths = new WeakMap();
  const blocks = [];
  for (let i = 0; i < 30; i++) {
    const kind = i % 3 === 0 ? 'figure' : 'table';
    const naturalWidth = i % 2 === 0 ? 520 : 840 + (i % 5) * 140;
    blocks.push(makeFakeBlock({ kind, naturalWidth, clientWidth: 600, log }));
  }

  adjustScaleBatch(blocks.map((b) => b.item), lastWidths, false);

  for (const b of blocks) {
    const naturalWidth = blocks.indexOf(b) % 2 === 0 ? 520 : 840 + (blocks.indexOf(b) % 5) * 140;
    const expected = legacyZoom(naturalWidth, 600, scaleMinFor(b.item.kind));
    assert.equal(b.zoom, expected);
  }
  assert.ok(countReadWriteTransitions(log) <= 1, `expected batched passes, got ${countReadWriteTransitions(log)} W->R transitions`);
  const writtenKeys = new Set(log.filter((e) => e.op === 'W').map((e) => e.key));
  assert.equal(writtenKeys.size, 15);

  log.length = 0;
  adjustScaleBatch(blocks.map((b) => b.item), lastWidths, false);
  assert.equal(log.filter((e) => e.kind === 'sw').length, 0);
  assert.equal(log.filter((e) => e.op === 'W').length, 0);

  log.length = 0;
  for (const b of blocks) b.setClientWidth(1600);
  adjustScaleBatch(blocks.map((b) => b.item), lastWidths, false);
  for (const b of blocks) assert.equal(b.zoom, '');
  assert.ok(countReadWriteTransitions(log) <= 1);
});

test('scaleWideBlocks handles DOM adapter filtering, phone reset, disconnect, and explicit adjustScale', () => {
  function makeDomBlock({ cls, naturalWidth, clientWidth, connected = true, insideExcluded = false }) {
    const target = { style: { zoom: '' } };
    const el = {
      isConnected: connected,
      clientWidth,
      get scrollWidth() {
        const z = target.style.zoom ? Number(target.style.zoom) : 1;
        return Math.ceil(naturalWidth * z);
      },
      classList: { contains: (name) => name === cls },
      querySelector: (sel) => ((cls === 'table-wrap' && sel === 'table') || (cls === 'mermaid-block' && sel === 'svg') ? target : null),
      firstElementChild: cls === 'math-block' ? target : null,
      closest: () => (insideExcluded ? {} : null),
    };
    return { el, target };
  }

  const disconnected = [];
  const tbl = makeDomBlock({ cls: 'table-wrap', naturalWidth: 900, clientWidth: 600 });
  const excluded = makeDomBlock({ cls: 'table-wrap', naturalWidth: 900, clientWidth: 600, insideExcluded: true });
  const gone = makeDomBlock({ cls: 'mermaid-block', naturalWidth: 900, clientWidth: 600, connected: false });

  scaleWideBlocks([tbl.el, tbl.el, excluded.el, gone.el], false, (el) => disconnected.push(el));
  assert.deepEqual(disconnected, [gone.el]);
  assert.equal(excluded.target.style.zoom, '');
  assert.equal(tbl.target.style.zoom, legacyZoom(900, 600, 0.55));

  scaleWideBlocks([tbl.el], true);
  assert.equal(tbl.target.style.zoom, '');
  scaleWideBlocks([tbl.el], false);
  assert.equal(tbl.target.style.zoom, legacyZoom(900, 600, 0.55));

  tbl.target.style.zoom = '0.9';
  adjustScale(tbl.el);
  assert.equal(tbl.target.style.zoom, legacyZoom(900, 600, 0.55));
});
