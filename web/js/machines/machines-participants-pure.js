// @ts-check

import { tn, tp } from '../i18n/i18n-pure.js';

/**
 * @typedef {object} InviteCard
 * @property {string} [ref]
 * @property {string} [title]
 * @property {string | null} [subtitle]
 * @property {string | null} [repo]
 * @property {string | null} [tool]
 * @property {string | null} [machine]
 * @property {boolean} [human]
 * @property {boolean} [ready]
 * @property {unknown} [session_id]
 * @property {string | boolean | null} [unavailable]
 * @property {string | null} [warning]
 */

/**
 * @typedef {object} InviteGroups
 * @property {InviteCard[]} vivantes
 * @property {InviteCard[]} sans
 * @property {InviteCard[]} pretes
 * @property {InviteCard[]} humains
 */

/**
 * @typedef {object} UnavailableTool
 * @property {string} [machine]
 * @property {string} [tool]
 * @property {string} [reason]
 */

/**
 * @typedef {object} RepoDetail
 * @property {string} [name]
 * @property {string | null} [path]
 * @property {string | null} [source]
 * @property {boolean} [to_approve]
 * @property {boolean} [missing]
 */

/**
 * @typedef {object} OfferRepos
 * @property {string} [machine]
 * @property {string} [tool]
 * @property {RepoDetail[] | null} [repository_details]
 * @property {Array<RepoDetail | string> | null} [repositories]
 */

/**
 * @typedef {object} RepoEntry
 * @property {string} nom
 * @property {string | null} chemin
 * @property {string[]} machines
 * @property {boolean} manquant
 * @property {boolean} a_approuver
 */

/**
 * @param {string} base
 * @param {number} n
 * @returns {string}
 */
const s = (base, n) => tn(base, n);

/**
 * @param {{name?: string, handle?: string, agent_type?: string | null}} c
 * @returns {string}
 */
export function agentName(c) {
  const n = c.name || c.handle || '';
  const suffixe = '-' + String(c.agent_type || '').toLowerCase();
  return n.length > suffixe.length && n.toLowerCase().endsWith(suffixe)
    ? n.slice(0, n.length - suffixe.length) : n;
}

/**
 * @param {unknown} v
 * @returns {string}
 */
export function foldCard(v) {
  return String(v || '').normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
}

/**
 * @param {InviteCard[] | null | undefined} rawOnes
 * @returns {InviteGroups}
 */
export function inviteCards(rawOnes) {
  /**
   * @param {InviteCard} a
   * @param {InviteCard} b
   * @returns {number}
   */
  const sortBy = (a, b) => {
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

/**
 * @param {Partial<InviteGroups> | null | undefined} groups
 * @param {string | null | undefined} query
 * @returns {InviteGroups}
 */
export function filterCards(groups, query) {
  const q = foldCard(query).trim();
  /** @param {InviteCard} x */
  const guard = (x) => !q || [x.title, x.subtitle, x.repo, x.tool, x.machine]
    .some((v) => foldCard(v).includes(q));
  const g = groups || {};
  /** @param {InviteCard[] | undefined} xs */
  const filter = (xs) => (xs || []).filter(guard);
  return { vivantes: filter(g.vivantes), sans: filter(g.sans), pretes: filter(g.pretes), humains: filter(g.humains) };
}

/**
 * @param {OfferRepos[] | null | undefined} offers
 * @returns {{depots: RepoEntry[], outils: Map<string, string[]>}}
 */
export function repoIndex(offers) {
  /**
   * @typedef {object} RepoAccumulator
   * @property {string} nom
   * @property {string | null} chemin
   * @property {string[]} machines
   * @property {number} listings
   * @property {number} manquants
   * @property {boolean} aApprouver
   */
  /** @type {Map<string, RepoAccumulator>} */
  const byName = new Map();
  /** @type {Map<string, string[]>} */
  const tools = new Map();
  /**
   * @param {OfferRepos} o
   * @returns {RepoDetail[]}
   */
  const detailOf = (o) => (o.repository_details && o.repository_details.length ? o.repository_details
    : (o.repositories || []).map((item) => (typeof item === 'object' && item
      ? { path: null, source: null, to_approve: false, ...item }
      // Not an object, so the cast only narrows the union.
      : { name: /** @type {string} */ (item), path: null, source: null, to_approve: false })));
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
  /** @type {RepoEntry[]} */
  const repos = [...byName.values()].map(({ listings: listingList, manquants: missing, aApprouver: toApprove, ...e }) =>
    ({ ...e, manquant: listingList > 0 && missing === listingList, a_approuver: toApprove }))
    .sort((a, b) => String(a.nom).localeCompare(String(b.nom), 'fr', { sensitivity: 'base' }));
  return { depots: repos, outils: tools };
}

/**
 * @template {{requires_model?: boolean, models?: unknown[] | null, accounts?: Array<{models?: unknown[] | null}> | null,
 *   machine?: string, tool?: string}} T
 * @param {T[] | null | undefined} offers
 * @returns {T[]}
 */
export function offersWithoutModel(offers) {
  /** @param {{models?: unknown[] | null} | null | undefined} x */
  const some = (x) => !!(x && x.models && x.models.length);
  return (offers || []).filter((o) => o && o.requires_model && !some(o) && !(o.accounts || []).some(some));
}

/**
 * @param {Map<string, string[]>} tools
 * @param {Array<{machine?: string, tool?: string}> | null | undefined} blocked
 * @returns {Map<string, string[]>}
 */
export function withoutBlockedTools(tools, blocked) {
  /** @type {Map<string, string[]>} */
  const out = new Map(tools);
  for (const b of blocked || []) {
    if (!b.machine) continue;
    out.set(b.machine, (out.get(b.machine) || []).filter((t) => t !== b.tool));
  }
  return out;
}

/**
 * @param {Array<{machine?: string, tool?: string}> | null | undefined} offers
 * @returns {string[]}
 */
export function connectedMachines(offers) {
  /** @type {string[]} */
  const out = [];
  for (const o of offers || []) {
    if (o && o.machine && o.tool && !out.includes(o.machine)) out.push(o.machine);
  }
  return out;
}

/**
 * @param {OfferRepos[] | null | undefined} offers
 * @param {string | null | undefined} machineName
 * @returns {RepoEntry[]}
 */
export function machineRepos(offers, machineName) {
  if (!machineName) return [];
  return repoIndex((offers || []).filter((o) => o && o.machine === machineName)).depots;
}

/**
 * @param {Array<{machine?: string, reason_code?: string}> | null | undefined} blockers
 * @returns {string | null}
 */
export function connectedMachineBlockerLine(blockers) {
  const b = (blockers || []).find((x) => x && x.machine);
  if (!b || !b.machine) return null;
  const key = b.reason_code === 'connected_no_agent' ? 'cp.connected_no_agent'
    : b.reason_code === 'connected_consent_required' ? 'cp.connected_consent' : 'cp.connected_no_tool';
  return tp(key, { machine: b.machine });
}

/**
 * Unknown (not yet loaded) never folds (#1039).
 * @param {boolean | null | undefined} hasAnyThread
 * @returns {boolean}
 */
export function isFirstThread(hasAnyThread) {
  return hasAnyThread === false;
}

/**
 * @param {string[] | null | undefined} machineList
 * @param {string | null | undefined} currentOne
 * @returns {string}
 */
export function initialMachine(machineList, currentOne) {
  const l = machineList || [];
  return currentOne != null && l.includes(currentOne) ? currentOne : (l[0] || '');
}

/**
 * Without a place chosen, list tools of all machines so tools only on another machine are not silenced.
 * @param {{outils?: Map<string, string[]> | null, indispos?: UnavailableTool[] | null, machine?: string | null, sansLieu?: boolean | null}} input
 * @returns {{lancables: string[], indispos: UnavailableTool[]}}
 */
export function offeredTools({ outils: tools, indispos: unavailableOnes, machine: machineName, sansLieu: noPlace }) {
  const ind = unavailableOnes || [];
  if (!noPlace) {
    return { lancables: [...((tools && machineName != null && tools.get(machineName)) || [])],
      indispos: ind.filter((x) => x && x.machine === machineName) };
  }
  /** @type {string[]} */
  const launchable = [];
  for (const ts of (tools ? tools.values() : [])) {
    for (const o of ts) if (!launchable.includes(o)) launchable.push(o);
  }
  const seenOnes = new Set(launchable);
  /** @type {UnavailableTool[]} */
  const leftovers = [];
  for (const x of ind) {
    if (!x || !x.tool || seenOnes.has(x.tool)) continue;
    seenOnes.add(x.tool);
    leftovers.push(x);
  }
  return { lancables: launchable, indispos: leftovers };
}

/**
 * @param {string[] | null | undefined} machineList
 * @param {Map<string, string[]> | null | undefined} tools
 * @param {string} tool
 * @param {string | null | undefined} currentOne
 * @returns {string | null | undefined}
 */
export function machineForTool(machineList, tools, tool, currentOne) {
  const l = machineList || [];
  /** @param {string} m */
  const launched = (m) => ((tools && tools.get(m)) || []).includes(tool);
  if (currentOne != null && l.includes(currentOne) && launched(currentOne)) return currentOne;
  const m = l.find(launched);
  if (m) return m;
  if ((currentOne != null && l.includes(currentOne)) || !l.length) return currentOne;
  return l[0];
}

/**
 * @param {{tool?: string, machine?: string | null, repo?: string | null, folder?: string | null, role?: string | null, inThread?: string | null}} input
 * @returns {string | null}
 */
export function launchSentence({ tool: tool, machine: machineName, repo: repo, folder: folder, role: roleName, inThread: inThread }) {
  if (!repo && !folder) return null;
  const ou = folder ? tp('machines.launch_in_folder', { dossier: folder }) : tp('machines.launch_in_repo', { depot: repo });
  const name = String(roleName || '').trim() || '…';
  return tp('machines.launch_phrase', { outil: tool || '—', machine: machineName || '—', ou,
    fil: inThread || tp('cp.the_thread'), nom: name });
}

/**
 * @param {{participants?: number | null, lancees?: number | null, creation?: boolean | null}} input
 * @returns {string}
 */
export function footerText({ participants, lancees: launchedOnes, creation: created }) {
  const n = Math.max(0, (participants || 0) | 0);
  const m = Math.max(0, (launchedOnes || 0) | 0);
  if (!n) return tp('machines.pied_none');
  const head = s('machines.participants', n);
  if (!m) return created ? tp('machines.pied_woken', { tete: head, etat: tn('machines.woken', n) }) : head;
  return `${head} · ${tn('machines.launched', m)}`;
}

/**
 * @param {boolean | null | undefined} opened
 * @param {string | null | undefined} query
 * @returns {boolean}
 */
export function noSessionFold(opened, query) {
  return !opened && !String(query || '').trim();
}
