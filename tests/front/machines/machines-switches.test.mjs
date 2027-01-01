import assert from 'node:assert/strict';
import { after, test } from 'node:test';
import { fileURLToPath } from 'node:url';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));

class FakeNode {
  constructor(tag = '') {
    this.tagName = tag.toUpperCase();
    this.children = [];
    this.listeners = {};
    this.attrs = {};
    this.dataset = {};
    this.style = { setProperty: () => {} };
    this.className = '';
  }
  set textContent(value) { this.own = String(value); this.children = []; }
  appendChild(child) { this.children.push(child); return child; }
  append(...nodes) { this.children.push(...nodes); }
  replaceChildren(...nodes) { this.children = nodes; }
  setAttribute(name, value) { this.attrs[name] = String(value); }
  set disabled(value) { if (value) this.attrs.disabled = ''; else delete this.attrs.disabled; }
  get disabled() { return 'disabled' in this.attrs; }
  addEventListener(type, listener) { this.listeners[type] = listener; }
  click() { if (!this.disabled) this.listeners.click?.({ stopPropagation: () => {} }); }
}

const GLOBALS = ['document', 'window', 'Node', 'localStorage', 'fetch', 'dispatchEvent'];
const saved = new Map(GLOBALS.map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]));
const calls = [];
function install() {
  globalThis.document = { createElement: (tag) => new FakeNode(tag), createTextNode: (text) => Object.assign(new FakeNode(), { own: String(text) }), querySelector: () => null };
  globalThis.window = { addEventListener: () => {}, dispatchEvent: () => {}, matchMedia: () => ({ matches: false, addEventListener: () => {} }) };
  globalThis.dispatchEvent = () => {};
  globalThis.Node = FakeNode;
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.fetch = async (url, options) => {
    calls.push(JSON.parse(options.body));
    return { ok: true, status: 200, headers: { get: () => 'application/json' }, json: async () => ({}) };
  };
}
install();
after(() => {
  for (const [name, descriptor] of saved) {
    if (descriptor) Object.defineProperty(globalThis, name, descriptor);
    else delete globalThis[name];
  }
});

const { createToolCells, createRightCells } = await import(STATIC + 'js/machines/machines-cells-switches.ts');
const { setDefaultReload } = await import(STATIC + 'js/machines/machines-inventory.ts');
setDefaultReload(async () => {});

const ctx = { getAsking: () => null, setAsking: () => {}, redraw: () => {}, focusOn: () => {}, setFocusTarget: () => {}, save: (button, msg, call) => call() };
const column = { id: 1, name: 'alpha', mine: true, host: { connector: {}, sessions: [], inventory: { roots: [] } } };

async function pressed(button) {
  install();
  calls.length = 0;
  button.click();
  await new Promise((resolve) => setTimeout(resolve, 10));
  return calls;
}

test('the switch of a project is clickable and sends the new state', async () => {
  const { projectToggle } = createRightCells(ctx);
  install();
  for (const [checked, state] of [[false, 'confirmed'], [true, 'excluded']]) {
    const button = projectToggle(column, { key: '/src/a', name: 'a', path: '/src/a', checked }, new FakeNode('div'));
    assert.deepEqual(await pressed(button), [{ machine_id: 1, kind: 'repository', key: '/src/a', state }]);
  }
});

test('the switch of a tool is clickable and sends the new state', async () => {
  const { toolSwitch } = createToolCells(ctx);
  install();
  for (const [before, state] of [['off', 'confirmed'], ['on', 'excluded']]) {
    const button = toolSwitch(column, { tool: 'claude-code', cells: new Map([[1, { state: before }]]) }, new FakeNode('div'));
    assert.deepEqual(await pressed(button), [{ machine_id: 1, kind: 'tool', key: 'claude-code', state }]);
  }
});
