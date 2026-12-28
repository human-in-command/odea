
import type { Reply } from '../../../tests/front/types/api.generated.js';
export type PickerContext = import('./participant-picker.ts').PickerContext;
export type OffersData = import('./participant-picker.ts').OffersData;
export type ApiFailure = Error & { status?: number, body?: { why?: string } | null };

import { tp } from '../i18n/i18n-pure.js';
import { api, h } from '../core/core.ts';
import {
  connectedMachines, initialMachine, machineForRepo, machineRepos, offersWithoutModel, repoIndex, threadContext,
  withoutBlockedTools,
} from '../machines/machines-pure.ts';
import { cachedQuotasUnread, readArbitration, readQuotas } from './participant-picker-models.ts';

export function applyOffersUpdate(ctx: PickerContext, data: OffersData | null) {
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
  const blocked = ((offersWithoutModel(ctx.offers)) as PickerContext['offers']);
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
  const repos = ((machineRepos(ctx.offers, draft.machine)) as { nom: string }[]);
  if (draft.repo && !repos.some((d) => d.nom === draft.repo)
    && !draft.folder) {
    draft.repo = '';
    ctx.choosePlaceOpen = true;
  }
  ctx.ensureToolValid();
  ctx.paintAll();
}

export async function loadPickerData(ctx: PickerContext) {
  ctx.pendingWait = tp('cp.loading_lc');
  ctx.paintAll();
  ctx.status.textContent = '';
  const [cands, launch, quotas, arb] = await Promise.all([
    ctx.opts.candidats().catch((e: ApiFailure) => {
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

export async function loadPickerTeams(ctx: PickerContext) {
  if (!ctx.created) return;
  let p: Reply<'GET /api/v3/ui/people'>;
  try { p = ((await api('GET', '/api/v3/ui/people')) as Reply<'GET /api/v3/ui/people'>); } catch (e) { return; }
  const me = p.me && p.me.login;
  const teams: { id: number, nom: string, displayName: string, general: boolean }[] = [];
  const scope = (ctx.scope as HTMLSelectElement);
  const scopeBlock = (ctx.scopeBlock as HTMLElement);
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
