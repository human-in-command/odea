// @ts-check

import { TOOLS, providerName } from '../core/tools.js';
import { canonicalAccountName } from '../plans/account-quota-pure.js';
import { machineOf } from './network-pure.js';

/** @type {Record<string, string>} */
const TINTS = {
  openrouter: 'depot-4',
  kilo: 'depot-9',
  requesty: 'depot-3',
  opencode: 'depot-2',
  zai: 'depot-0',
  anthropic: 'depot-1',
  google: 'depot-12',
  cursor: 'depot-11',
  deepseek: 'depot-5',
  mistral: 'depot-10',
};
/**
 * @typedef {object} BandSession
 * @property {string|null} [provider]
 * @property {string|null} [account_label]
 * @property {string|null} [tool_account_label]
 * @property {string|null} [agent_handle]
 */

const NEUTRAL = 'compte-autre';
/** @type {Record<string, string>} */
export const LOCAL = {
  'local': 'Local', 'local-llm': 'Local', 'ollama': 'Ollama', 'lmstudio': 'LM Studio',
  'lm-studio': 'LM Studio', 'vllm': 'vLLM', 'llamacpp': 'llama.cpp',
};
const LOCAL_TINT = 'depot-6';
// Multi-provider tool that must never fall back to a guessed account.
const NEVER_GUESS = new Set(['opencode']);

/** @param {string|null|undefined} v @returns {string} */
function clean(v) { return typeof v === 'string' ? v.trim().toLowerCase() : ''; }

/**
 * @param {string} toolKey
 * @returns {{provider?: string, account?: string}}
 */
function sheetOf(toolKey) {
  const f = TOOLS[toolKey] || null;
  if (!f) return {};
  if (f.provider || f.account !== undefined) return f;
  const same = (/** @type {import('../core/tools.js').ToolSheet} */ o) => (f.family && o.family === f.family) || (f.icon && o.icon === f.icon);
  const sibling = Object.values(TOOLS).find((o) => same(o) && (o.provider || o.account !== undefined));
  return sibling ? { provider: sibling.provider, account: sibling.account } : {};
}

// Always reflects the subscription (never the model); single-vendor tools on their own subscription omit the lintel.
/**
 * @param {BandSession|null|undefined} s
 * @param {string} toolKey
 * @returns {{text: string, tint: string}|null}
 */
export function subscriptionOf(s, toolKey) {
  const provider = clean(s && s.provider);
  const tool = sheetOf(toolKey);
  const own = clean(tool.provider);
  let key = provider === 'lm-studio' ? 'lmstudio' : provider;
  if (!key && !NEVER_GUESS.has(toolKey)) key = own;
  if (!key) return { text: '?', tint: NEUTRAL };
  const local = Object.hasOwn(LOCAL, key);
  if (!local && providerName(key) === key) return { text: '?', tint: NEUTRAL };
  // Single-vendor tool on its own subscription is already shown by its icon.
  if (tool.account === undefined && key === own) return null;
  // Account label only names local accounts; hosted accounts use the canonical provider name.
  const label = String((s && (s.account_label || s.tool_account_label)) || '').trim();
  const account = local
    ? { provider: key, label: label || LOCAL[key], type: 'local' }
    : { provider: key, label };
  return { text: canonicalAccountName(account, []) || '?', tint: local ? LOCAL_TINT : TINTS[key] || NEUTRAL };
}

/**
 * @param {BandSession|null|undefined} s @param {string} toolKey
 * @returns {{lintel: {text: string, tint: string}|null, plinth: {text: string}}}
 */
export function bandsOf(s, toolKey) {
  const machine = machineOf(s && s.agent_handle);
  return {
    lintel: subscriptionOf(s, toolKey),
    plinth: { text: machine || '?' },
  };
}

/**
 * @param {{depots: string[], comptes: {autre: string} & Record<string, string>}} P @param {string} tint
 * @returns {string}
 */
export function bandTint(P, tint) {
  if (tint.startsWith('depot-')) return P.depots[Number(tint.slice(6))] || P.comptes.autre;
  if (tint.startsWith('compte-')) return P.comptes[tint.slice(7)] || P.comptes.autre;
  return P.comptes.autre;
}

// Head texture space is 128 units (apex 58, shoulders ±50.2/±29); HEAD_K scales to node radius r.
export const BANDS = {
  PXU: 4,
  APEX: 58, SX: 50.2, SY: 29,
  LINTEL: { top: 94, chamfer: 10, margin: 18, min: 60.2, max: 104, textY: 74 },
  PLINTH: { top: -54, bottom: -78, chamfer: 12, margin: 20, min: 64.2, max: 108, textY: -66 },
  // Hide text below headPx (with hysteresis) where 0.36r labels become unreadable.
  FAR: { headPx: 28, hysteresis: 2, lintel: { y: 62, w: 56, h: 10 }, plinth: { y: -62, w: 48, h: 7 } },
  HEAD_K: 2.5 / 128,
};

/**
 * @param {boolean|null} prev @param {number} headPx @returns {boolean}
 */
export function bandsFar(prev, headPx) {
  const threshold = BANDS.FAR.headPx + (prev ? BANDS.FAR.hysteresis : 0);
  return headPx < threshold;
}

// Labels sit above lintel top (+3 stroke) so they never overlap it.
export const LABEL_K = (BANDS.LINTEL.top + 3) * BANDS.HEAD_K;

/**
 * @param {string} text @param {number} maxUnits @param {(t: string) => number} measure
 * @returns {string}
 */
export function fitName(text, maxUnits, measure) {
  const t = String(text || '?');
  if (measure(t) <= maxUnits) return t;
  let cut = t.length - 1;
  while (cut > 1 && measure(`${t.slice(0, cut)}…`) > maxUnits) cut -= 1;
  return `${t.slice(0, cut)}…`;
}

/**
 * @param {number} wU
 */
export function lintelProfile(wU) {
  const B = BANDS.LINTEL;
  const half = Math.min(Math.max(B.min, wU / 2 + B.margin), B.max);
  const yMin = BANDS.SY - 3, yMax = B.top + 3;
  return {
    half, wU: half * 2 + 6, hU: yMax - yMin, yMin, yMax, textY: B.textY,
    anchorY: BANDS.APEX, // notch rides on head apex
    cyFrac: (yMax - BANDS.APEX) / (yMax - yMin),
    points: [[-half + B.chamfer, B.top], [half - B.chamfer, B.top],
      [half, B.top - B.chamfer], [half, BANDS.SY], [BANDS.SX, BANDS.SY], [0, BANDS.APEX],
      [-BANDS.SX, BANDS.SY], [-half, BANDS.SY], [-half, B.top - B.chamfer]],
  };
}

/**
 * @param {number} wU
 */
export function plinthProfile(wU) {
  const B = BANDS.PLINTH;
  const half = Math.min(Math.max(B.min, wU / 2 + B.margin), B.max);
  const yMin = B.bottom - 3, yMax = B.top + 3;
  return {
    half, wU: half * 2 + 6, hU: yMax - yMin, yMin, yMax, textY: B.textY,
    anchorY: B.top, // plate starts above head bottom point
    cyFrac: (yMax - B.top) / (yMax - yMin),
    points: [[-half, B.top], [half, B.top], [half, B.bottom + B.chamfer],
      [half - B.chamfer, B.bottom], [-half + B.chamfer, B.bottom], [-half, B.bottom + B.chamfer]],
  };
}

/**
 * @param {'lintel'|'plinth'} kind
 */
export function farProfile(kind) {
  const F = kind === 'lintel' ? BANDS.FAR.lintel : BANDS.FAR.plinth;
  return {
    wU: F.w + 4, hU: F.h + 4, anchorY: F.y,
    cyFrac: kind === 'lintel' ? 1 : 0, // edge resting against the head at anchor
  };
}
