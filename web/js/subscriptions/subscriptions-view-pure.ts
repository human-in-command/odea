
import { tn, tp } from '../i18n/i18n-pure.ts';
import { formatInteger } from '../core/formats-pure.ts';
import { awaitsToolConfirmation, canonicalAccountName, isLocalAccount, quotaLevelTier } from '../plans/account-quota-pure.ts';
import { machineReadFailed, quotaUnmeasured } from '../machines/machines-pure.ts';
import { groupByScope, isNoRecentRateLimit, localizeCause, normalizeScope, quotaPercent, scopeLabel, shortCause } from '../plans/plan-metering-core-pure.ts';
import {
  accountLiveUsage,
  compactTokens,
  providerBillingTier,
} from '../plans/plan-metering-ribbon-pure.ts';
import { partitionProviderQuotas } from '../plans/ribbon-quota-pure.ts';
import { isUnmeasuredConnected, providerHasMeter, subscriptionAvailable } from '../plans/subscription-availability-pure.ts';
import { isMultiQuota } from '../plans/subscription-quotas-pure.ts';

export type SubscriptionAccount = import('../plans/account-quota-pure.ts').SubscriptionAccount;

type QuotaWindow = import('../plans/plan-metering-core-pure.ts').QuotaWindow;

export type DuplicateMergeSuggestion = {
  source: SubscriptionAccount;
  target: SubscriptionAccount;
  sourceLabel: string;
  targetLabel: string;
  windowLabel: string;
};

export type QuotaTelemetryAccount = {
  id?: number|null;
  provider?: string;
  retry_at?: string|null;
  retry_attempt?: number|null;
  retry_reason?: string|null;
  usage_24h?: {tokens?: number, sessions?: number, requests?: number}|null;
  usage_7d?: {tokens?: number, sessions?: number, requests?: number, daily?: number[], requests_measure?: string}|null;
  allowances?: Array<{quota_key: string, state: string, retry_at?: string|null, retry_attempt?: number, retry_reason?: string|null}>|null;
  availability?: SubscriptionAccount['availability'];
  credit_per_month_usd?: number|null;
  credit_renews_on?: string|null;
  credit_used_percent?: number|null;
  access_mode?: AccessAccount['access_mode'];
  credential_custody?: AccessAccount['credential_custody'];
  credential_state?: AccessAccount['credential_state'];
  credential_fingerprint?: AccessAccount['credential_fingerprint'];
  credential_updated_at?: AccessAccount['credential_updated_at'];
  measurement_capabilities?: AccessAccount['measurement_capabilities'];
  machine_access?: AccessAccount['machine_access'];
  consumption?: SubscriptionAccount['consumption'];
  properties?: SubscriptionAccount['properties'];
  entrust_stops_tools?: AccessAccount['entrust_stops_tools'];
  entrust_from_machines?: AccessAccount['entrust_from_machines'];
  key_entrustment?: AccessAccount['key_entrustment'];
  quotas?: Array<{scope?: string, window?: string, machine?: string, quota_key?: string, sublimit?: string, level?: ('open'|'warm'|'warn'|'blocked'|null), outdated?: boolean, used?: number|null, limit?: number|null}>|null;
};

export type LevelsPanelView = import('../plans/levels-panel-pure.ts').LevelsPanelView;

export type PrimaryQuotaInfo = {
  primary: QuotaWindow|null;
  primaryGroup: {scope: string, quotas: QuotaWindow[]}|null;
  secondaryPools: Array<{scope: string, quotas: QuotaWindow[]}>;
  secondaryCount: number;
  pct: number|null;
  tier: string;
};

import { accountFilling } from '../plans/levels-panel-pure.ts';
import type { AccessAccount } from './machine-access-pure.ts';

export const SUBS_MATRIX_OPEN_KEY = 'odea.subs.matrix.open';
export const SUBS_INACTIVE_OPEN_KEY = 'odea.subs.inactive.open';

const PROVIDER_ICON: Record<string, string> = {
  google: 'gemini',
  gemini: 'gemini',
  openai: 'codex',
  codex: 'codex',
  anthropic: 'claude-code',
  claude: 'claude-code',
  cursor: 'cursor',
  zai: 'zcode',
  zcode: 'zcode',
  opencode: 'opencode',
  mistral: 'vibe',
  vibe: 'vibe',
  xai: 'grok',
  grok: 'grok',
};

const KNOWN_TOOL_ICONS = new Set([
  'claude-code', 'claude-desktop', 'cursor', 'cursor-agent', 'cursor-ide',
  'zcode', 'codex', 'gemini', 'opencode', 'pi', 'dsh', 'vibe', 'grok',
]);

export function readBoolPref(storage: import('../plans/plan-metering-ribbon-pure.ts').KeyValueStore|null|undefined, key: string, fallback: boolean = false): boolean {
  if (!storage || typeof storage.getItem !== 'function') return fallback;
  try {
    const v = storage.getItem(key);
    if (v === '1') return true;
    if (v === '0') return false;
  } catch (e) { /* ignore storage errors */ }
  return fallback;
}

export function writeBoolPref(storage: import('../plans/plan-metering-ribbon-pure.ts').KeyValueStore|null|undefined, key: string, value: boolean): boolean {
  if (!storage || typeof storage.setItem !== 'function') return false;
  try {
    storage.setItem(key, value ? '1' : '0');
    return true;
  } catch (e) {
    return false;
  }
}

export function mergeQuotaTelemetry(accounts: SubscriptionAccount[]|null|undefined, quotaAccounts: QuotaTelemetryAccount[]|null): SubscriptionAccount[] {
  const list = Array.isArray(accounts) ? accounts : [];
  if (!Array.isArray(quotaAccounts) || !quotaAccounts.length) return list;
  const byId = new Map();
  const byProvider = new Map();
  const providersWithIds = new Set();
  for (const q of quotaAccounts) {
    if (!q) continue;
    if (q.id != null) {
      byId.set(q.id, q);
      if (q.provider) providersWithIds.add(q.provider);
    }
    if (q.provider && !byProvider.has(q.provider)) byProvider.set(q.provider, q);
  }
  return list.map((acc) => {
    if (!acc) return acc;
    const src = (acc.id != null && byId.get(acc.id))
      || (acc.id == null || !providersWithIds.has(acc.provider) ? byProvider.get(acc.provider) : null);
    if (!src) return acc;
    return {
      ...acc,
      retry_at: acc.retry_at ?? src.retry_at ?? null,
      retry_attempt: acc.retry_attempt ?? src.retry_attempt ?? 0,
      retry_reason: acc.retry_reason ?? src.retry_reason ?? null,
      usage_24h: acc.usage_24h ?? src.usage_24h ?? null,
      usage_7d: acc.usage_7d ?? src.usage_7d ?? null,
      allowances: acc.allowances ?? src.allowances ?? null,
      availability: src.availability ?? null,
      mode: src.id === acc.id ? src.mode : null,
      ...(src.id === acc.id ? accessFacts(src) : {}),
      quotas: withQuotaFacts(acc.quotas, src.quotas),
    };
  });
}

type AccessFacts = Omit<AccessAccount, 'allowances'|'quota_readable'|'machines'> & Pick<SubscriptionAccount, 'consumption'|'properties'|'credit_per_month_usd'|'credit_renews_on'|'credit_used_percent'>;

export const ACCESS_FACTS = {
  access_mode: true, credential_custody: true, credential_state: true, credential_fingerprint: true, credential_updated_at: true,
  measurement_capabilities: true, machine_access: true, consumption: true, properties: true,
  entrust_stops_tools: true, entrust_from_machines: true, key_entrustment: true,
  credit_per_month_usd: true, credit_renews_on: true, credit_used_percent: true,
} satisfies Record<keyof AccessFacts, true>;

function accessFacts(src: QuotaTelemetryAccount): AccessFacts {
  return Object.fromEntries((Object.keys(ACCESS_FACTS) as Array<keyof AccessFacts>).map((name) => [name, src[name]])) as AccessFacts;
}

function withQuotaFacts(windows: SubscriptionAccount['quotas'], sourceWindows: QuotaTelemetryAccount['quotas']): SubscriptionAccount['quotas'] {
  if (!Array.isArray(windows) || !Array.isArray(sourceWindows) || !sourceWindows.length) return windows;
  return windows.map((w) => {
    if (!w) return w;
    const match = sourceWindows.find((x) => x && x.window === w.window
      && normalizeScope(x.scope) === normalizeScope(w.scope));
    if (!match) return w;
    const { quota_key, sublimit, level, outdated, used, limit } = match;
    return { ...w, quota_key, sublimit, level, outdated, used, limit } as typeof w;
  });
}

export function resolveNextLaunchAccount<T extends SubscriptionAccount>(accounts: T[]|null|undefined, view: LevelsPanelView|null|undefined): T|null {
  const list = Array.isArray(accounts) ? accounts : [];
  if (list.length <= 1) return null;
  const launch = view && view.next_launch;
  if (!launch) return null;
  if (launch.account_id != null && launch.account_id > 0) {
    return list.find((c) => c && c.id === launch.account_id) || null;
  }
  if (!launch.provider) return null;
  return list.find((c) => c && c.provider === launch.provider) || null;
}

export function groupSubscriptionSections(accounts: SubscriptionAccount[]|null): {local: SubscriptionAccount[], free: SubscriptionAccount[], paid: SubscriptionAccount[], inactive: SubscriptionAccount[]} {
  const out: ReturnType<typeof groupSubscriptionSections> = { local: [], free: [], paid: [], inactive: [] };
  for (const c of accounts || []) {
    if (!c) continue;
    if (c.suspended === true || c.manual_only === true) {
      out.inactive.push(c);
      continue;
    }
    const tier = providerBillingTier([c]);
    if (tier === 'local') out.local.push(c);
    else if (tier === 'free') out.free.push(c);
    else out.paid.push(c);
  }
  return out;
}

export function accountIconKey(c: SubscriptionAccount|null|undefined): string {
  if (!c) return '';
  const pref = String(c.preferred_tool || '').trim().toLowerCase();
  if (KNOWN_TOOL_ICONS.has(pref)) return pref;
  for (const m of c.machines || []) {
    for (const t of m.tools || []) {
      const key = String(t || '').trim().toLowerCase();
      if (KNOWN_TOOL_ICONS.has(key)) return key;
    }
  }
  const prov = String(c.provider || '').trim().toLowerCase();
  return PROVIDER_ICON[prov] || '';
}

export function accountPlanSubtitle(c: SubscriptionAccount|null|undefined): string {
  if (!c) return '';
  const local = isLocalAccount(c);
  const unmeasured = quotaUnmeasured(c);
  const tier = providerBillingTier([c]);
  const plan = String(c.plan || '').trim();
  const planIsFreeWord = /^(?:free|gratuit|trial|essai)$/i.test(plan);
  const planIsGenericWord = /^(?:abonnement|abonnements|subscription|subscriptions)$/i.test(plan);
  if (local) return tp('abonnements.type_local');
  if (tier === 'free' && unmeasured) return tp('abonnements.unmeasured_free_plan');
  if (tier === 'free') return c.type === 'api' ? `${tp('abonnements.tier_free')} · API` : tp('abonnements.tier_free');
  if (plan && !planIsFreeWord && !planIsGenericWord) return plan.charAt(0).toUpperCase() + plan.slice(1);
  return c.type === 'api' ? 'API' : tp('abonnements.tier_paid');
}

/** Secondary pools never tint the card's primary gauge. */
export function accountPrimaryQuota(c: SubscriptionAccount|null|undefined, nowMs: number = Date.now()): PrimaryQuotaInfo {
  const quotas = (c && Array.isArray(c.quotas)) ? c.quotas : [];
  if (!quotas.length) {
    return { primary: null, primaryGroup: null, secondaryPools: [], secondaryCount: 0, pct: null, tier: 'inconnue' };
  }
  const groups = groupByScope(quotas);
  const part = partitionProviderQuotas(groups, c!.primary_scope ?? null);
  const primary = part.longWindow || quotas[0];
  const pct = primary && primary.unit !== 'amount' ? quotaPercent(primary) : null;
  // A window whose reset has passed is not a full account: neutral tone, never red.
  const past = !!(primary && primary.resets_at && Number.isFinite(Date.parse(primary.resets_at)) && Date.parse(primary.resets_at) <= nowMs);
  const tier = past || pct == null || primary.outdated || awaitsToolConfirmation(c) ? 'inconnue' : quotaLevelTier(primary.level);
  return {
    primary,
    primaryGroup: part.primaryGroup,
    secondaryPools: part.secondaryPools,
    secondaryCount: part.secondaryPools.length,
    pct,
    tier,
  };
}

/** Refusal-only accounts have no meter (#910): show backoff or availability, never a guessed gauge. */
export function noMeterRestLine(c: SubscriptionAccount|null|undefined, nowMs: number = Date.now()): {kind: string, text: string}|null {
  if (!c || c.suspended === true || isLocalAccount(c)) return null;
  if (awaitsToolConfirmation(c)) return { kind: 'stale', text: tp('forfaits.tool_unconfirmed_tag') };
  const quotas = Array.isArray(c.quotas) ? c.quotas : [];
  if (!quotas.length || providerHasMeter([c])) return null;
  const verdict = subscriptionAvailable({ cs: [c] } as Parameters<typeof subscriptionAvailable>[0]);
  if (verdict.reason === 'absent') return null;
  if (verdict.reason === 'unconnected') {
    return { kind: 'stale', text: tp('forfaits.unconnected_tag') };
  }
  if (verdict.reason === 'full') {
    return { kind: 'retry', text: tp('forfaits.state_full') };
  }
  if (verdict.reason === 'paused') {
    const live = accountLiveUsage(c, nowMs);
    return { kind: 'retry', text: tp('forfaits.refusing_retry', { duree: live.retry ? live.retry.duree : '' }) };
  }
  return { kind: 'available', text: tp('abonnements.no_meter_available') };
}

export function accountHealthBadges(c: (SubscriptionAccount & {zdr?: string, supervised?: boolean})|null|undefined, nowMs: number = Date.now(), primaryInfo: Pick<PrimaryQuotaInfo, 'secondaryCount'|'secondaryPools'>|null = null): Array<{kind: string, text: string, title?: string}> {
  const badges: ReturnType<typeof accountHealthBadges> = [];
  if (!c) return badges;
  if (c.zdr === 'yes') {
    badges.push({ kind: 'zdr', text: tp('abonnements.badge_zdr') });
  } else {
    badges.push({ kind: 'non-zdr', text: tp('abonnements.badge_non_zdr') });
  }
  if (c.supervised === true) {
    badges.push({ kind: 'supervised', text: tp('abonnements.badge_supervised') });
  }
  const live = accountLiveUsage(c, nowMs);
  if (live.retry && live.retry.active) {
    badges.push({ kind: 'retry', text: live.retry.label, title: live.retry.reason || live.retry.label });
  }
  if (awaitsToolConfirmation(c)) {
    badges.push({ kind: 'stale', text: tp('forfaits.tool_unconfirmed_tag'), title: tp('forfaits.tool_unconfirmed_tip') });
  }
  const local = isLocalAccount(c);
  const unmeasured = quotaUnmeasured(c);
  const readable = c.quota_readable && c.quota_readable.state === 'yes';
  const failedMachine: (NonNullable<SubscriptionAccount['machines']>[number] & {machine?: string})|undefined = (c.machines || []).find(machineReadFailed);
  if (!local && !unmeasured && !readable) {
    const code = c.quota_readable && (c.quota_readable.code || (c.quota_readable.reason ? 'read_failed' : null));
    const reason = localizeCause(code) || tp('machines.reason_unknown');
    if (isNoRecentRateLimit(code)) {
      // No recent Codex session is neutral (#518); distinguish past measures from none.
      const hasPast = (c.quotas || []).length > 0;
      badges.push({
        kind: 'stale',
        text: hasPast ? tp('forfaits.cause_codex_no_recent_observed_short') : shortCause(code) as string,
        title: reason,
      });
    } else {
      badges.push({ kind: 'warn', text: tp('abonnements.badge_read_err'), title: reason });
    }
  } else if (failedMachine) {
    badges.push({
      kind: 'err',
      text: `${failedMachine.machine}${tp('machines.poste_failed')}`,
      title: localizeCause(failedMachine.error_code || 'read_failed') || tp('machines.poste_failed'),
    });
  } else if (!local && unmeasured && !isUnmeasuredConnected(c)) {
    badges.push({
      kind: 'stale',
      text: tp('forfaits.unconnected_tag'),
      title: tp('forfaits.unconnected_tip'),
    });
  }
  const info = primaryInfo || accountPrimaryQuota(c);
  if (info.secondaryCount > 0 && !isMultiQuota(c)) {
    const firstSec = info.secondaryPools[0];
    const secLabel = firstSec && firstSec.scope ? scopeLabel(firstSec.scope, { short: true }) : '';
    const secQuota = firstSec && firstSec.quotas && firstSec.quotas[0];
    const secPct = secQuota && secQuota.unit !== 'amount' ? quotaPercent(secQuota) : null;
    const baseText = tn('abonnements.badge_pool_more', info.secondaryCount);
    const detail = secLabel && secPct != null ? ` · ${secLabel} ${Math.round(secPct)} %` : '';
    badges.push({ kind: 'sec', text: `${baseText}${detail}` });
  }
  return badges;
}

export function sparklinePaths(values: Array<number|null>|null|undefined, width: number = 100, height: number = 22): {flat: boolean, dLine: string, dArea: string}|null {
  const nums = (values || []).map((v) => (Number.isFinite(Number(v)) ? Math.max(0, Number(v)) : 0));
  if (nums.length < 2) return null;
  const max = Math.max(...nums);
  if (max <= 0) return { flat: true, dLine: `M2,${height - 3} L${width - 2},${height - 3}`, dArea: '' };
  const padX = 2;
  const topY = 3;
  const botY = height - 3;
  const spanX = width - padX * 2;
  const spanY = botY - topY;
  const pts = nums.map((v, i) => {
    const x = Math.round((padX + (i / (nums.length - 1)) * spanX) * 10) / 10;
    const y = Math.round((botY - (v / max) * spanY) * 10) / 10;
    return [x, y];
  });
  const dLine = pts.map(([x, y], i) => `${i ? 'L' : 'M'}${x},${y}`).join(' ');
  const dArea = `${dLine} L${pts[pts.length - 1][0]},${botY} L${pts[0][0]},${botY} Z`;
  return { flat: false, dLine, dArea };
}

export function usageSparklineModel(c: SubscriptionAccount|null|undefined, view: LevelsPanelView|null|undefined): {label: string, summary: string, idle: boolean, paths: {flat: boolean, dLine: string, dArea: string}|null} {
  const u7 = c && c.usage_7d;
  if (u7 && typeof u7 === 'object') {
    if (u7.requests_measure === 'unreadable') {
      return { label: tp('abonnements.usage_7d_label'), summary: tp('unread.value'), idle: true, paths: null };
    }
    const tokens = Number(u7.tokens) || 0;
    const sessions = Number(u7.sessions) || 0;
    const requests = Number(u7.requests) || 0;
    const active = tokens > 0 || sessions > 0 || requests > 0;
    const series = Array.isArray(u7.daily) && u7.daily.length >= 2 ? u7.daily : null;
    const paths = series ? sparklinePaths(series) : null;
    const tokText = tokens > 0 ? compactTokens(tokens) : '0 tok';
    const summary = !active
      ? tp('abonnements.usage_7d_idle')
      : sessions > 0
        ? tp('abonnements.usage_7d_summary', { tokens: tokText, sessions: formatInteger(sessions) })
        : `${tokText} · ${formatInteger(requests)} req`;
    return {
      label: tp('abonnements.usage_7d_label'),
      summary,
      idle: !active,
      paths,
    };
  }
  const fill = view && c ? accountFilling(view, c.id as number, c.provider) : null;
  if (fill && Array.isArray(fill.history) && fill.history.length >= 2) {
    const paths = sparklinePaths(fill.history);
    const hasSignal = fill.history.some((v) => Number(v) > 0);
    return {
      label: tp('abonnements.filling'),
      summary: fill.filling != null ? `${Math.round(fill.filling)} %${fill.trend ? ` ${fill.trend}` : ''}` : '—',
      idle: !hasSignal,
      paths,
    };
  }
  return {
    label: tp('abonnements.usage_7d_label'),
    summary: tp('abonnements.usage_7d_idle'),
    idle: true,
    paths: { flat: true, dLine: 'M2,19 L98,19', dArea: '' },
  };
}

const MATCH_WINDOW_KEYS: Record<string, string> = {
  '5h': 'machines.window_5h',
  day: 'machines.window_day',
  week: 'machines.week',
  cycle: 'machines.month',
  month: 'machines.month',
  credit: 'machines.window_credit',
  credit_day: 'machines.window_credit_day',
  credit_week: 'machines.window_credit_week',
  credit_month: 'machines.window_credit_month',
};

export function formatMatchedWindow(scope: string|null|undefined, win: string|null|undefined): string {
  const sc = scope ? scopeLabel(scope) : '';
  const wKey = win ? MATCH_WINDOW_KEYS[String(win).toLowerCase()] : '';
  const wLabel = wKey ? tp(wKey) : String(win || '');
  return [sc, wLabel].filter(Boolean).join(' · ');
}

function suggestionAccountLabel(c: SubscriptionAccount, all: SubscriptionAccount[]): string {
  const base = canonicalAccountName(c, all);
  const machines = c.local_to
    ? [c.local_to]
    : (c.machines || []).map((m: NonNullable<SubscriptionAccount['machines']>[number] & {machine?: string}) => m && m.machine).filter(Boolean);
  const named = machines.join(', ');
  return named && !base.endsWith(` · ${named}`) ? `${base} (${named})` : base;
}

export function duplicateMergeSuggestions(accounts: SubscriptionAccount[]|null|undefined): DuplicateMergeSuggestion[] {
  const list = Array.isArray(accounts) ? accounts : [];
  const byId: Map<number, SubscriptionAccount> = new Map();
  for (const acc of list) {
    if (acc && acc.id != null && acc.suspended !== true) byId.set(acc.id, acc);
  }
  const out: DuplicateMergeSuggestion[] = [];
  for (const acc of list) {
    if (!acc || acc.id == null || acc.suspended === true || !acc.attach_suggestion) continue;
    const targetId = acc.attach_suggestion.target_id;
    const target = byId.get(targetId);
    if (!target || target.id === acc.id || target.provider !== acc.provider) continue;
    out.push({
      source: acc,
      target,
      sourceLabel: suggestionAccountLabel(acc, list),
      targetLabel: suggestionAccountLabel(target, list),
      windowLabel: formatMatchedWindow(acc.attach_suggestion.matched_scope, acc.attach_suggestion.matched_window),
    });
  }
  return out;
}

export function drawerMergeSuggestion(c: SubscriptionAccount|null|undefined, all: SubscriptionAccount[]|null|undefined): {source: SubscriptionAccount, target: SubscriptionAccount, otherLabel: string, windowLabel: string, isSource: boolean}|null {
  if (!c || c.id == null) return null;
  const suggestions = duplicateMergeSuggestions(all);
  for (const s of suggestions) {
    if (s.source.id === c.id) {
      return { source: s.source, target: s.target, otherLabel: s.targetLabel, windowLabel: s.windowLabel, isSource: true };
    }
    if (s.target.id === c.id) {
      return { source: s.source, target: s.target, otherLabel: s.sourceLabel, windowLabel: s.windowLabel, isSource: false };
    }
  }
  return null;
}
