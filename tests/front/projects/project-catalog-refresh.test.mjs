import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  COLOR_KEY_ATTR,
  loadProjectCatalog,
  refreshProjectMentions,
  repaintProjectColors,
  setProjectCatalog,
  setProjectPalette,
} from '../../../web/js/projects/project-catalog.js';

class FakeNode {
  constructor(nodeName) {
    this.nodeName = nodeName;
    this.nodeType = 1;
    this.childNodes = [];
    this.parentNode = null;
    this.attributes = new Map();
    this.classes = new Set();
    this.textContent = '';
  }
  get className() { return [...this.classes].join(' '); }
  set className(value) { this.classes = new Set(String(value).split(/\s+/).filter(Boolean)); }
  get classList() { return { contains: (name) => this.classes.has(name) }; }
  get data() { return this.textContent; }
  appendChild(node) { node.parentNode = this; this.childNodes.push(node); return node; }
  insertBefore(node, ref) {
    node.parentNode = this;
    this.childNodes.splice(this.childNodes.indexOf(ref), 0, node);
    return node;
  }
  removeChild(node) {
    this.childNodes = this.childNodes.filter((c) => c !== node);
    node.parentNode = null;
    return node;
  }
  setAttribute(name, value) { this.attributes.set(name, String(value)); }
  getAttribute(name) { return this.attributes.has(name) ? this.attributes.get(name) : null; }
  get style() {
    const props = this.props || (this.props = new Map());
    return { setProperty: (name, value) => props.set(name, String(value)) };
  }
  getProperty(name) { return (this.props || new Map()).get(name); }
  querySelectorAll() { return []; }
}

function text(value) {
  const node = new FakeNode('#text');
  node.nodeType = 3;
  node.textContent = value;
  return node;
}

function bodyWith(...children) {
  const body = new FakeNode('DIV');
  body.classes.add('msg-body');
  for (const child of children) body.appendChild(child);
  return body;
}

function root(...hosts) {
  return { querySelectorAll: () => hosts };
}

let swatches = [];

function swatch(key) {
  const el = new FakeNode('SPAN');
  el.setAttribute(COLOR_KEY_ATTR, key);
  return el;
}

function installDom() {
  globalThis.document = {
    hidden: false,
    createTextNode: (value) => text(value),
    createElement: (name) => new FakeNode(name.toUpperCase()),
    querySelectorAll: (selector) => (selector.includes(COLOR_KEY_ATTR) ? swatches : []),
    addEventListener() {},
  };
}

function describeChildren(host) {
  return host.childNodes.map((n) => (n.nodeType === 3
    ? ['text', n.textContent]
    : ['mention', n.textContent, n.getAttribute('data-proj-color-key')]));
}

test('a message rendered before the catalog is underlined once the catalog arrives', () => {
  installDom();
  setProjectCatalog([]);
  const body = bodyWith(text('Voir odea maintenant'));
  refreshProjectMentions(root(body));
  assert.deepEqual(describeChildren(body), [['text', 'Voir odea maintenant']]);

  setProjectCatalog([{ color_key: 'odea', display_name: 'Odea', color_slot: 1, color_hex: null }]);
  refreshProjectMentions(root(body));
  assert.deepEqual(describeChildren(body), [
    ['text', 'Voir '],
    ['mention', 'odea', 'odea'],
    ['text', ' maintenant'],
  ]);
});

test('text inside a link or code is not underlined', () => {
  installDom();
  setProjectCatalog([{ color_key: 'odea', display_name: 'Odea', color_slot: 1, color_hex: null }]);
  const link = new FakeNode('A');
  link.appendChild(text('odea'));
  const code = new FakeNode('CODE');
  code.appendChild(text('odea'));
  const body = bodyWith(link, code);
  refreshProjectMentions(root(body));
  assert.equal(body.childNodes[0].childNodes[0].nodeType, 3);
  assert.equal(body.childNodes[1].childNodes[0].nodeType, 3);
  assert.equal(body.childNodes.length, 2);
});

test('a second refresh does not wrap a mention twice', () => {
  installDom();
  setProjectCatalog([{ color_key: 'odea', display_name: 'Odea', color_slot: 1, color_hex: null }]);
  const body = bodyWith(text('odea'));
  refreshProjectMentions(root(body));
  refreshProjectMentions(root(body));
  assert.deepEqual(describeChildren(body), [['mention', 'odea', 'odea']]);
});

test('repainting leaves an archived project swatch with its own colour', () => {
  installDom();
  setProjectPalette({ colorOf: (slot) => `c${slot}`, slotCount: 0, slotColor: () => '' });
  setProjectCatalog([{ color_key: 'odea', display_name: 'Odea', color_slot: 2, color_hex: null }]);
  const known = swatch('odea');
  const archived = swatch('old-tool');
  archived.style.setProperty('--proj-color', 'c9');
  swatches = [known, archived];
  repaintProjectColors();
  assert.equal(known.getProperty('--proj-color'), 'c2');
  assert.equal(archived.getProperty('--proj-color'), 'c9');
  swatches = [];
});

test('a failed catalog reload keeps the previous names underlined', async () => {
  installDom();
  const realFetch = globalThis.fetch;
  globalThis.fetch = async () => { throw new TypeError('offline'); };
  try {
    setProjectCatalog([{ color_key: 'odea', display_name: 'Odea', color_slot: 1, color_hex: null }]);
    await loadProjectCatalog();
    const body = bodyWith(text('odea'));
    refreshProjectMentions(root(body));
    assert.deepEqual(describeChildren(body), [['mention', 'odea', 'odea']]);
  } finally {
    globalThis.fetch = realFetch;
  }
});
