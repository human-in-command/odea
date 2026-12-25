/*
 * Odea v2 — participant-picker-offers.js: loading and applying launch offers,
 * candidates, quotas, arbitration and team scopes for the participant picker.
 * Native ES module, no build tool; wired through the shared context object.
 */

/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {import('./participant-picker.js').PickerContext} PickerContext */
/** @typedef {import('./participant-picker.js').OffersData} OffersData */
/** @typedef {Error & { status?: number, body?: { why?: string } | null }} ApiFailure */

import { tp } from '../i18n/i18n-pure.js';
import { api, h } from '../core/core.js';
import {
  connectedMachines, initialMachine, machineForRepo, machineRepos, offersWithoutModel, repoIndex, threadContext,
  withoutBlockedTools,
} from '../machines/machines-pure.js';
import { cachedQuotasUnread, readArbitration, readQuotas } from './participant-picker-models.js';

/**
 * @param {PickerContext} ctx
 * @param {OffersData | null} data the answer of a launch route
 */
export function applyOffersUpdate(ctx, data) {
  const { draft, opts, created, lines } = ctx;
  ctx.lastOffersData = data;
  const allOnes = (data && data.offers) || [];
  const allInd = (data && data.unavailable) || [];
  const rawActive = data && data.active ? allOnes : [];
  ctx.unavailableOnes = data && data.active ? allInd : [];
  ctx.toolsRefs = [...allOnes, ...allInd];

  if (!ctx.appliqueContext && rawActive.length) {
    ctx.appliqueContext = true;
    const threadCtx = threadContext(opts.threadParticipants, rawActive);
    if (threadCtx.repo || threadCtx.machine) ctx.inheritedPlace = threadCtx;
    if (!draft.repo && threadCtx.repo) draft.repo = threadCtx.repo;
    if (!draft.machine && threadCtx.machine) draft.machine = threadCtx.machine;
    if (!created && draft.repo) ctx.choosePlaceOpen = false;
    if (!ctx.chosenDoor && !rawActive.length) ctx.door = 'sessions';
  }

  // The Work / Personal filter applies on the server (`/ui/launch` keeps the prefilled
  // repository; a thread's own launch read is never filtered).
  ctx.offers = rawActive;
  ctx.machinesWithoutOffer = (data && data.machines_without_offer) || [];
  if (data && typeof data.has_thread === 'boolean') ctx.hasThread = data.has_thread;
  ctx.byName = repoIndex(ctx.offers);
  // A tool that knows no model it may run would be refused: said here, before sending.
  const blocked = /** @type {PickerContext['offers']} */ (offersWithoutModel(ctx.offers));
  ctx.byName.outils = withoutBlockedTools(ctx.byName.outils, blocked);
  ctx.unavailableOnes = [...ctx.unavailableOnes, ...blocked.map((o) => ({
    machine: o.machine, tool: o.tool, noModel: true,
    reason: tp('cp.no_usable_model', { outil: ctx.toolLib(o.tool), machine: o.machine }),
  }))];

  const prefMach = (ctx.inheritedPlace && ctx.inheritedPlace.machine) || opts.initialMachine || '';
  const m = draft.repo
    ? machineForRepo(ctx.offers, draft.repo, draft.machine, prefMach)
    : (machineForRepo(ctx.offers, '', draft.machine, prefMach) || initialMachine(connectedMachines(ctx.offers), draft.machine));
  if (m && m !== draft.machine) draft.machine = m;
  const repos = /** @type {{ nom: string }[]} */ (machineRepos(ctx.offers, draft.machine));
  if (draft.repo && !repos.some((d) => d.nom === draft.repo)
    && !draft.folder) {
    draft.repo = '';
    ctx.choosePlaceOpen = true;
  }
  ctx.ensureToolValid();
  ctx.paintAll();
}

/** @param {PickerContext} ctx */
export async function loadPickerData(ctx) {
  ctx.pendingWait = tp('cp.loading_lc');
  ctx.paintAll();
  ctx.status.textContent = '';
  const [cands, launch, quotas, arb] = await Promise.all([
    ctx.opts.candidats().catch((/** @type {ApiFailure} */ e) => {
      if (e.status !== 401) ctx.status.textContent = (e.body && e.body.why) || tp('cp.unreadable_list');
      return null;
    }),
    ctx.opts.readOffers(true).catch(() => null),
    readQuotas(),
    readArbitration(),
  ]);
  ctx.latest = cands || { sessions: [], agents: [] };
  ctx.quotasAccounts = quotas || [];
  ctx.quotasUnread = cachedQuotasUnread();
  ctx.arbitrationView = arb || null;
  ctx.pendingWait = '';
  applyOffersUpdate(ctx, launch || { active: false, offers: [], unavailable: [], });
}

/** @param {PickerContext} ctx */
export async function loadPickerTeams(ctx) {
  if (!ctx.created) return;
  /** @type {Reply<'GET /api/v3/ui/people'>} */
  let p;
  try { p = /** @type {Reply<'GET /api/v3/ui/people'>} */ (await api('GET', '/api/v3/ui/people')); } catch (e) { return; }
  const me = p.me && p.me.login;
  /** @type {{ id: number, nom: string, displayName: string, general: boolean }[]} */
  const teams = [];
  const scope = /** @type {HTMLSelectElement} only a new thread has a team scope */ (ctx.scope);
  const scopeBlock = /** @type {HTMLElement} only a new thread has a team scope */ (ctx.scopeBlock);
  ctx.teamNames.clear();
  for (const o of p.organizations || []) {
    for (const t of ('teams' in o && o.teams) || []) {
      if (me && (t.members || []).includes(me)) {
        const displayName = t.is_default && t.name === 'Général' ? tp('people.team_general') : t.name;
        teams.push({ id: t.id, nom: `${o.name} › ${displayName}`, displayName, general: !!t.is_default });
        ctx.teamNames.set(String(t.id), displayName);
      }
    }
  }
  while (scope.options.length > 1) scope.remove(1);
  teams.forEach((c) => scope.appendChild(h('option', { value: String(c.id), text: c.nom })));
  const preselect = ctx.opts.teamId != null && teams.some((c) => String(c.id) === String(ctx.opts.teamId));
  scopeBlock.hidden = !preselect && teams.every((c) => c.general);
  if (preselect) {
    scope.value = String(ctx.opts.teamId);
    ctx.updateSentenceAndFooter();
  } else if (scopeBlock.hidden) {
    scope.value = '';
    ctx.updateSentenceAndFooter();
  }
}
