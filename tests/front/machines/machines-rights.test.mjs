import assert from 'node:assert/strict';
import { after, test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));

class FakeNode {
  constructor(tag = '') {
    this.tagName = tag.toUpperCase();
    this.nodeType = tag ? 1 : 3;
    this.children = [];
    this.listeners = {};
    this.attrs = {};
    this.dataset = {};
    this.style = { setProperty: () => {} };
    this.className = '';
    this.value = '';
    this.own = '';
  }
  get textContent() { return this.own + this.children.map((child) => child.textContent).join(''); }
  set textContent(value) { this.own = String(value); this.children = []; }
  appendChild(child) { this.children.push(child); return child; }
  append(...nodes) {
    for (const node of nodes) if (node != null) this.appendChild(typeof node === 'string' ? textNode(node) : node);
  }
  replaceChildren(...nodes) { this.own = ''; this.children = []; this.append(...nodes); }
  setAttribute(name, value) { this.attrs[name] = String(value); if (name === 'disabled') this.disabled = true; }
  getAttribute(name) { return name in this.attrs ? this.attrs[name] : null; }
  addEventListener(type, listener) { this.listeners[type] = listener; }
  click() { return this.disabled ? undefined : this.listeners.click({ stopPropagation: () => {} }); }
  get firstChild() { return this.children[0] || null; }
  removeChild(child) { this.children = this.children.filter((one) => one !== child); }
}
const textNode = (text) => Object.assign(new FakeNode(), { own: String(text) });
const all = (node, keep) => [...(keep(node) ? [node] : []), ...node.children.flatMap((child) => all(child, keep))];
const byKey = (node, key) => all(node, (one) => one.dataset.key === key)[0];
const byClass = (node, name) => all(node, (one) => one.className.split(' ').includes(name));

const GLOBALS = ['document', 'window', 'Node', 'localStorage', 'fetch', 'dispatchEvent'];
const saved = new Map(GLOBALS.map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]));
const calls = [];
let refusal = null;
globalThis.document = { createElement: (tag) => new FakeNode(tag), createTextNode: textNode, querySelector: () => null };
globalThis.window = { addEventListener: () => {}, dispatchEvent: () => {}, matchMedia: () => ({ matches: false, addEventListener: () => {} }) };
globalThis.dispatchEvent = () => {};
globalThis.Node = FakeNode;
globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
globalThis.fetch = async (url, options) => {
  calls.push({ url: String(url), body: options && options.body ? JSON.parse(options.body) : null });
  return { ok: !refusal, status: refusal ? 409 : 200, headers: { get: () => 'application/json' }, json: async () => refusal || {} };
};
after(() => {
  for (const [name, descriptor] of saved) {
    if (descriptor) Object.defineProperty(globalThis, name, descriptor);
    else delete globalThis[name];
  }
});

const { createRightsPanels, forgetOrder } = await import(STATIC + 'js/machines/machines-rights.ts');
const { createToolCells } = await import(STATIC + 'js/machines/machines-cells-switches.ts');
const { action, setDefaultReload } = await import(STATIC + 'js/machines/machines-inventory.ts');
setDefaultReload(async () => {});

const settle = () => new Promise((resolve) => setTimeout(resolve, 10));

function panel({ mine = true, alive = true, sessions = [] } = {}) {
  setAppLanguage('en');
  calls.length = 0;
  refusal = null;
  forgetOrder(1);
  const column = { id: 1, name: 'alpha', mine, health: alive ? 'live' : 'away', unread: [], host: {
    id: 1, machine: 'alpha', connector: { alive }, sessions,
    repositories: [{ key: '/src/on', path: '/src/on', name: 'on', checked: true }, { key: '/src/off', path: '/src/off', name: 'off', checked: false }],
  } };
  const root = new FakeNode('div');
  let asking = null;
  let draw = () => {};
  const ctx = {
    getAsking: () => asking, setAsking: (key) => { asking = key; }, redraw: () => draw(), focusOn: () => {},
    setFocusTarget: () => {}, getFocusedKey: () => null, reload: async () => {},
    save: (button, msg, call) => action([button], msg, call, async () => {}),
  };
  const { rightPanel } = createRightsPanels(ctx);
  draw = () => root.replaceChildren(rightPanel(column, 'launch', { machines: [], claimed: new Map() }));
  draw();
  return root;
}

const choice = (key, state) => ({ machine_id: 1, kind: 'repository', key, state });

test('a project not allowed is allowed in one click', async () => {
  const root = panel();
  byKey(root, 'repo|1|/src/off').click();
  await settle();
  assert.deepEqual(calls.map((call) => call.body), [choice('/src/off', 'confirmed')]);
});

test('a project with no open session is withdrawn in one click', async () => {
  const root = panel();
  byKey(root, 'repo|1|/src/on').click();
  await settle();
  assert.deepEqual(calls.map((call) => call.body), [choice('/src/on', 'excluded')]);
});

test('a project with open sessions asks first: cancel sends nothing, confirm withdraws it', async () => {
  const root = panel({ sessions: [{ repo: 'on', state: 'busy' }] });
  byKey(root, 'repo|1|/src/on').click();
  assert.equal(byClass(root, 'mb-sure').length, 1);
  byKey(root, 'ask|no').click();
  assert.equal(byClass(root, 'mb-sure').length, 0);
  assert.equal(calls.length, 0);
  byKey(root, 'repo|1|/src/on').click();
  byKey(root, 'ask|yes').click();
  await settle();
  assert.deepEqual(calls.map((call) => call.body), [choice('/src/on', 'excluded')]);
});

test('a refusal from the server is said on the row and the switch keeps its state', async () => {
  const root = panel();
  refusal = { error: 'refused', why: 'This folder is protected.', what_to_do: 'Ask its owner.' };
  const button = byKey(root, 'repo|1|/src/off');
  button.click();
  await settle();
  assert.match(root.textContent, /This folder is protected\./);
  assert.equal(button.disabled, false);
  assert.equal(button.getAttribute('aria-checked'), 'false');
});

test('the switch of a tool is clickable and says its new state', async () => {
  panel();
  const column = { id: 1, name: 'alpha', mine: true, host: { connector: {}, sessions: [] } };
  const { toolSwitch } = createToolCells({ getAsking: () => null, setFocusTarget: () => {}, save: (pressed, msg, call) => action([pressed], msg, call, async () => {}) });
  const button = toolSwitch(column, { tool: 'claude-code', cells: new Map([[1, { state: 'off' }]]) }, new FakeNode('div'));
  button.click();
  await settle();
  assert.deepEqual(calls.map((call) => call.body), [{ machine_id: 1, kind: 'tool', key: 'claude-code', state: 'confirmed' }]);
});

test('the rights of a machine that is off can still be changed', () => {
  assert.ok(byKey(panel({ alive: false }), 'repo|1|/src/off'));
});

test('the machine of someone else is read only', () => {
  const root = panel({ mine: false });
  assert.equal(all(root, (one) => one.getAttribute('role') === 'switch').length, 0);
  assert.equal(byClass(root, 'ml-cell-txt').length, 2);
});
