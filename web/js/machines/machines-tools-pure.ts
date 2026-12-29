import { tp } from '../i18n/i18n-pure.ts';
import { prevails } from '../plans/plan-metering.ts';
import { quotaLevelTier, worstLevel } from '../plans/account-quota-pure.ts';
import type { QuotaWindow } from '../plans/plan-metering-core-pure.ts';

export type QuotaAccount = {
  machines?: { machine?: string; state?: string; tools?: string[] | null }[] | null;
  quotas?: (Omit<QuotaWindow, 'used' | 'limit'> & { used?: number | null; limit?: number | null })[] | null;
};

// Language can change after loading, so this is a function.
export const deprecatedMark = () => tp('machines.deprecated');

export function toolLabel(name: string | null | undefined, deprecated: boolean | null | undefined): string {
  const n = name || '—';
  return deprecated ? tp('machines.tool_deprecated', { nom: n }) : n;
}

export function toolOrder(seenOnes: Array<string | null | undefined> | null | undefined, referenceList: Array<{ tool?: string } | null | undefined> | null | undefined): string[] {
  const rank: Map<string, number> = new Map();
  for (const o of referenceList || []) {
    const id = o && o.tool;
    if (id && !rank.has(id)) rank.set(id, rank.size);
  }
  const view: string[] = [];
  const seen: Set<string> = new Set();
  for (const id of seenOnes || []) {
    if (!id || seen.has(id)) continue;
    seen.add(id);
    view.push(id);
  }
  const knownList = view.filter((id) => rank.has(id)).sort((a, b) => rank.get(a)! - rank.get(b)!);
  return [...knownList, ...view.filter((id) => !rank.has(id))];
}

export function defaultToolChoice(tools: string[] | null | undefined, opts?: { garder?: string | null; deprecies?: Iterable<string> | null; interdits?: Iterable<string> | null }): string | null {
  const o = opts || {};
  const set = (x: Iterable<string> | null | undefined) => (x instanceof Set ? x : new Set(x || []));
  const dep = set(o.deprecies);
  const off = set(o.interdits);
  const list = tools || [];
  const allowed = (id: string) => !off.has(id);
  if (o.garder && list.includes(o.garder) && allowed(o.garder)) return o.garder;
  return list.find((id) => allowed(id) && !dep.has(id)) || list.find(allowed) || null;
}

export function mergeToolOrder(main: string[] | null | undefined, extra: string[] | null | undefined): string[] {
  const more = extra || [];
  const out: string[] = [];
  const seen: Set<string> = new Set();
  for (const id of main || []) {
    if (!id || seen.has(id)) continue;
    seen.add(id);
    out.push(id);
  }
  const place = (): Map<string, number> => new Map(out.map((id, i) => [id, i]));
  let ou = place();
  for (const id of extra || []) {
    if (!id || ou.has(id)) continue;
    let before = -1;
    for (const neighbor of more) {
      if (neighbor === id) break;
      if (ou.has(neighbor)) before = Number(ou.get(neighbor));
    }
    out.splice(before + 1, 0, id);
    ou = place();
  }
  return out;
}

export function toolsInOrder(installations: Array<{ tool?: string } | null | undefined> | null | undefined, inventory: Array<{ tool?: string } | null | undefined> | null | undefined, sessions: Array<{ tool?: string } | null | undefined> | null | undefined): string[] {
  const ids = (xs: Array<{ tool?: string } | null | undefined> | null | undefined): string[] => (xs || []).flatMap((o) => (o && o.tool ? [o.tool] : []));
  const fading = mergeToolOrder(ids(installations), ids(inventory));
  const seen = new Set(fading);
  for (const id of ids(sessions)) {
    if (!seen.has(id)) { fading.push(id); seen.add(id); }
  }
  return fading;
}

export function toolQuota(accounts: QuotaAccount[] | null | undefined, tool: string, machineName: string = ''): { texte: string; niveau: string } | null {
  if (!tool || !Array.isArray(accounts)) return null;
  const cands = accounts.filter((c) => (c.machines || []).some((p) => p.state !== 'excluded'
    && (p.tools || []).includes(tool) && (!machineName || p.machine === machineName)));
  const cs = cands.length ? cands
    : accounts.filter((c) => (c.machines || []).some((p) => p.state !== 'excluded' && (p.tools || []).includes(tool)));
  if (!cs.length) return null;
  // used and limit are not read here: launch listing does not serve them.
  const qs = (cs.flatMap((c) => c.quotas || []).filter((q) => q && q.unit !== 'amount'
    && q.utilization != null && Number.isFinite(Number(q.utilization))) as QuotaWindow[]);
  if (!qs.length) return null;
  const windowName: Record<string, string> = { '5h': '5\u00a0h', week: tp('machines.week_short'), cycle: tp('machines.month') };
  const order = ['5h', 'week', 'cycle'];
  const byWindow: Map<string, QuotaWindow> = new Map();
  for (const q of qs) {
    const key = q.window || '';
    const cur = byWindow.get(key) || null;
    if (prevails(q, cur)) byWindow.set(key, q);
  }
  const retainedOnes = order.flatMap((f) => byWindow.get(f) || []);
  if (!retainedOnes.length) retainedOnes.push(qs[0]);
  const tier = quotaLevelTier(worstLevel(retainedOnes.map((q) => q.level)));
  const fmt = (n: unknown) => Math.round(Number(n) * 10) / 10;
  const text = retainedOnes.map((q) => `${windowName[q.window || ''] || q.window} ${fmt(q.utilization)}\u00a0%`).join(' · ');
  return { texte: text, niveau: tier };
}

export function toolConnectionStatus(item: { credentialMissing?: boolean; etat?: string } | null | undefined): { notConnected: boolean; labelKey: string; hintKey: string } | null {
  const st = item && item.etat;
  if (!item || item.credentialMissing !== true || st === 'absent' || st === 'removed') return null;
  return {
    notConnected: true,
    labelKey: 'machines.tool_not_connected',
    hintKey: 'machines.tool_connect_hint',
  };
}
