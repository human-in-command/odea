// Pure unit tests for the filterable "Tools & capabilities" view (#728, Lot 3):
// Missing only (strictly unsupported), machine filter, subject pills, tool isolation &
// lack counters, poll-free search, refresh filter reconciliation, and zero-icon/sphere guards.
// COMMAND: node --test tests/front/machines/tool-capabilities.test.mjs
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const T = await import(STATIC + 'js/machines/tool-sheet-pure.js');
const C = await import(STATIC + 'js/machines/tool-capabilities-pure.js');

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
      createElementNS: (_ns, t) => makeEl(t),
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
  const saved = {
    document: globalThis.document,
    window: globalThis.window,
    Node: globalThis.Node,
    localStorage: globalThis.localStorage,
  };
  globalThis.document = dom.document;
  globalThis.window = dom.window;
  globalThis.Node = dom.FakeNode;
  globalThis.localStorage = dom.localStorage;
  try {
    return await fn(dom);
  } finally {
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  }
}

const host = (id, machine, installations) => ({ id, machine, sessions: [], installations });
const yes = { state: 'yes', kind: 'yes' };
const unsup = (reason = 'not supported') => ({ state: 'no', kind: 'unsupported', reason });
const unavail = (reason = 'auth expired') => ({ state: 'no', kind: 'unavailable', reason });
const na = (reason = 'headless mode') => ({ state: 'no', kind: 'not_applicable', reason });

const alpha = host(1, 'alpha', [
  { tool: 'codex', state: 'confirmed', capabilities: {
    'odea/host.session.spawn': yes,
    'odea/session.effort.set': unsup(),
    'odea/session.permission.answer': na(),
    'odea/host.models.list': unavail('not signed in on alpha'),
  } },
  { tool: 'claude-code', state: 'confirmed', capabilities: {
    'odea/host.session.spawn': yes,
    'odea/session.effort.set': yes,
    'odea/session.permission.answer': yes,
    'odea/host.models.list': yes,
  } },
]);

const beta = host(2, 'beta', [
  { tool: 'codex', state: 'confirmed', capabilities: {
    'odea/host.session.spawn': yes,
    'odea/session.effort.set': unsup(),
    'odea/host.models.list': yes,
  } },
]);

test('toolLackCounts counts only unsupported as missing, never unavailable or not_applicable', () => {
  const rows = T.compareRows(['codex', 'claude-code'], [alpha]);
  const counts = C.toolLackCounts(rows, ['codex', 'claude-code']);
  const codex = counts.find((x) => x.tool === 'codex');
  const claude = counts.find((x) => x.tool === 'claude-code');
  assert.equal(codex.missing, 1, 'only effort is unsupported');
  assert.equal(codex.unavailable, 1, 'models is unavailable, not missing');
  assert.equal(codex.yes, 1);
  assert.equal(claude.missing, 0);
  assert.equal(claude.yes, 4);
});

test('filterCapabilityRows: Missing only strictly keeps unsupported rows, supports subject, tool isolation, and accent-free search', () => {
  const rows = T.compareRows(['codex', 'claude-code'], [alpha]);
  const names = {
    launch: 'Se lance à distance',
    effort: "Change d'effort en pleine tâche",
    permission: 'Te demande ses permissions ici',
    models: 'Liste ses modèles',
  };
  const opts = { tools: ['codex', 'claude-code'], nameOf: (r) => names[r.id] || r.id };

  // Missing only: only effort (unsupported), never permission (not_applicable) or models (unavailable).
  const onlyMissing = C.filterCapabilityRows(rows, { ...C.DEFAULT_CAP_FILTERS, onlyMissing: true }, opts);
  assert.deepEqual(onlyMissing.rows.map((r) => r.id), ['effort']);
  assert.equal(onlyMissing.hasActiveFilters, true);

  // Isolating claude-code with Missing only yields 0 rows cleanly.
  const claudeMissing = C.filterCapabilityRows(rows, { ...C.DEFAULT_CAP_FILTERS, onlyMissing: true, tool: 'claude-code' }, opts);
  assert.deepEqual(claudeMissing.rows, []);
  assert.deepEqual(claudeMissing.activeTools, ['claude-code']);

  // Subject filter keeps only matching subject.
  const talk = C.filterCapabilityRows(rows, { ...C.DEFAULT_CAP_FILTERS, subject: 'talk' }, opts);
  assert.ok(talk.rows.every((r) => r.subject === 'talk'));

  // Accent- and case-insensitive search matches ability names.
  const search = C.filterCapabilityRows(rows, { ...C.DEFAULT_CAP_FILTERS, query: 'tache' }, opts);
  assert.deepEqual(search.rows.map((r) => r.id), ['effort']);
});

test('machinesForCapFilter and toolsForCapFilter scope the comparison to one selected machine', () => {
  const columns = [
    { id: 1, name: 'alpha', host: alpha },
    { id: 2, name: 'beta', host: beta },
  ];
  const toolRows = [
    { tool: 'codex', cells: new Map([[1, {}], [2, {}]]) },
    { tool: 'claude-code', cells: new Map([[1, {}]]) },
  ];

  assert.equal(C.machinesForCapFilter(columns, 'all').length, 2);
  assert.deepEqual(C.machinesForCapFilter(columns, '2').map((h) => h.machine), ['beta']);
  assert.deepEqual(C.toolsForCapFilter(toolRows, 'all'), ['codex', 'claude-code']);
  assert.deepEqual(C.toolsForCapFilter(toolRows, '2'), ['codex']);

  // On alpha alone, codex models is unavailable; across alpha+beta, beta yes wins while keeping alpha detail.
  const onAlpha = T.compareRows(['codex'], C.machinesForCapFilter(columns, '1'));
  assert.equal(onAlpha.find((r) => r.id === 'models').answers.get('codex'), 'unavailable');
  const onBeta = T.compareRows(['codex'], C.machinesForCapFilter(columns, '2'));
  assert.equal(onBeta.find((r) => r.id === 'models').answers.get('codex'), 'yes');
});

test('reconcileCapFilters preserves valid selections across refreshes and resets vanished ones', () => {
  const kept = C.reconcileCapFilters(
    { onlyMissing: true, machineId: '2', subject: 'talk', tool: 'codex', query: 'effort' },
    { machineIds: [1, 2], tools: ['codex', 'claude-code'], subjects: ['launch', 'talk'] },
  );
  assert.deepEqual(kept, { onlyMissing: true, machineId: '2', subject: 'talk', tool: 'codex', query: 'effort' });

  const pruned = C.reconcileCapFilters(
    { onlyMissing: true, machineId: '99', subject: 'more', tool: 'gone-tool', query: 'x' },
    { machineIds: [1], tools: ['codex'], subjects: ['launch', 'talk'] },
  );
  assert.deepEqual(pruned, { onlyMissing: true, machineId: 'all', subject: 'all', tool: 'all', query: 'x' });
});

test('toolSheet and toolComparison render zero SVGs, poll-free search, and What-it-does before Limits', async () => {
  const { setAppLanguage, tp } = await import(STATIC + 'js/i18n/i18n-pure.js');
  setAppLanguage('en');

  const walk = (node, pred, out = []) => {
    if (!node || node.nodeType !== 1) return out;
    if (pred(node)) out.push(node);
    for (const ch of node.children) walk(ch, pred, out);
    return out;
  };

  await withFakeDom(async (dom) => {
    const { toolSheet, toolComparison } = await import(STATIC + 'js/machines/tool-sheet.js');
    const columns = [{ id: 1, name: 'alpha', health: 'live', host: alpha }];
    const tools = [
      { tool: 'codex', deprecated: false, cells: new Map([[1, { state: 'on', version: '1.0' }]]) },
      { tool: 'claude-code', deprecated: false, cells: new Map([[1, { state: 'on', version: '1.0' }]]) },
    ];
    const m = { columns, machines: [alpha], tools, accountsById: new Map() };

    const sheet = toolSheet('codex', m, { phone: false, toolSwitch: () => {}, msg: dom.document.createElement('div') });
    assert.equal(walk(sheet, (n) => n.tagName === 'SVG').length, 0, 'zero decorative SVGs or spheres on toolSheet');

    const headings = walk(sheet, (n) => n.tagName === 'H2').map((n) => n.textContent);
    const iSkills = headings.indexOf(tp('machines.sheet_what_it_does'));
    const iLimits = headings.indexOf(tp('machines.sheet_limits'));
    const iUnseen = headings.indexOf(tp('machines.unseen'));
    assert.ok(iSkills >= 0 && iLimits > iSkills && iUnseen > iLimits,
      `What it does (${iSkills}) < Limits (${iLimits}) < Not seen yet (${iUnseen})`);

    const cmp = toolComparison(m, {
      phone: false,
      lit: null,
      redraw: () => {},
      toolCell: () => dom.document.createElement('td'),
      message: () => dom.document.createElement('div'),
    });
    assert.equal(walk(cmp, (n) => n.tagName === 'SVG').length, 0, 'zero decorative SVGs on toolComparison');
    const capSearch = walk(cmp, (n) => n.tagName === 'INPUT' && n.dataset.key === 'filter|capabilities');
    assert.equal(capSearch.length, 1, 'capability search input rendered');
    assert.equal(capSearch[0].hasAttribute('data-poll-free'), true, 'capability search is poll-free');
  });
});
