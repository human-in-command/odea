// @ts-check
/*
 * Odea v2 — the user's interface, levels-panel-newer-pure.js:
 * what the "Levels" panel says of a newer model a level does not use yet (#1742), and what
 * its two buttons send.
 *
 * The offers are `newer_models` of GET /api/v3/ui/model-selection/panel: which model is
 * newer is the server's rule. No DOM, no network: tested under node --test
 * (tests/front/plans/levels-panel-newer.test.mjs).
 */

import { formatTokensShort, formatUsd } from '../core/formats-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { accountName, modelName } from './levels-panel-pure.js';

/**
 * One offer as served.
 * @typedef {object} NewerModel
 * @property {string} tool
 * @property {string} provider
 * @property {number} rank
 * @property {string} model
 * @property {string} used
 * @property {string} choice_id
 * @property {number} machines
 * @property {number} machines_total
 * @property {number|null} price_input_per_m
 * @property {number|null} price_output_per_m
 * @property {number|null} context_window
 */

/** The price of an offer, or that it is unknown: never a figure the server did not give. */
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

/** What the machines without the model lose; '' when every machine declares it. */
/** @param {NewerModel} o @returns {string} */
function machinesText(o) {
  const without = o.machines_total - o.machines;
  if (without <= 0) return '';
  return tn('levels.newer_partial', without, { have: o.machines, total: o.machines_total });
}

/**
 * The lines of one level: the sentence, the price, what other machines lose, and the body
 * of each button's request.
 */
/**
 * @param {{newer_models?: Array<NewerModel>|null}|null|undefined} view
 * @param {number} rank
 * @param {Map<string|number, string>|null} names
 */
export function newerModelLines(view, rank, names) {
  return ((view && view.newer_models) || []).filter((o) => o.rank === rank).map((o) => ({
    text: tp('levels.newer_line', { model: modelName(o.model, ''), used: modelName(o.used, '') }),
    account: accountName(o.provider, null, names),
    price: priceText(o),
    machines: machinesText(o),
    use: { choices: [{ tool: o.tool, provider: o.provider, rank: o.rank, model_id: o.choice_id }] },
    keep: { tool: o.tool, provider: o.provider, rank: o.rank, model: o.model },
  }));
}
