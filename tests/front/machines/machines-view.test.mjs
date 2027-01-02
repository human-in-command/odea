
import assert from 'node:assert/strict';
import { test as nodeTest } from 'node:test';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { fileURLToPath } from 'node:url';

const test = (name, body) => nodeTest(name, async (t) => { try { await body(t); } finally { setAppLanguage('fr'); } });
const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const V = await import(STATIC + 'js/machines/machines-view-pure.ts');
const { underRoot } = await import(STATIC + 'js/machines/machines-pure.ts');
const { formatDateTime } = await import(STATIC + 'js/core/formats-pure.ts');

test('snapshotOf ignores the server clock, not the data', () => {
  const a = V.snapshotOf({ now: '2026-12-08T10:00:00Z', machines: [{ machine: 'box' }] }, { x: 1 });
  const b = V.snapshotOf({ now: '2026-12-08T10:00:20Z', machines: [{ machine: 'box' }] }, { x: 1 });
  const c = V.snapshotOf({ now: '2026-12-08T10:00:20Z', machines: [{ machine: 'box2' }] }, { x: 1 });
  assert.ok(V.sameSnapshot(a, b));
  assert.ok(!V.sameSnapshot(a, c));
  assert.ok(!V.sameSnapshot(null, a), 'no previous snapshot is never the same');
});

test('sameSkip: only an identical beat on a drawn view, for at most MAX_SAME_AGE_MS', () => {
  const t0 = 1_000_000;
  assert.ok(V.sameSkip({ tick: true, rendered: true, same: true, renderedAt: t0, now: t0 + 20000 }));
  assert.ok(!V.sameSkip({ tick: false, rendered: true, same: true, renderedAt: t0, now: t0 }), 'a user load or an action reread always draws');
  assert.ok(!V.sameSkip({ tick: true, rendered: false, same: true, renderedAt: t0, now: t0 }));
  assert.ok(!V.sameSkip({ tick: true, rendered: true, same: false, renderedAt: t0, now: t0 }));
  assert.ok(!V.sameSkip({ tick: true, rendered: true, same: true, renderedAt: t0, now: t0 + V.MAX_SAME_AGE_MS }),
    'relative times are refreshed after a while');
});

test('typingSkip: bounded in time — 3 beats of 20 s, 1 beat of 120 s', () => {
  const t0 = 1_000_000;
  const run = (beatMs) => {
    let since = null; let skipped = 0;
    for (let i = 0; i < 10; i += 1) {
      const now = t0 + i * beatMs;
      if (!V.typingSkip({ tick: true, typing: true, waitingSince: since, now })) return skipped;
      if (since == null) since = now;
      skipped += 1;
    }
    return skipped;
  };
  assert.equal(run(20000), 3);
  assert.equal(run(120000), 1);
  assert.ok(!V.typingSkip({ tick: true, typing: false, now: t0 }));
  assert.ok(!V.typingSkip({ tick: false, typing: true, now: t0 }));
});

test('restorable: a field gets its value and a caret within bounds back', () => {
  assert.deepEqual(V.restorable({ value: 'ws-lab', start: 2, end: 4 }, 'field'), { value: 'ws-lab', start: 2, end: 4 });
  assert.deepEqual(V.restorable({ value: 'ab', start: 9, end: null }, 'field'), { value: 'ab', start: 2, end: 2 });
  assert.deepEqual(V.restorable({ open: true }, 'fold'), { open: true });
  assert.deepEqual(V.restorable({ hidden: false }, 'box'), { hidden: false });
  assert.equal(V.restorable({ open: true }, 'field'), null);
  assert.equal(V.restorable(undefined, 'fold'), null);
});

const conn = { alive: true };
const repo = (key, more = {}) => ({ key, path: key, name: key.split('/').pop(), tools: ['claude'], declared: true,
  checked: false, ignored: false, ...more });
const host = (machine, more = {}) => ({ machine, connector: conn, sessions: [], installations: [], tool_accounts: [],
  inventory: { tools: [], roots: [] }, repositories: [], ...more });

const busy = host('host', {
  id: 1,
  repositories: [repo('/src/zeta'), repo('/src/alpha'), repo('/src/done', { checked: true }),
    repo('/src/skip', { ignored: true }), repo('/src/gone', { declared: false }), repo('/ops/infra')],
  installations: [{ tool: 'claude-code', state: 'confirmed' }, { tool: 'opencode', version: '0.9.2', state: 'detected' }],
  inventory: { tools: [{ tool: 'claude-code', state: 'confirmed' }], roots: [{ path: '/ops', state: 'confirmed' }, { path: '/data', state: 'detected' }] },
  tool_accounts: [7, 8],
});
const accounts = new Map([
  [7, { id: 7, provider_label: 'Anthropic', label: 'pro', machines: [{ machine: 'host', state: 'detected' }] }],
  [8, { id: 8, provider_label: 'OpenAI', label: 'team', machines: [{ machine: 'host', state: 'confirmed' }] }],
]);
const desk = { pending: { items: [{ user_code: 'K7Q-2LM', machine: 'ws-lab', requested_at: '2026-12-08T10:00:00Z' }] }, recent: { items: [] } };

test('pendingActions: kinds in order, tool accounts auto-confirmed, ignored and no-longer-declared projects left out', () => {
  assert.equal(V.PENDING_KINDS.includes('tool_account'), false, 'tool_account is removed from PENDING_KINDS');
  const l = V.pendingActions([busy], accounts, desk);
  assert.deepEqual(l.map((x) => x.id), [
    'enrollment||K7Q-2LM',
    'tool|host|opencode',
    'root|host|/data',
    'repository|host|/src/alpha', 'repository|host|/ops/infra', 'repository|host|/src/zeta',
  ]);
  const enr = l[0];
  assert.equal(enr.body, null, 'an enrollment is examined, never decided in one click');
  const infra = l.find((x) => x.key === '/ops/infra');
  assert.equal(infra.root, '/ops');
  assert.equal('zdr' in infra, false, 'legacy per-path zdr_required was removed in favor of project client_zdr');
  assert.equal(l.some((x) => x.kind === 'tool_account'), false, 'tool accounts are auto-confirmed and never await confirmation');
});

test('pendingActions uses case-sensitive root matching on Linux', () => {
  const machine = host('linux', {
    repositories: [repo('/Ops/project')],
    inventory: { tools: [], roots: [{ path: '/ops', state: 'confirmed' }] },
  });
  const item = V.pendingActions([machine], new Map(), null).find((entry) => entry.kind === 'repository');
  assert.equal(item.root, null);
});

test('pendingActions: someone else\'s machine never awaits me; absent `mine` is mine', () => {
  const theirs = host('gpu-box', { mine: false, owner: 'camille', repositories: [repo('/x/y')] });
  const legacy = host('old', { repositories: [repo('/a/b')] });
  const ids = V.pendingActions([theirs, legacy], new Map(), null).map((x) => x.id);
  assert.deepEqual(ids, ['repository|old|/a/b']);
});

test('pendingActions: without a connector the gestures are disabled; a machine that is off keeps its decisions', () => {
  const none = host('mac', { connector: null, repositories: [repo('/p/q')] });
  const asleep = host('mini', { connector: { alive: false }, repositories: [repo('/p/r')] });
  const [a] = V.pendingActions([none], new Map(), null);
  assert.equal(a.enabled, false);
  assert.equal(a.reason, 'machines.no_service_tip');
  assert.equal(a.id, 'repository|mac|/p/q');
  assert.deepEqual(V.pendingActions([asleep], new Map(), null).map((x) => [x.id, x.enabled]), [['repository|mini|/p/r', true]]);
});

test('pendingActions: a project its owner unticked is decided, it does not come back', () => {
  const p = host('tower', { id: 1, repositories: [repo('/a/no', { state: 'excluded' }), repo('/a/new', { state: 'detected' })] });
  assert.deepEqual(V.pendingActions([p], new Map(), null).map((x) => x.key), ['/a/new']);
});

test('pendingActions: nothing to decide gives an empty list', () => {
  assert.deepEqual(V.pendingActions([host('calm')], new Map(), { pending: { items: [] } }), []);
});


test('a first machine waits in the queue of an account that owns none yet', () => {
  const desk = { pending: { items: [{ user_code: 'ABC234', machine: 'box', requested_at: '2026-12-30T11:00:00Z' }] } };
  const [item, ...rest] = V.pendingActions([], new Map(), desk);
  assert.deepEqual(rest, []);
  assert.equal(item.kind, 'enrollment');
  assert.equal(item.key, 'ABC234');
});

test('focusAfter: the next line, else the previous one, else the title', () => {
  const l = [{ id: 'a' }, { id: 'b' }, { id: 'c' }];
  assert.equal(V.focusAfter(l, 'a'), 'b');
  assert.equal(V.focusAfter(l, 'c'), 'b');
  assert.equal(V.focusAfter([{ id: 'a' }], 'a'), null);
  assert.equal(V.focusAfter(l, 'zz'), null);
});

test('toolStates: the owner\'s choice overrides the installation unless it is gone or removed', () => {
  const p = {
    installations: [{ tool: 'a', state: 'detected' }, { tool: 'b', state: 'absent' }, { tool: 'r', state: 'removed' }],
    inventory: { tools: [
      { tool: 'a', state: 'confirmed' },
      { tool: 'b', state: 'confirmed' },
      { tool: 'c', state: 'detected', version: '1' },
      { tool: 'r', installed: false, state: 'removed' },
    ] },
  };
  assert.deepEqual(V.toolStates(p).map((o) => [o.tool, o.state]), [['a', 'confirmed'], ['b', 'absent'], ['r', 'removed'], ['c', 'detected']]);
});

test('machineHealth: the five states of a connector', () => {
  assert.equal(V.machineHealth({ connector: { alive: true }, sessions: [] }), 'live');
  assert.equal(V.machineHealth({ connector: { alive: false }, sessions: [] }), 'away');
  assert.equal(V.machineHealth({ access_cut: true, connector: { alive: false }, sessions: [] }), 'cut');
  assert.equal(V.machineHealth({ access_cut: true, connector: null, sessions: [] }), 'cut', 'before it ever declared anything');
  assert.equal(V.machineHealth({ connector: null, sessions: [{}] }), 'no_service');
  assert.equal(V.machineHealth({ connector: null, sessions: [] }), 'declared_only');
});

test('filterItems: accents and case ignored, partial path, empty query keeps all', () => {
  const items = [{ n: 'Éditorial', p: '/srv/themes/editorial' }, { n: 'agora', p: '/home/x/projects/agora' }];
  const f = (x) => [x.n, x.p];
  assert.deepEqual(V.filterItems(items, 'editorial', f).map((x) => x.n), ['Éditorial']);
  assert.deepEqual(V.filterItems(items, 'ÉDITO', f).map((x) => x.n), ['Éditorial']);
  assert.deepEqual(V.filterItems(items, 'projects/ag', f).map((x) => x.n), ['agora']);
  assert.equal(V.filterItems(items, '  ', f).length, 2);
});

test('filterVisible: from 8, and it does not vanish under the user\'s hands', () => {
  assert.equal(V.filterVisible({ n: 7 }), false);
  assert.equal(V.filterVisible({ n: 8 }), true);
  assert.equal(V.filterVisible({ n: 7, wasShown: true, query: 'ag' }), true);
  assert.equal(V.filterVisible({ n: 7, wasShown: true, focused: true }), true);
  assert.equal(V.filterVisible({ n: 7, wasShown: true }), false);
});


test('a list filter is poll-free: busy() ignores it, the Machines view bounds its own wait', async () => {
  setAppLanguage('en');

  class FakeNode {
    constructor() {
      this.children = [];
      this.parentNode = null;
      this._text = '';
      this.style = {};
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
    append(...nodes) {
      for (const n of nodes) if (n != null) this.appendChild(typeof n === 'string' ? makeText(n) : n);
    }
    replaceChildren(...nodes) {
      this.children = [];
      this.append(...nodes);
    }
    contains(target) {
      if (target === this) return true;
      return this.children.some((c) => c.contains && c.contains(target));
    }
  }
  const makeText = (t) => Object.assign(new FakeNode(), { nodeType: 3, _text: String(t) });
  const matchesSelector = (el, sel) => {
    if (sel.startsWith('#')) return el.id === sel.slice(1);
    if (sel.startsWith('.')) {
      const cls = sel.slice(1).split(':')[0];
      return el.className.split(/\s+/).includes(cls) && (!sel.includes(':not([hidden])') || !el.hidden);
    }
    if (sel === 'input') return el.tagName === 'INPUT';
    if (sel === '[data-key], [id]') return Boolean(el.dataset.key || el.id);
    return false;
  };
  const walk = (node, pred, out = []) => {
    if (!node || node.nodeType !== 1) return out;
    if (pred(node)) out.push(node);
    for (const ch of node.children) walk(ch, pred, out);
    return out;
  };
  const makeEl = (tag) => {
    const el = new FakeNode();
    el.nodeType = 1;
    el.tagName = tag.toUpperCase();
    el.attrs = {};
    el.className = '';
    el.id = '';
    el.hidden = false;
    el.value = '';
    el.defaultValue = '';
    el.dataset = new Proxy({}, {
      set(t, k, v) {
        t[k] = String(v);
        el.attrs[`data-${String(k).replace(/[A-Z]/g, (m) => `-${m.toLowerCase()}`)}`] = String(v);
        return true;
      },
    });
    el.setAttribute = (k, v) => { el.attrs[k] = String(v); if (k === 'id') el.id = String(v); if (k === 'value') el.value = el.defaultValue = String(v); if (k === 'hidden') el.hidden = true; };
    el.getAttribute = (k) => (k in el.attrs ? el.attrs[k] : null);
    el.hasAttribute = (k) => k in el.attrs;
    el.addEventListener = () => {};
    el.focus = () => {};
    el.querySelector = (sel) => walk(el, (n) => matchesSelector(n, sel))[0] || null;
    el.querySelectorAll = (sel) => walk(el, (n) => matchesSelector(n, sel));
    el.classList = {
      add: (...c) => { el.className = [el.className, ...c].filter(Boolean).join(' '); },
      contains: (c) => el.className.split(/\s+/).includes(c),
      toggle: () => {},
    };
    return el;
  };

  const viewEl = makeEl('div');
  viewEl.id = 'view-postes';
  viewEl.className = 'on';

  const GLOBAL_KEYS = ['document', 'window', 'Node', 'localStorage', 'fetch', 'addEventListener', 'dispatchEvent'];
  const saved = new Map(GLOBAL_KEYS.map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]));
  const doc = {
    activeElement: null,
    createElement: (t) => makeEl(t),
    createTextNode: makeText,
    querySelector: (sel) => (sel === '#view-postes' ? viewEl : null),
    querySelectorAll: () => [],
    body: makeEl('body'),
  };
  globalThis.document = doc;
  globalThis.window = {
    addEventListener: () => {},
    dispatchEvent: () => {},
    matchMedia: () => ({ matches: false, addEventListener: () => {} }),
  };
  globalThis.addEventListener = () => {};
  globalThis.dispatchEvent = () => {};
  globalThis.Node = FakeNode;
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  let machines = [];
  const asking = { user_code: 'K7Q-2LM', machine: 'new-box', kind: 'machine', requested_at: '2026-12-15T12:00:00Z', expires_in_s: 300, polls_count: 1 };
  globalThis.fetch = async (url) => ({
    ok: true,
    status: 200,
    headers: { get: () => 'application/json' },
    json: async () => {
      if (String(url).includes('/api/v3/machines')) return { machines, tool_accounts: [] };
      if (String(url).includes('/api/v3/admin/enrollments') && !String(url).includes('state=all')) return { items: [asking] };
      return { items: [] };
    },
  });
  const fleet = (count) => Array.from({ length: count }, (_, at) => host(`box-${at}`, { id: at + 1 }));

  try {
    const { busy } = await import(STATIC + 'js/shell/state.ts');
    const { loadMachineScreen } = await import(STATIC + 'js/machines/machines.ts');
    setAppLanguage('en');
    await loadMachineScreen();
    assert.match(viewEl.querySelector('.mcard-enroll').textContent, /new-box.*K7Q-2LM.*Approve.*Refuse/s, 'a first machine asking to connect has its card');

    machines = fleet(7);
    await loadMachineScreen();
    assert.ok(viewEl.querySelector('.mcard-enroll'), 'the card stays above the other machines');
    assert.equal(viewEl.querySelector('.mb-filter'), null, 'no search under eight machines');

    machines = fleet(8);
    await loadMachineScreen();
    const filterInput = viewEl.querySelector('.mb-filter');
    assert.ok(filterInput, 'Machines view renders .mb-filter from eight machines');
    assert.equal(filterInput.hasAttribute('data-poll-free'), true, 'filter input is marked data-poll-free');

    filterInput.value = 'alpha';
    doc.activeElement = filterInput;
    assert.equal(busy(viewEl), false, 'busy() ignores focused/filled poll-free filter');

    const regularInput = makeEl('input');
    viewEl.appendChild(regularInput);
    doc.activeElement = regularInput;
    assert.equal(busy(viewEl), true, 'busy() still blocks on focused regular input');
  } finally {
    for (const [k, d] of saved) {
      if (d) Object.defineProperty(globalThis, k, d);
      else delete globalThis[k];
    }
  }
});

test('launchesElsewhere: a box on my machines as soon as I have two', () => {
  const a = { id: 1, launches_elsewhere: true };
  const b = { id: 2, launches_elsewhere: false };
  const theirs = { id: 3, mine: false };
  assert.equal(V.launchesElsewhere(a, [a, b]), true);
  assert.equal(V.launchesElsewhere(b, [a, b, theirs]), false);
  assert.equal(V.launchesElsewhere(a, [a]), null, 'nowhere else to launch');
  assert.equal(V.launchesElsewhere(a, [a, theirs]), null, 'not on the machine of someone else');
  assert.equal(V.launchesElsewhere(theirs, [a, theirs]), null, 'the setting of someone else is not mine');
});

test('repository root matching stays case-sensitive on Linux', () => {
  assert.equal(underRoot('/Ops/infra', ['/ops']), null);
  assert.equal(underRoot('/ops/infra', ['/ops']), '/ops');
});

const B = await import(STATIC + 'js/machines/machines-board-pure.ts');
const S = await import(STATIC + 'js/machines/machines-sheet-pure.ts');
const L = await import(STATIC + 'js/machines/machines-list-pure.ts');
const { tp } = await import(STATIC + 'js/i18n/i18n-pure.ts');

test('every unread part reaches a place of the screen, with words for it', () => {
  const parts = ['machine_choices', 'ignored_repositories', 'project_index', 'account_choices', 'quotas', 'account_aliases',
    'tool_accounts', 'confirmed_roots', 'token_activity', 'installations', 'open_sessions',
    'machine_tokens', 'merge_targets', 'agent_identities'];
  for (const part of parts) assert.ok(V.unreadPlaces([part]).length, `${part} is said nowhere`);
  for (const key of Object.values(V.UNREAD_LABELS)) assert.notEqual(tp(key), key);
  assert.deepEqual(V.unreadPlaces(['installations']), ['tools', 'projects']);
  assert.deepEqual(V.unreadPlaces(['project_index']), ['projects']);
  assert.deepEqual(V.unreadPlaces([]), []);
});

test('unreadParts joins the answers without repeats', () => {
  assert.deepEqual(V.unreadParts(['quotas'], undefined, null, ['quotas', 'installations']), ['quotas', 'installations']);
});

test('pendingActions holds back the decisions that depend on an unread part', () => {
  const machine = (unread) => ({ id: 1, machine: 'box', connector: { alive: true }, unread,
    installations: [{ tool: 'codex', state: 'detected' }],
    inventory: { roots: [{ path: '/srv/a', state: 'detected' }] },
    repositories: [{ key: '/srv/b', declared: true }] });
  const kinds = (unread, all) => V.pendingActions([machine(unread)], new Map(), null, all).map((x) => x.kind).sort();
  assert.deepEqual(kinds(undefined), ['repository', 'root', 'tool']);
  assert.deepEqual(kinds(['installations']), ['root']);
  assert.deepEqual(kinds(['ignored_repositories']), ['root', 'tool']);
  assert.deepEqual(kinds(['confirmed_roots']), ['repository', 'tool']);
  assert.deepEqual(kinds(undefined, ['machine_choices']), []);
});

test('a machine with an unread state is neither live nor away', () => {
  const host = { id: 1, machine: 'box', connector: { alive: true }, sessions: [], unread: ['token_activity'] };
  const [col] = B.boardColumns([{ host }], ['quotas']);
  assert.equal(col.health, 'unread');
  assert.deepEqual(col.unread, ['quotas', 'token_activity']);
  assert.deepEqual(L.statusFilterCounts([col]), { total: 1, live: 0, away: 0, pending: 0 });
  assert.equal(L.filterMachineColumns([col], { status: 'away' }).length, 0);
});

test('a machine with an unread part is never filed as quiet', () => {
  const host = { id: 1, machine: 'box', sessions: [], installations: [] };
  assert.deepEqual(S.machinesSheet([host], [], []).quiet, ['box']);
  assert.deepEqual(S.machinesSheet([{ ...host, unread: ['open_sessions'] }], [], []).quiet, []);
  assert.deepEqual(S.machinesSheet([host], [], [], ['tool_accounts']).quiet, []);
});

test('scopesView: nothing from an older connector, a notice when there is nothing to count', () => {
  assert.equal(V.scopesView(undefined), null);
  assert.deepEqual(V.scopesView({ state: 'not_applicable', items: [] }), { notice: 'machines.scopes_not_applicable', items: [], readAt: null });
  assert.equal(V.scopesView({ state: 'unreadable' }).notice, 'machines.scopes_unreadable');
  assert.deepEqual(V.scopesView({ state: 'ok', items: [] }), { notice: null, items: [], readAt: null });
});

test('scopesView: one line per scope, shared told apart, with the command to inspect it', () => {
  const view = V.scopesView({ state: 'ok', items: [
    { name: 'odea-a-1', kind: 'leftover', processes: 2, main_process: 'node', memory_bytes: 0 },
    { name: 'odea-b-2', kind: 'shared', processes: 1, main_process: 'svc', started_at: '2026-01-02T03:04:05Z' },
  ] });
  assert.deepEqual(view.items.map((s) => s.kindKey), ['machines.scope_leftover', 'machines.scope_shared']);
  assert.equal(view.items[0].command, 'systemctl --user status odea-a-1.scope');
  assert.equal(view.items[0].memory, 0);
  assert.equal(view.items[0].startedAt, null);
  assert.equal(view.items[1].memory, null);
});

test('scopesView: the time the list was last declared, in the interface date format', () => {
  const declared = '2026-09-24T16:02:00Z';
  const read = (state, at) => V.scopesView({ state, items: [] }, at).readAt;
  assert.equal(read('ok', declared), formatDateTime(new Date(declared)));
  assert.equal(read('ok', null), null);
  assert.equal(read('ok', 'not a date'), null);
  assert.equal(read('unreadable', declared), null);
});
