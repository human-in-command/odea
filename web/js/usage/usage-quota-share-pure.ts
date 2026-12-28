
export type Apiv3BillingTier = import('../../../tests/front/types/api.generated.js').Apiv3BillingTier;
export type Apiv3UsagePaidQuotaEstimate = import('../../../tests/front/types/api.generated.js').Apiv3UsagePaidQuotaEstimate;
export type Apiv3QuotaEstimateState = import('../../../tests/front/types/api.generated.js').Apiv3QuotaEstimateState;
export type Apiv3UsagePaidQuotaWindow = import('../../../tests/front/types/api.generated.js').Apiv3UsagePaidQuotaWindow;

import { currentAppLanguage, normalizeLanguage, translate } from '../i18n/i18n-pure.js';
import { formatInteger, formatPercent, formatShortDayDateTime, formatTokensShort } from '../core/formats-pure.ts';

function langOf(lang?: string|null|undefined): 'fr'|'en' {
  return normalizeLanguage(lang || currentAppLanguage()) || 'en';
}

function msg(key: string, vars: Record<string, string|number>, lang: 'fr'|'en'): string {
  return translate(lang, key, vars);
}

function formatOneDecimal(n: number, lang: 'fr'|'en'): string {
  const fixed = n.toFixed(1);
  return lang === 'fr' ? fixed.replace('.', ',') : fixed;
}

export function formatGaugeDelta(deltaPct: number|null|undefined, lang: 'fr'|'en'): string {
  const l = lang;
  if (deltaPct == null || !Number.isFinite(deltaPct)) return '';
  const n = formatOneDecimal(deltaPct, l);
  return msg('usage.quota_gauge_delta', { n }, l);
}

export function formatQuotaShareText(est: Pick<Apiv3UsagePaidQuotaEstimate, 'status'|'measure_count'|'estimated_share_pct'|'error_margin_pct'>|null|undefined, lang: string|null|undefined = undefined, opts: { billingTier?: Apiv3BillingTier } | undefined = undefined): string {
  const l = langOf(lang);
  if (opts?.billingTier === 'free' || opts?.billingTier === 'local') {
    return msg('usage.quota_share_outside', {}, l);
  }
  if (!est) return '';
  if (est.status === 'insufficient_gauge' || est.status === 'no_session_measures') {
    return msg('usage.quota_share_no_reading', {}, l);
  }
  if (est.status !== 'measured') {
    return '';
  }
  const count = typeof est.measure_count === 'number' && Number.isFinite(est.measure_count)
    ? Math.max(0, Math.round(est.measure_count))
    : 0;
  if (count === 0 || est.estimated_share_pct == null || !Number.isFinite(est.estimated_share_pct)) {
    return msg('usage.quota_share_no_reading', {}, l);
  }
  if (count < 3 || est.error_margin_pct == null || !Number.isFinite(est.error_margin_pct)) {
    return msg('usage.quota_share_no_margin', { n: count }, l);
  }
  return msg('usage.quota_share_measured', {
    share: formatOneDecimal(est.estimated_share_pct, l),
    margin: formatOneDecimal(est.error_margin_pct, l),
    n: count,
  }, l);
}

export function classifyQuotaCardState(est: Apiv3UsagePaidQuotaEstimate|null|undefined, acct: { billingTier?: Apiv3BillingTier, exhausted?: boolean, idle?: boolean }|null|undefined = undefined, lang: string|null|undefined = undefined) {
  const l = langOf(lang);
  const tier = acct?.billingTier;
  if (tier === 'free' || tier === 'local') {
    return {
      state: ('outside_quota' as const),
      shareText: formatQuotaShareText(null, l, { billingTier: tier }),
      marginExceedsShare: false,
      exhausted: false,
      idle: false,
      outsideQuota: true,
    };
  }
  const exhausted = Boolean(acct?.exhausted);
  const idle = Boolean(acct?.idle);
  const count = est && typeof est.measure_count === 'number' && Number.isFinite(est.measure_count)
    ? Math.max(0, Math.round(est.measure_count))
    : 0;
  const shareText = est ? formatQuotaShareText(est, l) : '';
  const hasShare = Boolean(est && est.estimated_share_pct != null && Number.isFinite(est.estimated_share_pct));
  const hasMargin = Boolean(est && est.error_margin_pct != null && Number.isFinite(est.error_margin_pct));
  const marginExceedsShare = Boolean(
    est && est.status === 'measured' && count >= 3 && hasShare && hasMargin
    && (est.error_margin_pct as number) > (est.estimated_share_pct as number)
  );
  let state = ('unknown' as 'measured'|'no_margin'|'no_reading'|'exhausted'|'idle'|'unknown');
  if (exhausted) {
    state = 'exhausted';
  } else if (idle) {
    state = 'idle';
  } else if (est && (est.status === 'insufficient_gauge' || est.status === 'no_session_measures' || count === 0 || !hasShare)) {
    state = 'no_reading';
  } else if (est && est.status === 'measured' && hasShare && (count < 3 || !hasMargin)) {
    state = 'no_margin';
  } else if (est && est.status === 'measured' && count >= 3 && hasShare && hasMargin) {
    state = 'measured';
  }
  return {
    state,
    shareText,
    marginExceedsShare,
    exhausted,
    idle,
    outsideQuota: false,
  };
}

/** Strict ground truth: null when unmeasured so no number is guessed. */
export function buildQuotaDetailModel(est: Apiv3UsagePaidQuotaEstimate|null|undefined, win: Apiv3UsagePaidQuotaWindow|null|undefined = undefined, lang: string|null|undefined = undefined): { lines: { key: string, label: string, value: string }[] } | null {
  const l = langOf(lang);
  if (!est) return null;
  const lines: { key: string, label: string, value: string }[] = [];
  lines.push({
    key: 'state',
    label: msg('usage.quota_detail_state', {}, l),
    value: msg(`usage.quota_state_${est.status}`, {}, l),
  });
  const shareText = formatQuotaShareText(est, l);
  if (shareText) {
    lines.push({ key: 'share', label: msg('usage.quota_detail_share', {}, l), value: shareText });
  }
  const deltaText = formatGaugeDelta(est.gauge_delta_pct, l);
  if (deltaText) {
    lines.push({ key: 'gauge_delta', label: msg('usage.quota_detail_delta', {}, l), value: deltaText });
  }
  lines.push({
    key: 'measures',
    label: msg('usage.quota_detail_measures', {}, l),
    value: msg('usage.quota_detail_measures_v', {
      readings: formatInteger(est.gauge_readings, l),
      sessions: formatInteger(est.session_measures, l),
    }, l),
  });
  if (est.unpriced_share != null && Number.isFinite(est.unpriced_share)) {
    lines.push({ key: 'unpriced', label: msg('usage.quota_detail_unpriced', {}, l), value: formatPercent(est.unpriced_share, 1, l) });
  }
  if (est.unsplit_share != null && Number.isFinite(est.unsplit_share)) {
    lines.push({ key: 'unsplit', label: msg('usage.quota_detail_unsplit', {}, l), value: formatPercent(est.unsplit_share, 1, l) });
  }
  if (win) {
    const earliest = win.full_earliest ? Date.parse(win.full_earliest) : NaN;
    const latest = win.full_latest ? Date.parse(win.full_latest) : NaN;
    if (Number.isFinite(earliest)) {
      const from = formatShortDayDateTime(new Date(earliest), l);
      const value = Number.isFinite(latest) && latest !== earliest
        ? msg('usage.quota_detail_horizon_range', { from, to: formatShortDayDateTime(new Date(latest), l) }, l)
        : from;
      lines.push({ key: 'horizon', label: msg('usage.quota_detail_horizon', {}, l), value });
    }
    if (win.reserve) {
      const parts = [];
      if (win.reserve.tokens != null && Number.isFinite(win.reserve.tokens)) parts.push(formatTokensShort(win.reserve.tokens, l));
      if (win.reserve.calls_measure === 'measured' && win.reserve.calls != null) {
        parts.push(msg('usage_top.calls_n', { n: formatInteger(win.reserve.calls, l) }, l));
      }
      if (parts.length > 0) {
        lines.push({ key: 'reserve', label: msg('usage.quota_detail_reserve', {}, l), value: parts.join(' · ') });
      }
    }
  }
  return { lines };
}

export function formatSessionQuotaShare(sharePct: number|null|undefined, marginPct: number|null|undefined, billingTier: string|null|undefined, lang: string|null|undefined = undefined): string {
  const l = langOf(lang);
  if (billingTier === 'free') return msg('usage.quota_share_free', {}, l);
  if (billingTier === 'local') return msg('usage.quota_share_local', {}, l);
  if (sharePct == null || !Number.isFinite(sharePct)) return '—';
  const share = formatOneDecimal(sharePct, l);
  if (marginPct != null && Number.isFinite(marginPct)) {
    return msg('usage.quota_share_session', { share, margin: formatOneDecimal(marginPct, l) }, l);
  }
  return msg('usage.quota_share_session_no_margin', { share }, l);
}

/** Strict ground truth: null when unmeasured so no number is guessed. */
export function buildSessionQuotaModel(sharePct: number|null|undefined, marginPct: number|null|undefined, billingTier: string|null|undefined, lang: string|null|undefined = undefined): { shareText: string, marginExceedsShare: boolean, note: string } | null {
  const l = langOf(lang);
  if (billingTier === 'free' || billingTier === 'local') return null;
  if (sharePct == null || !Number.isFinite(sharePct)) return null;
  return {
    shareText: formatSessionQuotaShare(sharePct, marginPct, billingTier, l),
    marginExceedsShare: marginPct != null && Number.isFinite(marginPct) && marginPct > sharePct,
    note: msg('usage.quota_session_note', {}, l),
  };
}
