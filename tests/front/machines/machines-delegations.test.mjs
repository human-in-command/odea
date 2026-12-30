import assert from 'node:assert/strict';
import { test } from 'node:test';

import * as D from '../../../web/js/machines/machines-delegations-pure.ts';
import { toolRows } from '../../../web/js/machines/machines-board-pure.ts';
import * as I from '../../../web/js/i18n/i18n-pure.ts';
import { getInstanceTimeZone, setInstanceTimeZone } from '../../../web/js/core/formats-pure.ts';
import { toLocalField } from '../../../web/js/core/layout-pure.ts';

const NOW_MS = Date.parse('2026-12-30T10:00:00Z');

test('closed lists and status capabilities match the domain contract', () => {
  assert.deepEqual(D.DELEGATION_KINDS, ['accept_free_tool']);
  assert.deepEqual(D.DELEGATION_STATUSES, ['active', 'expired', 'withdrawn']);
  assert.equal(D.isDelegationKind('accept_free_tool'), true);
  assert.equal(D.isDelegationKind('other'), false);
  assert.equal(D.isDelegationStatus('active'), true);
  assert.equal(D.isDelegationStatus('expired'), true);
  assert.equal(D.isDelegationStatus('withdrawn'), true);
  assert.equal(D.isDelegationStatus('pending'), false);
  assert.equal(D.canEditDelegation({ status: 'active' }), true);
  assert.equal(D.canEditDelegation({ status: 'expired' }), true);
  assert.equal(D.canEditDelegation({ status: 'withdrawn' }), false);
  assert.equal(D.canWithdrawDelegation({ status: 'active' }), true);
  assert.equal(D.canWithdrawDelegation({ status: 'expired' }), false);
  assert.equal(D.canWithdrawDelegation({ status: 'withdrawn' }), false);
});

test('kind and status labels localize in English and French without leaving residual language', () => {
  const prevLang = I.currentAppLanguage();
  try {
    I.setAppLanguage('en');
    assert.equal(D.delegationKindLabel('accept_free_tool'), 'Accept free tool');
    assert.equal(D.delegationStatusLabel('active'), 'Active');
    assert.equal(D.delegationStatusLabel('expired'), 'Expired');
    assert.equal(D.delegationStatusLabel('withdrawn'), 'Withdrawn');
    assert.equal(D.delegationStatusLabel('custom_code'), 'custom_code');

    I.setAppLanguage('fr');
    assert.equal(D.delegationKindLabel('accept_free_tool'), 'Accepter un outil gratuit');
    assert.equal(D.delegationStatusLabel('active'), 'Active');
    assert.equal(D.delegationStatusLabel('expired'), 'Expirée');
    assert.equal(D.delegationStatusLabel('withdrawn'), 'Retirée');
  } finally {
    I.setAppLanguage(prevLang);
  }
});

test('expiry bounds, presets, and 30-day validation enforce server rules', () => {
  const prevTz = getInstanceTimeZone();
  try {
    setInstanceTimeZone('UTC');
    const bounds = D.delegationExpiryBounds(NOW_MS);
    assert.equal(bounds.minLocal, '2026-12-30T10:01');
    assert.equal(bounds.defaultLocal, '2027-01-06T10:00');
    assert.equal(bounds.maxLocal, '2027-01-29T09:59');

    for (const days of D.DELEGATION_PRESET_DAYS) {
      const preset = D.presetExpiryLocal(NOW_MS, days);
      const checked = D.validateDelegationExpiry(preset, NOW_MS);
      assert.equal(checked.ok, true, `preset ${days}d must validate`);
    }

    assert.deepEqual(D.validateDelegationExpiry('', NOW_MS), { ok: false, errorKey: 'machines.delegation_err_expiry_required' });
    assert.deepEqual(D.validateDelegationExpiry('not-a-date', NOW_MS), { ok: false, errorKey: 'machines.delegation_err_expiry_invalid' });
    assert.deepEqual(D.validateDelegationExpiry('2026-12-30T10:00', NOW_MS), { ok: false, errorKey: 'machines.delegation_err_expiry_past' });
    assert.deepEqual(D.validateDelegationExpiry('2026-12-29T10:00', NOW_MS), { ok: false, errorKey: 'machines.delegation_err_expiry_past' });
    assert.deepEqual(D.validateDelegationExpiry('2027-01-29T10:01', NOW_MS), { ok: false, errorKey: 'machines.delegation_err_expiry_max' });
    assert.deepEqual(D.validateDelegationExpiry('2027-01-29T10:00', NOW_MS), { ok: true, value: '2027-01-29T10:00:00Z' });
  } finally {
    setInstanceTimeZone(prevTz);
  }
});

test('buildCreateDelegationPayload validates all fields and normalizes machine_ids', () => {
  const prevTz = getInstanceTimeZone();
  try {
    setInstanceTimeZone('UTC');
    assert.deepEqual(
      D.buildCreateDelegationPayload({ agent: ' ', machineIds: [1], expiresLocal: '2027-01-05T10:00', nowMs: NOW_MS }),
      { ok: false, errorKey: 'machines.delegation_err_agent_required' },
    );
    assert.deepEqual(
      D.buildCreateDelegationPayload({ agent: 'worker@laptop', kind: 'bogus', machineIds: [1], expiresLocal: '2027-01-05T10:00', nowMs: NOW_MS }),
      { ok: false, errorKey: 'machines.delegation_err_kind_invalid' },
    );
    assert.deepEqual(
      D.buildCreateDelegationPayload({ agent: 'worker@laptop', machineIds: [0, -2], expiresLocal: '2027-01-05T10:00', nowMs: NOW_MS }),
      { ok: false, errorKey: 'machines.delegation_err_machines_required' },
    );
    assert.deepEqual(
      D.buildCreateDelegationPayload({ agent: ' worker@laptop ', machineIds: [5, 2, 5, '3'], expiresLocal: '2027-01-05T10:00', nowMs: NOW_MS }),
      {
        ok: true,
        value: {
          agent: 'worker@laptop',
          kind: 'accept_free_tool',
          machine_ids: [2, 3, 5],
          expires_at: '2027-01-05T10:00:00Z',
        },
      },
    );
  } finally {
    setInstanceTimeZone(prevTz);
  }
});

test('buildUpdateDelegationPayload blocks withdrawn grants and emits minimal diffs', () => {
  const prevTz = getInstanceTimeZone();
  try {
    setInstanceTimeZone('UTC');
    const active = {
      status: 'active',
      machines: [{ id: 2, name: 'box-b' }, { id: 1, name: 'box-a' }],
      expires_at: '2027-01-05T10:00:00Z',
    };
    const sameExpiry = toLocalField(active.expires_at);
    assert.deepEqual(
      D.buildUpdateDelegationPayload({ ...active, status: 'withdrawn' }, { machineIds: [1], expiresLocal: sameExpiry, nowMs: NOW_MS }),
      { ok: false, errorKey: 'machines.delegation_err_already_withdrawn' },
    );
    assert.deepEqual(
      D.buildUpdateDelegationPayload(active, { machineIds: [], expiresLocal: sameExpiry, nowMs: NOW_MS }),
      { ok: false, errorKey: 'machines.delegation_err_machines_required' },
    );
    assert.deepEqual(
      D.buildUpdateDelegationPayload(active, { machineIds: [2, 1], expiresLocal: sameExpiry, nowMs: NOW_MS }),
      { ok: true, changed: false, payload: {} },
    );
    assert.deepEqual(
      D.buildUpdateDelegationPayload(active, { machineIds: [1, 3], expiresLocal: sameExpiry, nowMs: NOW_MS }),
      { ok: true, changed: true, payload: { machine_ids: [1, 3] } },
    );
    assert.deepEqual(
      D.buildUpdateDelegationPayload(active, { machineIds: [1, 2], expiresLocal: '2027-01-10T12:30', nowMs: NOW_MS }),
      { ok: true, changed: true, payload: { expires_at: '2027-01-10T12:30:00Z' } },
    );
    const expired = {
      status: 'expired',
      machines: [{ id: 1, name: 'box-a' }],
      expires_at: '2026-12-20T10:00:00Z',
    };
    assert.deepEqual(
      D.buildUpdateDelegationPayload(expired, { machineIds: [1, 2], expiresLocal: toLocalField(expired.expires_at), nowMs: NOW_MS }),
      { ok: false, errorKey: 'machines.delegation_err_expiry_past' },
    );
    assert.deepEqual(
      D.buildUpdateDelegationPayload(expired, { machineIds: [1], expiresLocal: '2027-01-02T10:00', nowMs: NOW_MS }),
      { ok: true, changed: true, payload: { expires_at: '2027-01-02T10:00:00Z' } },
    );
    const soonExpiringActive = {
      status: 'active',
      machines: [{ id: 1, name: 'box-a' }],
      expires_at: '2026-12-30T10:00:45Z',
    };
    const soonNowMs = Date.parse('2026-12-30T10:00:15Z');
    assert.deepEqual(
      D.buildUpdateDelegationPayload(soonExpiringActive, {
        machineIds: [1, 2],
        expiresLocal: toLocalField(soonExpiringActive.expires_at),
        nowMs: soonNowMs,
      }),
      { ok: true, changed: true, payload: { machine_ids: [1, 2] } },
    );
  } finally {
    setInstanceTimeZone(prevTz);
  }
});

test('delegationAgentOptions merges personal agents across sources and excludes humans and gateways', () => {
  const candidates = {
    sessions: [
      { handle: 'ops@box-b', name: 'ops', machine: 'box-b', agent_type: 'claude' },
      { handle: 'alice@odea', name: 'alice', machine: 'odea', agent_type: 'human' },
      { handle: 'guest@gw', name: 'guest', machine: 'gw', agent_type: 'gateway' },
    ],
    agents: [
      { handle: 'worker@box-a', name: 'worker', machine: 'box-a', agent_type: 'codex' },
      { handle: 'OPS@BOX-B', name: 'OPS', machine: 'BOX-B', agent_type: 'claude' },
    ],
  };
  const machines = [
    {
      mine: true,
      machine: 'box-c',
      sessions: [
        { handle: 'builder@box-c', name: 'builder', machine: 'box-c', agent_type: 'gemini' },
        { handle: 'alice@odea', name: 'alice', machine: 'odea', agent_type: 'human' },
      ],
    },
    {
      mine: false,
      machine: 'shared-box',
      sessions: [{ handle: 'other@shared-box', name: 'other', machine: 'shared-box', agent_type: 'codex' }],
    },
  ];
  const delegations = [
    { agent: { id: 9, handle: 'alpha@box-a', name: 'alpha', machine: 'box-a' } },
  ];
  assert.deepEqual(
    D.delegationAgentOptions(candidates, machines, delegations).map((a) => a.handle),
    ['alpha@box-a', 'builder@box-c', 'ops@box-b', 'worker@box-a'],
  );
});

test('delegationMachineOptions keeps only active non-retired owned machines', () => {
  const cols = [
    { id: 3, name: 'server-b', mine: true, health: 'live', host: { kind: 'machine' }, token: null },
    { id: 1, name: 'laptop-a', mine: true, health: 'away', host: { kind: 'machine' }, token: { is_operator: false, retired_at: null } },
    { id: 2, name: 'peer-box', mine: false, health: 'live', host: { kind: 'machine' }, token: null },
    { id: 4, name: 'app-box', mine: true, health: 'live', host: { kind: 'application' }, token: null },
    { id: 5, name: 'op-token', mine: true, health: 'live', host: null, token: { is_operator: true, retired_at: null } },
    { id: 6, name: 'retired-box', mine: true, health: 'away', host: null, token: { is_operator: false, retired_at: '2026-12-01T00:00:00Z' } },
  ];
  assert.deepEqual(
    D.delegationMachineOptions(cols),
    [
      { id: 1, name: 'laptop-a', health: 'away' },
      { id: 3, name: 'server-b', health: 'live' },
    ],
  );
});

test('sortDelegations orders active soonest-first, then expired, then withdrawn, and tallies counts', () => {
  const items = [
    { id: 1, status: 'withdrawn', expires_at: '2027-01-10T00:00:00Z', withdrawn_at: '2026-12-28T09:00:00Z' },
    { id: 2, status: 'active', expires_at: '2027-01-15T00:00:00Z', withdrawn_at: null },
    { id: 3, status: 'expired', expires_at: '2026-12-25T00:00:00Z', withdrawn_at: null },
    { id: 4, status: 'active', expires_at: '2027-01-02T00:00:00Z', withdrawn_at: null },
    { id: 5, status: 'withdrawn', expires_at: '2027-01-05T00:00:00Z', withdrawn_at: '2026-12-29T18:00:00Z' },
    { id: 6, status: 'expired', expires_at: '2026-12-29T00:00:00Z', withdrawn_at: null },
  ];
  assert.deepEqual(D.sortDelegations(items).map((x) => x.id), [4, 2, 6, 3, 5, 1]);
  assert.deepEqual(D.delegationCounts(items), { total: 6, active: 2, expired: 2, withdrawn: 2 });
});

test('formatToolDecisionTrace shows server decided_by and decided_at verbatim without fabricating owner name', () => {
  const prevLang = I.currentAppLanguage();
  const prevTz = getInstanceTimeZone();
  try {
    setInstanceTimeZone('UTC');
    I.setAppLanguage('en');
    const traceEn = D.formatToolDecisionTrace({
      state: 'confirmed',
      decidedBy: 'worker@laptop#ab12c',
      decidedAt: '2026-12-30T09:15:00Z',
    });
    assert.ok(traceEn);
    assert.equal(traceEn.decidedBy, 'worker@laptop#ab12c');
    assert.ok(traceEn.text.startsWith('Accepted by worker@laptop#ab12c · '));
    assert.ok(traceEn.decidedAtText && traceEn.decidedAtText.length > 0);

    const noDate = D.formatToolDecisionTrace({ state: 'on', decidedBy: 'worker@laptop#ab12c', decidedAt: null });
    assert.deepEqual(noDate, { text: 'Accepted by worker@laptop#ab12c', decidedBy: 'worker@laptop#ab12c', decidedAtText: null });

    assert.equal(D.formatToolDecisionTrace({ state: 'confirmed', decidedBy: '', decidedAt: '2026-12-30T09:15:00Z' }), null);
    assert.equal(D.formatToolDecisionTrace({ state: 'confirmed', decidedBy: null, decidedAt: '2026-12-30T09:15:00Z' }), null);
    assert.equal(D.formatToolDecisionTrace({ state: 'excluded', decidedBy: 'alice', decidedAt: '2026-12-30T09:15:00Z' }), null);
    assert.equal(D.formatToolDecisionTrace({ state: 'detected', decidedBy: 'worker@laptop#ab12c', decidedAt: '2026-12-30T09:15:00Z' }), null);

    I.setAppLanguage('fr');
    const traceFr = D.formatToolDecisionTrace({
      state: 'confirmed',
      decidedBy: 'worker@laptop#ab12c',
      decidedAt: '2026-12-30T09:15:00Z',
    });
    assert.ok(traceFr && traceFr.text.startsWith('Accepté par worker@laptop#ab12c · '));
  } finally {
    I.setAppLanguage(prevLang);
    setInstanceTimeZone(prevTz);
  }
});

test('toolRows propagates decidedBy and decidedAt onto BoardToolCell', () => {
  const columns = [{ id: 1, mine: true, host: { id: 1, machine: 'box-a' } }];
  const toolsOf = () => [{
    outil: 'codex',
    etat: 'confirmed',
    version: '1.2.3',
    deprecie: false,
    decidedBy: 'worker@box-a#xy99z',
    decidedAt: '2026-12-30T08:00:00Z',
  }];
  const rows = toolRows(columns, toolsOf);
  assert.equal(rows.length, 1);
  const cell = rows[0].cells.get(1);
  assert.equal(cell.state, 'on');
  assert.equal(cell.decidedBy, 'worker@box-a#xy99z');
  assert.equal(cell.decidedAt, '2026-12-30T08:00:00Z');
});
