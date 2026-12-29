export type AdminCommandsTelemetry = import('../../../tests/front/types/api.generated.js').DomainCommandUsageReport;

export type SanitizedCommandWindow = {
  days: number;
  by_command: Array<{command: string, uses: number, refused: number, errors: number, top_error: string, usage_reasons: Array<{reason: string, name: string, uses: number}>, p50_ms: number, p95_ms: number}>;
  by_agent: Array<{agent_id: number, handle: string, uses: number, refused: number, errors: number}>;
};

import { tp } from '../i18n/i18n-pure.ts';
import { decimalMark } from '../core/formats-pure.ts';

// Suppress failure-rate tone below this count to avoid small-sample noise.
export const MIN_USES_FOR_RATE = 20;

export function commandsT(key: string, vars?: Record<string, string|number>|null): string {
  return tp(key, vars || undefined);
}

const SLUG = /^[a-z0-9][a-z0-9_-]{0,63}$/;

/** Untrusted input: read field by field, never trusted. */
export type Loose = Record<string, unknown>;

const rec = (v: unknown): Loose => (v && typeof v === 'object' ? (v as Loose) : {});
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
const slug = (v: unknown): string => (typeof v === 'string' && SLUG.test(v) ? v : '');

function count(v: unknown): number {
  const n = Number(v);
  return Number.isFinite(n) && n > 0 ? Math.floor(n) : 0;
}

function totals(raw: unknown): {uses: number, refused: number, errors: number} {
  const r = rec(raw);
  const uses = count(r.uses);
  return {
    uses,
    refused: Math.min(count(r.refused), uses),
    errors: Math.min(count(r.errors), uses),
  };
}

function sanitizeWindow(raw: unknown, days: number): SanitizedCommandWindow {
  const w = rec(raw);
  return {
    days,
    by_command: list(w.by_command).map((c) => {
      const r = rec(c);
      const first = rec(list(r.top_errors)[0]);
      return {
        command: slug(r.command),
        ...totals(r),
        top_error: slug(first.error),
        usage_reasons: list(r.usage_reasons).map((u) => {
          const x = rec(u);
          return { reason: slug(x.reason), name: slug(x.name), uses: count(x.uses) };
        }).filter((x) => x.reason && x.uses),
        p50_ms: count(r.p50_ms),
        p95_ms: count(r.p95_ms),
      };
    }).filter((c) => c.command && c.uses),
    by_agent: list(w.by_agent).map((a) => {
      const r = rec(a);
      return {
        agent_id: count(r.agent_id),
        handle: String(r.agent_handle || '').trim(),
        ...totals(r),
      };
    }).filter((a) => a.handle && a.uses),
  };
}

export function sanitizeCommandUsage(payload: unknown): {window_7d: SanitizedCommandWindow, window_30d: SanitizedCommandWindow}|null {
  const src = rec(payload).commands;
  if (!src || typeof src !== 'object') return null;
  const s = rec(src);
  return { window_7d: sanitizeWindow(s.window_7d, 7), window_30d: sanitizeWindow(s.window_30d, 30) };
}

const decimal = (n: number): string => {
  const txt = n < 10 ? String(Math.round(n * 10) / 10) : String(Math.round(n));
  return decimalMark(txt);
};

export function formatMs(ms: number): string {
  if (!ms) return '—';
  if (ms < 1000) return `${ms} ms`;
  return ms < 60000 ? `${decimal(ms / 1000)} s` : `${decimal(ms / 60000)} min`;
}

// Rare failures (< 1 %) never round down to "0 %".
export function formatFailures(errors: number, uses: number): string {
  if (!uses) return '—';
  if (!errors) return '0 %';
  const pct = (errors / uses) * 100;
  return pct < 1 ? '< 1 %' : `${Math.round(pct)} %`;
}

function failureTone(errors: number, uses: number): string {
  if (uses < MIN_USES_FOR_RATE) return '';
  if (errors / uses >= 0.2) return 'bad';
  return errors / uses >= 0.05 ? 'warn' : '';
}

function reasonLines(rows: Array<{reason: string, name: string, uses: number}>): Array<{label: string, uses: number, names: string}> {
  const byReason: Map<string, {uses: number, names: Array<{name: string, uses: number}>}> = new Map();
  for (const r of rows) {
    const group = byReason.get(r.reason) || { uses: 0, names: [] };
    group.uses += r.uses;
    if (r.name) group.names.push({ name: r.name, uses: r.uses });
    byReason.set(r.reason, group);
  }
  return [...byReason].sort((a, b) => b[1].uses - a[1].uses || a[0].localeCompare(b[0]))
    .map(([reason, group]) => {
      const key = 'cmd.reason_' + reason;
      const label = commandsT(key);
      return {
        label: label === key ? reason : label,
        uses: group.uses,
        names: group.names.sort((a, b) => b.uses - a.uses || a.name.localeCompare(b.name))
          .map((n) => `${n.name} ×${n.uses}`).join(', '),
      };
    });
}

const shown = (x: {uses: number, errors: number, refused: number}) => ({
  uses: x.uses,
  refused: x.refused,
  failures: formatFailures(x.errors, x.uses),
  tone: failureTone(x.errors, x.uses),
});

export type CardCommand = {
  command: string;
  uses: number;
  refused: number;
  failures: string;
  tone: string;
  error: string;
  reasons: Array<{label: string, uses: number, names: string}>;
  p50: string;
  p95: string;
};

export type CardAgent = {
  handle: string;
  uses: number;
  refused: number;
  failures: string;
  tone: string;
};

export type CommandsCardModel = {
  available: boolean;
  empty: boolean;
  days: number;
  commands: CardCommand[];
  extraCommands: number;
  active: CardAgent[];
  failing: CardAgent[];
};

const byUses = (a: {uses: number}, b: {uses: number}): number => b.uses - a.uses;

export function buildCommandsCardModel(sanitized: {window_7d: SanitizedCommandWindow, window_30d: SanitizedCommandWindow}|null, windowKey: string = '7d', { maxCommands = 15, maxAgents = 5 }: {maxCommands?: number, maxAgents?: number} = {}): CommandsCardModel {
  const key = windowKey === '30d' ? '30d' : '7d';
  const win = sanitized && (key === '30d' ? sanitized.window_30d : sanitized.window_7d);
  if (!win) {
    return { available: false, empty: true, days: key === '30d' ? 30 : 7,
      commands: [], extraCommands: 0, active: [], failing: [] };
  }
  const commands = [...win.by_command].sort((a, b) => byUses(a, b) || a.command.localeCompare(b.command));
  const agents = [...win.by_agent].sort((a, b) => byUses(a, b) || a.handle.localeCompare(b.handle));
  const failing = agents.filter((a) => a.errors && a.uses >= MIN_USES_FOR_RATE)
    .sort((a, b) => (b.errors / b.uses) - (a.errors / a.uses) || byUses(a, b));
  const line = (a: {handle: string, uses: number, errors: number, refused: number}) => ({ handle: a.handle, ...shown(a) });
  return {
    available: true,
    empty: !commands.length,
    days: win.days,
    commands: commands.slice(0, maxCommands).map((c) => ({
      command: c.command === 'unknown' ? commandsT('cmd.unknown') : c.command,
      ...shown(c),
      error: c.top_error === 'usage' ? commandsT('cmd.error_usage') : c.top_error || '—',
      reasons: reasonLines(c.usage_reasons),
      p50: formatMs(c.p50_ms),
      p95: formatMs(c.p95_ms),
    })),
    extraCommands: Math.max(0, commands.length - maxCommands),
    active: agents.slice(0, maxAgents).map(line),
    failing: failing.slice(0, maxAgents).map(line),
  };
}
