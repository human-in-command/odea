import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { handoffView, launchRefusalView, permissionView, systemViews, viewSignature } from '../../../web/js/for-you/for-you-system-pure.ts';
import { NO_HISTORY, friezeRows, requestCount, systemCardRows } from '../../../web/js/for-you/for-you-frieze-pure.ts';
import { carouselPendingRows, carouselPosition } from '../../../web/js/for-you/for-you-shape-pure.ts';

const names = { session: (p) => p.session_role, agent: (a) => a };
const abandoned = (more = {}) => ({ id: 6, state: 'abandoned', previous: { name: 'Analyst' }, successor: null,
  requester: 'lee', reason: 'Handoff note deadline expired.', abandoned_at: '2026-01-01T10:00:00Z', trigger_kind: 'manual', ...more });
const request = (more = {}) => ({ id: 7, type: 'permission_request', session_role: 'Analyst', repo: 'ledger', machine: 'desk',
  tool: 'Bash', command: 'rm -r drafts', options: ['allow', 'deny'], since: '2026-01-01T10:00:00Z', ...more });

const inLanguages = (run) => {
  try {
    for (const lang of ['fr', 'en']) { setAppLanguage(lang); run(lang); }
  } finally { setAppLanguage('fr'); }
};

test('an abandoned handoff names the session, its cause, and keeps the raw reason under details', () => {
  inLanguages((lang) => {
    const view = handoffView(abandoned({ abandon_cause: 'note_expired' }), names);
    assert.equal(view.key, 'sys-handoff-6');
    assert.equal(view.title, lang === 'fr' ? 'Analyst n’a pas pu passer le relais' : 'Analyst could not hand off');
    assert.equal(view.lines[0], lang === 'fr' ? 'La passation n’a pas été rédigée à temps.' : 'The handoff note was not written in time.');
    assert.ok(!view.lines.join(' ').includes('deadline expired'), 'the server sentence stays out of the body');
    assert.equal(view.details[0].text, 'Handoff note deadline expired.');
    assert.equal(view.asks, false);
    assert.deepEqual(view.seen, { path: '/api/v3/ui/handoffs/6/seen', body: {} });
  });
});

test('every closed cause has a sentence, and an absent or unknown one reads as other', () => {
  inLanguages(() => {
    const other = handoffView(abandoned({ abandon_cause: 'other' }), names).lines[0];
    const seen = new Set([other]);
    for (const cause of ['note_expired', 'launch_refused', 'launch_failed', 'successor_not_declared', 'session_ended', 'sleep_cancelled']) {
      const line = handoffView(abandoned({ abandon_cause: cause }), names).lines[0];
      assert.ok(!line.startsWith('sys.'), cause);
      seen.add(line);
    }
    assert.equal(seen.size, 7);
    assert.equal(handoffView(abandoned(), names).lines[0], other);
    assert.equal(handoffView(abandoned({ abandon_cause: 'brand_new' }), names).lines[0], other);
  });
});

test('a silent successor is its own title, and the shared context is used when the server sends it', () => {
  const silent = abandoned({ state: 'done', successor: { name: 'Relay' }, done_at: '2026-01-01T11:00:00Z' });
  inLanguages((lang) => {
    assert.equal(handoffView(silent, names).title, lang === 'fr'
      ? 'Relay n’a pas encore pris le relais de Analyst' : 'Relay has not yet taken over from Analyst');
  });
  assert.equal(handoffView(silent, names).at, '2026-01-01T11:00:00Z');
  const bare = handoffView(silent, names);
  assert.deepEqual([bare.project, bare.colorSlot, bare.threadId], ['', null, null]);
  const full = handoffView({ ...silent, project_name: 'ledger', color_slot: 3, thread_id: 40, thread_subject: 'Books' }, names);
  assert.deepEqual([full.project, full.colorSlot, full.threadId, full.threadSubject], ['ledger', 3, 40, 'Books']);
  assert.notEqual(viewSignature(full), viewSignature(bare));
});

test('a permission asks a decision only when the request offers allow or deny', () => {
  inLanguages((lang) => {
    const view = permissionView(request(), names);
    assert.equal(view.key, 'sys-permission-7');
    assert.equal(view.title, lang === 'fr' ? 'Autoriser cette action ?' : 'Allow this action?');
    assert.equal(view.asks, true);
    assert.equal(view.seen, null);
    assert.equal(view.project, 'ledger');
  });
  assert.equal(permissionView(request({ options: ['yes', 'no'] }), names).asks, false);
  const wait = permissionView({ id: 4, type: 'action', session_role: 'Analyst', instruction: 'Answer in the terminal.' }, names);
  assert.equal(wait.asks, false);
  assert.ok(wait.lines.includes('Answer in the terminal.'));
  assert.equal(wait.seen.path, '/api/v3/ui/actions/4/close');
});

test('an abandoned handoff includes machine and formatted tried_tools under details when present', () => {
  const toolNames = { ...names, tool: (id) => ({ 'claude-code': 'Claude Code', codex: 'Codex' }[id] || id) };
  inLanguages((lang) => {
    const bare = handoffView(abandoned(), toolNames);
    assert.ok(!bare.details.some((d) => d.label === 'Machine'));
    assert.ok(!bare.details.some((d) => d.label === (lang === 'fr' ? 'Outils essayés' : 'Tools tried')));

    const enriched = handoffView(abandoned({ machine: 'workstation', machine_id: 10, tried_tools: ['claude-code', 'codex'] }), toolNames);
    assert.equal(enriched.details[0].text, 'Handoff note deadline expired.');
    assert.ok(enriched.details.some((d) => d.label === 'Machine' && d.text === 'workstation'));
    assert.ok(enriched.details.some((d) => d.label === (lang === 'fr' ? 'Outils essayés' : 'Tools tried') && d.text === 'Claude Code, Codex'));
  });
  const rawTools = handoffView(abandoned({ tried_tools: ['claude-code', 'codex'] }), names);
  assert.ok(rawTools.details.some((d) => d.text === 'claude-code, codex'));
});

test('launchRefusalView handles the three closed kinds, reason fallback, details, screen, and seen action in FR and EN', () => {
  const toolNames = { ...names, tool: (id) => ({ 'claude-code': 'Claude Code', codex: 'Codex' }[id] || id) };
  const refusal = (more = {}) => ({
    id: 11, kind: 'hibernate_wake', machine: 'workstation', machine_id: 10,
    session: { id: 5, code: 'ab12c', name: 'Analyst' }, repo: 'odea-repo',
    reason: 'Project not approved for this tool.', tried_tools: ['claude-code', 'codex'],
    occurred_at: '2027-01-02T10:00:00Z', spaces: [], all_spaces: false,
    project_name: 'Odea', color_slot: 2, color_hex: null, thread_id: 40, thread_subject: 'Ops', ...more,
  });
  inLanguages((lang) => {
    const wake = launchRefusalView(refusal(), toolNames);
    assert.equal(wake.key, 'sys-launch_refusal-11');
    assert.equal(wake.kind, 'launch_refusal');
    assert.equal(wake.asks, false);
    assert.equal(wake.urgent, false);
    assert.equal(wake.who, 'Analyst');
    assert.equal(wake.project, 'Odea');
    assert.equal(wake.at, '2027-01-02T10:00:00Z');
    assert.equal(wake.screen.href, '/sessions');
    assert.equal(wake.title, lang === 'fr' ? 'Réveil de la session refusé' : 'Session wake-up refused');
    assert.deepEqual(wake.lines, ['Project not approved for this tool.']);
    assert.ok(!wake.details.some((d) => d.text.includes('Project not approved')), 'reason is not duplicated under details');
    assert.deepEqual(wake.details, [
      { label: 'Machine', text: 'workstation' },
      { label: lang === 'fr' ? 'Projet' : 'Project', text: 'odea-repo' },
      { label: lang === 'fr' ? 'Outils essayés' : 'Tools tried', text: 'Claude Code, Codex' },
    ]);
    assert.deepEqual(wake.seen, { path: '/api/v3/ui/launch-refusals/11/seen', body: {} });
    assert.deepEqual([wake.threadId, wake.threadSubject], [40, 'Ops']);

    const handoff = launchRefusalView(refusal({ id: 12, kind: 'auto_handoff' }), toolNames);
    assert.equal(handoff.title, lang === 'fr' ? 'Passation automatique refusée' : 'Automatic handoff refused');
    assert.equal(handoff.screen.href, '/sessions');

    const handoffNoSession = launchRefusalView(refusal({ id: 13, kind: 'auto_handoff', session: null, project_name: null, repo: 'notes', reason: '' }), toolNames);
    assert.equal(handoffNoSession.who, 'workstation');
    assert.equal(handoffNoSession.project, 'notes');
    assert.equal(handoffNoSession.screen.href, '/machines');
    assert.deepEqual(handoffNoSession.lines, [lang === 'fr'
      ? 'Aucun outil disponible n’a pu lancer la session.'
      : 'No available tool could launch the session.']);
    assert.ok(!handoffNoSession.details.some((d) => d.text === 'notes'), 'repo matching project is not duplicated');

    const autoLaunch = launchRefusalView(refusal({ id: 14, kind: 'auto_launch', session: null, machine: '', repo: '', project_name: null, tried_tools: [] }), toolNames);
    assert.equal(autoLaunch.title, lang === 'fr' ? 'Lancement automatique refusé' : 'Automatic launch refused');
    assert.equal(autoLaunch.who, lang === 'fr' ? 'la session' : 'the session');
    assert.equal(autoLaunch.screen.href, '/machines');
    assert.deepEqual(autoLaunch.details, []);
  });
  const rows = systemCardRows(systemViews({ abandoned_handoffs: [abandoned()], launch_refusals: [refusal()] }, toolNames));
  assert.deepEqual(rows.map((r) => r.key), ['sys-handoff-6', 'sys-launch_refusal-11']);
  assert.equal(requestCount(rows), 2);
});

test('two abandoned handoffs are two cards: "1 / 2" and 2 in the filter', () => {
  const rows = systemCardRows(systemViews({ abandoned_handoffs: [abandoned(), abandoned({ id: 9 })] }, names));
  assert.deepEqual(rows.map((r) => r.key), ['sys-handoff-6', 'sys-handoff-9']);
  assert.deepEqual(carouselPosition(rows, 'sys-handoff-6'), { index: 1, total: 2 });
  assert.equal(requestCount(rows), 2);
});

const keyCard = (more = {}) => ({ id: 7, state: 'pending', label: 'Alice API', provider: 'anthropic', machine: 'box',
  setting: 'entrust_key', value_before: '', value: '', why: '', paid: false, stops_tools: ['codex'], requester: 'alice@box', thread_id: 12, expires_at: '2026-01-02T10:00:00Z', requested_at: '2026-01-01T12:00:00Z', ...more });

test('a key to entrust is a system card with its consequences written and nothing preselected', () => {
  inLanguages((lang) => {
    const [view, ...others] = systemViews({ subscription_requests: [keyCard(), keyCard({ id: 8, state: 'approved' })] }, names);
    assert.equal(others.length, 0, 'an answered request is no card');
    assert.equal(view.key, 'sys-subscription-7');
    assert.equal(view.asks, true);
    assert.equal(view.seen, null);
    assert.ok(view.lines.some((line) => line.includes('codex')));
    assert.ok(view.lines.includes(lang === 'fr' ? 'Elle servira ensuite sur tous tes postes.' : 'It will then serve on all your machines.'));
    assert.deepEqual(view.choices.map((c) => c.path),
      ['/api/v3/ui/subscription-requests/7/approve', '/api/v3/ui/subscription-requests/7/refuse']);
  });
});

test('a setting request is the same card, naming the subscription, the change and what a yes spends', () => {
  inLanguages((lang) => {
    const card = keyCard({ setting: 'mode', value_before: 'manual', value: 'auto', paid: true, why: 'the other one is full', machine: '' });
    const [view] = systemViews({ subscription_requests: [card] }, names);
    assert.equal(view.title, lang === 'fr' ? 'Changer un réglage de « Alice API » (anthropic) ?' : 'Change a setting of “Alice API” (anthropic)?');
    assert.ok(view.lines.includes(lang === 'fr' ? 'Son crédit pourra être dépensé sans te redemander.' : 'Its credit can be spent without asking you again.'));
    assert.ok(view.lines.some((line) => line.includes('the other one is full')));
    assert.ok(view.lines.at(-1).includes('the other one is full'), 'nothing is written after the reason');
    assert.equal(view.choices[0].toast, undefined);
    assert.equal(view.seen, null);
  });
});

test('a key to entrust comes after the permissions and before the questions', () => {
  const rows = systemCardRows(systemViews({ subscription_requests: [keyCard()], permissions: [request()] }, names));
  const question = { request_id: 1, thread_id: 1, thread_subject: 'S', content: 'Ship?', created_at: '2026-01-03T00:00:00Z' };
  const shown = friezeRows(NO_HISTORY, { waiting: [question], done: new Set(), system: rows }, (group) => group);
  assert.deepEqual(shown.map((row) => row.key), ['h-waiting', 'sys-permission-7', 'sys-subscription-7', 'q1']);
});

test('at opening: the permission, then the request from Odea, then the questions', () => {
  const rows = systemCardRows(systemViews({ subscription_requests: [keyCard()], permissions: [request()] }, names));
  const question = { request_id: 1, thread_id: 1, thread_subject: 'S', content: 'Ship?', created_at: '2026-01-03T00:00:00Z' };
  const shown = friezeRows(NO_HISTORY, { waiting: [question], done: new Set(), system: rows }, (group) => group);
  assert.deepEqual(carouselPendingRows(shown).map((row) => row.key), ['sys-permission-7', 'sys-subscription-7', 'q1']);
});
