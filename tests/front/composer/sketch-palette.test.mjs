// Theme-independent sketch colors and enriched palette/shapes/stroke options.

import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import {
  TONES, STROKE_WIDTHS, toneColor, strokeWidthPx,
  normalizeScene, touchObject, containedInBox,
  crc32, injectPngChunk, extractPngChunk,
} from '../../../web/js/composer/sketch-pure.js';

function makeFakeDom() {
  class FakeNode {
    constructor() {
      this.children = [];
      this._textContent = '';
      this.parentNode = null;
    }
    get textContent() {
      if (this.nodeType === 3) return this._textContent;
      return this._textContent + this.children.map((c) => c.textContent).join('');
    }
    set textContent(v) {
      this._textContent = String(v ?? '');
      this.children = [];
    }
    appendChild(child) {
      child.parentNode = this;
      this.children.push(child);
      return child;
    }
    append(...nodes) {
      for (const n of nodes) {
        if (n == null || n === false) continue;
        this.appendChild(n instanceof FakeNode ? n : createTextNode(String(n)));
      }
    }
  }
  const createTextNode = (t) => Object.assign(new FakeNode(), { nodeType: 3, textContent: String(t) });
  const noop = () => {};
  const ctx2d = {
    save: noop, restore: noop, scale: noop, clearRect: noop, fillRect: noop,
    strokeRect: noop, beginPath: noop, moveTo: noop, lineTo: noop, stroke: noop,
    fill: noop, arc: noop, ellipse: noop, closePath: noop, setLineDash: noop,
    drawImage: noop, fillText: noop, measureText: () => ({ width: 0 }),
  };
  function makeEl(tag) {
    const el = new FakeNode();
    el.nodeType = 1;
    el.tagName = tag.toUpperCase();
    el.attrs = {};
    el.dataset = {};
    el.style = {};
    el._classes = new Set();
    el.hidden = false;
    el.value = '';
    el.classList = {
      add: (...cs) => cs.forEach((c) => el._classes.add(c)),
      remove: (...cs) => cs.forEach((c) => el._classes.delete(c)),
      toggle: (c, f) => {
        const on = f === undefined ? !el._classes.has(c) : !!f;
        if (on) el._classes.add(c); else el._classes.delete(c);
        return on;
      },
      contains: (c) => el._classes.has(c),
    };
    Object.defineProperty(el, 'className', {
      get: () => [...el._classes].join(' '),
      set: (v) => { el._classes = new Set(String(v || '').split(/\s+/).filter(Boolean)); },
    });
    el.setAttribute = (k, v) => { el.attrs[k] = String(v); };
    el.getAttribute = (k) => (k in el.attrs ? el.attrs[k] : null);
    el.addEventListener = noop;
    el.removeEventListener = noop;
    el.focus = noop;
    el.select = noop;
    if (el.tagName === 'CANVAS') {
      el.getContext = () => ctx2d;
      el.getBoundingClientRect = () => ({ left: 0, top: 0, width: 1080, height: 380 });
    }
    return el;
  }
  return {
    Node: FakeNode,
    document: {
      createElement: makeEl,
      createTextNode,
      querySelector: () => null,
      querySelectorAll: () => [],
      addEventListener: noop,
      removeEventListener: noop,
      activeElement: null,
    },
  };
}

function findAll(root, pred, out = []) {
  if (!root || !root.children) return out;
  for (const c of root.children) {
    if (c.nodeType === 1 && pred(c)) out.push(c);
    findAll(c, pred, out);
  }
  return out;
}

function withFakeDom(fn) {
  const dom = makeFakeDom();
  const prevDoc = globalThis.document;
  const prevNode = globalThis.Node;
  const prevRaf = globalThis.requestAnimationFrame;
  const prevAdd = globalThis.addEventListener;
  globalThis.Node = dom.Node;
  globalThis.document = dom.document;
  globalThis.requestAnimationFrame = () => 0;
  if (!globalThis.addEventListener) globalThis.addEventListener = () => {};
  return Promise.resolve().then(fn).finally(() => {
    if (prevDoc === undefined) delete globalThis.document; else globalThis.document = prevDoc;
    if (prevNode === undefined) delete globalThis.Node; else globalThis.Node = prevNode;
    if (prevRaf === undefined) delete globalThis.requestAnimationFrame; else globalThis.requestAnimationFrame = prevRaf;
    if (prevAdd === undefined) delete globalThis.addEventListener; else globalThis.addEventListener = prevAdd;
  });
}

function minimalPng() {
  const sig = [137, 80, 78, 71, 13, 10, 26, 10];
  const chunk = (type, data) => {
    const t = Buffer.from(type, 'ascii');
    const d = Buffer.from(data);
    const len = Buffer.alloc(4);
    len.writeUInt32BE(d.length, 0);
    const crcBuf = Buffer.alloc(4);
    crcBuf.writeUInt32BE(crc32(Buffer.concat([t, d])), 0);
    return Buffer.concat([len, t, d, crcBuf]);
  };
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(8, 0);
  ihdr.writeUInt32BE(8, 4);
  ihdr[8] = 8;
  ihdr[9] = 6;
  return new Uint8Array(Buffer.concat([
    Buffer.from(sig),
    chunk('IHDR', ihdr),
    chunk('IDAT', [0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00, 0x05, 0x00, 0x01]),
    chunk('IEND', []),
  ]));
}

describe('sketch theme-independent colors and enriched options', () => {
  it('uses fixed hex colors for swatches and strokes, never theme CSS tokens', async () => {
    assert.ok(TONES.length >= 10, 'palette should offer at least 10 preset colors');
    for (const t of TONES) {
      assert.match(t.css, /^#[0-9a-f]{6}$/i, `tone ${t.id} must be a fixed hex color`);
      assert.equal(toneColor(t.id), t.css);
    }
    assert.equal(toneColor('#22CC88'), '#22cc88');
    assert.equal(toneColor('unknown'), TONES[0].css);

    await withFakeDom(async () => {
      const { sketchZone } = await import('../../../web/js/composer/sketch.js');
      const zone = sketchZone({
        pieces: { items: [], remplacerOuAjouter: () => {} },
        focusTexte: () => {},
      });
      const swatches = findAll(zone.enveloppe, (el) => el.dataset && el.dataset.tone);
      assert.equal(swatches.length, TONES.length);
      for (const t of TONES) {
        const btn = swatches.find((el) => el.dataset.tone === t.id);
        assert.ok(btn, `swatch for tone ${t.id} should be rendered`);
        assert.equal(btn.style.backgroundColor, t.css);
      }
    });
  });

  it('supports stroke widths, dashed style, and new shapes (ellipse, line, highlighter)', () => {
    assert.equal(STROKE_WIDTHS.length, 3);
    assert.ok(strokeWidthPx('f') < strokeWidthPx('m'));
    assert.ok(strokeWidthPx('m') < strokeWidthPx('e'));

    const scene = normalizeScene([1080, 380], [
      { t: 'ellipse', ton: 'bleu', x: 100.2, y: 50.6, w: 120.4, h: 80.1, ep: 'e', pointille: true, texte: 'Node' },
      { t: 'ligne', ton: '#33aaff', x1: 10.3, y1: 20.8, x2: 200.1, y2: 20.2, ep: 'f', pointille: true },
      { t: 'surligneur', ton: 'jaune', ep: 'e', pts: [[10, 10], [50, 10], [90, 12]] },
    ]);

    assert.equal(scene.objets[0].t, 'ellipse');
    assert.equal(scene.objets[0].ep, 'e');
    assert.equal(scene.objets[0].pointille, true);
    assert.equal(scene.objets[1].t, 'ligne');
    assert.equal(scene.objets[1].ton, '#33aaff');
    assert.equal(scene.objets[2].t, 'surligneur');

    const roundTrip = extractPngChunk(injectPngChunk(minimalPng(), scene));
    assert.deepEqual(roundTrip, scene);
  });

  it('detects hits and containment for ellipse, line, and highlighter', () => {
    const ellipse = { t: 'ellipse', x: 100, y: 100, w: 200, h: 100, texte: 'Core' };
    assert.equal(touchObject(ellipse, 200, 100, 8), true);   // top perimeter
    assert.equal(touchObject(ellipse, 200, 150, 8), true);   // center label
    assert.equal(touchObject(ellipse, 105, 105, 4), false);  // outside corner of bounding box
    assert.equal(containedInBox(ellipse, 200, 150), true);
    assert.equal(containedInBox(ellipse, 102, 102), false);

    const line = { t: 'ligne', x1: 20, y1: 40, x2: 220, y2: 40 };
    assert.equal(touchObject(line, 120, 44, 8), true);
    assert.equal(touchObject(line, 120, 70, 8), false);

    const hl = { t: 'surligneur', pts: [[10, 100], [100, 100]] };
    assert.equal(touchObject(hl, 50, 112, 8), true);
    assert.equal(touchObject(hl, 50, 140, 8), false);
  });
});
