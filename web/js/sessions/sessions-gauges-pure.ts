import type { SessionMetrics, SessionLine } from './session-row-pure.ts';
import type { HibernationProbe } from './warm-hibernate-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { decimalMark } from '../core/formats-pure.ts';
import { isHibernatedSession } from './warm-hibernate-pure.ts';

export type { SessionMetrics, SessionLine, HibernationProbe };

export type ContextRow = HibernationProbe & {session_id?: number, metrics?: SessionMetrics|null, compaction_requested?: unknown};

export const GAUGE_THRESHOLD = Object.freeze({ haut: 85, moyen: 50 });

// 85 itself does not trigger an alert ("beyond 85%").
export const ALERT_THRESHOLD = GAUGE_THRESHOLD.haut;

export function ringLevel(p: number|null|undefined): string {
  if (p == null || !Number.isFinite(Number(p))) return 'inconnu';
  return p > ALERT_THRESHOLD ? 'haut' : p >= GAUGE_THRESHOLD.moyen ? 'moyen' : 'bas';
}

export function maxText(n: number|null|undefined): string|null {
  const v = Number(n);
  if (!Number.isFinite(v) || v <= 0) return null;
  if (v >= 1e6) return decimalMark(`${Math.round(v / 1e5) / 10} M`);
  return `${Math.round(v / 1e3)} k`;
}

export function measureState(m: SessionMetrics|null|undefined): string|null {
  if (!m) return null;
  if (m.state === 'failed') return 'echec';
  if (m.context_used == null) return 'non_mesuree';
  if (m.nature === 'cumulative') return 'cumul';
  if (m.value_stale) return 'perimee';
  if (m.percent == null) return m.context_max == null ? 'sans_fenetre' : 'depasse';
  return 'mesuree';
}

export function contextText(m: SessionMetrics|null): string {
  const e = measureState(m);
  if (e == null || e === 'non_mesuree') return '—';
  if (e === 'echec') return tp('ss.ctx_fail');
  if (e === 'cumul') return tp('ss.ctx_unmeasurable');
  if (e === 'sans_fenetre' || e === 'depasse') return maxText(m?.context_used) ?? String(m?.context_used);
  return `${m?.percent} %`;
}

export function contextTitle(m: SessionMetrics|null): string {
  if (!m) return '';
  const l: string[] = [];
  if (m.state === 'failed') l.push(tp('ss.ctx_fail_reason', { raison: m.reason || tp('ss.ctx_unknown_reason') }));
  if (m.nature === 'cumulative') {
    l.push(tp('ss.ctx_cumul_tip'));
  }
  if (m.context_used != null && m.context_max != null && m.nature !== 'cumulative') {
    l.push(tp('ss.ctx_pct_of', { p: m.percent, max: maxText(m.context_max) }));
  }
  if (m.context_used != null && m.context_max == null) l.push(tp('ss.ctx_unknown_win'));
  if (m.context_used != null && m.context_max != null && m.percent == null
    && m.nature !== 'cumulative') l.push(tp('ss.ctx_over_win'));
  if (m.value_stale) l.push(tp('ss.ctx_stale'));
  return l.join(' · ');
}

// Hibernated session's pre-sleep measure is stale: never trigger a live alert (#1039).
export function contextTooLarge(s: SessionLine): boolean {
  const p = s && s.metrics && s.metrics.percent != null ? s.metrics.percent : null;
  return !s.ended_at && !isHibernatedSession(s) && p != null && p > ALERT_THRESHOLD;
}

export function contextPercent(x: {metrics?: SessionMetrics|null}|null|undefined): number|null {
  return x && x.metrics && x.metrics.percent != null ? x.metrics.percent : null;
}

export function contextAlerts<T extends ContextRow>(list: T[]|null|undefined, threshold: number = ALERT_THRESHOLD): T[] {
  // A hibernated session's measure predates its sleep: no live context alert (#1039).
  return (list || []).filter((x) => {
    const p = contextPercent(x);
    return p != null && p > threshold && x.compaction_requested == null && !isHibernatedSession(x);
  }).sort((a, b) => (contextPercent(b) ?? 0) - (contextPercent(a) ?? 0));
}
