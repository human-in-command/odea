export type LevelsPanelView = {
  accounts?: Array<LevelsPanelAccount>;
  levels?: Array<LevelsPanelLevel>;
  handoffs?: Array<LevelsPanelHandoff>;
  launches?: Array<LevelsPanelLaunch>;
  next_launch?: {level?: string, provider?: string, account_id?: number}|null;
};

export type LevelsPanelAccount = {
  id: number;
  provider: string;
  label: string;
  billing_tier: string;
  properties?: import('../../../tests/front/types/api.generated.js').DomainSubscriptionProperties|null;
  filling: number|null;
  trend_24h?: number|null;
  history?: Array<number|null>;
};

export type LevelsPanelLevel = {
  rank: number;
  reason: string;
  chosen: {tool: string, model: string, effort: string, provider: string, rank: number, tool_account_id?: number, account_id?: number}|null;
  candidates?: Array<{tool: string, model: string, effort: string, provider: string, reason: string, tool_account_id?: number, account_id?: number}>;
};

export type LevelsPanelHandoff = {
  at: string;
  name: string|null;
  trigger?: string;
  from?: {model: string, effort: string}|null;
  to?: {model: string, effort: string}|null;
  thread_id?: number|null;
  session_id?: number|null;
};

export type LevelsPanelLaunch = {
  at: string;
  name: string|null;
  level?: string|null;
  fallback?: boolean;
  model?: string|null;
  effort?: string|null;
  thread_id?: number|null;
  session_id?: number|null;
};

export type NameMap = Map<string|number, string>;

import { tp } from '../i18n/i18n-pure.ts';
import { briefLabel, sessionLevelInfo } from '../participants/model-pure.ts';
import { canonicalAccountName } from './account-quota-pure.ts';

const RE_EFFORT_SUFFIX = /-(low|medium|high|xhigh|max)$/i;

export const LIST_MAX = 8;

export function modelName(model: string|null|undefined, effort: string|null|undefined): string {
  let id = String(model || '').trim();
  if (!id) return '';
  id = id.slice(id.lastIndexOf('/') + 1);
  let eff = String(effort || '').trim().toLowerCase();
  const suffix = RE_EFFORT_SUFFIX.exec(id);
  if (suffix) {
    if (!eff) eff = suffix[1].toLowerCase();
    id = id.slice(0, suffix.index);
  }
  const glm = /^glm-(.+)$/i.exec(id);
  const name = glm ? `GLM ${glm[1]}` : briefLabel(id);
  return eff ? `${name} · ${eff}` : name;
}

export function accountName(provider: string, label: string|null|undefined, names: NameMap|null): string {
  const known = names ? names.get(provider) : undefined;
  return known || canonicalAccountName({ provider, label: label ?? undefined });
}

function levelLabel(level: number|string|null|undefined): string {
  const l = level == null ? null : sessionLevelInfo(level);
  return l ? l.label : '';
}

export function trendText(delta: number|null|undefined): string {
  if (delta == null || !Number.isFinite(Number(delta))) return '';
  const n = Math.round(Number(delta));
  if (n === 0) return '=';
  return n > 0 ? `↗ +${n}` : `↘ −${-n}`;
}

export function accountFilling(view: LevelsPanelView|null|undefined, id: string|number, provider: string|null = null): {filling: number|null, trend: string, history: Array<number|null>}|null {
  const accounts = (view && view.accounts) || [];
  const byId = typeof id === 'number' ? accounts.find((x) => x.id === id) : undefined;
  const prov = provider || (typeof id === 'string' ? id : null);
  const hasIdsForProv = prov != null && accounts.some((x) => x.provider === prov && x.id != null);
  const a = byId || (!hasIdsForProv && prov != null ? accounts.find((x) => x.provider === prov) : undefined);
  if (!a) return null;
  const history = a.history || [];
  if (history.filter((v) => v != null).length < 2) return null;
  return { filling: a.filling == null ? null : Math.round(a.filling), trend: trendText(a.trend_24h), history };
}

/** Null points break the line so gaps stay gaps. */
export function trendPaths(history: Array<number|null>|null, width: number, height: number): {line: string, area: string} {
  const pts = history || [];
  const top = Math.max(100, ...pts.filter((v) => v != null));
  const x = (i: number) => (pts.length > 1 ? (i * width) / (pts.length - 1) : width);
  const y = (v: number) => 1.5 + (height - 3) * (1 - v / top);
  const runs: number[][] = [];
  let run: number[]|null = null;
  pts.forEach((v: number|null, i) => {
    if (v == null) { run = null; return; }
    if (!run) { run = []; runs.push(run); }
    run.push(i);
  });
  const draw = (r: number[]) => r.map((i, k) => `${k ? 'L' : 'M'}${x(i).toFixed(1)} ${y(((pts[i]) as number)).toFixed(1)}`).join('');
  const drawn = runs.filter((r) => r.length > 1);
  return {
    line: drawn.map(draw).join(''),
    area: drawn.map((r) => `${draw(r)}L${x(r[r.length - 1]).toFixed(1)} ${height}L${x(r[0]).toFixed(1)} ${height}Z`).join(''),
  };
}

function lineHref(l: {thread_id?: number|null, session_id?: number|null}): string|null {
  if (l.thread_id) return `/threads/${l.thread_id}`;
  return l.session_id ? `/sessions#s${l.session_id}` : null;
}

export function handoffLines(view: LevelsPanelView|null|undefined): Array<{at: string, name: string, how: string, warn: boolean, from: string, model: string, href: string|null}> {
  return ((view && view.handoffs) || []).slice(0, LIST_MAX).map((l) => {
    const from = modelName(l.from && l.from.model, l.from && l.from.effort);
    const model = modelName(l.to && l.to.model, l.to && l.to.effort) || '—';
    return {
      at: l.at,
      name: l.name || '—',
      how: l.trigger === 'auto' ? tp('levels.handoff_auto') : tp('levels.handoff_asked'),
      warn: false,
      from: from === model ? '' : from,
      model,
      href: lineHref(l),
    };
  });
}

export function launchLines(view: LevelsPanelView|null|undefined): Array<{at: string, name: string, how: string, warn: boolean, from: string, model: string, href: string|null}> {
  return ((view && view.launches) || []).slice(0, LIST_MAX).map((l) => {
    const level = levelLabel(l.level);
    return {
      at: l.at,
      name: l.name || '—',
      how: !level ? tp('levels.imposed')
        : l.fallback ? tp('levels.launch_fallback', { niveau: level }) : level,
      warn: !!(level && l.fallback),
      from: '',
      model: modelName(l.model, l.effort) || '—',
      href: lineHref(l),
    };
  });
}

export type ProjectKind = 'none'|'open'|'no_supervised'|'client_zdr';

export const PROJECT_KINDS: Array<ProjectKind> = ['none', 'open', 'no_supervised', 'client_zdr'];

export const LEVELS_PANEL_PATH = '/api/v3/ui/model-selection/panel';

export function levelsPanelPath(kind: ProjectKind): string {
  return kind === 'none' ? LEVELS_PANEL_PATH : `${LEVELS_PANEL_PATH}?project_marks=${kind}`;
}

export function nextProjectKind(current: ProjectKind, key: string): ProjectKind|null {
  const i = PROJECT_KINDS.indexOf(current);
  const last = PROJECT_KINDS.length - 1;
  switch (key) {
    case 'ArrowRight':
    case 'ArrowDown':
      return PROJECT_KINDS[i >= last ? 0 : i + 1];
    case 'ArrowLeft':
    case 'ArrowUp':
      return PROJECT_KINDS[i <= 0 ? last : i - 1];
    case 'Home':
      return PROJECT_KINDS[0];
    case 'End':
      return PROJECT_KINDS[last];
    default:
      return null;
  }
}
