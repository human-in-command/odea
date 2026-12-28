import { tn, tp } from '../i18n/i18n-pure.ts';

export type InviteCard = {
  ref?: string;
  title?: string;
  subtitle?: string | null;
  repo?: string | null;
  tool?: string | null;
  machine?: string | null;
  human?: boolean;
  ready?: boolean;
  session_id?: unknown;
  unavailable?: string | boolean | null;
  warning?: string | null;
};

export type InviteGroups = {
  vivantes: InviteCard[];
  sans: InviteCard[];
  pretes: InviteCard[];
  humains: InviteCard[];
};

export type UnavailableTool = {
  machine?: string;
  tool?: string;
  reason?: string;
};

export type RepoDetail = {
  name?: string;
  path?: string | null;
  source?: string | null;
  to_approve?: boolean;
  missing?: boolean;
};

export type OfferRepos = {
  machine?: string;
  tool?: string;
  repository_details?: RepoDetail[] | null;
  repositories?: Array<RepoDetail | string> | null;
};

export type RepoEntry = {
  nom: string;
  chemin: string | null;
  machines: string[];
  manquant: boolean;
  a_approuver: boolean;
};

const s = (base: string, n: number): string => tn(base, n);

export function agentName(c: { name?: string; handle?: string; agent_type?: string | null }): string {
  const n = c.name || c.handle || '';
  const suffixe = '-' + String(c.agent_type || '').toLowerCase();
  return n.length > suffixe.length && n.toLowerCase().endsWith(suffixe)
    ? n.slice(0, n.length - suffixe.length) : n;
}

export function foldCard(v: unknown): string {
  return String(v || '').normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
}

export function inviteCards(rawOnes: InviteCard[] | null | undefined): InviteGroups {
  const sortBy = (a: InviteCard, b: InviteCard): number => {
    const da = a.repo ? 0 : 1;
    const db = b.repo ? 0 : 1;
    if (da !== db) return da - db;
    return String(a.repo).localeCompare(String(b.repo), 'fr', { sensitivity: 'base' })
      || String(a.title).localeCompare(String(b.title), 'fr', { sensitivity: 'base' });
  };
  const l = (rawOnes || []).filter((x) => x && x.ref);
  return {
    vivantes: l.filter((x) => !x.human && x.session_id != null).sort(sortBy),
    sans: l.filter((x) => !x.human && !x.ready && x.session_id == null).sort(sortBy),
    pretes: l.filter((x) => !x.human && x.ready).sort(sortBy),
    humains: l.filter((x) => x.human).sort(sortBy),
  };
}

export function filterCards(groups: Partial<InviteGroups> | null | undefined, query: string | null | undefined): InviteGroups {
  const q = foldCard(query).trim();
  const guard = (x: InviteCard) => !q || [x.title, x.subtitle, x.repo, x.tool, x.machine]
    .some((v) => foldCard(v).includes(q));
  const g = groups || {};
  const filter = (xs: InviteCard[] | undefined) => (xs || []).filter(guard);
  return { vivantes: filter(g.vivantes), sans: filter(g.sans), pretes: filter(g.pretes), humains: filter(g.humains) };
}

export function repoIndex(offers: OfferRepos[] | null | undefined): { depots: RepoEntry[]; outils: Map<string, string[]> } {
  type RepoAccumulator = {
    nom: string;
    chemin: string | null;
    machines: string[];
    listings: number;
    manquants: number;
    aApprouver: boolean;
  };
  const byName: Map<string, RepoAccumulator> = new Map();
  const tools: Map<string, string[]> = new Map();
  const detailOf = (o: OfferRepos): RepoDetail[] => (o.repository_details && o.repository_details.length ? o.repository_details
    : (o.repositories || []).map((item) => (typeof item === 'object' && item
      ? { path: null, source: null, to_approve: false, ...item }
      // Not an object, so the cast only narrows the union.
      : { name: (item as string), path: null, source: null, to_approve: false })));
  for (const o of offers || []) {
    if (!o || !o.machine || !o.tool) continue;
    if (!tools.has(o.machine)) tools.set(o.machine, []);
    const ts = tools.get(o.machine) || [];
    if (!ts.includes(o.tool)) ts.push(o.tool);
    for (const d of detailOf(o)) {
      if (!d || !d.name) continue;
      if (!byName.has(d.name)) byName.set(d.name, { nom: d.name, chemin: d.path || null,
        machines: [], listings: 0, manquants: 0, aApprouver: false });
      const e = byName.get(d.name);
      if (!e) continue;
      e.listings += 1;
      if (d.missing) e.manquants += 1;
      e.aApprouver = e.aApprouver || !!d.to_approve;
      if (!e.machines.includes(o.machine)) e.machines.push(o.machine);
      if (!e.chemin && d.path) e.chemin = d.path;
    }
  }
  const repos: RepoEntry[] = [...byName.values()].map(({ listings: listingList, manquants: missing, aApprouver: toApprove, ...e }) =>
    ({ ...e, manquant: listingList > 0 && missing === listingList, a_approuver: toApprove }))
    .sort((a, b) => String(a.nom).localeCompare(String(b.nom), 'fr', { sensitivity: 'base' }));
  return { depots: repos, outils: tools };
}

export function offersWithoutModel<T extends {
  requires_model?: boolean; models?: unknown[] | null; accounts?: Array<{ models?: unknown[] | null }> | null;
  machine?: string; tool?: string;
}>(offers: T[] | null | undefined): T[] {
  const some = (x: { models?: unknown[] | null } | null | undefined) => !!(x && x.models && x.models.length);
  return (offers || []).filter((o) => o && o.requires_model && !some(o) && !(o.accounts || []).some(some));
}

export function withoutBlockedTools(tools: Map<string, string[]>, blocked: Array<{ machine?: string; tool?: string }> | null | undefined): Map<string, string[]> {
  const out: Map<string, string[]> = new Map(tools);
  for (const b of blocked || []) {
    if (!b.machine) continue;
    out.set(b.machine, (out.get(b.machine) || []).filter((t) => t !== b.tool));
  }
  return out;
}

export function connectedMachines(offers: Array<{ machine?: string; tool?: string }> | null | undefined): string[] {
  const out: string[] = [];
  for (const o of offers || []) {
    if (o && o.machine && o.tool && !out.includes(o.machine)) out.push(o.machine);
  }
  return out;
}

export function machineRepos(offers: OfferRepos[] | null | undefined, machineName: string | null | undefined): RepoEntry[] {
  if (!machineName) return [];
  return repoIndex((offers || []).filter((o) => o && o.machine === machineName)).depots;
}

export function connectedMachineBlockerLine(blockers: Array<{ machine?: string; reason_code?: string }> | null | undefined): string | null {
  const b = (blockers || []).find((x) => x && x.machine);
  if (!b || !b.machine) return null;
  const key = b.reason_code === 'connected_no_agent' ? 'cp.connected_no_agent'
    : b.reason_code === 'connected_consent_required' ? 'cp.connected_consent' : 'cp.connected_no_tool';
  return tp(key, { machine: b.machine });
}

/**
 * Unknown (not yet loaded) never folds (#1039).
 */
export function isFirstThread(hasAnyThread: boolean | null | undefined): boolean {
  return hasAnyThread === false;
}

export function initialMachine(machineList: string[] | null | undefined, currentOne: string | null | undefined): string {
  const l = machineList || [];
  return currentOne != null && l.includes(currentOne) ? currentOne : (l[0] || '');
}

/**
 * Without a place chosen, list tools of all machines so tools only on another machine are not silenced.
 */
export function offeredTools({ outils: tools, indispos: unavailableOnes, machine: machineName, sansLieu: noPlace }: { outils?: Map<string, string[]> | null; indispos?: UnavailableTool[] | null; machine?: string | null; sansLieu?: boolean | null }): { lancables: string[]; indispos: UnavailableTool[] } {
  const ind = unavailableOnes || [];
  if (!noPlace) {
    return { lancables: [...((tools && machineName != null && tools.get(machineName)) || [])],
      indispos: ind.filter((x) => x && x.machine === machineName) };
  }
  const launchable: string[] = [];
  for (const ts of (tools ? tools.values() : [])) {
    for (const o of ts) if (!launchable.includes(o)) launchable.push(o);
  }
  const seenOnes = new Set(launchable);
  const leftovers: UnavailableTool[] = [];
  for (const x of ind) {
    if (!x || !x.tool || seenOnes.has(x.tool)) continue;
    seenOnes.add(x.tool);
    leftovers.push(x);
  }
  return { lancables: launchable, indispos: leftovers };
}

export function machineForTool(machineList: string[] | null | undefined, tools: Map<string, string[]> | null | undefined, tool: string, currentOne: string | null | undefined): string | null | undefined {
  const l = machineList || [];
  const launched = (m: string) => ((tools && tools.get(m)) || []).includes(tool);
  if (currentOne != null && l.includes(currentOne) && launched(currentOne)) return currentOne;
  const m = l.find(launched);
  if (m) return m;
  if ((currentOne != null && l.includes(currentOne)) || !l.length) return currentOne;
  return l[0];
}

export function launchSentence({ tool: tool, machine: machineName, repo: repo, folder: folder, role: roleName, inThread: inThread }: { tool?: string; machine?: string | null; repo?: string | null; folder?: string | null; role?: string | null; inThread?: string | null }): string | null {
  if (!repo && !folder) return null;
  const ou = folder ? tp('machines.launch_in_folder', { dossier: folder }) : tp('machines.launch_in_repo', { depot: repo });
  const name = String(roleName || '').trim() || '…';
  return tp('machines.launch_phrase', { outil: tool || '—', machine: machineName || '—', ou,
    fil: inThread || tp('cp.the_thread'), nom: name });
}

export function footerText({ participants, lancees: launchedOnes, creation: created }: { participants?: number | null; lancees?: number | null; creation?: boolean | null }): string {
  const n = Math.max(0, (participants || 0) | 0);
  const m = Math.max(0, (launchedOnes || 0) | 0);
  if (!n) return tp('machines.pied_none');
  const head = s('machines.participants', n);
  if (!m) return created ? tp('machines.pied_woken', { tete: head, etat: tn('machines.woken', n) }) : head;
  return `${head} · ${tn('machines.launched', m)}`;
}

export function noSessionFold(opened: boolean | null | undefined, query: string | null | undefined): boolean {
  return !opened && !String(query || '').trim();
}
