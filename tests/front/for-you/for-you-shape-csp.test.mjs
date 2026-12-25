import test from 'node:test';
import assert from 'node:assert/strict';

import { drawShape, haloLayers, morphShape } from '../../../web/js/for-you/for-you-shape.js';
import { shapeLayout, stackedLayout } from '../../../web/js/for-you/for-you-shape-pure.js';

class FakeStyle {
  constructor() { this.props = new Map(); }
  setProperty(name, value) { this.props.set(name, String(value)); }
  getPropertyValue(name) { return this.props.get(name) ?? ''; }
  get cssText() { return [...this.props].map(([k, v]) => `${k}: ${v};`).join(' '); }
  set cssText(text) {
    this.props = new Map();
    for (const decl of String(text).split(';')) {
      const i = decl.indexOf(':');
      if (i > 0) this.setProperty(decl.slice(0, i).trim(), decl.slice(i + 1).trim());
    }
  }
}

class FakeElement {
  constructor(tagName) {
    this.tagName = tagName;
    this.attributes = new Map();
    this.style = new FakeStyle();
    this.childNodes = [];
    this.parentElement = null;
    this.id = '';
    this.dataset = {};
  }
  get children() { return this.childNodes; }
  setAttribute(name, value) {
    if (name === 'style') throw new Error('CSP: inline style attribute blocked');
    this.attributes.set(name, String(value));
  }
  getAttribute(name) { return this.attributes.has(name) ? this.attributes.get(name) : null; }
  append(...nodes) { for (const n of nodes) this.appendChild(n); }
  appendChild(node) { node.parentElement = this; this.childNodes.push(node); return node; }
  replaceChildren(...nodes) { this.childNodes = []; this.append(...nodes); }
  cloneNode(deep) {
    const copy = new FakeElement(this.tagName);
    copy.attributes = new Map(this.attributes);
    copy.style.props = new Map(this.style.props);
    copy.id = this.id;
    if (deep) for (const child of this.childNodes) copy.appendChild(child.cloneNode(true));
    return copy;
  }
  matches(selector) {
    if (selector.startsWith('#')) return this.id === selector.slice(1);
    if (selector.startsWith('.')) return (this.getAttribute('class') ?? '').split(/\s+/).includes(selector.slice(1));
    return this.tagName === selector;
  }
  querySelector(selector) {
    for (const child of this.childNodes) {
      if (child.matches(selector)) return child;
      const deeper = child.querySelector(selector);
      if (deeper) return deeper;
    }
    return null;
  }
  findAll(tagName, out = []) {
    for (const child of this.childNodes) {
      if (child.tagName === tagName) out.push(child);
      child.findAll(tagName, out);
    }
    return out;
  }
}

function withFakeDocument(run) {
  const previous = globalThis.document;
  globalThis.document = { createElementNS: (_ns, name) => new FakeElement(name) };
  try { return run(); } finally { globalThis.document = previous; }
}

const layout = shapeLayout(1440, 900);

test('drawShape: every gradient stop carries its colour in the CSSOM, none in a style attribute', () => {
  const svg = withFakeDocument(() => {
    const layer = new FakeElement('div');
    drawShape(layer, layout, 240, '#3366cc');
    return layer.childNodes[0];
  });
  const stops = svg.findAll('stop');
  assert.ok(stops.length > 0, 'the shape draws gradient stops');
  for (const stop of stops) {
    assert.equal(stop.getAttribute('style'), null);
    assert.match(stop.style.getPropertyValue('stop-color'), /\S/, 'stop-color set through the CSSOM');
    assert.match(stop.style.getPropertyValue('stop-opacity'), /^[\d.]+$/, 'stop-opacity set through the CSSOM');
  }
});

test('haloLayers: one tint per colour through the CSSOM, transparent stops take the project colour', () => {
  withFakeDocument(() => {
    const layer = new FakeElement('div');
    const defs = new FakeElement('defs');
    const gradient = new FakeElement('radialGradient');
    gradient.id = 'pt-os-halo';
    const transparentStop = new FakeElement('stop');
    transparentStop.style.setProperty('stop-color', 'transparent');
    transparentStop.style.setProperty('stop-opacity', '0.6');
    gradient.appendChild(transparentStop);
    defs.appendChild(gradient);
    const rect = new FakeElement('rect');
    rect.setAttribute('class', 'pt-os-halo');
    const host = new FakeElement('g');
    host.append(defs, rect);
    layer.appendChild(host);

    const layers = haloLayers(layer, ['#3366cc']);
    const group = layers.get('#3366cc');
    assert.ok(group, 'a halo group per colour');
    const own = group.childNodes[0];
    assert.equal(own.getAttribute('style'), null);
    assert.equal(own.style.getPropertyValue('--tint-dark'), '#3366cc');
    assert.notEqual(own.style.getPropertyValue('--tint-light'), '');
    const [copied] = own.childNodes;
    assert.equal(copied.style.getPropertyValue('stop-color'), 'var(--project)');
    assert.equal(copied.style.getPropertyValue('stop-opacity'), '0.6');
  });
});

test('stacked, the shadow sits under the bottom of the card, at rest and while it grows', () => {
  const narrow = stackedLayout(390, 700);
  withFakeDocument(() => {
    const layer = new FakeElement('div');
    drawShape(layer, narrow, 400, '#3366cc');
    const cast = layer.childNodes[0].findAll('rect').find((r) => r.getAttribute('class') === 'pt-os-cast');
    const bottom = () => Number(cast.getAttribute('y')) + Number(cast.getAttribute('height'));
    assert.equal(bottom(), narrow.bottom);
    morphShape(layer, narrow, 300);
    assert.equal(cast.getAttribute('height'), '150');
    assert.equal(bottom(), narrow.bottom);
  });
});
