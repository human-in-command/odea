// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { modelName } from './levels-panel-pure.js';
import { COGNITIVE_TIERS } from '../participants/model-selection-pure.js';
import { TOOLS, subscriptionToolPair, toolDisplayName } from '../core/tools.js';
import { canonicalAccountName, isLocalAccount } from './account-quota-pure.js';
import { isMultiQuota, levelSlotOf, quotaKeysOf, quotaName } from './subscription-quotas-pure.js';

/** @typedef {import('./subscription-quotas-pure.js').LevelSlotLike} LevelSlotLike */
/** @typedef {{key: string, accountId: number|null, slots: LevelSlotLike[]|null}} QuotaView */

export { subscriptionToolPair, toolDisplayName };

/** @typedef {import('./account-quota-pure.js').SubscriptionAccount} SubscriptionAccount */

/**
 * @typedef {object} Binding
 * @property {number|null} [tool_account_id]
 * @property {number|null} [max_slots]
 * @property {number|null} [available_slots]
 * @property {string|null} [status]
 * @property {boolean} [available]
 * @property {boolean} [warm]
 */

/**
 * @typedef {object} Installation
 * @property {number|null} [id]
 * @property {string|null} [tool]
 * @property {number|null} [tool_account_id]
 * @property {Binding[]} [accounts]
 */

/**
 * @typedef {object} PanelModel
 * @property {string} provider
 * @property {string} tool
 * @property {string} model
 * @property {string} [effort]
 * @property {string} [quota_key]
 * @property {number} [rank]
 * @property {number|null} [up_to_rank]
 * @property {number|null} [default_rank]
 * @property {number[]|null} [serves_ranks]
 * @property {boolean} [current]
 * @property {boolean} [warm]
 */

/**
 * @typedef {object} LevelChoice
 * @property {string} [tool]
 * @property {string} [provider]
 * @property {string} [quota_key] named quota; '' or absent = the whole provider
 * @property {boolean} [default] true = restored to Odea's default; not an own choice
 * @property {number} rank
 * @property {string|null} [model_id]
 */

/**
 * @typedef {PanelModel & {key: string, name: string}} NamedModel
 */

/**
 * @param {PanelModel} m
 * @returns {string}
 */
const keyOf = (m) => `${m.tool}|${m.model}`;
const EM_DASH = '—';

/**
 * @param {PanelModel} m
 * @param {number} rank
 * @returns {boolean}
 */
const servesLevel = (m, rank) => Array.isArray(m.serves_ranks)
  ? m.serves_ranks.includes(rank)
  : (m.rank === rank || ((m.rank ?? 0) > 0 && rank > (m.rank ?? 0) && (m.up_to_rank ?? 0) >= rank && (m.up_to_rank ?? 0) < 50));

/**
 * @param {PanelModel} m
 * @returns {boolean}
 */
const servesAny = (m) => Array.isArray(m.serves_ranks) ? m.serves_ranks.length > 0 : !!(m.default_rank || m.rank);

/**
 * @param {LevelChoice[]|null|undefined} choices
 * @param {string|undefined} provider
 * @param {string|undefined} tool
 * @param {number} rank
 * @returns {LevelChoice|null}
 */
function choiceAt(choices, provider, tool, rank, quotaKey = '') {
  const live = (choices || []).filter((c) => c && c.rank === rank && (!tool || c.tool === tool));
  const prov = provider || '';
  if (quotaKey) {
    const named = live.find((c) => c.quota_key === quotaKey && (c.provider || '') === prov);
    if (named) return named.default === true ? null : named;
  }
  const own = live.find((c) => !c.quota_key && (c.provider || '') === prov);
  if (own) return own.default === true ? null : own;
  return live.find((c) => !c.quota_key && !c.provider && c.default !== true) || null;
}

/**
 * @param {number|string} id
 * @returns {string}
 */
export const subscriptionCardId = (id) => `sp-account-${id}`;

/**
 * @param {SubscriptionAccount} account
 * @param {SubscriptionAccount[]} all
 * @returns {string}
 */
export function subscriptionShortName(account, all) {
  return canonicalAccountName(account, all);
}

/**
 * Multi-account installations attach only under primary account; index under every bound tool_account_id and dedup by inst.id.
 * @param {SubscriptionAccount[]|null|undefined} accounts
 * @param {SubscriptionAccount[]|null|undefined} detailAccounts
 * @returns {SubscriptionAccount[]}
 */
export function mergeAccountDetails(accounts, detailAccounts) {
  /** @type {SubscriptionAccount[]} */
  const base = Array.isArray(accounts) ? accounts : [];
  /** @type {SubscriptionAccount[]} */
  const details = Array.isArray(detailAccounts) ? detailAccounts : [];
  if (!details.length) return base;

  /** @type {Map<number|string, SubscriptionAccount>} */
  const byId = new Map();
  /** @type {Map<number|string, {seen: Set<unknown>, list: Installation[]}>} */
  const instsByAccId = new Map();
  /**
   * @param {number|string|null|undefined} accId
   * @param {Installation|null|undefined} inst
   */
  const addInst = (accId, inst) => {
    if (accId == null || !inst) return;
    let bucket = instsByAccId.get(accId);
    if (!bucket) {
      bucket = { seen: new Set(), list: [] };
      instsByAccId.set(accId, bucket);
    }
    const dedupKey = inst.id != null ? `id:${inst.id}` : inst;
    if (bucket.seen.has(dedupKey)) return;
    bucket.seen.add(dedupKey);
    bucket.list.push(inst);
  };

  for (const d of details) {
    if (!d) continue;
    if (d.id != null) byId.set(d.id, d);
    for (const inst of d.installations || []) {
      if (!inst) continue;
      if (d.id != null) addInst(d.id, inst);
      if (inst.tool_account_id != null) addInst(inst.tool_account_id, inst);
      for (const ia of inst.accounts || []) {
        if (ia && ia.tool_account_id != null) addInst(ia.tool_account_id, inst);
      }
    }
  }

  return base.map((c) => {
    if (!c) return c;
    const extra = c.id != null ? byId.get(c.id) : undefined;
    const indexed = c.id != null ? instsByAccId.get(c.id) : undefined;
    const installations = indexed && indexed.list.length
      ? indexed.list
      : (extra && extra.installations) || c.installations;
    if (!extra && !installations) return c;
    return {
      ...c,
      installations,
      active_sessions: extra && extra.active_sessions !== undefined ? extra.active_sessions : c.active_sessions,
      idle_sessions: extra && extra.idle_sessions !== undefined ? extra.idle_sessions : c.idle_sessions,
      billing_tier: (extra && extra.billing_tier) || c.billing_tier,
      preferred_tool: extra && extra.preferred_tool !== undefined ? extra.preferred_tool : c.preferred_tool,
      auto_pick: extra && extra.auto_pick !== undefined ? extra.auto_pick : c.auto_pick,
    };
  });
}

/**
 * @param {SubscriptionAccount|null|undefined} account
 * @returns {Array.<{value: string, label: string}>}
 */
export function accountToolOptions(account) {
  /** @type {Set<string>} */
  const seen = new Set();
  /** @type {string[]} */
  const ordered = [];
  /** @param {string|null|undefined} t */
  const push = (t) => {
    const key = String(t || '').trim();
    if (!key || seen.has(key)) return;
    seen.add(key);
    ordered.push(key);
  };
  if (account) {
    if (account.preferred_tool) push(account.preferred_tool);
    for (const m of account.machines || []) {
      for (const t of m.tools || []) push(t);
    }
    for (const inst of account.installations || []) {
      if (inst && inst.tool) push(inst.tool);
    }
  }
  for (const [key, meta] of Object.entries(TOOLS)) {
    if (meta && meta.connectable) push(key);
  }
  return [
    { value: '', label: tp('abonnements.tool_default') },
    ...ordered.map((value) => ({ value, label: toolDisplayName(value) })),
  ];
}

/**
 * @param {SubscriptionAccount|null|undefined} account
 * @returns {{state: string, label: string, slotsUsed: number, slotsMax: number, slotsText: string, slotsAria: string}|null}
 */
export function localAccountStatus(account) {
  if (!account || !isLocalAccount(account)) return null;
  /** @type {Binding[]} */
  const bindings = [];
  if (Array.isArray(account.local_bindings)) {
    for (const b of account.local_bindings) if (b) bindings.push(b);
  } else {
    for (const inst of account.installations || []) {
      for (const ia of (inst && inst.accounts) || []) {
        if (!ia) continue;
        if (account.id == null || ia.tool_account_id === account.id) bindings.push(ia);
      }
    }
  }
  let slotsMax = 0;
  let slotsUsed = 0;
  let anyReportedAvail = false;
  for (const ia of bindings) {
    const max = ia.max_slots != null ? Number(ia.max_slots) : 0;
    if (!Number.isFinite(max) || max <= 0) continue;
    // Slots belong to the local server, not each tool binding: read once, never sum.
    slotsMax = Math.max(slotsMax, max);
    if (ia.available_slots != null && Number.isFinite(Number(ia.available_slots))) {
      anyReportedAvail = true;
      const avail = Math.max(0, Math.min(max, Number(ia.available_slots)));
      slotsUsed = Math.max(slotsUsed, max - avail);
    }
  }
  const activeSessions = account.active_sessions != null && Number.isFinite(Number(account.active_sessions))
    ? Math.max(0, Number(account.active_sessions))
    : 0;
  if (slotsMax > 0) {
    slotsUsed = Math.min(slotsMax, anyReportedAvail ? Math.max(slotsUsed, activeSessions) : activeSessions);
  }

  // Saturated local endpoint reports available: false with status: 'busy' (or 0 slots); keep online so it renders Busy.
  const online = bindings.filter((ia) => {
    const st = String(ia.status || '').toLowerCase();
    if (st === 'offline') return false;
    if (st === 'busy' || ia.available === true) return true;
    return st === 'ready' && ia.available_slots != null
      && Number.isFinite(Number(ia.available_slots)) && Number(ia.available_slots) <= 0;
  });
  let state = 'offline';
  if (online.length > 0) {
    const free = online.filter((ia) => {
      const st = String(ia.status || '').toLowerCase();
      if (st === 'busy') return false;
      if (ia.available_slots != null && Number(ia.available_slots) <= 0) return false;
      if (slotsMax > 0 && slotsUsed >= slotsMax) return false;
      return true;
    });
    if (free.length === 0) state = 'busy';
    else if (free.some((ia) => ia.warm !== false)) state = 'ready';
    else state = 'cold';
  }
  return {
    state,
    label: tp(`abonnements.local_${state}`),
    slotsUsed,
    slotsMax,
    slotsText: slotsMax > 0 ? tp('abonnements.local_slots', { used: slotsUsed, max: slotsMax }) : '',
    slotsAria: slotsMax > 0 ? tp('abonnements.local_slots_aria', { used: slotsUsed, max: slotsMax }) : '',
  };
}

/**
 * @param {PanelModel[]|null|undefined} models
 * @param {string|undefined} provider
 * @param {string} [tool]
 * @returns {PanelModel[]}
 */
function scopedModels(models, provider, tool = '') {
  const allProv = (models || []).filter((m) => m.provider === provider);
  if (!tool) return allProv;
  const byTool = allProv.filter((m) => m.tool === tool);
  return byTool.length ? byTool : allProv;
}

/**
 * @param {PanelModel[]|null|undefined} models
 * @param {string|undefined} provider
 * @param {string} [tool]
 * @returns {NamedModel[]}
 */
function modelsOf(models, provider, tool = '') {
  const mine = scopedModels(models, provider, tool);
  const tools = new Set(mine.map((m) => m.tool));
  const names = mine.map((m) => `${modelName(m.model, m.effort)}${tools.size > 1 ? ` (${m.tool})` : ''}`);
  return mine.map((m, i) => ({ ...m, key: keyOf(m),
    name: names.indexOf(names[i]) === names.lastIndexOf(names[i]) ? names[i] : m.model }));
}

/**
 * @param {NamedModel[]} at
 * @param {LevelChoice[]|null|undefined} choices
 * @param {string|undefined} provider
 * @param {string|undefined} tool
 * @param {number} rank
 * @returns {NamedModel|undefined}
 */
function shownAt(at, choices, provider, tool, rank, quotaKey = '') {
  const ch = choiceAt(choices, provider, tool, rank, quotaKey);
  if (ch && ch.model_id) {
    const chosen = at.find((m) => m.model === ch.model_id);
    if (chosen) return chosen;
  }
  return at.find((m) => m.current) || at[0];
}

/**
 * @param {PanelModel[]|null|undefined} models
 * @param {string} provider
 * @param {string} [tool]
 * @param {LevelChoice[]|null|undefined} [choices]
 * @param {QuotaView|null} [quota] one named quota: its models only, its slots when given
 */
export function levelRows(models, provider, tool = '', choices = [], quota = null) {
  const quotaKey = quota ? quota.key : '';
  const mine = modelsOf(quota ? (models || []).filter((m) => (m.quota_key || '') === quota.key) : models, provider, tool);
  /** @type {{rank: number, label: string, current: string, name: string, own: boolean}[]} */
  const rows = [];
  /** @type {{rank: number, label: string, own: boolean}[]} */
  const missing = [];
  for (const { rank, label } of COGNITIVE_TIERS) {
    const slot = quota && quota.slots && quota.accountId != null
      ? levelSlotOf(quota.slots, quota.accountId, quota.key, rank) : null;
    if (slot) {
      const hit = slot.model ? mine.find((m) => m.model === slot.model) : undefined;
      const own = slot.source === 'choice';
      if (hit) rows.push({ rank, label, current: hit.key, name: hit.name, own });
      else missing.push({ rank, label, own });
      continue;
    }
    const at = mine.filter((m) => servesLevel(m, rank));
    const shown = shownAt(at, choices, provider, tool, rank, quotaKey);
    const own = !!choiceAt(choices, provider, tool, rank, quotaKey);
    if (shown) rows.push({ rank, label, current: shown.key, name: shown.name, own });
    else missing.push({ rank, label, own });
  }
  /** @param {{key: string, name: string}} o @returns {{key: string, name: string}} */
  const option = ({ key, name }) => ({ key, name });
  return {
    rows,
    missing,
    options: mine.filter(servesAny).map(option),
    more: mine.filter((m) => !servesAny(m)).map(option),
    others: mine.filter((m) => !servesAny(m)).length,
  };
}

/**
 * @param {PanelModel[]|null|undefined} models
 * @param {string} provider
 * @param {number} rank
 * @param {string} key
 * @param {string} [tool]
 * @param {string} [quotaKey] the quota of the cell, used when no model is chosen
 * @returns {Array.<{tool: string, provider: string, rank: number, model_id: string, quota_key?: string}>}
 */
export function chooseModel(models, provider, rank, key, tool = '', quotaKey = '') {
  const mine = scopedModels(models, provider, tool);
  const chosen = key ? mine.find((m) => keyOf(m) === key) : null;
  const modelID = chosen ? chosen.model : '';
  const quota = chosen ? (chosen.quota_key || '') : quotaKey;
  const tools = [...new Set(mine.map((m) => m.tool).filter(Boolean))];
  if (!tools.length) tools.push(tool || '');
  return tools.map((t) => withQuota({ tool: t, provider: provider || '', rank, model_id: modelID }, quota));
}

/**
 * @param {PanelModel[]|null|undefined} models
 * @param {string} provider
 * @param {number} rank
 * @param {string} [tool]
 * @param {string} [quotaKey] only this quota; by default one item per quota of the models
 * @returns {Array.<{tool: string, provider: string, rank: number, model_id: null, quota_key?: string}>}
 */
export function restoreLevel(models, provider, rank, tool = '', quotaKey = '') {
  const mine = scopedModels(models, provider, tool);
  const tools = [...new Set(mine.map((m) => m.tool).filter(Boolean))];
  if (!tools.length) tools.push(tool || '');
  const named = quotaKey ? [quotaKey] : [...new Set(mine.map((m) => m.quota_key || '').filter(Boolean))];
  const quotas = named.length ? named : [''];
  return tools.flatMap((t) => quotas.map((q) => withQuota({ tool: t, provider: provider || '', rank, model_id: null }, q)));
}

/**
 * @template {object} T
 * @param {T} item
 * @param {string} quota
 * @returns {T & {quota_key?: string}}
 */
function withQuota(item, quota) {
  return quota ? Object.assign({}, item, { quota_key: quota }) : item;
}

/**
 * @param {{id?: number|null, provider?: string, cardId: string}} col
 * @param {LevelSlotLike} slot
 * @param {NamedModel[]} mine
 * @param {number} rank
 */
function slotCell(col, slot, mine, rank) {
  const base = { accountId: col.id, cardId: col.cardId, provider: col.provider, own: slot.source === 'choice' };
  if (!slot.model) {
    return { ...base, empty: true, text: EM_DASH, model: '', effort: '', viaUpTo: false };
  }
  const pm = mine.find((m) => m.model === slot.model);
  return {
    ...base,
    empty: false,
    text: modelName(slot.model, slot.effort || ''),
    model: slot.model,
    effort: slot.effort || '',
    viaUpTo: !!pm && !!pm.default_rank && pm.default_rank !== rank && rank > pm.default_rank,
  };
}

/**
 * @param {SubscriptionAccount[]|null|undefined} accounts
 * @param {PanelModel[]|null|undefined} models
 * @param {LevelChoice[]|null|undefined} [choices]
 * @param {LevelSlotLike[]|null|undefined} [slots]
 */
export function levelMatrix(accounts, models, choices = [], slots = null) {
  /** @type {SubscriptionAccount[]} */
  const all = Array.isArray(accounts) ? accounts.filter(Boolean) : [];
  if (!all.length) return { columns: [], rows: [] };
  const columns = all.flatMap((c) => {
    const label = subscriptionShortName(c, all);
    const tool = c.preferred_tool || '';
    const suspended = c.suspended === true;
    const manualOnly = c.manual_only === true;
    const multi = isMultiQuota(c);
    return quotaKeysOf(c).map((quotaKey) => {
      const colLabel = multi ? `${label} · ${quotaName(quotaKey)}` : label;
      return {
        id: c.id,
        provider: c.provider,
        tool,
        quotaKey,
        label: colLabel,
        displayLabel: subscriptionToolPair(colLabel, tool),
        cardId: subscriptionCardId(String(c.id)),
        suspended,
        manualOnly,
        inactive: suspended || manualOnly,
      };
    });
  });
  /** @type {Map<string, NamedModel[]>} */
  const byScope = new Map();
  for (const col of columns) {
    const k = `${col.provider}|${col.tool}`;
    if (!byScope.has(k)) byScope.set(k, modelsOf(models, col.provider, col.tool));
  }
  const rows = COGNITIVE_TIERS.map(({ rank, key, label }) => ({
    rank,
    key,
    label,
    cells: columns.map((col) => {
      const mine = byScope.get(`${col.provider}|${col.tool}`) || [];
      const slot = slots && col.id != null ? levelSlotOf(slots, col.id, col.quotaKey, rank) : null;
      if (slot) return slotCell(col, slot, mine, rank);
      const at = mine.filter((m) => servesLevel(m, rank));
      const ch = choiceAt(choices, col.provider, col.tool, rank, col.quotaKey);
      const chosen = ch && ch.model_id ? at.find((m) => m.model === ch.model_id) : null;
      const shown = chosen || at.find((m) => m.rank === rank && m.current) || at.find((m) => m.rank === rank) || at[0];
      const own = !!ch;
      if (!shown) {
        return {
          accountId: col.id,
          cardId: col.cardId,
          provider: col.provider,
          empty: true,
          text: EM_DASH,
          model: '',
          effort: '',
          own,
          viaUpTo: false,
        };
      }
      return {
        accountId: col.id,
        cardId: col.cardId,
        provider: col.provider,
        empty: false,
        text: shown.name,
        model: shown.model,
        effort: shown.effort || '',
        own,
        viaUpTo: !!shown.default_rank && shown.default_rank !== rank && rank > shown.default_rank,
      };
    }),
  }));
  return { columns, rows };
}
