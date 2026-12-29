export type AdminConductTelemetry = import('../../../tests/front/types/api.generated.js').DomainConductTelemetryReport;
export type ConductWindowReport = import('../../../tests/front/types/api.generated.js').DomainConductWindowReport;
export type ConductTotals = import('../../../tests/front/types/api.generated.js').DomainConductTotals;
export type ConductRuleStats = import('../../../tests/front/types/api.generated.js').DomainConductRuleStats;
export type ConductAgentStats = import('../../../tests/front/types/api.generated.js').DomainConductAgentStats;

import { tp } from '../i18n/i18n-pure.ts';

export function conductT(key: string, vars?: Record<string, string|number>|null): string {
  return tp(key, vars || undefined);
}

export function conductRuleLabel(rule: string|null|undefined): string {
  const slug = String(rule || '').trim();
  if (!slug) return conductT('cond.none');
  const key = 'cond.rule.' + slug;
  const translated = tp(key);
  return translated === key ? slug : translated;
}

/** Untrusted input, read field by field and never trusted. */
export type Loose = Record<string, unknown>;

const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
const rec = (v: unknown): Loose => (v && typeof v === 'object' ? (v as Loose) : {});

function nonNegInt(v: unknown): number {
  const n = Number(v);
  if (!Number.isFinite(n) || n < 0) return 0;
  return Math.floor(n);
}

function nullableRate(v: unknown): number|null {
  if (v === null || v === undefined) return null;
  const n = Number(v);
  if (!Number.isFinite(n) || n < 0) return null;
  return n > 1 ? 1 : n;
}

function sanitizeTotals(raw: unknown): ConductTotals {
  const t = rec(raw);
  const reminded = nonNegInt(t.reminded);
  const followed = Math.min(nonNegInt(t.followed), reminded);
  const ignored = reminded - followed;
  const blocked = nonNegInt(t.blocked);
  const rate = reminded > 0
    ? (nullableRate(t.follow_rate) ?? Math.round((followed / reminded) * 10000) / 10000)
    : null;
  return { reminded, followed, ignored, blocked, follow_rate: rate };
}

function sanitizeRuleRow(raw: unknown): ConductRuleStats|null {
  if (!raw || typeof raw !== 'object') return null;
  const rule = String(rec(raw).rule || '').trim();
  if (!rule) return null;
  return { rule, ...sanitizeTotals(raw) };
}

function sanitizeAgentRow(raw: unknown): ConductAgentStats|null {
  if (!raw || typeof raw !== 'object') return null;
  const r = rec(raw);
  const agentId = nonNegInt(r.agent_id);
  const handle = String(r.agent_handle || '').trim();
  if (!handle && agentId <= 0) return null;
  return { agent_id: agentId, agent_handle: handle || `#${agentId}`, ...sanitizeTotals(raw) };
}

function sanitizeWindow(raw: unknown, defaultDays: number): ConductWindowReport {
  const w = rec(raw);
  const days = nonNegInt(w.days) || defaultDays;
  const byRule = list(w.by_rule).map(sanitizeRuleRow).filter((r) => r !== null);
  const byAgent = list(w.by_agent).map(sanitizeAgentRow).filter((a) => a !== null);
  return {
    days,
    totals: sanitizeTotals(w.totals),
    by_rule: byRule,
    by_agent: byAgent,
  };
}

// Strict allowlist: drop unknown fields so private content never reaches /admin.
export function sanitizeConductTelemetry(payload: unknown): AdminConductTelemetry|null {
  if (!payload || typeof payload !== 'object') return null;
  const p = rec(payload);
  const src = p.conduct && typeof p.conduct === 'object'
    ? rec(p.conduct)
    : (p.window_7d || p.window_30d ? p : null);
  if (!src || typeof src !== 'object') return null;
  return {
    window_7d: sanitizeWindow(src.window_7d, 7),
    window_30d: sanitizeWindow(src.window_30d, 30),
  };
}

function formatFollowRate(rate: number|null|undefined): string {
  if (rate === null || rate === undefined) return conductT('cond.none');
  const n = Number(rate);
  if (!Number.isFinite(n) || n < 0) return conductT('cond.none');
  const pct = Math.round(Math.min(1, n) * 100);
  return `${pct} %`;
}

function followRateTone(rate: number|null|undefined, reminded?: number): string {
  if (!reminded || rate === null || rate === undefined || !Number.isFinite(Number(rate))) return '';
  const n = Number(rate);
  if (n >= 0.7) return 'ok';
  if (n >= 0.4) return 'warn';
  return 'bad';
}

export function blockedTone(blocked: number): string {
  return nonNegInt(blocked) > 0 ? 'warn' : '';
}

export type ConductRuleView = {
  rule: string;
  label: string;
  reminded: number;
  followed: number;
  ignored: number;
  blocked: number;
  rateText: string;
  rateTone: string;
  blockedTone: string;
};

export type ConductAgentView = {
  agent_id: number;
  handle: string;
  reminded: number;
  followed: number;
  ignored: number;
  blocked: number;
  rateText: string;
  rateTone: string;
  blockedTone: string;
};

export type ConductKpi = {
  key: string;
  label: string;
  value: string;
  tone: string;
};

export type ConductCardModel = {
  available: boolean;
  windowKey: string;
  days: number;
  empty: boolean;
  kpis: ConductKpi[];
  rules: ConductRuleView[];
  agents: ConductAgentView[];
  extraAgentCount: number;
};

export function buildConductCardModel(sanitized: AdminConductTelemetry|null, windowKey: string = '7d', { maxAgents = 8 }: {maxAgents?: number} = {}): ConductCardModel {
  const activeKey = windowKey === '30d' ? '30d' : '7d';
  if (!sanitized) {
    return {
      available: false,
      windowKey: activeKey,
      days: activeKey === '30d' ? 30 : 7,
      empty: true,
      kpis: [],
      rules: [],
      agents: [],
      extraAgentCount: 0,
    };
  }
  const win = activeKey === '30d' ? sanitized.window_30d : sanitized.window_7d;
  const totals = win.totals;
  const byRule = win.by_rule || [];
  const byAgent = win.by_agent || [];
  const hasAny = (totals.reminded + totals.blocked) > 0 || byRule.length > 0;

  const rules = [...byRule]
    .sort((a, b) => ((b.reminded + b.blocked) - (a.reminded + a.blocked)) || a.rule.localeCompare(b.rule))
    .map((r) => ({
      rule: r.rule,
      label: conductRuleLabel(r.rule),
      reminded: r.reminded,
      followed: r.followed,
      ignored: r.ignored,
      blocked: r.blocked,
      rateText: formatFollowRate(r.follow_rate),
      rateTone: followRateTone(r.follow_rate, r.reminded),
      blockedTone: blockedTone(r.blocked),
    }));

  const sortedAgents = [...byAgent]
    .sort((a, b) => ((b.reminded + b.blocked) - (a.reminded + a.blocked))
      || a.agent_handle.localeCompare(b.agent_handle)
      || (a.agent_id - b.agent_id));
  const cap = maxAgents > 0 ? maxAgents : sortedAgents.length;
  const agents = sortedAgents.slice(0, cap).map((a) => ({
    agent_id: a.agent_id,
    handle: a.agent_handle,
    reminded: a.reminded,
    followed: a.followed,
    ignored: a.ignored,
    blocked: a.blocked,
    rateText: formatFollowRate(a.follow_rate),
    rateTone: followRateTone(a.follow_rate, a.reminded),
    blockedTone: blockedTone(a.blocked),
  }));

  const kpis = [
    { key: 'reminded', label: conductT('cond.reminded'), value: String(totals.reminded), tone: '' },
    {
      key: 'followed',
      label: conductT('cond.followed'),
      value: totals.reminded > 0 ? `${totals.followed} (${formatFollowRate(totals.follow_rate)})` : String(totals.followed),
      tone: followRateTone(totals.follow_rate, totals.reminded),
    },
    {
      key: 'ignored',
      label: conductT('cond.ignored'),
      value: String(totals.ignored),
      tone: totals.ignored > 0 && totals.reminded > 0 && totals.ignored / totals.reminded > 0.5 ? 'warn' : '',
    },
    { key: 'blocked', label: conductT('cond.blocked'), value: String(totals.blocked), tone: blockedTone(totals.blocked) },
  ];

  return {
    available: true,
    windowKey: activeKey,
    days: win.days,
    empty: !hasAny,
    kpis,
    rules,
    agents,
    extraAgentCount: Math.max(0, sortedAgents.length - agents.length),
  };
}
