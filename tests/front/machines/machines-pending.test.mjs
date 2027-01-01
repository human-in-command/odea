
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL('../../../web/js/machines/machines-pending-pure.ts', import.meta.url)));
const V = await import(fileURLToPath(new URL('../../../web/js/machines/machines-view-pure.ts', import.meta.url)));

function makeFakeDom() {
  class FakeNode {
    constructor() {
      this.children = [];
      this.parentNode = null;
      this._text = '';
    }
    get textContent() {
      return this.nodeType === 3 ? this._text : this._text + this.children.map((c) => c.textContent).join('');
    }
    set textContent(v) {
      this._text = String(v);
      this.children = [];
    }
    appendChild(c) {
      c.parentNode = this;
      this.children.push(c);
      return c;
    }
    replaceChildren(...nodes) {
      this.children = [];
      for (const n of nodes) if (n) this.appendChild(typeof n === 'string' ? makeText(n) : n);
    }
  }
  const makeText = (t) => Object.assign(new FakeNode(), { nodeType: 3, _text: String(t) });
  const makeEl = (tag) => {
    const el = new FakeNode();
    el.nodeType = 1;
    el.tagName = tag.toUpperCase();
    el.attrs = {};
    el.className = '';
    el.dataset = new Proxy({}, {
      set(t, k, v) {
        t[k] = String(v);
        el.attrs[`data-${String(k).replace(/[A-Z]/g, (m) => `-${m.toLowerCase()}`)}`] = String(v);
        return true;
      },
    });
    el.setAttribute = (k, v) => { el.attrs[k] = String(v); };
    el.getAttribute = (k) => (k in el.attrs ? el.attrs[k] : null);
    el.hasAttribute = (k) => k in el.attrs;
    el.addEventListener = () => {};
    el.classList = {
      add: (...c) => { el.className = [el.className, ...c].filter(Boolean).join(' '); },
      contains: (c) => el.className.split(/\s+/).includes(c),
    };
    return el;
  };
  return {
    FakeNode,
    document: {
      createElement: (t) => makeEl(t),
      createTextNode: makeText,
      querySelector: () => null,
      querySelectorAll: () => [],
      body: makeEl('body'),
    },
    window: { addEventListener: () => {}, dispatchEvent: () => {} },
    localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
  };
}

async function withFakeDom(fn) {
  const dom = makeFakeDom();
  const GLOBAL_KEYS = ['document', 'window', 'Node', 'localStorage'];
  const saved = new Map(GLOBAL_KEYS.map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]));
  globalThis.document = dom.document;
  globalThis.window = dom.window;
  globalThis.Node = dom.FakeNode;
  globalThis.localStorage = dom.localStorage;
  try {
    return await fn();
  } finally {
    for (const [k, d] of saved) {
      if (d) Object.defineProperty(globalThis, k, d);
      else delete globalThis[k];
    }
  }
}

const makeItem = (kind, machineId, machine, key, extra = {}) => ({
  id: `${kind}|${machine}|${key}`,
  kind,
  machineId,
  machine,
  key,
  label: extra.label || key,
  detail: null,
  body: kind === 'enrollment' ? null : { kind, key },
  enabled: extra.enabled !== undefined ? extra.enabled : true,
  reason: extra.enabled === false ? 'machines.no_service_tip' : null,
  ...extra,
});

const makeEnrollment = (code, machine) => ({
  id: `enrollment||${code}`,
  kind: 'enrollment',
  machine,
  key: code,
  label: machine || code,
  detail: code,
  at: '2026-12-15T12:00:00Z',
  body: null,
  enabled: true,
  reason: null,
});

test('isSafeBulkItem and bulkApprovePayload strictly exclude enrollments and disabled items', () => {
  const enr = makeEnrollment('ABC-123', 'new-box');
  const enrWithFakeBody = { ...enr, machineId: 9, body: { kind: 'enrollment', key: 'ABC-123' } };
  const repo = makeItem('repository', 1, 'alpha', '/src/app');
  const tool = makeItem('tool', 1, 'alpha', 'codex');
  const root = makeItem('root', 1, 'alpha', '/work');
  const disabled = makeItem('repository', 2, 'beta', '/src/off', { enabled: false });
  const account = makeItem('tool_account', 1, 'alpha', '7', { body: { kind: 'tool_account', tool_account_id: 7 } });

  assert.equal(P.isSafeBulkItem(enr), false);
  assert.equal(P.isSafeBulkItem(enrWithFakeBody), false, 'enrollments are never bulk-approvable even with a body');
  assert.equal(P.isSafeBulkItem(disabled), false);
  assert.equal(P.isSafeBulkItem(account), false);
  assert.equal(P.isSafeBulkItem(repo), true);
  assert.equal(P.isSafeBulkItem(tool), true);
  assert.equal(P.isSafeBulkItem(root), true);

  assert.equal(P.bulkApprovePayload(enr), null);
  assert.equal(P.bulkApprovePayload(disabled), null);
  assert.deepEqual(P.bulkApprovePayload(repo), { machine_id: 1, state: 'confirmed', kind: 'repository', key: '/src/app' });
  assert.deepEqual(P.bulkApprovePayload(tool), { machine_id: 1, state: 'confirmed', kind: 'tool', key: 'codex' });
});

test('groupPendingByMachine separates enrollments, sorts groups stably by machine name, and computes safe bulk eligibility', () => {
  const items = [
    makeItem('repository', 2, 'zeta', '/z/b', { label: 'b' }),
    makeItem('repository', 2, 'zeta', '/z/a', { label: 'a' }),
    makeItem('tool', 2, 'zeta', 'gemini', { label: 'gemini' }),
    makeItem('root', 1, 'alpha', '/data', { label: '/data' }),
    makeItem('repository', 3, 'no-conn', '/x/1', { enabled: false }),
    makeItem('repository', 3, 'no-conn', '/x/2', { enabled: false }),
    makeEnrollment('K7Q-2LM', 'ws-lab'),
  ];
  const grouped = P.groupPendingByMachine(items);
  assert.equal(grouped.total, 7);
  assert.deepEqual(grouped.enrollments.map((e) => e.key), ['K7Q-2LM']);
  assert.deepEqual(grouped.groups.map((g) => g.machine), ['alpha', 'no-conn', 'zeta']);

  assert.equal(grouped.groups[0].total, 1);
  assert.equal(grouped.groups[0].canBulkApprove, false);

  assert.equal(grouped.groups[1].total, 2);
  assert.equal(grouped.groups[1].safeItems.length, 0);
  assert.equal(grouped.groups[1].canBulkApprove, false);

  const zeta = grouped.groups[2];
  assert.deepEqual(zeta.items.map((x) => x.id), [
    'tool|zeta|gemini',
    'repository|zeta|/z/a',
    'repository|zeta|/z/b',
  ]);
  assert.equal(zeta.safeItems.length, 3);
  assert.equal(zeta.canBulkApprove, true);
});

test('summarizeBulkResult and focusAfterGroupBulk handle full success and partial failure cleanly', () => {
  const err = new Error('conflict');
  const summary = P.summarizeBulkResult([
    { item: { id: 'a' }, ok: true, error: null },
    { item: { id: 'b' }, ok: false, error: err },
    { item: { id: 'c' }, ok: true, error: null },
  ]);
  assert.equal(summary.total, 3);
  assert.equal(summary.succeeded, 2);
  assert.equal(summary.failed.length, 1);
  assert.equal(summary.firstError, err);

  const { groups } = P.groupPendingByMachine([
    makeItem('repository', 1, 'alpha', '/1'),
    makeItem('repository', 1, 'alpha', '/2'),
    makeItem('repository', 2, 'beta', '/1'),
    makeItem('repository', 2, 'beta', '/2'),
    makeItem('tool', 3, 'gamma', 'codex'),
  ]);
  assert.equal(P.focusAfterGroupBulk(groups, '1'), 'pending-bulk|2');
  assert.equal(P.focusAfterGroupBulk(groups, '2'), 'pending|tool|gamma|codex');
  assert.equal(P.focusAfterGroupBulk(groups, '3'), 'pending-bulk|2');
  assert.equal(P.focusAfterGroupBulk(groups.slice(0, 1), '1'), 'title');
});

test('tool accounts never appear in PENDING_KINDS and accountsLines never offers Confirm', async () => {
  assert.equal(V.PENDING_KINDS.includes('tool_account'), false);
  const { setAppLanguage } = await import(fileURLToPath(new URL('../../../web/js/i18n/i18n-pure.ts', import.meta.url)));
  setAppLanguage('en');
  try {

    const collectButtons = (node, out = []) => {
      if (!node || node.nodeType !== 1) return out;
      if (node.tagName === 'BUTTON') out.push(node);
      for (const ch of node.children) collectButtons(ch, out);
      return out;
    };

    await withFakeDom(async () => {
      const { accountsLines } = await import(fileURLToPath(new URL('../../../web/js/machines/machines-inventory.ts', import.meta.url)));
      const machine = { id: 1, machine: 'alpha', mine: true, connector: { alive: true } };
      const lines = accountsLines(machine, [
        { id: 7, provider_label: 'Anthropic', label: 'pro', stable_identifier: true, machines: [{ machine: 'alpha', state: 'detected' }] },
        { id: 8, provider_label: 'OpenAI', label: 'team', stable_identifier: true, machines: [{ machine: 'alpha', state: 'excluded' }] },
      ]);
      assert.equal(lines.length, 2);

      const activeButtons = collectButtons(lines[0]);
      assert.deepEqual(activeButtons.map((b) => b.dataset.etat), ['excluded']);
      assert.equal(activeButtons.some((b) => /confirm/i.test(b.textContent)), false);

      const excludedButtons = collectButtons(lines[1]);
      assert.deepEqual(excludedButtons.map((b) => b.dataset.etat), ['confirmed']);
      assert.match(excludedButtons[0].textContent, /restore/i);
    });
  } finally {
    setAppLanguage('fr');
  }
});
