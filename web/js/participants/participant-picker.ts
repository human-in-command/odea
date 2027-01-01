
import { tp } from '../i18n/i18n-pure.ts';
import { api, h, navigate } from '../core/core.ts';
import { openDialog } from '../core/dialog.ts';
import { cachedArbitration, cachedQuotas, cachedQuotasUnread, createModels } from './participant-picker-models.ts';
import { createCatalog } from './participant-picker-catalog.ts';
import { buildLaunchPanel, buildModalShell, buildPlaceDom, buildThreadHeader } from './participant-picker-dom.ts';
import { createFolderBrowser } from './participant-picker-folder.ts';
import { createLaunch } from './participant-picker-launch.ts';
import { applyOffersUpdate, loadPickerData, loadPickerTeams } from './participant-picker-offers.ts';
import { createSubmit } from './participant-picker-submit.ts';

import type { Reply } from '../../../tests/front/types/api.generated.js';
export type Draft = import('./participant-picker-pure.ts').Draft;
export type Line = import('./participant-picker-pure.ts').Line;
export type LaunchOffer = import('./participant-picker-pure.ts').LaunchOffer;
export type LaunchBody = import('./participant-picker-pure.ts').LaunchBody;
/** The answer of a launch route; `has_thread` is unknown when it could not be read. */
export type OffersData = Omit<Reply<'GET /api/v3/ui/launch'>, 'has_thread'> & { has_thread?: boolean };
export type ServedCandidates = Reply<'GET /api/v3/ui/candidates'>;
export type CreatedThread = Reply<'POST /api/v3/ui/threads'>;

export type Candidates = { sessions: ServedCandidates['sessions'], agents: ServedCandidates['agents'],
  unread?: ServedCandidates['unread'],
  teamAgents?: { ref: string, label: string, human?: boolean, active?: boolean }[] };

export type SeatTarget = { crew: number, crewName: string, seat: string, seatName: string, repository: string };

export type PickerOptions = {
  seat?: SeatTarget;
  adding?: boolean;
  mode?: string;
  tid?: number;
  subject?: string;
  lines?: Partial<Line>[] | null;
  message?: string | null;
  inThread?: string;
  team?: boolean;
  threadParticipants?: { repo?: string | null, machine?: string | null }[];
  initialDoor?: string | null;
  initialRepo?: string;
  initialMachine?: string;
  initialSubject?: string;
  teamId?: number | null;
  candidats: () => Promise<Candidates>;
  readOffers: (force?: boolean) => Promise<OffersData | null>;
  launch?: (body: LaunchBody) => Promise<unknown>;
  onLaunched?: () => unknown;
  afterLaunches?: () => unknown;
  afterCreation?: (view: CreatedThread, refused: import('./participant-picker-submit.ts').RefusedLine[]) => void;
};

export type NewThreadPrefill = {
  initialRepo?: string;
  initialMachine?: string;
  initialSubject?: string;
  initialDoor?: string | null;
  teamId?: number | null;
  lines?: Partial<Line>[] | null;
  apres?: (view: CreatedThread) => void;
};

export type PickerState = {
  opts: PickerOptions;
  created: boolean;
  inTeam: boolean;
  lines: Line[];
  draft: Draft;
  teamNames: Map<string, string>;
  inThread: string;
  teamZone: () => boolean;
  latest: Candidates | null;
  lastOffersData: OffersData | null;
  offers: LaunchOffer[];
  machinesWithoutOffer: NonNullable<OffersData['machines_without_offer']>;
  hasThread: boolean | undefined;
  firstFolded: boolean;
  unavailableOnes: (NonNullable<OffersData['unavailable']>[number] & { noModel?: boolean })[];
  toolsRefs: { tool?: string, machine?: string, deprecated?: boolean }[];
  quotasAccounts: NonNullable<Reply<'GET /api/v3/ui/quotas'>['tool_accounts']>;
  quotasUnread: readonly string[];
  arbitrationView: Reply<'GET /api/v3/ui/model-selection'> | null;
  pendingWait: string;
  door: string;
  chosenDoor: boolean;
  filter: string;
  repoQ: string;
  withoutOpen: boolean;
  appliqueContext: boolean;
  inheritedPlace: { repo: string, machine: string } | null;
  choosePlaceOpen: boolean;
  manualFolded?: boolean;
  byName: { depots: import('./participant-picker-launch-ui.ts').IndexedRepo[], outils: Map<string, string[]> };
  paintAll: () => void;
  rereadOffers: (force?: boolean) => Promise<void>;
  close: () => void;
};

export type PickerZones = {
  cardsQ: HTMLInputElement;
  zoneSessions: HTMLElement;
  peopleZone: HTMLElement;
  nav: HTMLElement;
};

export type PickerContext = PickerState & Omit<import('./participant-picker-dom.ts').HeaderDom, 'headEl'>
  & import('./participant-picker-dom.ts').PlaceDom & import('./participant-picker-dom.ts').ShellDom
  & import('./participant-picker-dom.ts').LaunchPanelDom & PickerZones
  & import('./participant-picker-launch.ts').LaunchControls
  & import('./participant-picker-models.ts').ModelsApi
  & import('./participant-picker-catalog.ts').CatalogApi
  & import('./participant-picker-launch.ts').LaunchApi
  & import('./participant-picker-folder.ts').FolderApi
  & import('./participant-picker-submit.ts').SubmitApi;

export type PickerWindow = {
  open: (on?: boolean) => void;
  close: () => void;
  updateOffers: (data: OffersData) => void;
  value: () => import('./participant-picker-pure.ts').LaunchRequest;
  isEmpty: () => boolean;
  empty: () => void;
};

let open: PickerWindow | null = null;

export function updateOffersOpen(data: OffersData) {
  if (open) open.updateOffers(data);
}

function createDraft(opts: PickerOptions): Draft {
  return {
    id: 0,
    machine: opts.initialMachine || '',
    tool: '',
    repo: opts.initialRepo || '',
    folder: null,
    role: '',
    brief: '',
    model: '',
    modelKey: null,
    level: '',
    effort: '',
    effortKey: null,
    touched: false,
  };
}

function bindPickerEvents(ctx: PickerContext, showDoor: () => void) {
  const {
    created, draft, doorL, doorS, doorP, cancel, closeBtnX, veil, win,
    scope, subject, goal, go, reposQ, roleIn, brief, qEffort,
  } = ctx;

  doorL.addEventListener('click', () => { if (!doorL.disabled) { ctx.door = 'lancer'; ctx.chosenDoor = true; showDoor(); } });
  doorS.addEventListener('click', () => { ctx.door = 'sessions'; ctx.chosenDoor = true; showDoor(); });
  doorP.addEventListener('click', () => { ctx.door = 'personnes'; ctx.chosenDoor = true; showDoor(); });
  cancel.addEventListener('click', () => ctx.close());
  closeBtnX.addEventListener('click', () => ctx.close());
  win.addEventListener('submit', (ev) => ev.preventDefault());
  if (scope && subject) {
    scope.addEventListener('change', () => ctx.updateSentenceAndFooter());
    subject.addEventListener('input', () => { ctx.updatePlaceholderRole(); ctx.updateNote(); });
  }
  go.addEventListener('click', () => (created ? ctx.create() : ctx.append()));
  reposQ.addEventListener('input', () => { ctx.repoQ = reposQ.value; ctx.updatePlaceUi(); });
  roleIn.addEventListener('input', () => { draft.role = roleIn.value; draft.touched = true; ctx.updateNote(); ctx.updateSentenceAndFooter(); });
  brief.addEventListener('input', () => { draft.brief = brief.value; draft.touched = true; ctx.updateSentenceAndFooter(); });
  qEffort.addEventListener('input', () => { draft.effort = qEffort.value; draft.level = ''; draft.touched = true; ctx.updateArbitrationUi(); ctx.updateSentenceAndFooter(); });
}

function emptyZones(): PickerZones & import('./participant-picker-dom.ts').LaunchPanelDom
  & import('./participant-picker-launch.ts').LaunchControls {
  const none = (null as never);
  return {
    cardsQ: none, zoneSessions: none, peopleZone: none, nav: none, toolsGrid: none,
    zoneEffortPills: none, roleIn: none, quickRoles: none, brief: none, briefWarning: none,
    bModelSel: none, qEffort: none, note: none, addOther: none, modelDescEl: none,
    arbitrationBlock: none, manualValue: none, manualOverride: none, firstFoldBtn: none,
    launchPanel: none, updateFirstFold: () => {},
  };
}

function initialState(opts: PickerOptions, created: boolean) {
  return {
    latest: null,
    lastOffersData: null,
    offers: [],
    machinesWithoutOffer: [],
    hasThread: undefined,
    firstFolded: true,
    unavailableOnes: [],
    toolsRefs: [],
    quotasAccounts: cachedQuotas(),
    quotasUnread: cachedQuotasUnread(),
    arbitrationView: cachedArbitration(),
    pendingWait: tp('cp.loading_lc'),
    door: opts.initialDoor || 'lancer',
    chosenDoor: !!opts.initialDoor,
    filter: '',
    repoQ: '',
    withoutOpen: false,
    appliqueContext: false,
    inheritedPlace: null,
    choosePlaceOpen: created,
    byName: { depots: [], outils: new Map() },
  };
}

function createPickerContext(opts: PickerOptions, base: Pick<PickerState, 'created' | 'inTeam' | 'lines' | 'draft' | 'teamNames' | 'inThread'>, header: import('./participant-picker-dom.ts').HeaderDom, place: import('./participant-picker-dom.ts').PlaceDom, shell: import('./participant-picker-dom.ts').ShellDom): PickerContext {
  const { headEl, ...head } = header;
  const ctx = (((({
    ...base, opts,
    teamZone: () => base.created && !!header.scope && header.scope.value !== '',
    ...initialState(opts, base.created),
    ...head, ...place, ...shell, ...emptyZones(),
    paintAll: () => {},
    rereadOffers: async () => {},
    close: () => {},
  }) as unknown)) as PickerContext);
  // The models come first: createLaunch(ctx) draws its model picker at construction, so
  // `ctx.modelPicker` must already be on the context (#2108).
  Object.assign(ctx, createModels(ctx));
  return Object.assign(
    ctx,
    createCatalog(ctx),
    createLaunch(ctx),
    createFolderBrowser(ctx),
    createSubmit(ctx),
  );
}

export function participantsWindow(opts: PickerOptions): PickerWindow {
  const created = !opts.adding && opts.mode !== 'ajout';
  if (open) open.close();
  const lines: Line[] = [];
  const inTeam = !created && !!opts.team;
  const draft = createDraft(opts);
  const teamNames = new Map();
  const inThread = opts.inThread || (created ? tp('cp.the_thread') : tp('cp.this_thread'));

  const header = buildThreadHeader(created, opts);
  const place = buildPlaceDom(created && !opts.seat);
  const shell = buildModalShell(created, header.headEl);
  const ctx = createPickerContext(opts, { created, inTeam, lines, draft, teamNames, inThread }, header, place, shell);
  const { seat } = opts;
  if (seat) {
    opts.launch = (body) => api('POST', `/api/v3/ui/crews/${seat.crew}/seats/${encodeURIComponent(seat.seat)}/launch`,
      { ...body, new_thread: { subject: header.subject?.value.trim() || '' } });
  }

  const launchPanel = buildLaunchPanel(ctx, created, inTeam);
  if (opts.seat) {
    shell.partsHead.classList.add('fp-seat-only');
    ctx.addOther.classList.add('fp-seat-only');
  }
  const panelSessions = h('div', { class: 'fp-porte-corp' }, ctx.cardsQ, ctx.zoneSessions);
  const panelPeople = h('div', { class: 'fp-porte-corp' }, ctx.peopleZone);

  function paintAll() {
    ctx.updateCarries();
    const wanted = ctx.door === 'lancer' ? launchPanel : ctx.door === 'sessions' ? panelSessions : panelPeople;
    if (shell.body.firstChild !== wanted) shell.body.replaceChildren(wanted);
    if (ctx.door === 'lancer') ctx.updateSteps();
    else ctx.updateCards();
    ctx.paintChipsAndDetailed();
    ctx.updateSentenceAndFooter();
  }
  ctx.paintAll = paintAll;
  ctx.rereadOffers = async (force) => {
    const data = await opts.readOffers(force);
    if (data) applyOffersUpdate(ctx, data);
  };

  const onContextFilter = async () => {
    try { ctx.latest = (await opts.candidats()) || ctx.latest; } catch (e) {}
    if (ctx.lastOffersData) applyOffersUpdate(ctx, ctx.lastOffersData);
    else paintAll();
    if (created && !opts.seat) loadPickerTeams(ctx);
  };
  let dlg: ReturnType<typeof openDialog> | null = null;
  const cleanup = () => {
    window.removeEventListener('odea:context-filter', onContextFilter);
    if (open === apiFen) open = null;
  };
  const close = () => {
    cleanup();
    if (dlg) {
      const d = dlg;
      dlg = null;
      d.close({ restoreFocus: true });
    } else {
      shell.veil.remove();
    }
  };
  ctx.close = close;
  bindPickerEvents(ctx, paintAll);

  const apiFen: PickerWindow = {
    open(on = true) {
      if (!on) { close(); return; }
      window.addEventListener('odea:context-filter', onContextFilter);
      open = apiFen;
      if (opts.lines) { ctx.setLines(opts.lines); opts.lines = null; }
      if (opts.message) { shell.status.textContent = opts.message; opts.message = null; }
      paintAll();
      loadPickerData(ctx);
      if (!opts.seat) loadPickerTeams(ctx);
      dlg = openDialog({
        role: 'dialog',
        modal: true,
        label: opts.seat ? tp('structures.launch_agent') : created ? tp('cp.new_thread') : tp('cp.add_to_thread'),
        backdropEl: shell.veil,
        panelEl: shell.win,
        mountTo: document.body,
        blurFieldOnEscape: true,
        removeOnClose: true,
        initialFocus: () => header.subject || (ctx.door === 'sessions' ? ctx.cardsQ : ctx.roleIn),
        onKeyDown: (ev: KeyboardEvent) => {
          if (ev.key === 'Enter' && (ev.target === header.subject || ev.target === header.goal || ev.target === ctx.roleIn)) {
            ev.preventDefault();
            if (!shell.go.disabled) shell.go.click();
          }
        },
        onClose: cleanup,
      });
      if (!shell.veil.isConnected) document.body.appendChild(shell.veil);
    },
    close,
    updateOffers: (data) => applyOffersUpdate(ctx, data),
    value: () => ctx.value(),
    isEmpty: () => !ctx.linesAll().length,
    empty() {
      lines.splice(0);
      shell.status.textContent = '';
      paintAll();
    },
  };
  return apiFen;
}

function resumeAdd(tid: number, lines: Partial<Line>[], message: string, subject: string) {
  participantsWindow({
    adding: true, tid, subject, lines, message, inThread: tp('cp.this_thread'),
    candidats: () => ((api('GET', `/api/v3/ui/threads/${tid}/candidates`)) as Promise<Candidates>),
    readOffers: () => ((api('GET', `/api/v3/ui/threads/${tid}/launch`)) as Promise<OffersData>),
    launch: (body) => api('POST', `/api/v3/ui/threads/${tid}/launch`, body),
  }).open();
}

export function openSeatLaunch(seat: SeatTarget, launched: () => void) {
  participantsWindow({
    seat,
    initialRepo: seat.repository,
    initialDoor: 'lancer',
    candidats: () => ((api('GET', '/api/v3/ui/candidates')) as Promise<Candidates>),
    readOffers: () => ((api('GET', seat.repository
      ? `/api/v3/ui/launch?keep_repo=${encodeURIComponent(seat.repository)}` : '/api/v3/ui/launch')) as Promise<OffersData>).catch(() => null),
    onLaunched: launched,
  }).open();
}

export function openNewThread(extra: NewThreadPrefill = {}) {
  participantsWindow({
    initialRepo: extra.initialRepo || '',
    initialMachine: extra.initialMachine || '',
    initialSubject: extra.initialSubject || '',
    initialDoor: extra.initialDoor || 'lancer',
    teamId: extra.teamId ?? null,
    lines: extra.lines || null,
    candidats: () => ((api('GET', '/api/v3/ui/candidates')) as Promise<Candidates>),
    readOffers: () => ((api('GET', extra.initialRepo
      ? `/api/v3/ui/launch?keep_repo=${encodeURIComponent(extra.initialRepo)}` : '/api/v3/ui/launch')) as Promise<OffersData>).catch(() => null),
    afterCreation: (view, refused) => {
      if (refused.length) {
        resumeAdd(view.id, refused, refused.every((r) => r.approval || r.pending?.kind === 'running')
          ? (refused.length > 1 ? tp('cp.created_wait_many', { n: refused.length }) : tp('cp.created_wait_one'))
          : (refused.length > 1
            ? tp('cp.created_refused_many', { n: refused.length }) : tp('cp.created_refused_one')),
          view.subject);
      }
      if (extra.apres) extra.apres(view);
      navigate(`/threads/${view.id}`);
    },
  }).open();
}
