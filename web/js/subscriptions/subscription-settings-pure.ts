import type { Reply } from '../../../tests/front/types/api.generated.js';
import { tp } from '../i18n/i18n-pure.ts';
import { k } from '../sessions/auto-handoff-pure.ts';
import { WARM_HIBERNATE_BOUNDS, warmHibernateState } from '../sessions/warm-hibernate-pure.ts';

export type SubscriptionSettings = Reply<'GET /api/v3/ui/settings/auto-handoff'>;

export type UnavailableSwitchView = {
  enabled: boolean;
  title: string;
  explain: string;
  nextPayload: { on_unavailable: boolean };
};

export type WarmHibernateFormDraft = {
  idleMinutes: string;
  contextMin: string;
  fallbackRequests: string;
  fallbackTokens: string;
};

export type SubscriptionSettingsView = {
  status: 'error' | 'ready';
  title: string;
  loadError: string | null;
  saveError: string | null;
  whError: string | null;
  whSaved: boolean;
  unavailable: UnavailableSwitchView;
  warmHibernate: ReturnType<typeof warmHibernateState>;
  draft: WarmHibernateFormDraft;
  bounds: typeof WARM_HIBERNATE_BOUNDS;
  idleHint: string;
  contextHint: string;
  fallbackRequestsHint: string;
  fallbackTokensHint: string;
};

export function unavailableSwitchState(setting: SubscriptionSettings | null): UnavailableSwitchView {
  const enabled = Boolean(setting && setting.on_unavailable);
  return {
    enabled,
    title: tp('ra.unavailable_title'),
    explain: tp('ra.unavailable_explain'),
    nextPayload: { on_unavailable: !enabled },
  };
}

export function warmHibernateDraftFromSetting(setting: SubscriptionSettings | null): WarmHibernateFormDraft {
  const wh = warmHibernateState(setting);
  return {
    idleMinutes: String(wh.idleMinutes),
    contextMin: String(wh.contextMin),
    fallbackRequests: wh.fallbackRequests != null ? String(wh.fallbackRequests) : '',
    fallbackTokens: wh.fallbackTokens != null ? String(wh.fallbackTokens) : '',
  };
}

export function formatSubscriptionSettingsError(info: { why?: string; message?: string } | null | undefined): string {
  return (info && (info.why || info.message)) || tp('ra.err_not_set');
}

export function buildSubscriptionSettingsView(
  setting: SubscriptionSettings | null,
  opts: { loadFailed?: boolean; saveError?: string | null; whError?: string | null; whSaved?: boolean } = {},
): SubscriptionSettingsView {
  const b = WARM_HIBERNATE_BOUNDS;
  const wh = warmHibernateState(setting);
  return {
    status: !setting || opts.loadFailed ? 'error' : 'ready',
    title: tp('abonnements.settings_title'),
    loadError: !setting || opts.loadFailed ? tp('abonnements.settings_failed') : null,
    saveError: opts.saveError || null,
    whError: opts.whError || null,
    whSaved: Boolean(opts.whSaved),
    unavailable: unavailableSwitchState(setting),
    warmHibernate: wh,
    draft: warmHibernateDraftFromSetting(setting),
    bounds: b,
    idleHint: tp('wh.idle_hint', { min: b.idleMinutes.min, max: b.idleMinutes.max }),
    contextHint: tp('wh.context_hint', { min: k(b.contextMin.min), max: k(b.contextMin.max) }),
    fallbackRequestsHint: tp('wh.fallback_hint', { def: b.fallbackRequests.default }),
    fallbackTokensHint: tp('wh.fallback_hint', { def: k(b.fallbackTokens.default) }),
  };
}
