/*
 * Odea v2 — the user's interface, participant-picker.js:
 * the unified "New thread / Add to this thread" modal.
 *
 * This file is the facade: the window shell, the shared context and the
 * entry points. The picker is split into sibling modules —
 * participant-picker-dom.js (modal and panel DOM builders),
 * participant-picker-offers.js (offers, candidates, quotas, teams loading),
 * participant-picker-models.js (lines, model selector, quotas),
 * participant-picker-catalog.js (candidate cards, chips, footer),
 * participant-picker-launch.js (spawn selection and wiring),
 * participant-picker-launch-ui.js (spawn configurator renderers),
 * participant-picker-folder.js (folder browser) and
 * participant-picker-submit.js (creation and append) — all wired through the
 * shared context object built here.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { tp } from '../i18n/i18n-pure.js';
import { api, h, navigate } from '../core/core.js';
import { openDialog } from '../core/dialog.js';
import { cachedArbitration, cachedQuotas, cachedQuotasUnread, createModels } from './participant-picker-models.js';
import { createCatalog } from './participant-picker-catalog.js';
import { buildLaunchPanel, buildModalShell, buildPlaceDom, buildThreadHeader } from './participant-picker-dom.js';
import { createFolderBrowser } from './participant-picker-folder.js';
import { createLaunch } from './participant-picker-launch.js';
import { applyOffersUpdate, loadPickerData, loadPickerTeams } from './participant-picker-offers.js';
import { createSubmit } from './participant-picker-submit.js';

/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {import('./participant-picker-pure.js').Draft} Draft */
/** @typedef {import('./participant-picker-pure.js').Line} Line */
/** @typedef {import('./participant-picker-pure.js').LaunchOffer} LaunchOffer */
/** @typedef {import('./participant-picker-pure.js').LaunchBody} LaunchBody */
/**
 * The answer of a launch route; `has_thread` is unknown when it could not be read.
 * @typedef {Omit<Reply<'GET /api/v3/ui/launch'>, 'has_thread'> & { has_thread?: boolean }} OffersData
 */
/** @typedef {Reply<'GET /api/v3/ui/candidates'>} ServedCandidates */
/** @typedef {Reply<'POST /api/v3/ui/threads'>} CreatedThread */

/**
 * The candidates of the window: one's own sessions and agents, and in a team thread the
 * people and lent agents of the team (`teamCandidates`).
 * @typedef {{ sessions: ServedCandidates['sessions'], agents: ServedCandidates['agents'],
 *   unread?: ServedCandidates['unread'],
 *   teamAgents?: { ref: string, libelle: string, humain?: boolean, actif?: boolean }[] }} Candidates
 */

/**
 * What an entry point gives the window.
 * @typedef {object} PickerOptions
 * @property {boolean} [adding]
 * @property {string} [mode]
 * @property {number} [tid]
 * @property {string} [subject]
 * @property {Partial<Line>[] | null} [lines]
 * @property {string | null} [message]
 * @property {string} [inThread]
 * @property {boolean} [team]
 * @property {{ repo?: string | null, machine?: string | null }[]} [threadParticipants]
 * @property {string | null} [initialDoor]
 * @property {string} [initialRepo]
 * @property {string} [initialMachine]
 * @property {string} [initialSubject]
 * @property {number | null} [teamId]
 * @property {() => Promise<Candidates>} candidats
 * @property {(force?: boolean) => Promise<OffersData | null>} readOffers
 * @property {(body: LaunchBody) => Promise<unknown>} [launch]
 * @property {() => unknown} [onLaunched]
 * @property {() => unknown} [afterLaunches]
 * @property {(view: CreatedThread, refused: import('./participant-picker-submit.js').RefusedLine[]) => void} [afterCreation]
 */

/**
 * The prefill of "+ New thread".
 * @typedef {object} NewThreadPrefill
 * @property {string} [initialRepo]
 * @property {string} [initialMachine]
 * @property {string} [initialSubject]
 * @property {string | null} [initialDoor]
 * @property {number | null} [teamId]
 * @property {Partial<Line>[] | null} [lines]
 * @property {(view: CreatedThread) => void} [apres]
 */

/**
 * The state of the window.
 * @typedef {object} PickerState
 * @property {PickerOptions} opts
 * @property {boolean} created
 * @property {boolean} inTeam
 * @property {Line[]} lines
 * @property {Draft} draft
 * @property {Map<string, string>} teamNames
 * @property {string} inThread
 * @property {() => boolean} teamZone
 * @property {Candidates | null} latest
 * @property {OffersData | null} lastOffersData
 * @property {LaunchOffer[]} offers
 * @property {NonNullable<OffersData['machines_without_offer']>} machinesWithoutOffer
 * @property {boolean | undefined} hasThread
 * @property {boolean} firstFolded
 * @property {(NonNullable<OffersData['unavailable']>[number] & { noModel?: boolean })[]} unavailableOnes
 * @property {{ tool?: string, machine?: string, deprecated?: boolean }[]} toolsRefs
 * @property {NonNullable<Reply<'GET /api/v3/ui/quotas'>['tool_accounts']>} quotasAccounts
 * @property {readonly string[]} quotasUnread
 * @property {Reply<'GET /api/v3/ui/model-selection'> | null} arbitrationView
 * @property {string} pendingWait
 * @property {string} door `lancer`, `sessions` or `personnes`.
 * @property {boolean} chosenDoor
 * @property {string} filter
 * @property {string} repoQ
 * @property {boolean} withoutOpen
 * @property {boolean} appliqueContext
 * @property {{ repo: string, machine: string } | null} inheritedPlace Inherited from the current thread.
 * @property {boolean} choosePlaceOpen
 * @property {boolean} [manualFolded]
 * @property {{ depots: import('./participant-picker-launch-ui.js').IndexedRepo[], outils: Map<string, string[]> }} byName
 * @property {() => void} paintAll
 * @property {(force?: boolean) => Promise<void>} rereadOffers
 * @property {() => void} close
 */

/**
 * The fields of the context filled by the catalogue and the folder browser.
 * @typedef {object} PickerZones
 * @property {HTMLInputElement} cardsQ
 * @property {HTMLElement} zoneSessions
 * @property {HTMLElement} peopleZone
 * @property {HTMLElement} nav
 */

/** @typedef {PickerState & Omit<import('./participant-picker-dom.js').HeaderDom, 'headEl'>
 *   & import('./participant-picker-dom.js').PlaceDom & import('./participant-picker-dom.js').ShellDom
 *   & import('./participant-picker-dom.js').LaunchPanelDom & PickerZones
 *   & import('./participant-picker-launch.js').LaunchControls
 *   & import('./participant-picker-models.js').ModelsApi
 *   & import('./participant-picker-catalog.js').CatalogApi
 *   & import('./participant-picker-launch.js').LaunchApi
 *   & import('./participant-picker-folder.js').FolderApi
 *   & import('./participant-picker-submit.js').SubmitApi} PickerContext */

/**
 * The handle an entry point gets back.
 * @typedef {object} PickerWindow
 * @property {(on?: boolean) => void} open
 * @property {() => void} close
 * @property {(data: OffersData) => void} updateOffers
 * @property {() => import('./participant-picker-pure.js').LaunchRequest} value
 * @property {() => boolean} isEmpty
 * @property {() => void} empty
 */

/** @type {PickerWindow | null} */
let open = null;

/**
 * The heartbeat of a thread feeds the open window, if it is still alive.
 * @param {OffersData} data
 */
export function updateOffersOpen(data) {
  if (open) open.updateOffers(data);
}

/** @param {PickerOptions} opts @returns {Draft} */
function createDraft(opts) {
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

/** @param {PickerContext} ctx @param {() => void} showDoor */
function bindPickerEvents(ctx, showDoor) {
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
  if (scope && subject) { // only a new thread has these fields
    scope.addEventListener('change', () => ctx.updateSentenceAndFooter());
    subject.addEventListener('input', () => { ctx.updatePlaceholderRole(); ctx.updateNote(); });
  }
  go.addEventListener('click', () => (created ? ctx.create() : ctx.append()));
  reposQ.addEventListener('input', () => { ctx.repoQ = reposQ.value; ctx.updatePlaceUi(); });
  roleIn.addEventListener('input', () => { draft.role = roleIn.value; draft.touched = true; ctx.updateNote(); ctx.updateSentenceAndFooter(); });
  brief.addEventListener('input', () => { draft.brief = brief.value; draft.touched = true; ctx.updateSentenceAndFooter(); });
  qEffort.addEventListener('input', () => { draft.effort = qEffort.value; draft.level = ''; draft.touched = true; ctx.updateArbitrationUi(); });
}

/**
 * The fields the builders and the factories fill in turn, empty until then.
 * @returns {PickerZones & import('./participant-picker-dom.js').LaunchPanelDom
 *   & import('./participant-picker-launch.js').LaunchControls}
 */
function emptyZones() {
  const none = /** @type {never} filled before any use by the builders and factories */ (null);
  return {
    cardsQ: none, zoneSessions: none, peopleZone: none, nav: none, toolsGrid: none,
    zoneEffortPills: none, roleIn: none, quickRoles: none, brief: none, briefWarning: none,
    bModelSel: none, qEffort: none, note: none, addOther: none, modelDescEl: none,
    arbitrationBlock: none, manualValue: none, manualOverride: none, firstFoldBtn: none,
    launchPanel: none, updateFirstFold: () => {},
  };
}

/**
 * The state of a window just opened.
 * @param {PickerOptions} opts @param {boolean} created
 */
function initialState(opts, created) {
  return {
    latest: null,
    lastOffersData: null,   // raw payload from /ui/launch or /ui/threads/{id}/launch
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

/**
 * @param {PickerOptions} opts
 * @param {Pick<PickerState, 'created' | 'inTeam' | 'lines' | 'draft' | 'teamNames' | 'inThread'>} base
 * @param {import('./participant-picker-dom.js').HeaderDom} header
 * @param {import('./participant-picker-dom.js').PlaceDom} place
 * @param {import('./participant-picker-dom.js').ShellDom} shell
 * @returns {PickerContext}
 */
function createPickerContext(opts, base, header, place, shell) {
  const { headEl, ...head } = header;
  // The factories below add their functions to this one object and call each other
  // through it: it is a whole PickerContext once they have all run.
  const ctx = /** @type {PickerContext} */ (/** @type {unknown} */ ({
    ...base, opts,
    teamZone: () => base.created && !!header.scope && header.scope.value !== '',
    ...initialState(opts, base.created),
    ...head, ...place, ...shell, ...emptyZones(),
    paintAll: () => {},
    rereadOffers: async () => {},
    close: () => {},
  }));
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

/**
 * @param {PickerOptions} opts
 * @returns {PickerWindow}
 */
export function participantsWindow(opts) {
  const created = !opts.adding && opts.mode !== 'ajout';
  if (open) open.close();
  /** @type {Line[]} */
  const lines = [];
  // A team thread: the people and lent agents of its team, next to one's own sessions.
  const inTeam = !created && !!opts.team;
  const draft = createDraft(opts);
  const teamNames = new Map();
  const inThread = opts.inThread || (created ? tp('cp.the_thread') : tp('cp.this_thread'));

  const header = buildThreadHeader(created, opts);
  const place = buildPlaceDom(created);
  const shell = buildModalShell(created, header.headEl);
  const ctx = createPickerContext(opts, { created, inTeam, lines, draft, teamNames, inThread }, header, place, shell);

  const launchPanel = buildLaunchPanel(ctx, created, inTeam);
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
    // The candidates come filtered by the server: reread them.
    try { ctx.latest = (await opts.candidats()) || ctx.latest; } catch (e) { /* keep the last read */ }
    if (ctx.lastOffersData) applyOffersUpdate(ctx, ctx.lastOffersData);
    else paintAll();
    if (created) loadPickerTeams(ctx);
  };
  /** @type {ReturnType<typeof openDialog> | null} */
  let dlg = null;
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

  /** @type {PickerWindow} */
  const apiFen = {
    open(on = true) {
      if (!on) { close(); return; }
      window.addEventListener('odea:context-filter', onContextFilter);
      open = apiFen;
      if (opts.lines) { ctx.setLines(opts.lines); opts.lines = null; }
      if (opts.message) { shell.status.textContent = opts.message; opts.message = null; }
      paintAll();
      loadPickerData(ctx);
      loadPickerTeams(ctx);
      dlg = openDialog({
        role: 'dialog',
        modal: true,
        label: created ? tp('cp.new_thread') : tp('cp.add_to_thread'),
        backdropEl: shell.veil,
        panelEl: shell.win,
        mountTo: document.body,
        blurFieldOnEscape: true,
        removeOnClose: true,
        initialFocus: () => header.subject || (ctx.door === 'sessions' ? ctx.cardsQ : ctx.roleIn),
        onKeyDown: (/** @type {KeyboardEvent} */ ev) => {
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

/**
 * New sessions refused when creating a thread ("Nouveau fil" creates the thread then spawns)
 * come back here: the window opens with these chips, their input and their error. The thread
 * exists, so one fixes and spawns again.
 */
/**
 * @param {number} tid @param {Partial<Line>[]} lines @param {string} message @param {string} subject
 */
function resumeAdd(tid, lines, message, subject) {
  participantsWindow({
    adding: true, tid, subject, lines, message, inThread: tp('cp.this_thread'),
    candidats: () => /** @type {Promise<Candidates>} */ (api('GET', `/api/v3/ui/threads/${tid}/candidates`)),
    readOffers: () => /** @type {Promise<OffersData>} */ (api('GET', `/api/v3/ui/threads/${tid}/launch`)),
    launch: (body) => api('POST', `/api/v3/ui/threads/${tid}/launch`, body),
  }).open();
}

/**
 * Single entry point of "+ Nouveau fil" (from Threads, For You, Sessions and "Ouvrir un fil
 * avec elle…"), with optional prefill (`initialRepo`, `initialMachine`, `initialSubject`,
 * `initialDoor`, `lines`, `apres`).
 */
/** @param {NewThreadPrefill} [extra] */
export function openNewThread(extra = {}) {
  participantsWindow({
    initialRepo: extra.initialRepo || '',
    initialMachine: extra.initialMachine || '',
    initialSubject: extra.initialSubject || '',
    initialDoor: extra.initialDoor || 'lancer',
    teamId: extra.teamId ?? null,
    lines: extra.lines || null,
    candidats: () => /** @type {Promise<Candidates>} */ (api('GET', '/api/v3/ui/candidates')),
    readOffers: () => /** @type {Promise<OffersData>} */ (api('GET', extra.initialRepo
      ? `/api/v3/ui/launch?keep_repo=${encodeURIComponent(extra.initialRepo)}` : '/api/v3/ui/launch')).catch(() => null),
    afterCreation: (view, refused) => {
      if (refused.length) {
        resumeAdd(view.id, refused, refused.every((r) => r.approval)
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
