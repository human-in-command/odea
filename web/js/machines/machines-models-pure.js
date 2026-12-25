// @ts-check

import { tn, tp } from '../i18n/i18n-pure.js';
import { bodyEffort } from './machines-effort-pure.js';

/**
 * @typedef {{id: string, label: string, default: boolean}} CatalogueModel
 */

export const MODEL_LABEL_MAX = 60;

/** A catalogue entry as the offer carries it: a model ID string, or an object. @typedef {string | {id?: unknown, label?: unknown, default?: unknown}} RawModelEntry */

/**
 * @param {Array<string | {id?: unknown, label?: unknown, default?: unknown}> | null | undefined} raw
 * @returns {CatalogueModel[]}
 */
export function modelCatalog(raw) {
  /** @type {CatalogueModel[]} */
  const out = [];
  const seenOnes = new Set();
  let defaultTaken = false;
  for (const m of raw || []) {
    if (typeof m === 'string') {
      const id = m.trim().slice(0, 100);
      if (!id || seenOnes.has(id)) continue;
      seenOnes.add(id);
      out.push({ id, label: (id.split('/').pop() || '').slice(0, MODEL_LABEL_MAX), default: false });
      continue;
    }
    if (!m || typeof m !== 'object') continue;
    const id = typeof m.id === 'string' ? m.id.trim().slice(0, 100) : '';
    if (!id || seenOnes.has(id)) continue;
    seenOnes.add(id);
    const lib = (typeof m.label === 'string' ? m.label.trim() : '').slice(0, MODEL_LABEL_MAX);
    const fallback = !!m.default && !defaultTaken;
    defaultTaken = defaultTaken || !!m.default;
    out.push({ id, label: lib || id.split('/').pop() || '', default: fallback });
  }
  return out;
}

/**
 * @param {Array<string | {id?: unknown, label?: unknown, default?: unknown}> | null | undefined} catalogue
 * @param {unknown} agora
 * @returns {string | null}
 */
export function agoraModel(catalogue, agora) {
  const a = typeof agora === 'string' ? agora.trim() : '';
  if (!a) return null;
  return modelCatalog(catalogue).some((m) => m.id === a) ? a : null;
}

/** @param {{models?: RawModelEntry[] | null, agora_model?: unknown} | null | undefined} offer @returns {string} */
export function initialModel(offer) {
  const o = offer || {};
  return agoraModel(o.models, o.agora_model) || '';
}

/** @param {CatalogueModel} m @param {string | null} agora @returns {string} */
function lineLabel(m, agora) {
  if (agora && m.id === agora) return tp('machines.model_agora_default', { nom: m.label });
  return m.default ? tp('machines.model_default', { nom: m.label }) : m.label;
}

/**
 * @param {RawModelEntry[] | null | undefined} catalogue
 * @param {string | null | undefined} chosen
 * @param {unknown} [agora]
 * @returns {string}
 */
export function chosenModelLabel(catalogue, chosen, agora) {
  const cat = modelCatalog(catalogue);
  const d = cat.find((m) => m.default) || null;
  const m = chosen ? cat.find((x) => x.id === chosen) : null;
  if (!m) return d ? tp('machines.tool_default_named', { nom: d.label }) : tp('machines.tool_default');
  return lineLabel(m, agoraModel(cat, agora));
}

/** @param {{lines: unknown[], reste?: number} | null | undefined} result @returns {string} */
export function listText(result) {
  const r = result || { lines: [], reste: 0 };
  if (!r.lines.length) return tp('machines.no_model');
  if (!r.reste) return '';
  return tn('machines.model_others', r.reste);
}

/** @param {{id: string}[] | null | undefined} lines @param {string | null | undefined} id @returns {number} */
export function currentIndex(lines, id) {
  const i = (lines || []).findIndex((l) => l.id === (id || ''));
  if (i >= 0) return i;
  return lines && lines.length ? 0 : -1;
}

/**
 * @param {{index: number, n?: number, requete?: string}} state
 * @param {string} key
 * @returns {{index: number, action: string}}
 */
export function pickerKey(state, key) {
  const n = state.n || 0;
  const index = state.index;
  if (key === 'ArrowDown') {
    if (!n) return { index: -1, action: 'rien' };
    return { index: index < 0 ? 0 : Math.min(n - 1, index + 1), action: 'rien' };
  }
  if (key === 'ArrowUp') {
    if (!n) return { index: -1, action: 'rien' };
    return { index: index <= 0 ? 0 : index - 1, action: 'rien' };
  }
  if (key === 'Home') return { index: n ? 0 : -1, action: 'rien' };
  if (key === 'End') return { index: n ? n - 1 : -1, action: 'rien' };
  if (key === 'Enter') {
    if (index >= 0 && index < n) return { index, action: 'choisir' };
    return { index, action: 'rien' };
  }
  if (key === 'Escape') {
    if (state.requete) return { index: n ? 0 : -1, action: 'effacer' };
    return { index, action: 'fermer' };
  }
  return { index, action: 'rien' };
}

/** @param {unknown} model @param {RawModelEntry[] | null | undefined} catalogue @returns {string | null} */
export function sentModel(model, catalogue) {
  const m = typeof model === 'string' ? model.trim() : '';
  if (!m) return null;
  return modelCatalog(catalogue).some((x) => x.id === m) ? m : null;
}

// Send catalogue default when none is chosen so the server never picks a different level (#1039).
/** @param {unknown} model @param {RawModelEntry[] | null | undefined} catalogue @param {unknown} agora @returns {string | null} */
export function creationModel(model, catalogue, agora) {
  const mid = sentModel(model, catalogue);
  if (mid) return mid;
  const d = modelCatalog(catalogue).find((m) => m.default);
  if (d) return d.id;
  return agoraModel(catalogue, agora) ? '' : null;
}

/** @param {unknown} model @param {RawModelEntry[] | null | undefined} catalogue @param {unknown} [agora] @returns {{model?: string}} */
export function launchFields(model, catalogue, agora = null) {
  const mid = creationModel(model, catalogue, agora);
  return mid !== null ? { model: mid } : {};
}

// Send only level when chosen and not overridden so the server persists requested_level.
/**
 * @param {{level?: string, model?: unknown, catalogue?: RawModelEntry[], agora?: unknown, effort?: unknown}} [opts]
 * @returns {{level?: string, model?: string, reasoning?: string}}
 */
export function launchSelectionFields({ level = '', model = '', catalogue = [], agora = null, effort = '' } = {}) {
  const lv = typeof level === 'string' ? level.trim().toLowerCase() : '';
  if (lv) return { level: lv };
  return {
    ...launchFields(model, catalogue, agora),
    ...bodyEffort(effort),
  };
}
