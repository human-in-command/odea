import { formatTokensShort, formatUsd } from '../core/formats-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.js';
import { scopeLabel } from './plan-metering-core-pure.ts';
import { accountName, modelName } from './levels-panel-pure.ts';

export type NewerModel = {
  tool: string;
  provider: string;
  rank: number;
  model: string;
  used: string;
  choice_id: string;
  quota_key?: string;
  machines: number;
  machines_total: number;
  price_input_per_m: number|null;
  price_output_per_m: number|null;
  context_window: number|null;
};

function priceText(o: NewerModel): string {
  if (o.price_input_per_m == null || o.price_output_per_m == null || o.context_window == null) {
    return tp('levels.newer_price_unknown');
  }
  return tp('levels.newer_price', {
    input: formatUsd(o.price_input_per_m),
    output: formatUsd(o.price_output_per_m),
    context: formatTokensShort(o.context_window),
  });
}

function machinesText(o: NewerModel): string {
  const without = o.machines_total - o.machines;
  if (without <= 0) return '';
  return tn('levels.newer_partial', without, { have: o.machines, total: o.machines_total });
}

export function newerModelLines(view: {newer_models?: Array<NewerModel>|null}|null|undefined, rank: number, names: Map<string|number, string>|null) {
  return ((view && view.newer_models) || []).filter((o) => o.rank === rank).map((o) => {
    const quota = o.quota_key || '';
    const choice = quota
      ? { tool: o.tool, provider: o.provider, rank: o.rank, model_id: o.choice_id, quota_key: quota }
      : { tool: o.tool, provider: o.provider, rank: o.rank, model_id: o.choice_id };
    return {
      text: tp('levels.newer_line', { model: modelName(o.model, ''), used: modelName(o.used, '') }),
      account: quota ? `${accountName(o.provider, null, names)} · ${scopeLabel(quota)}` : accountName(o.provider, null, names),
      price: priceText(o),
      machines: machinesText(o),
      use: { choices: [choice] },
      keep: { tool: o.tool, provider: o.provider, rank: o.rank, model: o.model },
    };
  });
}
