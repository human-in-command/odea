// @ts-check

/** @typedef {import('../../../tests/front/types/api.generated.js').OrchestrationModelSelectionViewJSON} SelectionView */
/** @typedef {import('../../../tests/front/types/api.generated.js').OrchestrationModelSelectionLevelEntryJSON} LevelEntry */

/**
 * @typedef {number | string | { rank?: number | string, role?: string } | null | undefined} TierRef
 */

/**
 * @typedef {{ model?: string | null, effort?: string | null, level?: TierRef, rank?: number,
 *   requested_level?: TierRef }} TierSession
 */

/**
 * @typedef {string | { id?: string, default?: boolean } | Record<string, unknown>} CatalogEntry
 */

/**
 * @typedef {{ window?: string, utilization?: number | null, resets_at?: string | null }} QuotaWindow
 */

/**
 * @typedef {object} AccountSummary
 * @property {string} provider
 * @property {string} libelle
 * @property {number | null} remplissage
 * @property {boolean} sature
 * @property {boolean} partiellement_sature
 * @property {boolean} [manuel_seulement]
 * @property {string} [detail_scopes]
 * @property {{ window?: string, dans: string | null } | null} [remise]
 */

/** @typedef {{ scope: string, remplissage: number | null, sature: boolean }} ScopeState */

/** @typedef {{ rank: number, key: string, label: string, help: string, defaut?: boolean }} CognitiveTier */

import { tp } from '../i18n/i18n-pure.js';
import { effortLevel } from './model-pure.js';

export const MODEL_SELECTION_ROLES = [
  { rang: 10, get libelle() { return tp('tier.10.label'); }, get aide() { return tp('tier.10.help'); } },
  { rang: 20, get libelle() { return tp('tier.20.label'); }, get aide() { return tp('tier.20.help'); }, defaut: true },
  { rang: 30, get libelle() { return tp('tier.30.label'); }, get aide() { return tp('tier.30.help'); } },
  { rang: 40, get libelle() { return tp('tier.40.label'); }, get aide() { return tp('tier.40.help'); } },
  { rang: 50, get libelle() { return tp('tier.50.label'); }, get aide() { return tp('tier.50.help'); } },
];

// Both legacy role keys (small-hands..no-one-else) and pre-1.0 tier keys (basic..max)
// resolve here so backend renames need no UI change.
export const COGNITIVE_TIERS = [
  { rank: 10, key: 'basic', get label() { return tp('tier.10.label'); }, get help() { return tp('tier.10.help'); } },
  { rank: 20, key: 'standard', get label() { return tp('tier.20.label'); }, get help() { return tp('tier.20.help'); }, defaut: true },
  { rank: 30, key: 'advanced', get label() { return tp('tier.30.label'); }, get help() { return tp('tier.30.help'); } },
  { rank: 40, key: 'expert', get label() { return tp('tier.40.label'); }, get help() { return tp('tier.40.help'); } },
  { rank: 50, key: 'max', get label() { return tp('tier.50.label'); }, get help() { return tp('tier.50.help'); } },
];

/** @type {Record<string, number>} */
const TIER_KEY_ALIASES = {
  'small-hands': 10, 'small_hands': 10, 'small hands': 10, helper: 10,
  'petite-main': 10, 'petite main': 10, 'petite_main': 10,
  agent: 20,
  coordinator: 30, coordinateur: 30,
  expert: 40,
  'no-one-else': 50, 'no_one_else': 50, 'no one else': 50,
  basic: 10, standard: 20, advanced: 30, max: 50,
};

/** @param {TierRef} v @returns {number | null} */
export function cognitiveTierRank(v) {
  if (v == null) return null;
  if (typeof v === 'object') return cognitiveTierRank(v.rank != null ? v.rank : v.role);
  if (typeof v === 'number') return COGNITIVE_TIERS.some((t) => t.rank === v) ? v : null;
  const s = String(v).trim().toLowerCase();
  if (!s) return null;
  if (/^\d+$/.test(s)) {
    const n = Number(s);
    return COGNITIVE_TIERS.some((t) => t.rank === n) ? n : null;
  }
  return TIER_KEY_ALIASES[s] || null;
}

/** @param {number} rank */
export function cognitiveTierOfRank(rank) {
  return COGNITIVE_TIERS.find((t) => t.rank === rank) || null;
}

/** @param {string} model @param {string | null | undefined} effort */
function cognitiveTierTooltip(model, effort) {
  const id = typeof model === 'string' ? model.trim() : '';
  if (!id) return null;
  const tier = effortLevel(effort);
  return tier ? `${id} · ${tier}` : id;
}

/**
 * @param {TierSession | null | undefined} session
 * @param {SelectionView | null | undefined} modelSelection
 * @returns {(CognitiveTier & { tooltip: string | null }) | null}
 */
export function cognitiveTierForSession(session, modelSelection) {
  if (!session) return null;
  const model = typeof session.model === 'string' ? session.model.trim() : '';
  const requested = cognitiveTierRank(session.requested_level);
  const explicit = requested != null ? requested
    : cognitiveTierRank(session.level != null ? session.level : session.rank);
  if (explicit != null) {
    const tier = /** @type {CognitiveTier} a known rank has its tier */ (cognitiveTierOfRank(explicit));
    return { ...tier, tooltip: cognitiveTierTooltip(model, session.effort) };
  }
  if (!model || !modelSelection || !modelSelection.levels) return null;
  const levels = modelSelection.levels;
  const eff = effortLevel(session.effort);
  const withEffort = eff && !model.toLowerCase().endsWith(`-${eff.toLowerCase()}`) ? `${model}-${eff}` : '';
  const targets = withEffort ? [withEffort, model] : [model];
  for (const pass of ['exact', 'base']) {
    for (const target of targets) {
      for (const { rank } of COGNITIVE_TIERS) {
        const entry = levels[rank] || levels[String(rank)];
        if (!entry) continue;
        const candidates = Array.isArray(entry.candidates) ? entry.candidates.map((c) => c && c.model_id) : [];
        for (const m of [entry.model, entry.choice && entry.choice.model, entry.fallback && entry.fallback.model, ...candidates]) {
          if (typeof m !== 'string' || !m) continue;
          if (pass === 'exact' ? m === target : modelBaseKey(m) === modelBaseKey(target)) {
            return { .../** @type {CognitiveTier} a known rank has its tier */ (cognitiveTierOfRank(rank)), tooltip: cognitiveTierTooltip(model, session.effort) };
          }
        }
      }
    }
  }
  return null;
}

/** @type {Record<string, string>} */
const TOOL_OF_PROVIDER = {
  anthropic: 'claude-code',
  google: 'gemini',
  zai: 'zcode',
  cursor: 'cursor-agent',
};

const RE_EFFORT = /-(?:low|medium|high|xhigh|max|fast|thinking)$/i;

/** @param {string | null | undefined} id @returns {string} */
export function modelBaseKey(id) {
  let s = String(id || '').trim();
  if (s.includes('/')) s = s.slice(s.lastIndexOf('/') + 1);
  s = s.toLowerCase();
  while (true) {
    const nextOne = s.replace(RE_EFFORT, '');
    if (nextOne === s || !nextOne) break;
    s = nextOne;
  }
  return s;
}

const DESCENDING_EFFORT_ORDER = ['xhigh', 'high', 'medium', 'low'];

// Missing explicit effort steps down (xhigh -> high -> medium -> low); otherwise prefers default then -medium.
/** @param {string | null | undefined} key @param {unknown} catalogue @returns {string} */
export function resolveModelInCatalog(key, catalogue) {
  const m = String(key || '').trim();
  if (!m || !Array.isArray(catalogue) || !catalogue.length) return '';
  const entryList = /** @type {{ id: string, default?: boolean }[]} */ (catalogue).filter((e) => e && typeof e.id === 'string' && e.id);
  const exact = entryList.find((e) => e.id === m);
  if (exact) return exact.id;
  const requestedTail = m.slice(m.lastIndexOf('/') + 1).toLowerCase();
  const requestedExactTail = entryList.find(
    (e) => e.id.slice(e.id.lastIndexOf('/') + 1).toLowerCase() === requestedTail,
  );
  if (requestedExactTail) return requestedExactTail.id;
  const base = modelBaseKey(m);
  const exactTail = entryList.find(
    (e) => e.id.slice(e.id.lastIndexOf('/') + 1).toLowerCase() === base,
  );
  if (exactTail && requestedTail === base) return exactTail.id;
  const variants = entryList.filter((e) => {
    const q = e.id.slice(e.id.lastIndexOf('/') + 1).toLowerCase();
    return q.startsWith(`${base}-`) && modelBaseKey(e.id) === base;
  });
  if (!variants.length) return exactTail ? exactTail.id : '';
  if (requestedTail !== base && requestedTail.startsWith(`${base}-`)) {
    const suf = requestedTail.slice(base.length + 1);
    const idx = DESCENDING_EFFORT_ORDER.indexOf(suf);
    if (idx >= 0) {
      for (const eff of DESCENDING_EFFORT_ORDER.slice(idx)) {
        const candidate = variants.find((e) => e.id.toLowerCase().endsWith(`-${eff}`));
        if (candidate) return candidate.id;
      }
    }
  }
  const def = variants.find((e) => e.default);
  if (def) return def.id;
  const median = variants.find((e) => e.id.toLowerCase().endsWith('-medium'));
  return (median || variants[0]).id;
}

/** @param {string | null | undefined} iso */
export function shortDueDate(iso, nowMs = Date.now()) {
  if (!iso) return null;
  const ms = Date.parse(iso);
  if (!Number.isFinite(ms)) return null;
  const s = Math.floor((ms - nowMs) / 1000);
  if (s <= 0) return null;
  if (s < 60) return '< 1 min';
  const min = Math.floor(s / 60);
  if (min < 60) return `${min}\u00a0min`;
  const h = Math.floor(min / 60);
  const rm = min % 60;
  if (h < 24) return (h < 6 && rm >= 5) ? `${h}h${String(rm).padStart(2, '0')}` : `${h}\u00a0h`;
  const j = Math.floor(h / 24);
  const rh = h % 24;
  return (j < 3 && rh > 0) ? `${j}\u00a0${tp('time.days_suffix')}\u00a0${rh}\u00a0h` : `${j}\u00a0${tp('time.days_suffix')}`;
}

/** @param {QuotaWindow[] | null | undefined} windows */
export function nextDelivery(windows, nowMs = Date.now()) {
  if (!Array.isArray(windows) || !windows.length) return null;
  const futures = windows
    .map((f) => ({
      window: f.window,
      utilization: Number(f.utilization || 0),
      resets_at: f.resets_at,
      ms: f.resets_at ? Date.parse(f.resets_at) : NaN,
      dans: shortDueDate(f.resets_at, nowMs),
    }))
    .filter((f) => f.dans && Number.isFinite(f.ms));
  if (!futures.length) return null;
  const tall = futures.filter((f) => f.utilization >= 50);
  if (tall.length) {
    tall.sort((a, b) => b.utilization - a.utilization || a.ms - b.ms);
    return tall[0];
  }
  futures.sort((a, b) => a.ms - b.ms);
  return futures[0];
}

/** @param {{ rank?: number, role?: string } | null | undefined} level */
export function modelSelectionRoleName(level) {
  const known = MODEL_SELECTION_ROLES.find((r) => r.rang === Number(level && level.rank));
  return known ? known.libelle : (level && level.role) || '';
}

/**
 * @param {SelectionView | null | undefined} view
 * @param {{ tool?: string, machine?: string, models?: unknown }[]} [offers]
 */
export function modelSelectionRoleCards(view, offers = [], machineName = '') {
  const levels = (view && view.levels) || {};
  const offerList = Array.isArray(offers) ? offers : [];
  return MODEL_SELECTION_ROLES.map((r) => {
    const tier = cognitiveTierOfRank(r.rang);
    const slug = (tier && tier.key) || '';
    const entry = levels[r.rang] || levels[String(r.rang)] || null;
    if (!entry) {
      return { ...r, slug, entree: null, disponible: false, sature: false, cible: null, outil: '', modeleId: '' };
    }
    const saturated = !!entry.saturated;
    const target = (saturated && entry.fallback) ? entry.fallback : entry;
    const tool = target.tool || TOOL_OF_PROVIDER[target.tool_account || ''] || '';
    const offer = tool
      ? (offerList.find((o) => o.tool === tool && (!machineName || o.machine === machineName))
        || offerList.find((o) => o.tool === tool) || null)
      : null;
    const modelId = offer ? resolveModelInCatalog(target.model, offer.models || []) : '';
    const available = !!offer && !(r.rang === 50 && saturated);
    return {
      ...r,
      slug,
      entree: entry,
      sature: saturated,
      // Never show a model the user lacks: without an offer, grey the card and name none (#1039).
      cible: { ...target, model: offer ? (modelId || target.model || '') : '' },
      outil: tool,
      modeleId: modelId,
      effort: target.effort || '',
      // Reserved tier (rank 50) never falls back when saturated.
      disponible: available,
      // Hide server explanation (which names its model) when this machine cannot run the level.
      explication: available ? (entry.explanation || '') : '',
    };
  });
}

/** @type {Record<string, string>} */
const BANNER_SCOPE_KEYS = {
  '': 'forfaits.scope_general_short',
  gemini: 'machines.scope_gemini',
  'claude-gpt': 'forfaits.scope_claude_gpt_short',
  fable: 'machines.scope_fable',
  opus: 'machines.scope_opus',
  sonnet: 'machines.scope_sonnet',
};

/** @param {string | null | undefined} scope */
export function modelSelectionScopeLabel(scope) {
  const sc = String(scope || '').trim().toLowerCase();
  if (Object.prototype.hasOwnProperty.call(BANNER_SCOPE_KEYS, sc)) {
    return tp(BANNER_SCOPE_KEYS[sc]);
  }
  return sc;
}

/** @param {Record<string, { filling?: number | null, saturated?: boolean } | null> | null | undefined} rawScopes @param {Array<{ scope?: string | null }> | null | undefined} [serverQuotas] */
function parseAccountScopes(rawScopes, serverQuotas) {
  if (!rawScopes || typeof rawScopes !== 'object') return [];
  /** @type {string[]} */
  const served = [];
  for (const q of serverQuotas || []) {
    const sc = String((q && q.scope) || '').trim().toLowerCase();
    if (!served.includes(sc)) served.push(sc);
  }
  return Object.entries(rawScopes)
    .map(([key, sv]) => ({
      scope: String(key || '').trim().toLowerCase(),
      remplissage: sv && sv.filling != null ? Number(sv.filling) : null,
      sature: !!(sv && sv.saturated),
    }))
    .sort((a, b) => {
      if (a.sature !== b.sature) return a.sature ? -1 : 1;
      const ra = served.indexOf(a.scope);
      const rb = served.indexOf(b.scope);
      return (ra >= 0 ? ra : served.length) - (rb >= 0 ? rb : served.length);
    });
}

/** @param {ScopeState} sc */
function formatScopeState(sc) {
  const label = modelSelectionScopeLabel(sc.scope);
  if (sc.sature) return `${label} ${tp('cp.saturated')}`;
  if (sc.remplissage == null) return `${label} —`;
  return `${label} ${Math.round(sc.remplissage)}\u00a0%`;
}

/** @param {SelectionView | null | undefined} view */
export function modelSelectionAccountSummary(view, nowMs = Date.now()) {
  const accounts = (view && Array.isArray(view.tool_accounts)) ? view.tool_accounts : [];
  return accounts
    .map((c) => {
      const scopes = parseAccountScopes(c.scopes, c.quotas);
      const allSaturated = scopes.length > 0 ? scopes.every((s) => s.sature) : !!c.saturated;
      const anySaturated = scopes.some((s) => s.sature);
      const partiallySaturated = scopes.length > 1 && anySaturated && !allSaturated;
      return {
        provider: c.provider,
        libelle: c.label || c.provider,
        remplissage: c.filling == null ? null : Number(c.filling),
        sature: allSaturated,
        partiellement_sature: partiallySaturated,
        scopes,
        detail_scopes: partiallySaturated ? scopes.map(formatScopeState).join(', ') : '',
        manuel_seulement: !!c.manual_only,
        remise: nextDelivery(c.windows || [], nowMs),
      };
    })
    .sort((a, b) => Number(a.manuel_seulement) - Number(b.manuel_seulement)
      || (a.remplissage ?? 101) - (b.remplissage ?? 101));
}

// Drops unmeasured accounts: they stay on /subscriptions, not in the spawn flow.
/** @param {SelectionView | null | undefined} view */
export function compactLaunchAccountSummary(view, nowMs = Date.now()) {
  const byKey = new Map();
  for (const cp of modelSelectionAccountSummary(view, nowMs)) {
    if (cp.remplissage == null && !cp.sature && !cp.partiellement_sature) continue;
    const key = `${String(cp.provider || '').trim().toLowerCase()}\0${String(cp.libelle || '').trim().toLowerCase()}`;
    const prev = byKey.get(key);
    // The summary sorts least-full first: a case-twin may come before the saturated one, so
    // replace a duplicate with the most constraining signal, never a more optimistic one.
    if (!prev || (cp.sature && !prev.sature)
      || (cp.sature === prev.sature && (cp.remplissage ?? -1) > (prev.remplissage ?? -1))) {
      byKey.set(key, cp);
    }
  }
  return [...byKey.values()];
}

/** @param {AccountSummary} cp */
export function launchAccountChip(cp) {
  const name = String(cp.libelle || cp.provider).trim().split(/\s+/)[0];
  const detail = !cp.manuel_seulement && !!cp.partiellement_sature && !!cp.detail_scopes;
  const resetSuffix = cp.remise ? tp('cp.reset_in', {
    fenetre: cp.remise.window === 'week' ? tp('machines.week') : cp.remise.window, dans: cp.remise.dans,
  }) : '';
  const title = cp.manuel_seulement ? tp('cp.manual_only_plan', { compte: cp.libelle })
    : (detail ? tp('cp.filling_scopes', { compte: cp.libelle, detail: cp.detail_scopes })
      : cp.remplissage == null ? tp('cp.no_reading', { compte: cp.libelle })
        : tp('cp.filling', { compte: cp.libelle, n: Math.round(cp.remplissage) })) + resetSuffix;
  const value = cp.manuel_seulement ? tp('cp.manual_only')
    : detail ? cp.detail_scopes
      : cp.sature ? tp('cp.saturated')
        : cp.remplissage == null ? '—' : `${Math.round(cp.remplissage)}\u00a0%`;
  return { nom: name, detail, valeur: value, titre: title, remise: cp.remise ? cp.remise.dans : '' };
}
