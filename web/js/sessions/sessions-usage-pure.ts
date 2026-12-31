import type { SessionLine } from './session-row-pure.ts';
import type { Apiv3BillingTier } from '../../../tests/front/types/api.generated.js';
import { tp } from '../i18n/i18n-pure.ts';

export type BillingTier = Apiv3BillingTier;
export type { SessionLine };

export function sessionAccountKey(s: SessionLine|null|undefined): string { return (s && (s.account_label || s.provider)) || ''; }

export function sessionUsageTokens(s: SessionLine|null|undefined): number|null {
  const u = s && s.usage;
  if (!u) return null;
  if (typeof u.tokens === 'number') return u.tokens;
  return (u.input || 0) + (u.output || 0) + (u.cache_read || 0) + (u.cache_write || 0) || null;
}

// Server-computed API equivalent, never a bill; independent of usage-pure.js.
export function sessionEstimatedCost(s: SessionLine|null|undefined): number|null {
  const u = s && s.usage;
  if (!u) return null;
  return typeof u.estimated_cost_usd === 'number' && Number.isFinite(u.estimated_cost_usd)
    ? u.estimated_cost_usd
    : null;
}

export function usageTokensText(n: number|null|undefined): string|null {
  if (n == null) return null;
  if (n >= 1e6) return `${(n / 1e6).toFixed(n >= 1e7 ? 0 : 1)} M`;
  if (n >= 1e3) return `${Math.round(n / 1e3)} k`;
  return String(n);
}

export function usageCostText(c: number|null|undefined): string|null {
  if (c === 0) return '$0';
  return c == null ? null : `~$${c >= 100 ? Math.round(c) : c.toFixed(2)}`;
}

export function sessionUsageText(s: SessionLine|null|undefined): string|null {
  return [usageTokensText(sessionUsageTokens(s)), usageCostText(sessionEstimatedCost(s))]
    .filter(Boolean).join(' · ') || null;
}

export function sessionUsageTitle(s: SessionLine|null|undefined): string|null {
  const u = s && s.usage;
  if (!u) return null;
  return tp('ss.usage_tip', {
    in: usageTokensText(u.input) || '0', out: usageTokensText(u.output) || '0',
    cr: usageTokensText(u.cache_read) || '0', cw: usageTokensText(u.cache_write) || '0',
    req: u.requests != null ? u.requests : '—',
  });
}

