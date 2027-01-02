import { test } from 'node:test';
import assert from 'node:assert/strict';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { systemViews } from '../../../web/js/for-you/for-you-system-pure.ts';

const names = { session: (a) => a.session_role || a.handle, agent: (a) => a };
const at = '2026-01-01T10:00:00Z';
const post = (path, body) => `${path} ${JSON.stringify(body)}`;

const CASES = [
  { list: 'pending_agent_invites', key: 'sys-invite-1', urgent: true, asks: true,
    item: { id: 1, requester_handle: 'lee@desk', target_agent_name: 'helper', thread_id: 3, thread_subject: 'Ledger', reason: 'review', created_at: at },
    choices: ['thread_only', 'lend_team', 'refuse'].map((action) => post('/api/v3/ui/pending-invites/1/decide',
      action === 'lend_team' ? { action, direction: 'both' } : { action })),
    title: { fr: 'lee veut faire entrer helper dans « Ledger »', en: 'lee wants to add helper to “Ledger”' } },
  { list: 'gateway_proposals', key: 'sys-gateway-2', urgent: true, asks: true,
    item: { id: 2, requester_handle: 'lee@desk', thread_id: 3, thread_subject: 'Ledger', name: 'auditor', duration_h: 48, created_at: at },
    choices: [post('/api/v3/ui/gateway-proposals/2/approve', {}), post('/api/v3/ui/gateway-proposals/2/reject', {})],
    title: { fr: 'lee demande une passerelle pour « auditor »', en: 'lee asks for a gateway for “auditor”' } },
  { list: 'unapproved_repositories', key: 'sys-repository-desk:/r/ledger', urgent: true, asks: true,
    item: { machine_id: 4, machine: 'desk', key: '/r/ledger', path: '/r/ledger', name: 'ledger', requested_at: at },
    choices: ['confirmed', 'excluded'].map((state) => post('/api/v3/ui/machines/choices',
      { machine_id: 4, kind: 'repository', key: '/r/ledger', state })),
    title: { fr: 'Approuver le projet ledger sur desk ?', en: 'Approve project ledger on desk?' } },
  { list: 'disconnections', key: 'sys-disconnection-d1', urgent: true, asks: true,
    item: { id: 'd1', tool_name: 'Claude', machine: 'desk', since: at, reconnectable: true }, choices: [],
    title: { fr: 'Claude est déconnecté sur desk', en: 'Claude is disconnected on desk' } },
  { list: 'project_alerts', key: 'sys-alert-5', urgent: false, asks: true,
    item: { id: 5, repository_id: 9, display_name: 'ledger', kind: 'human_version_modified', base_version: 1, new_version: 2, actor_label: 'lee', created_at: at },
    choices: ['keep', 'restore'].map((action) => post('/api/v3/ui/projects/alerts/5/resolve', { action })),
    title: { fr: 'lee a modifié ta version de la fiche (v1 → v2)', en: 'lee modified your version of the sheet (v1 → v2)' } },
  { list: 'compactions', key: 'sys-compaction-6', urgent: false, asks: true,
    item: { id: 6, handle: 'lee', session_role: 'Analyst', requested_on: at },
    choices: ['done', 'cancelled'].map((state) => post('/api/v3/ui/actions/6/close', { state })),
    title: { fr: 'Analyst demande à compacter son contexte', en: 'Analyst asks to compact its context' } },
  { list: 'join_requests', key: 'sys-join-7', urgent: false, asks: true,
    item: { id: 7, thread_id: 3, thread_subject: 'Ledger', who: 'lee@desk', ref: 'lee@desk', reason: 'help', requested_on: at },
    choices: [post('/api/v3/ui/threads/3/participants', { agent: 'lee@desk', history: true }),
      post('/api/v3/ui/join-requests/7/reject', {}), post('/api/v3/ui/join-requests/7/dismiss', {})],
    title: { fr: /demande à entrer dans « Ledger »$/, en: /asks to join “Ledger”$/ } },
  { list: 'enrollments', key: 'sys-enrollment-ABCD', urgent: false, asks: true,
    item: { user_code: 'ABCD', kind: 'machine', machine: 'desk', requested_at: at }, choices: [],
    link: '/enrollments', title: { fr: /./, en: /./ } },
  { list: 'new_logins', key: 'sys-login-8', urgent: false, asks: false,
    item: { id: 8, ip: '203.0.113.1', at }, choices: [], link: '/logins',
    seen: '/api/v3/ui/logins/8/seen', title: { fr: /./, en: /./ } },
  { list: 'factor_changes', key: 'sys-factor-9', urgent: false, asks: false,
    item: { id: 9, kind: 'passkey', action: 'added', origin: 'public', at }, choices: [], link: '/logins',
    seen: '/api/v3/ui/auth-factors/alerts/9/seen', title: { fr: /./, en: /./ } },
  { list: 'launch_refusals', key: 'sys-launch_refusal-10', urgent: false, asks: false,
    item: { id: 10, kind: 'auto_launch', machine: 'desk', machine_id: 4, session: null, reason: 'Refused', occurred_at: at }, choices: [],
    seen: '/api/v3/ui/launch-refusals/10/seen',
    title: { fr: 'Lancement automatique refusé', en: 'Automatic launch refused' } },
  { list: 'launch_consents', key: 'sys-consent-4:claude', urgent: false, asks: false,
    item: { machine_id: 4, machine: 'desk', tool: 'claude', kind: 'unknown' }, choices: [], title: { fr: /./, en: /./ } },
];

test('each kind is one card: its title in both languages, its answers and whether it expects one', () => {
  try {
    for (const lang of ['fr', 'en']) {
      setAppLanguage(lang);
      for (const c of CASES) {
        const views = systemViews({ [c.list]: [c.item] }, names);
        assert.equal(views.length, 1, c.list);
        const view = views[0];
        assert.equal(view.key, c.key);
        assert.equal(view.urgent, c.urgent, `${c.list} urgent`);
        assert.equal(view.asks, c.asks, `${c.list} asks`);
        assert.deepEqual(view.choices.map((o) => post(o.path, o.body)), c.choices, c.list);
        assert.equal(view.link?.href, c.link, `${c.list} link`);
        assert.equal(view.seen?.path, c.seen, `${c.list} seen`);
        const title = c.title[lang];
        if (title instanceof RegExp) assert.match(view.title, title);
        else assert.equal(view.title, title);
        assert.ok(![view.title, ...view.lines].join(' ').match(/\b(sys|pt)\.[a-z_]+/), `${c.list}: no raw key`);
        assert.ok(view.choices.every((o) => o.label && !o.label.startsWith('pt.')), `${c.list}: labels`);
      }
    }
  } finally { setAppLanguage('fr'); }
});

test('a dispute left unanswered has nothing to restore, and a refusal may carry a reason', () => {
  const [alert] = systemViews({ project_alerts: [{ id: 5, repository_id: 9, kind: 'dispute_unanswered', base_version: 1, new_version: 2 }] }, names);
  assert.deepEqual(alert.choices.map((c) => c.id), ['keep']);
  const [join] = systemViews({ join_requests: [{ id: 7, thread_id: 3, ref: 'a@b', who: 'a@b' }] }, names);
  assert.equal(join.choices[1].reason.field, 'reason');
  assert.equal(join.choices[0].reason, undefined);
  assert.ok(join.choices.every((c) => c.detail && !c.detail.startsWith('sys.')), 'each answer says what it does');
  assert.equal(join.lines.length, 0, 'no paragraph explains the answers');
});
