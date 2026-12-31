import { tn, tp } from '../i18n/i18n-pure.ts';
import { formatDecimal, formatPercent } from '../core/formats-pure.ts';
import { sessionLevelInfo } from '../participants/model-pure.ts';
import { COGNITIVE_TIERS } from '../participants/model-selection-pure.ts';
import { subscriptionToolPair } from '../core/tools.ts';
import { canonicalAccountName } from './account-quota-pure.ts';
import { scopeLabel } from './plan-metering-core-pure.ts';
import { accountName, modelName } from './levels-panel-pure.ts';
import {
  accountLiveUsage,
  compactTokens,
  providerBillingTier,
  retryCountdown,
} from './plan-metering-ribbon-pure.ts';
import { accountIconKey } from '../subscriptions/subscriptions-view-pure.ts';

export type RawCandidate = {
  provider?: string;
  tool?: string;
  model?: string;
  effort?: string;
  billing_tier?: string|null;
  reason?: string;
  selected?: boolean;
  eligible?: boolean;
  saturated?: boolean;
  overridden?: boolean;
  filling?: number|null;
  pace?: number|null;
  retry_at?: string|null;
  retry_attempt?: number|null;
  tool_account_id?: number|null;
  account_id?: number|null;
  quota_key?: string;
  sublimit?: string;
};

export type LevelView = {
  rank: number;
  reason?: string;
  candidates?: RawCandidate[];
  chosen?: {tool?: string, model?: string, effort?: string, provider?: string, rank?: number, account_id?: number|null, tool_account_id?: number|null, quota_key?: string};
};

export type LevelsView = {
  accounts?: Array<{id?: number|null, provider?: string, billing_tier?: string|null, retry_at?: string|null, retry_attempt?: number|null, filling?: number|null, pace?: number|null, properties?: import('../../../tests/front/types/api.generated.js').DomainSubscriptionProperties|null}>;
  levels?: LevelView[];
  newer_models?: import('./levels-panel-newer-pure.ts').NewerModel[]|null;
  unread?: readonly string[];
};

export type Candidate = {
  index: number;
  provider: string;
  accountId: number|null;
  tool: string;
  model: string;
  accountTitle: string;
  pairLabel: string;
  iconKey: string;
  billingTier: string;
  tierLabel: string;
  quotaKey: string;
  quotaText: string;
  reason: string;
  selected: boolean;
  eligible: boolean;
  saturated: boolean;
  overridden: boolean;
  filling: number|null;
  pctText: string|null;
  pace: number|null;
  paceText: string|null;
  unmeasuredFree: boolean;
  usage24hTokens: string|null;
  retry: {active?: boolean, label?: string}|null;
  retryAttempt: number;
  extraModels: string[];
  step?: number;
  why?: {badge: string|null, badgeTone: string, detail: string};
};

export type CascadeCandidate = Candidate & {step?: number, why: {badge: string|null, badgeTone: string, detail: string}};

export type PrimaryMeta = {
  tierTag: string;
  tierTone: string;
  statusText: string;
  statusTone: string;
};

export type CascadeLevel = {
  rank: number;
  slug: string;
  label: string;
  subtitle: string;
  help: string;
  dotSlot: number;
  isMax: boolean;
  warn: boolean;
  primary: CascadeCandidate|null;
  primaryMeta: PrimaryMeta;
  runners: CascadeCandidate[];
  active: CascadeCandidate[];
  excluded: CascadeCandidate[];
  hasWarnExcluded: boolean;
  summaryPill: string;
  totalCount: number;
};

const LEVEL_DOT_SLOT: Record<number, number> = { 10: 4, 20: 3, 30: 2, 40: 1, 50: 5 };

const EXCLUDED_META = {
  local_offline: { badge: 'levels.badge_offline', detail: 'levels.why_detail_offline', tone: 'muted' },
  offline: { badge: 'levels.badge_offline', detail: 'levels.why_detail_offline', tone: 'muted' },
  local_busy: { badge: 'levels.badge_busy', detail: 'levels.why_detail_busy', tone: 'warn' },
  busy: { badge: 'levels.badge_busy', detail: 'levels.why_detail_busy', tone: 'warn' },
  saturated: { badge: 'levels.badge_saturated', detail: 'levels.why_detail_saturated', tone: 'bad' },
  quota_paused: { badge: 'levels.badge_cooldown', detail: 'levels.why_detail_cooldown', tone: 'warn' },
  supervised: { badge: 'levels.badge_supervised', detail: 'levels.why_detail_supervised', tone: 'muted' },
  manual_only: { badge: 'levels.badge_manual', detail: 'levels.why_detail_manual', tone: 'muted' },
  zdr_excluded: { badge: 'levels.badge_non_zdr', detail: 'levels.why_detail_non_zdr', tone: 'muted' },
  unknown_filling: { badge: 'levels.badge_unmeasured', detail: 'levels.why_detail_unmeasured', tone: 'muted' },
  disabled: { badge: 'levels.badge_disabled', detail: 'levels.why_detail_disabled', tone: 'muted' },
  out_of_catalog: { badge: 'levels.badge_catalog', detail: 'levels.why_detail_catalog', tone: 'muted' },
  suspended: { badge: 'levels.badge_suspended', detail: 'levels.why_detail_suspended', tone: 'muted' },
  key_unusable: { badge: 'levels.badge_key', detail: 'levels.why_detail_key', tone: 'bad' },
};

function normTier(raw: unknown): string {
  const s = String(raw || '').trim().toLowerCase();
  return s === 'local' || s === 'free' || s === 'paid' ? s : '';
}

function tierLabel(tier: string): string {
  if (tier === 'local') return tp('levels.tier_local');
  if (tier === 'free') return tp('levels.tier_free');
  return tp('levels.tier_paid');
}

function pctLabel(v: number|null|undefined): string|null {
  if (v == null || !Number.isFinite(Number(v))) return null;
  return formatPercent(Math.round(Number(v)), 0);
}

function paceLabel(v: number|null|undefined): string|null {
  if (v == null || !Number.isFinite(Number(v))) return null;
  return formatDecimal(Number(v), 2);
}

function buildAccountIndex(view: LevelsView|null|undefined, names: Map<string|number, string>|null|undefined, quotaAccounts: import('./account-quota-pure.ts').SubscriptionAccount[]|null|undefined) {
  const panelAccs = (view && Array.isArray(view.accounts)) ? view.accounts : [];
  const qAccs = Array.isArray(quotaAccounts) ? quotaAccounts : [];
  const panelById: Map<number, NonNullable<LevelsView['accounts']>[number]> = new Map();
  const panelByProv: Map<string, NonNullable<LevelsView['accounts']>[number]> = new Map();
  for (const a of panelAccs) {
    if (!a) continue;
    if (a.id != null) panelById.set(a.id, a);
    if (a.provider && !panelByProv.has(a.provider)) panelByProv.set(a.provider, a);
  }
  const quotaById: Map<number, import('./account-quota-pure.ts').SubscriptionAccount> = new Map();
  const quotaByProv: Map<string, import('./account-quota-pure.ts').SubscriptionAccount[]> = new Map();
  for (const a of qAccs) {
    if (!a) continue;
    if (a.id != null) quotaById.set(a.id, a);
    if (!a.provider) continue;
    let list = quotaByProv.get(a.provider);
    if (!list) { list = []; quotaByProv.set(a.provider, list); }
    list.push(a);
  }

  const panelAccountFor = (provider: string, id: number|null = null) => {
    if (id != null) return panelById.get(id) || null;
    return panelByProv.get(provider) || null;
  };

  const quotaAccountsFor = (provider: string, id: number|null = null): import('./account-quota-pure.ts').SubscriptionAccount[] => {
    if (id != null) {
      const q = quotaById.get(id);
      return q ? [q] : [];
    }
    return quotaByProv.get(provider) || [];
  };

  const resolveName = (provider: string, id: number|null = null): string => {
    const byId = id != null && names ? names.get(id) : undefined;
    if (byId) return byId;
    if (id != null) {
      const pa = panelById.get(id);
      if (pa) return canonicalAccountName(pa, panelAccs);
      const q = quotaById.get(id);
      if (q) return canonicalAccountName(q, qAccs);
    }
    const byProvider = names ? names.get(provider) : undefined;
    if (byProvider) return byProvider;
    const pa = panelByProv.get(provider);
    if (pa) return canonicalAccountName(pa, panelAccs);
    const qs = quotaByProv.get(provider);
    if (qs && qs[0]) return canonicalAccountName(qs[0], qAccs);
    return accountName(provider, '', names || null);
  };

  const resolveTier = (candidate: RawCandidate|null|undefined): string => {
    const direct = normTier(candidate && candidate.billing_tier);
    if (direct) return direct;
    const prov = (candidate && candidate.provider) || '';
    const id = candidate ? (candidate.account_id ?? candidate.tool_account_id ?? null) : null;
    const pa = panelAccountFor(prov, id);
    if (pa && normTier(pa.billing_tier)) return normTier(pa.billing_tier);
    const qs = quotaAccountsFor(prov, id);
    if (qs.length) return providerBillingTier(qs);
    return 'paid';
  };

  return { panelById, panelByProv, quotaById, quotaByProv, panelAccountFor, quotaAccountsFor, resolveName, resolveTier };
}

function normalizeCandidate(raw: RawCandidate, idx: number, accountIndex: ReturnType<typeof buildAccountIndex>, nowMs: number) {
  const provider = String(raw.provider || '').trim();
  const tool = String(raw.tool || '').trim();
  const accountId = raw.account_id ?? raw.tool_account_id ?? null;
  const billingTier = accountIndex.resolveTier(raw);
  const pa = accountIndex.panelAccountFor(provider, accountId);
  const qs = accountIndex.quotaAccountsFor(provider, accountId);
  const quotaKey = String(raw.quota_key || '').trim();
  const sublimit = String(raw.sublimit || '').trim();
  const live = qs.length ? accountLiveUsage(qs, nowMs) : { usage24h: null, usage7d: null, retry: null };
  const retryAt = raw.retry_at || (pa && pa.retry_at) || null;
  const retry = retryCountdown(retryAt, nowMs) || (live.retry && live.retry.active ? live.retry : null);

  const reason = String(raw.reason || '').trim();
  const saturated = raw.saturated === true || reason === 'saturated';
  const selected = typeof raw.selected === 'boolean' ? raw.selected : reason === 'best_quota';
  const eligible = typeof raw.eligible === 'boolean'
    ? (raw.eligible && !saturated)
    : (selected || reason === 'runner_up');

  const filling = raw.filling != null && Number.isFinite(Number(raw.filling)) ? Number(raw.filling) : null;
  const pace = raw.pace != null && Number.isFinite(Number(raw.pace)) ? Number(raw.pace) : null;
  const properties = pa?.properties ?? qs[0]?.properties;
  const unmeasuredFree = billingTier === 'free' && properties?.remainder === 'not_readable';

  const accountTitle = accountIndex.resolveName(provider, accountId);
  const pairLabel = subscriptionToolPair(accountTitle, tool);
  const iconKey = accountIconKey({ provider, preferred_tool: tool });
  const model = modelName(raw.model, raw.effort) || String(raw.model || '—');

  return {
    index: idx,
    provider,
    accountId,
    tool,
    model,
    accountTitle,
    pairLabel,
    iconKey,
    billingTier,
    tierLabel: tierLabel(billingTier),
    quotaKey,
    quotaText: [quotaKey, sublimit].filter(Boolean).map((s) => scopeLabel(s)).join(' · '),
    reason,
    selected,
    eligible,
    saturated,
    overridden: raw.overridden === true,
    filling,
    pctText: pctLabel(filling),
    pace,
    paceText: paceLabel(pace),
    unmeasuredFree,
    usage24h: live.usage24h,
    usage24hTokens: live.usage24h && (live.usage24h.tokens ?? 0) > 0 ? compactTokens(live.usage24h.tokens ?? 0) : null,
    retry,
    retryAttempt: Number(raw.retry_attempt ?? (pa && pa.retry_attempt) ?? 0) || 0,
    extraModels: [],
  };
}

export function groupCandidatesByProvider<T extends {provider?: string, accountId?: number|null, quotaKey?: string, model?: string, reason?: string, eligible?: boolean, selected?: boolean, extraModels?: string[]}>(list: T[]|null|undefined): T[] {

  const out = [];
  const seen = new Map();
  for (const item of list || []) {
    const base = item.accountId != null ? `id:${item.accountId}` : item.provider;
    const subKey = item.quotaKey ? `${base}#${item.quotaKey}` : base;
    const bucket = item.selected
      ? `selected:${subKey}:${item.model}`
      : `${item.eligible ? 'elig' : 'excl'}:${subKey}:${item.reason}`;
    const existing = seen.get(bucket);
    if (existing) {
      if (item.model && item.model !== existing.model && !existing.extraModels.includes(item.model)) {
        existing.extraModels.push(item.model);
      }
      continue;
    }
    const clone = { ...item, extraModels: [...(item.extraModels || [])] };
    seen.set(bucket, clone);
    out.push(clone);
  }
  return out;
}

function describeCandidateWhy(cand: Candidate, stepNumber: number): {badge: string|null, badgeTone: string, detail: string} {
  if (cand.eligible) {
    if (stepNumber === 1) {
      let detail = tp('levels.why_first_paid');
      if (cand.unmeasuredFree) detail = tp('levels.why_first_unmeasured');
      else if (cand.billingTier === 'local') detail = tp('levels.why_first_local');
      else if (cand.billingTier === 'free') detail = tp('levels.why_first_free');
      return { badge: tp('levels.badge_first'), badgeTone: 'ok', detail };
    }
    let detail = tp('levels.why_runner_generic');
    if (cand.unmeasuredFree) detail = tp('levels.why_runner_unmeasured');
    else if (cand.billingTier === 'free') detail = tp('levels.why_runner_free');
    else if (cand.paceText) detail = tp('levels.why_runner_paid', { pace: cand.paceText });
    return { badge: null, badgeTone: '', detail };
  }

  const excludedMeta: Record<string, {badge: string, detail: string, tone: string}> = EXCLUDED_META;
  const meta = excludedMeta[cand.reason] || {
    badge: 'levels.badge_suspended',
    detail: 'levels.why_detail_suspended',
    tone: 'muted',
  };
  if (cand.reason === 'quota_paused' && cand.retry && cand.retry.active) {
    return { badge: cand.retry.label ?? null, badgeTone: 'warn', detail: tp(meta.detail) };
  }
  return { badge: tp(meta.badge), badgeTone: meta.tone, detail: tp(meta.detail) };
}

function buildPrimarySummary(primary: Candidate|null, levelReason: string|undefined, chosenRank: number|null|undefined, isMax: boolean): PrimaryMeta {
  if (!primary) {
    return {
      tierTag: tp('levels.none'),
      tierTone: 'warn',
      statusText: tp('levels.none'),
      statusTone: 'warn',
    };
  }
  if (isMax) {
    return {
      tierTag: tp('levels.max_lock'),
      tierTone: 'max',
      statusText: [tp('levels.status_max_approval'), primary.pctText].filter(Boolean).join(' · '),
      statusTone: 'max',
    };
  }
  let tierTag = primary.tierLabel;
  let tierTone = primary.billingTier === 'free' ? 'free' : (primary.billingTier === 'local' ? 'local' : 'paid');
  if (primary.unmeasuredFree) tierTag = tp('levels.tier_free_unmeasured');
  else if (primary.billingTier === 'free' && primary.pctText) tierTag = tp('levels.tier_free_pct', { pct: primary.pctText });
  else if (primary.billingTier === 'paid' && primary.pctText) tierTag = tp('levels.tier_paid_pct', { pct: primary.pctText });

  let statusText;
  let statusTone = 'muted';
  if (levelReason === 'fallback' && chosenRank) {
    const info = sessionLevelInfo(chosenRank);
    statusText = tp('levels.status_fallback_tier', { niveau: info ? info.label : String(chosenRank) });
    statusTone = 'warn';
  } else if (primary.unmeasuredFree) {
    statusText = primary.usage24hTokens
      ? tp('levels.status_unmeasured_usage', { tokens: primary.usage24hTokens })
      : tp('levels.status_unmeasured_free');
    statusTone = 'ok';
  } else if (primary.billingTier === 'local') {
    statusText = tp('levels.status_local_ready');
    statusTone = 'ok';
  } else if (primary.pctText && primary.paceText) {
    statusText = tp('levels.status_measured_pace', { tier: primary.tierLabel, pct: primary.pctText, pace: primary.paceText });
  } else if (primary.pctText) {
    statusText = tp('levels.status_measured', { tier: primary.tierLabel, pct: primary.pctText });
  } else {
    statusText = primary.pairLabel;
  }
  return { tierTag, tierTone, statusText, statusTone };
}

export function buildLevelsCascade(view: LevelsView|null|undefined, names: Map<string|number, string>|null = null, quotaAccounts: import('./account-quota-pure.ts').SubscriptionAccount[] = [], nowMs: number = Date.now()): CascadeLevel[] {
  const accountIndex = buildAccountIndex(view, names, quotaAccounts);
  const byRank: Map<number, LevelView> = new Map(((view && view.levels) || []).map((l: LevelView) => [l.rank, l]));

  return COGNITIVE_TIERS.map((tier) => {
    const level = byRank.get(tier.rank) || null;
    const isMax = tier.rank === 50;
    const rawCands: RawCandidate[] = (level && Array.isArray(level.candidates)) ? level.candidates : [];
    const normalized = rawCands.map((c, i) => normalizeCandidate(c, i, accountIndex, nowMs));

    const activeRaw = normalized.filter((c) => c.eligible);
    const excludedRaw = normalized.filter((c) => !c.eligible);

    // Ensure `level.chosen` is always #1 even on cross-tier fallback or minimal legacy payloads.
    if (level && level.chosen) {
      const ch = level.chosen;
      const alreadyFirst = activeRaw[0] && activeRaw[0].selected
        && activeRaw[0].quotaKey === (ch.quota_key || '');
      if (!alreadyFirst) {
        const chId = ch.account_id ?? ch.tool_account_id ?? null;
        const pa = accountIndex.panelAccountFor(ch.provider || '', chId);
        const synthesized = normalizeCandidate({
          tool: ch.tool,
          model: ch.model,
          effort: ch.effort,
          provider: ch.provider,
          account_id: chId,
          quota_key: ch.quota_key || '',
          reason: level.reason || 'best_quota',
          selected: true,
          eligible: true,
          filling: pa?.filling ?? null,
          pace: pa?.pace ?? null,
        }, -1, accountIndex, nowMs);
        activeRaw.unshift(synthesized);
      }
    }

    const active = groupCandidatesByProvider(activeRaw).map((c, idx) => ({
      ...c,
      step: idx + 1,
      why: describeCandidateWhy(c, idx + 1),
    }));
    const excluded = groupCandidatesByProvider(excludedRaw).map((c) => ({
      ...c,
      why: describeCandidateWhy(c, 0),
    }));

    const primary = active[0] || null;
    const runners = active.slice(1);
    const primaryMeta = buildPrimarySummary(
      primary,
      level ? level.reason : '',
      level && level.chosen ? level.chosen.rank : null,
      isMax,
    );

    const hasWarnExcluded = excluded.some((c) => c.saturated || c.reason === 'quota_paused' || (c.retry && c.retry.active));
    const pillParts = [];
    if (runners.length > 0 && !hasWarnExcluded) pillParts.push(tn('levels.pill_runners', runners.length));
    if (excluded.length > 0) {
      pillParts.push(hasWarnExcluded
        ? tn('levels.pill_excluded_warn', excluded.length)
        : tn('levels.pill_excluded', excluded.length));
    }

    return {
      rank: tier.rank,
      slug: tier.key,
      label: tier.label,
      subtitle: tp(`levels.sub_${tier.rank}`),
      help: tier.help,
      dotSlot: LEVEL_DOT_SLOT[(tier.rank as 10|20|30|40|50)] || 1,
      isMax,
      warn: !!(level && (level.reason === 'fallback' || level.reason === 'saturated_best_quota')) || !primary,
      primary,
      primaryMeta,
      runners,
      active,
      excluded,
      hasWarnExcluded,
      summaryPill: pillParts.join(' · '),
      totalCount: active.length + excluded.length,
    };
  });
}
