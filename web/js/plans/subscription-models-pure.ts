import { tp } from '../i18n/i18n-pure.ts';
import { modelName } from './levels-panel-pure.ts';
import { COGNITIVE_TIERS } from '../participants/model-selection-pure.ts';
import { TOOLS, subscriptionToolPair, toolDisplayName } from '../core/tools.ts';
import { canonicalAccountName, isExplicitOnlyAccount, isLocalAccount } from './account-quota-pure.ts';
import { isMultiQuota, levelSlotOf, quotaKeysOf, quotaName } from './subscription-quotas-pure.ts';

export type LevelSlotLike = import('./subscription-quotas-pure.ts').LevelSlotLike;
export type QuotaView = {key: string, accountId: number|null, slots: LevelSlotLike[]|null};

export { subscriptionToolPair, toolDisplayName };

export type SubscriptionAccount = import('./account-quota-pure.ts').SubscriptionAccount;

export type Binding = {
  tool_account_id?: number|null;
  max_slots?: number|null;
  available_slots?: number|null;
  status?: string|null;
  available?: boolean;
  warm?: boolean;
};

export type Installation = {
  id?: number|null;
  tool?: string|null;
  tool_account_id?: number|null;
  accounts?: Binding[];
};

export type PanelModel = {
  provider: string;
  tool: string;
  model: string;
  effort?: string;
  quota_key?: string;
  rank?: number;
  up_to_rank?: number|null;
  default_rank?: number|null;
  serves_ranks?: number[]|null;
  current?: boolean;
  warm?: boolean;
};

export type LevelChoice = {
  tool?: string;
  provider?: string;
  quota_key?: string;
  default?: boolean;
  rank: number;
  model_id?: string|null;
};

export type NamedModel = PanelModel & {key: string, name: string};

const keyOf = (m: PanelModel): string => `${m.tool}|${m.model}`;
const EM_DASH = '—';

const servesLevel = (m: PanelModel, rank: number): boolean => Array.isArray(m.serves_ranks)
  ? m.serves_ranks.includes(rank)
  : (m.rank === rank || ((m.rank ?? 0) > 0 && rank > (m.rank ?? 0) && (m.up_to_rank ?? 0) >= rank && (m.up_to_rank ?? 0) < 50));

const servesAny = (m: PanelModel): boolean => Array.isArray(m.serves_ranks) ? m.serves_ranks.length > 0 : !!(m.default_rank || m.rank);

function choiceAt(choices: LevelChoice[]|null|undefined, provider: string|undefined, tool: string|undefined, rank: number, quotaKey = ''): LevelChoice|null {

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

export const subscriptionCardId = (id: number|string): string => `sp-account-${id}`;

export function subscriptionShortName(account: SubscriptionAccount, all: SubscriptionAccount[]): string {
  return canonicalAccountName(account, all);
}

/** Multi-account installations attach only under primary account; index under every bound tool_account_id and dedup by inst.id. */
export function mergeAccountDetails(accounts: SubscriptionAccount[]|null|undefined, detailAccounts: SubscriptionAccount[]|null|undefined): SubscriptionAccount[] {
  const base: SubscriptionAccount[] = Array.isArray(accounts) ? accounts : [];
  const details: SubscriptionAccount[] = Array.isArray(detailAccounts) ? detailAccounts : [];
  if (!details.length) return base;

  const byId: Map<number|string, SubscriptionAccount> = new Map();
  const instsByAccId: Map<number|string, {seen: Set<unknown>, list: Installation[]}> = new Map();
  const addInst = (accId: number|string|null|undefined, inst: Installation|null|undefined) => {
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

export function accountToolOptions(account: SubscriptionAccount|null|undefined): Array<{value: string, label: string}> {
  const seen: Set<string> = new Set();
  const ordered: string[] = [];
  const push = (t: string|null|undefined) => {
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

export function localAccountStatus(account: SubscriptionAccount|null|undefined): {state: string, label: string, slotsUsed: number, slotsMax: number, slotsText: string, slotsAria: string}|null {
  if (!account || !isLocalAccount(account)) return null;
  const bindings: Binding[] = [];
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

function scopedModels(models: PanelModel[]|null|undefined, provider: string|undefined, tool: string = ''): PanelModel[] {
  const allProv = (models || []).filter((m) => m.provider === provider);
  if (!tool) return allProv;
  const byTool = allProv.filter((m) => m.tool === tool);
  return byTool.length ? byTool : allProv;
}

function modelsOf(models: PanelModel[]|null|undefined, provider: string|undefined, tool: string = ''): NamedModel[] {
  const mine = scopedModels(models, provider, tool);
  const tools = new Set(mine.map((m) => m.tool));
  const names = mine.map((m) => `${modelName(m.model, m.effort)}${tools.size > 1 ? ` (${m.tool})` : ''}`);
  return mine.map((m, i) => ({ ...m, key: keyOf(m),
    name: names.indexOf(names[i]) === names.lastIndexOf(names[i]) ? names[i] : m.model }));
}

function shownAt(at: NamedModel[], choices: LevelChoice[]|null|undefined, provider: string|undefined, tool: string|undefined, rank: number, quotaKey = ''): NamedModel|undefined {

  const ch = choiceAt(choices, provider, tool, rank, quotaKey);
  if (ch && ch.model_id) {
    const chosen = at.find((m) => m.model === ch.model_id);
    if (chosen) return chosen;
  }
  return at.find((m) => m.current) || at[0];
}

export function levelRows(models: PanelModel[]|null|undefined, provider: string, tool: string = '', choices: LevelChoice[]|null|undefined = [], quota: QuotaView|null = null) {
  const quotaKey = quota ? quota.key : '';
  const mine = modelsOf(quota ? (models || []).filter((m) => (m.quota_key || '') === quota.key) : models, provider, tool);
  const rows: {rank: number, label: string, current: string, name: string, own: boolean}[] = [];
  const missing: {rank: number, label: string, own: boolean}[] = [];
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
  const option = ({ key, name }: {key: string, name: string}): {key: string, name: string} => ({ key, name });
  return {
    rows,
    missing,
    options: mine.filter(servesAny).map(option),
    more: mine.filter((m) => !servesAny(m)).map(option),
    others: mine.filter((m) => !servesAny(m)).length,
  };
}

export function chooseModel(models: PanelModel[]|null|undefined, provider: string, rank: number, key: string, tool: string = '', quotaKey: string = ''): Array<{tool: string, provider: string, rank: number, model_id: string, quota_key?: string}> {
  const mine = scopedModels(models, provider, tool);
  const chosen = key ? mine.find((m) => keyOf(m) === key) : null;
  const modelID = chosen ? chosen.model : '';
  const quota = chosen ? (chosen.quota_key || '') : quotaKey;
  const tools = [...new Set(mine.map((m) => m.tool).filter(Boolean))];
  if (!tools.length) tools.push(tool || '');
  return tools.map((t) => withQuota({ tool: t, provider: provider || '', rank, model_id: modelID }, quota));
}

export function restoreLevel(models: PanelModel[]|null|undefined, provider: string, rank: number, tool: string = '', quotaKey: string = ''): Array<{tool: string, provider: string, rank: number, model_id: null, quota_key?: string}> {
  const mine = scopedModels(models, provider, tool);
  const tools = [...new Set(mine.map((m) => m.tool).filter(Boolean))];
  if (!tools.length) tools.push(tool || '');
  const named = quotaKey ? [quotaKey] : [...new Set(mine.map((m) => m.quota_key || '').filter(Boolean))];
  const quotas = named.length ? named : [''];
  return tools.flatMap((t) => quotas.map((q) => withQuota({ tool: t, provider: provider || '', rank, model_id: null }, q)));
}

function withQuota<T extends object>(item: T, quota: string): T & {quota_key?: string} {

  return quota ? Object.assign({}, item, { quota_key: quota }) : item;
}

function slotCell(col: {id?: number|null, provider?: string, cardId: string}, slot: LevelSlotLike, mine: NamedModel[], rank: number) {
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

export function levelMatrix(accounts: SubscriptionAccount[]|null|undefined, models: PanelModel[]|null|undefined, choices: LevelChoice[]|null|undefined = [], slots: LevelSlotLike[]|null|undefined = null) {
  const all: SubscriptionAccount[] = Array.isArray(accounts) ? accounts.filter(Boolean) : [];
  if (!all.length) return { columns: [], rows: [] };
  const columns = all.filter((c) => !isExplicitOnlyAccount(c)).flatMap((c) => {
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
  const byScope: Map<string, NamedModel[]> = new Map();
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
