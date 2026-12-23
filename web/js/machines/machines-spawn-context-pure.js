// @ts-check
/*
 * Odea v2 — machines-spawn-context-pure.js: the context of a launch, deduced: the repository and machine of a thread, the recent repositories, the automatic role of an unnamed session, the draft rules and the sorting of sessions and threads by repository. It reads the participants index and the effort-variant labels: layer 2.
 *
 * Pure logic: neither DOM nor network.
 */

import { tp } from '../i18n/i18n-pure.js';
import { RE_EFFORT_LABEL } from './machines-model-variants-pure.js';
import { connectedMachines, foldCard, machineRepos, repoIndex } from './machines-participants-pure.js';

/**
 * An offer of the launch listing, with its deprecation flag.
 * @typedef {import('./machines-participants-pure.js').OfferRepos & {deprecated?: boolean}} OfferIn
 */
/**
 * A participant of a thread, as far as the context reads it.
 * @typedef {object} ParticipantIn
 * @property {string | null} [agent_type]
 * @property {unknown} [session_id]
 * @property {unknown} [session_ended_at]
 * @property {string | null} [repo]
 * @property {string | null} [machine]
 */
/**
 * The draft of "Spawn an agent" (the fields the rules read).
 * @typedef {object} DraftIn
 * @property {string | null} [repo]
 * @property {string | object | null} [folder] a path, or the folder picked in the browser
 * @property {string | null} [machine]
 * @property {string | null} [tool]
 * @property {string | null} [role]
 * @property {string | null} [brief]
 * @property {boolean} [touched]
 */
/**
 * An open session, as far as the split by repository reads it.
 * @typedef {object} SessionIn
 * @property {string | null} [repo]
 */
/**
 * An open thread where a session can be added.
 * @typedef {object} ThreadIn
 * @property {string | number | null} [id]
 * @property {string[] | null} [repos]
 * @property {string[] | null} [depots]
 * @property {Array<{repo?: string | null} | null> | null} [participants]
 * @property {string | null} [sujet]
 * @property {string | null} [subject]
 */

// -- prefilled unified modal, project → machine deduced, automatic role
// ------------------------

/**
 * Deduces `{repo, machine}` from the participants already present in a thread, favoring
 * open sessions that can be spawned on their offers, then any non-human agent. Returns
 * `{repo: '', machine: ''}` without a match.
 */
/**
 * @param {ParticipantIn[] | null | undefined} participants
 * @param {OfferIn[] | null | undefined} offers
 * @returns {{repo: string, machine: string}}
 */
export function threadContext(participants, offers) {
  const offs = (offers || []).filter((o) => o && o.machine && o.tool);
  const machineList = connectedMachines(offs);
  /** @type {Map<string, Set<string>>} */
  const byMachine = new Map(machineList.map((m) => [m, new Set(machineRepos(offs, m).map((d) => d.nom))]));
  const candidates = (participants || []).filter((p) => p && p.agent_type && p.agent_type !== 'human');
  /** @param {boolean} aliveOnly */
  const score = (aliveOnly) => {
    const accounts = new Map();
    for (const p of candidates) {
      const aliveOne = p.session_id != null && !p.session_ended_at;
      if (aliveOnly && !aliveOne) continue;
      const repo = typeof p.repo === 'string' && p.repo.trim() && p.repo !== 'aucun' ? p.repo.trim() : '';
      const machineRef = typeof p.machine === 'string' ? p.machine.trim() : '';
      const ownRepos = byMachine.get(machineRef);
      if (repo && machineRef && ownRepos && ownRepos.has(repo)) {
        const key = `${machineRef}|${repo}`;
        accounts.set(key, (accounts.get(key) || 0) + 1);
      } else if (repo) {
        const m = machineForRepo(offs, repo, '', machineRef);
        const mRepos = m ? byMachine.get(m) : undefined;
        if (m && mRepos && mRepos.has(repo)) {
          const key = `${m}|${repo}`;
          accounts.set(key, (accounts.get(key) || 0) + 1);
        }
      }
    }
    /** @type {{cle: string, n: number} | null} */
    let best = null;
    for (const [key, n] of accounts.entries()) {
      if (!best || n > best.n) best = { cle: key, n };
    }
    if (!best) return null;
    const [machineName, repo] = best.cle.split('|');
    return { repo: repo, machine: machineName };
  };
  const found = score(true) || score(false);
  if (found) return found;
  const soleMachine = candidates.map((p) => p.machine).find((m) => m != null && machineList.includes(m)) || '';
  return { repo: '', machine: soleMachine };
}

/**
 * All spawnable repositories, the `recents` (active / recently seen) first in their order,
 * without duplicates and excluding missing ones, then the rest sorted A→Z.
 */
/**
 * @param {OfferIn[] | null | undefined} offers
 * @param {unknown[] | null | undefined} recentOnes
 */
export function orderedRepos(offers, recentOnes) {
  const all = repoIndex(offers).depots;
  const byName = new Map(all.map((d) => [d.nom, d]));
  /** @type {Array<import('./machines-participants-pure.js').RepoEntry & {recent: boolean}>} */
  const head = [];
  /** @type {Set<string>} */
  const seenOnes = new Set();
  for (const r of recentOnes || []) {
    const name = typeof r === 'string' ? r.trim() : '';
    const d = name && byName.get(name);
    if (!d || d.manquant || seenOnes.has(name)) continue;
    seenOnes.add(name);
    head.push({ ...d, recent: true });
  }
  const next = all.filter((d) => !seenOnes.has(d.nom)).map((d) => ({ ...d, recent: false }));
  return [...head, ...next];
}

/**
 * Deduces the machine of a chosen repository: the only machine if alone; else `preferee` or
 * `actuelle` if they carry this repository; else the machine offering the most spawnable
 * tools there (avoids an alphabetical bias). Without a repository: same rule on all
 * connected ones.
 */
/**
 * @param {OfferIn[] | null | undefined} offers
 * @param {string | null | undefined} repo
 * @param {string | null | undefined} [currentOne]
 * @param {string | null | undefined} [preferredOne]
 * @returns {string}
 */
export function machineForRepo(offers, repo, currentOne = '', preferredOne = '') {
  const offs = (offers || []).filter((o) => o && o.machine && o.tool);
  const idx = repoIndex(offs);
  const d = repo ? idx.depots.find((x) => x.nom === repo) : null;
  const allowedOnes = d ? d.machines : connectedMachines(offs);
  if (!allowedOnes.length) return '';
  if (allowedOnes.length === 1) return allowedOnes[0];
  if (preferredOne && allowedOnes.includes(preferredOne)) return preferredOne;
  if (currentOne && allowedOnes.includes(currentOne)) return currentOne;
  /** @param {string} m */
  const toolCount = (m) => offs.filter((o) => o.machine === m && !o.deprecated
    && (!repo || (o.repositories || []).some((x) => x === repo || (typeof x === 'object' && x !== null && x.name === repo))
      || (o.repository_details || []).some((x) => x && x.name === repo))).length;
  return allowedOnes.slice().sort((a, b) => toolCount(b) - toolCount(a))[0];
}

/**
 * Short readable name generated when the human leaves the role empty (60 characters max, one
 * line): never empty, tells apart two tools in the same thread.
 */
/** @param {{role?: string|null, outilLibelle?: string|null, modeleLibelle?: string|null,
 *            repo?: string|null, folder?: string|null, subject?: string|null}} [launch] @returns {string} */
export function autoLaunchRole({ role: roleName, outilLibelle: toolLabel, modeleLibelle: modelLabel, repo, folder, subject } = {}) {
  const typed = String(roleName || '').replace(/[\r\n]+/g, ' ').trim();
  if (typed) return typed.slice(0, 60);
  // The labels come from `chosenModelLabel` and `toolLabel`: the same keys strip them,
  // whatever the language.
  const fallback = tp('machines.tool_default');
  /** @param {string} txt */
  const escaped = (txt) => txt.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  /** @param {string} txt */
  const end = (txt) => new RegExp(`${escaped(txt)}$`, 'i');
  const mod = String(modelLabel || '')
    .replace(new RegExp(`^${escaped(fallback)}\\s*·\\s*`, 'i'), '')
    .replace(end(tp('machines.model_agora_default').replace('{nom}', '')), '')
    .replace(end(tp('machines.model_default').replace('{nom}', '')), '')
    .replace(RE_EFFORT_LABEL, '')
    .trim();
  const who = (mod && mod !== fallback ? mod : String(toolLabel || 'Agent').trim())
    .replace(end(tp('machines.tool_deprecated').replace('{nom}', '')), '');
  const folderName = folder ? String(folder).replace(/[\\/]+$/, '').split(/[\\/]/).pop() : '';
  const place = String(repo || folderName || subject || '').replace(/[\r\n]+/g, ' ').trim();
  const base = place ? `${who} · ${place}` : who;
  return base.slice(0, 60).trim() || 'Session';
}

/**
 * Does the draft of "Spawn an agent" have all it needs to go, without requiring an
 * intermediate click on "Add to thread"?
 */
/**
 * @param {DraftIn | null | undefined} draft
 * @param {OfferIn[] | null | undefined} offers
 * @returns {boolean}
 */
export function completeDraft(draft, offers) {
  /** @type {DraftIn} */
  const b = draft || {};
  if (!b.repo && !b.folder) return false;
  return (offers || []).some((o) => o && o.machine === b.machine && o.tool === b.tool);
}

/**
 * Should the current draft be embedded automatically when the main button (Create / Spawn /
 * Add) is clicked?
 *  - On the `lancer` tab: yes as soon as it is complete and either no chip is pending yet,
 *    or the user filled/modified this draft.
 *  - On another tab (`sessions`, `personnes`): only if the user had explicitly written a
 *    role or a brief in `lancer`.
 */
/** @param {{porte?: string|null, lignesCount?: number, brouillon?: DraftIn|null,
 *            offres?: OfferIn[]|null}} [draft] @returns {boolean} */
export function includeAutoDraft({ porte: door, lignesCount: linesCount = 0, brouillon: draft, offres: offers } = {}) {
  if (!completeDraft(draft, offers)) return false;
  /** @type {DraftIn} */
  const b = draft || {};
  const explicit = Boolean(String(b.role || '').trim() || String(b.brief || '').trim());
  if (door === 'lancer') return linesCount === 0 || !!b.touched || explicit;
  return explicit;
}

/**
 * Separates the open sessions between those of the current `depot` (first) and the others.
 */
/**
 * @template {SessionIn} T
 * @param {T[] | null | undefined} aliveOnes
 * @param {string | null | undefined} repo
 * @returns {{duDepot: T[], autres: T[]}}
 */
export function splitSessionsByRepo(aliveOnes, repo) {
  const d = String(repo || '').trim().toLowerCase();
  if (!d) return { duDepot: [], autres: aliveOnes || [] };
  /** @type {T[]} */
  const ofRepo = [];
  /** @type {T[]} */
  const others = [];
  for (const x of aliveOnes || []) {
    if (String(x.repo || '').trim().toLowerCase() === d) ofRepo.push(x);
    else others.push(x);
  }
  return { duDepot: ofRepo, autres: others };
}

/**
 * Sorts the open threads where to add a session, putting first those that already carry the
 * same repository (`repos` / `depots` or a mention in the subject).
 */
/**
 * @template {ThreadIn} T
 * @param {T[] | null | undefined} threads
 * @param {string | null | undefined} repo
 * @returns {Array<{fil: T, memeDepot: boolean}>}
 */
export function sortThreadsByRepo(threads, repo) {
  const d = String(repo || '').trim().toLowerCase();
  const list = (threads || []).slice();
  if (!d) return list.map((thread) => ({ fil: thread, memeDepot: false }));
  /** @param {ThreadIn} f */
  const matches = (f) => {
    const idle = (f.repos || f.depots || []).map((r) => String(r || '').toLowerCase());
    if (idle.includes(d)) return true;
    const shares = (f.participants || []).map((p) => String((p && p.repo) || '').toLowerCase());
    if (shares.includes(d)) return true;
    return foldCard(f.sujet || f.subject || '').includes(foldCard(d));
  };
  /** @type {Array<{fil: T, memeDepot: boolean}>} */
  const yes = [];
  /** @type {Array<{fil: T, memeDepot: boolean}>} */
  const no = [];
  for (const thread of list) {
    if (matches(thread)) yes.push({ fil: thread, memeDepot: true });
    else no.push({ fil: thread, memeDepot: false });
  }
  return [...yes, ...no];
}
