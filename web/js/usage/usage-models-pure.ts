
export type UsageModelsResponse = import('../../../tests/front/types/api.generated.js').Reply<'GET /api/v3/ui/usage/models'>;
export type UsageModelRow = NonNullable<UsageModelsResponse['paid']>[number];

import { currentAppLanguage, normalizeLanguage, translate } from '../i18n/i18n-pure.ts';
import { formatFixedDecimal, formatInteger } from '../core/formats-pure.ts';
import { exploreLevelLabel } from './usage-explore-pure.ts';
import { formatDurationSeconds } from './usage-top-pure.ts';
import { formatQuotaShareText } from './usage-quota-share-pure.ts';

export function buildUsageModelsUrl(filter: { window: string, from?: string|null, to?: string|null }): string {
  const p = new URLSearchParams();
  if (filter.window === 'custom' && filter.from && filter.to) {
    p.set('from', filter.from);
    p.set('to', filter.to);
  } else {
    p.set('window', filter.window === 'custom' ? '24h' : filter.window);
  }
  return `/api/v3/ui/usage/models?${p.toString()}`;
}

function figure(n: number|null|undefined, lang: string): string {
  return n == null ? '—' : formatInteger(Math.round(n), lang);
}

function shareText(row: UsageModelRow, lang: string): string {
  if (row.billing_tier !== 'paid') return formatQuotaShareText(null, lang, { billingTier: row.billing_tier });
  if (row.median_share_pct == null) return '—';
  return formatQuotaShareText({
    status: 'measured',
    measure_count: row.measure_count ?? 0,
    estimated_share_pct: row.median_share_pct,
    error_margin_pct: row.median_margin_pct,
  }, lang);
}

function rowModel(row: UsageModelRow, lang: string) {
  const plan = row.billing_tier === 'paid'
    ? [row.account_label || row.provider, row.window].filter(Boolean).join(' · ')
    : translate(lang, `usage.models_tier_${row.billing_tier}`);
  const duration = row.median_duration_s == null ? '—' : formatDurationSeconds(row.median_duration_s, lang);
  const handoffs = row.average_handoffs == null
    ? '—'
    : formatFixedDecimal(row.average_handoffs, 1, lang);
  return {
    level: row.level ? exploreLevelLabel(row.level, lang) : '—',
    model: row.model,
    plan,
    launches: formatInteger(row.launches, lang),
    tooFew: !row.enough,
    share: shareText(row, lang),
    requests: figure(row.median_requests, lang),
    duration,
    handoffs,
    ranOut: formatInteger(row.ran_out, lang),
    incidents: formatInteger(row.incidents, lang),
  };
}

/** Ground truth: return null without a response so nothing unmeasured is shown (#836). */
export function buildUsageModelsTable(res: UsageModelsResponse|null|undefined, lang?: string|null) {
  if (!res) return null;
  const resolved = normalizeLanguage(lang) || currentAppLanguage();
  const rows = [...(res.paid ?? []), ...(res.unshared ?? [])].map((r) => rowModel(r, resolved));
  const notes: string[] = [];
  if (rows.some((r) => r.tooFew)) notes.push(translate(resolved, 'usage.models_too_few', { n: res.min_launches }));
  if (res.unknown_share > 0) notes.push(translate(resolved, 'usage.models_unknown_share', { n: res.unknown_share }));
  if (res.mixed_plans > 0) notes.push(translate(resolved, 'usage.models_mixed_plans', { n: res.mixed_plans }));
  return { rows, notes };
}
