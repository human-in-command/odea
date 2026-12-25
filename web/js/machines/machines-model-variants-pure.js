// @ts-check
/*
 * Odea v2 — machines-model-variants-pure.js: the effort variants of one base model: the split of a suffixed identifier, the regrouping of a catalogue with its pills and ranks, the description sheet of a model. It reads the catalogue of the models module: layer 2.
 *
 * Pure logic: neither DOM nor network.
 */

import { agoraModel, modelCatalog } from './machines-models-pure.js';

/** @typedef {import('./machines-models-pure.js').CatalogueModel} CatalogueModel */
/**
 * A model as the offer carries it: a string or an object (`id`, `label`, `default`, `window`).
 * @typedef {{id?: string, label?: string, default?: boolean, window?: number}} RawModel
 */
/**
 * The descriptive sheet of a model: its rank and its texts (cost, benchmark, media).
 * @typedef {{rank?: number, description?: string, cost?: string, benchmark?: string, media?: string}} ModelSheet
 */
/**
 * A group of models: one entry, or a base model with its effort pills.
 * @typedef {{base: string, libelle: string, defaultId: string, defaut: boolean, estAgora: boolean, fenetre: number | null, fiche: ModelSheet | null, rang: number, ordreOrig: number, efforts: {niveau: string, id: string}[]}} ModelGroup
 */

const SUFFIX_EFFORTS = ['low', 'medium', 'high', 'xhigh', 'max'];
const RE_EFFORT_END = /^(.*?)-(low|medium|high|xhigh|max)$/i;
export const RE_EFFORT_LABEL = /\s*\((?:low|medium|high|xhigh|extra high|max)\)\s*$/i;

/** @param {string | RawModel | undefined} m @returns {m is RawModel} */
const isRawModel = (m) => !!m && typeof m === 'object';

/**
 * Splits an identifier with an effort suffix (`gemini-4-carbon-medium` → `{base:
 * 'gemini-4-carbon', effort: 'medium'}`), or null without a suffix.
 */
/** @param {unknown} id @returns {{base: string, effort: string} | null} */
export function extractModelEffort(id) {
  const m = RE_EFFORT_END.exec(String(id || '').trim());
  if (!m || !m[1]) return null;
  return { base: m[1].toLowerCase(), effort: m[2].toLowerCase() };
}

/**
 * Groups the effort variants of one base model when the catalogue counts at least two
 * (`gemini-4-carbon-{low,medium,high}` → 1 entry + pills `low · medium · high`), sorts from
 * lightest to strongest according to `descriptions` (increasing `rang`) and attaches the
 * descriptive sheet.
 */
/**
 * @param {Array<string | RawModel>} catalogue
 * @param {unknown} agora
 * @param {Record<string, ModelSheet> | null} descriptions
 * @returns {ModelGroup[]}
 */
export function regroupModelsByBase(catalogue, agora = null, descriptions = null) {
  const cat = modelCatalog(catalogue);
  /** @type {Map<string, number>} */
  const windowById = new Map();
  for (const m of catalogue || []) {
    if (m && typeof m === 'object' && typeof m.id === 'string' && Number.isFinite(Number(m.window)) && Number(m.window) > 0) {
      windowById.set(m.id.trim(), Number(m.window));
    }
  }
  const ag = agoraModel(cat, agora);
  /** @type {Record<string, ModelSheet>} */
  const descriptionMap = descriptions && typeof descriptions === 'object' ? descriptions : {};
  /** @param {string} id @returns {ModelSheet | null} */
  const sheetOf = (id) => descriptionMap[id] || null;
  /** @type {Map<string, {m: CatalogueModel, effort: string}[]>} */
  const byBase = new Map();
  for (const m of cat) {
    const dec = extractModelEffort(m.id);
    if (!dec) continue;
    const bucket = byBase.get(dec.base);
    if (bucket) bucket.push({ m, effort: dec.effort });
    else byBase.set(dec.base, [{ m, effort: dec.effort }]);
  }
  /** @type {ModelGroup[]} */
  const groups = [];
  /** @type {Set<string>} */
  const seenOnes = new Set();
  for (const m of cat) {
    const dec = extractModelEffort(m.id);
    const siblings = dec && byBase.get(dec.base);
    if (!siblings || siblings.length < 2) {
      const f = sheetOf(m.id);
      groups.push({
        base: m.id,
        libelle: m.label,
        defaultId: m.id,
        defaut: m.default,
        estAgora: ag === m.id,
        fenetre: windowById.get(m.id) || null,
        fiche: f,
        rang: f && Number.isFinite(f.rank) ? Number(f.rank) : 90,
        ordreOrig: groups.length,
        efforts: [],
      });
      continue;
    }
    if (seenOnes.has(dec.base)) continue;
    seenOnes.add(dec.base);
    const sortedOnes = siblings.slice().sort((a, b) => SUFFIX_EFFORTS.indexOf(a.effort) - SUFFIX_EFFORTS.indexOf(b.effort));
    const preference = sortedOnes.find((x) => x.m.id === ag)
      || sortedOnes.find((x) => x.m.default)
      || sortedOnes.find((x) => x.effort === 'medium')
      || sortedOnes.find((x) => x.effort === 'high')
      || sortedOnes[0];
    const shortLabel = preference.m.label.replace(RE_EFFORT_LABEL, '').trim() || dec.base;
    const f = sheetOf(preference.m.id);
    groups.push({
      base: dec.base,
      libelle: shortLabel,
      defaultId: preference.m.id,
      defaut: sortedOnes.some((x) => x.m.default),
      estAgora: sortedOnes.some((x) => x.m.id === ag),
      fenetre: windowById.get(preference.m.id) || null,
      fiche: f,
      rang: f && Number.isFinite(f.rank) ? Number(f.rank) : 90,
      ordreOrig: groups.length,
      efforts: sortedOnes.map((x) => ({ niveau: x.effort, id: x.m.id })),
    });
  }
  if (Object.keys(descriptionMap).length) {
    groups.sort((a, b) => (a.rang - b.rang) || (a.ordreOrig - b.ordreOrig));
  }
  return groups;
}

/**
 * Formats the hint/description line under the model selector (`{badges, description}`), or
 * null if the model has no sheet.
 */
/**
 * @param {string | null | undefined} chosenModel
 * @param {Array<string | RawModel> | null | undefined} catalogue
 * @param {unknown} agora
 * @param {Record<string, ModelSheet> | null} descriptions
 */
export function modelDescriptionSummary(chosenModel, catalogue, agora = null, descriptions = null) {
  const cat = modelCatalog(catalogue);
  if (!cat.length) return null;
  const ag = agoraModel(cat, agora);
  const preferred = cat.find((m) => m.default) || cat[0];
  const idEff = chosenModel || ag || (preferred ? preferred.id : '') || '';
  /** @type {Record<string, ModelSheet>} */
  const descriptionMap = descriptions && typeof descriptions === 'object' ? descriptions : {};
  const f = descriptionMap[idEff];
  if (!f || !f.description) return null;
  const raw = (catalogue || []).filter(isRawModel).find((m) => typeof m.id === 'string' && m.id.trim() === idEff);
  const rawWindow = raw && Number.isFinite(Number(raw.window)) && Number(raw.window) > 0 ? Number(raw.window) : null;
  const win = rawWindow
    ? (rawWindow >= 1000000 ? '1 M' : `${Math.round(rawWindow / 1024)} k`)
    : null;
  const badgeList = [f.cost, f.benchmark, win, f.media].filter(Boolean);
  return { badges: badgeList, description: f.description };
}
