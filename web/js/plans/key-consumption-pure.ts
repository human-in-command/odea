import { tp } from '../i18n/i18n-pure.ts';
import { formatTokensShort, formatUsd } from '../core/formats-pure.ts';

export type KeyConsumption = import('../../../tests/front/types/api.generated.js').UiQuotaKeyConsumption;
type Period = import('../../../tests/front/types/api.generated.js').UiQuotaConsumptionPeriod;

export type ConsumptionView = {
  lines: Array<{label: string, value: string}>;
  note: string|null;
  unpriced: string|null;
};

const costText = (period: Period): string => (period.cost_usd == null
  ? tp('abonnements.consumption_price_unknown') : formatUsd(period.cost_usd));

function unpricedText(periods: Period[]): string|null {
  const models = [...new Set(periods.flatMap((p) => p.unpriced_models || []))]
    .map((m) => m || tp('abonnements.consumption_model_unknown'));
  return models.length ? tp('abonnements.consumption_unpriced', { models: models.join(', ') }) : null;
}

export function consumptionView(consumption: KeyConsumption|null|undefined): ConsumptionView|null {
  if (!consumption) return null;
  if (consumption.state === 'unreadable') return { lines: [], note: tp('unread.value'), unpriced: null };
  if (consumption.state === 'never_used') return { lines: [], note: tp('abonnements.consumption_never_used'), unpriced: null };
  const periods = consumption.periods || [];
  return {
    lines: periods.map((p) => ({
      label: tp(`abonnements.consumption_period_${p.period}`),
      value: tp('abonnements.consumption_value', { tokens: formatTokensShort(p.tokens), cost: costText(p) }),
    })),
    note: tp('abonnements.consumption_scope'),
    unpriced: unpricedText(periods),
  };
}

export function headerCostText(accounts: Array<{consumption?: KeyConsumption|null}>): string|null {
  const consumption = accounts.length === 1 ? accounts[0].consumption : null;
  if (!consumption) return null;
  if (consumption.state === 'unreadable') return tp('unread.value');
  if (consumption.state === 'never_used') return tp('abonnements.consumption_never_used');
  const month = (consumption.periods || []).find((p) => p.period === '30d');
  if (!month) return null;
  const key = (month.unpriced_models || []).length && month.cost_usd != null
    ? 'abonnements.consumption_header_partial' : 'abonnements.consumption_header';
  return tp(key, { cost: costText(month) });
}
