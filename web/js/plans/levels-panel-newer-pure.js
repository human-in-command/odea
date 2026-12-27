// @ts-check

import { formatTokensShort, formatUsd } from '../core/formats-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { scopeLabel } from './plan-metering-core-pure.js';
import { accountName, modelName } from './levels-panel-pure.js';

/**
 * @typedef {object} NewerModel
 * @property {string} tool
 * @property {string} provider
 * @property {number} rank
 * @property {string} model
 * @property {string} used
 * @property {string} choice_id
 * @property {string} [quota_key] "" when the provider has a single quota
 * @property {number} machines
 * @property {number} machines_total
 * @property {number|null} price_input_per_m
 * @property {number|null} price_output_per_m
 * @property {number|null} context_window
 */

/** @param {NewerModel} o @returns {string} */
function priceText(o) {
  if (o.price_input_per_m == null || o.price_output_per_m == null || o.context_window == null) {
    return tp('levels.newer_price_unknown');
  }
  return tp('levels.newer_price', {
    input: formatUsd(o.price_input_per_m),
    output: formatUsd(o.price_output_per_m),
    context: formatTokensShort(o.context_window),
  });
}

/** @param {NewerModel} o @returns {string} */
function machinesText(o) {
  const without = o.machines_total - o.machines;
  if (without <= 0) return '';
  return tn('levels.newer_partial', without, { have: o.machines, total: o.machines_total });
}

/**
 * @param {{newer_models?: Array<NewerModel>|null}|null|undefined} view
 * @param {number} rank
 * @param {Map<string|number, string>|null} names
 */
export function newerModelLines(view, rank, names) {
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
