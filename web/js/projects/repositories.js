
import { $, api, clear, errorBox, h } from '../core/core.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { unfilteredPath } from '../core/context-filter-pure.js';
import { refreshSpaces } from '../core/context-filter.js';
import {
  cardHeading,
  cardMachines,
  filterCounts,
  formatActivitySummary,
  mergeWhoHandlesResults,
  projectLaunchPrefill,
  repoBadges,
} from './repositories-pure.js';
import { placeRepositories, sheetlessId } from './repositories-machines-pure.js';
import { readServices } from './repositories-services-pure.js';
import { openNewThread } from '../participants/participants.js';
import { badgeLabel, pill, renderHostChip, renderMandatePill } from './repositories-shared.js';
import { createRepositoriesCatalog } from './repositories-catalog.js';
import { createRepositoriesCards } from './repositories-cards.js';
import { createRepositoriesGovernance } from './repositories-governance.js';
import { createRepositoriesAutoAnswers } from './repositories-auto-answers.js';
import { createRepositoriesForms } from './repositories-forms.js';
import { createRepositoriesTags } from './repositories-tags.js';
import { projectColorDot, projectColorPalette } from './repositories-color.js';
import { COLOR_EVENT } from './project-catalog.js';

/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {import('./repositories-pure.js').ProjectView} ProjectView */
/** @typedef {import('./repositories-pure.js').SheetlessRepository} SheetlessRepository */
/** @typedef {ProjectView & {_match?: import('./repositories-pure.js').WhoHandlesMatch}} ProjectRow */
/** @typedef {ReturnType<typeof import('./repositories-pure.js').projectsTarget>} Target */
/** @typedef {typeof viewCtx} RepositoriesCtx */

/** @type {number | null} */
let colorOpenFor = null;

window.addEventListener(COLOR_EVENT, (ev) => {
  const d = /** @type {CustomEvent<{repo: string, slot: number | null, color: string | null}>} */ (ev).detail;
  if (!d) return;
  const repaint = (/** @type {ProjectRow} */ p) => {
    if (p.color_key !== d.repo) return;
    p.color_slot = d.slot ?? p.color_slot;
    p.color_hex = d.color;
  };
  ((overview && overview.items) || []).forEach(repaint);
  if (detail) repaint(detail);
});

/** @type {Reply<'GET /api/v3/ui/projects'> | null} */
let overview = null;
/** @type {number | null} */
let selectedId = null;
/** @type {ProjectView | null} */
let detail = null;
let activeFilter = 'all';
let searchQuery = '';
let mode = 'view';
/** @type {number | null} */
let previewVersion = null;
let showAliases = false;
let showSpaces = false;
/** @type {import('../core/context-filter-pure.js').ContextSpace[]} */
let spacesList = [];
/** @type {string | null} */
let renamingSpaceKey = null;
/** @type {{key: string, label?: string, why: string} | null} */
let pendingDeleteSpace = null;
/** @type {{ok: boolean, issues?: import('../../../tests/front/types/api.generated.js').Apiv3PreflightIssue[] | null} | null} */
let preflightResult = null;
/** @type {{text: string, tone: string} | null} */
let feedbackMsg = null;
/** @type {Reply<'GET /api/v3/machines'> | null} */
let machinesOverview = null;
/** @type {SheetlessRepository[]} */
let sheetless = [];
/** @type {string | null} */
let selectedKey = null;
/** @type {Target} */
let target = null;
let targetPending = false;
/** @type {SheetlessRepository | null} */
let createDraft = null;
let whoHandlesQuery = '';
/** @type {Reply<'GET /api/v3/projects/who-handles'> | null} */
let whoHandlesData = null;
/** @type {ReturnType<typeof setTimeout> | null} */
let whoHandlesTimer = null;
let whoHandlesSeq = 0;
/** @type {import('../../../tests/front/types/api.generated.js').ServiceItemJSON[]|null} */
let repoServices = [];
let showMandateForm = false;

/**
 * @param {Target} wanted
 */
export function askProject(wanted) {
  target = wanted;
  targetPending = true;
}

/**
 * @param {string} text
 * @param {string} [tone]
 */
function setFeedback(text, tone = 'ok') {
  feedbackMsg = text ? { text, tone } : null;
}

/** @param {import('../core/core-pure.js').ReadOptions} [opts] */
export async function loadRepositories(opts) {
  const root = $('#view-depots');
  if (!root) return;
  let directory;
  let machines;
  let spacesRes;
  try {
    // Show presences without approval checkboxes if machines fail to load.
    [directory, machines, spacesRes] = await Promise.all([
      /** @type {Promise<Reply<'GET /api/v3/ui/projects'>>} */ (api('GET', '/api/v3/ui/projects', undefined, opts)),
      api('GET', '/api/v3/machines', undefined, opts).catch(() => null),
      /** @type {Promise<Reply<'GET /api/v3/ui/spaces'>>} */ (api('GET', unfilteredPath('/api/v3/ui/spaces'), undefined, opts))
        .catch(() => ({ items: [] })),
    ]);
  } catch (e) {
    clear(root);
    root.appendChild(errorBox(e));
    return;
  }
  overview = directory;
  machinesOverview = machines;
  spacesList = (spacesRes && Array.isArray(spacesRes.items)) ? spacesRes.items : [];
  ({ sheetless } = placeRepositories((overview && overview.items) || [],
    (machines && machines.machines) || []));
  if (targetPending) {
    const wanted = target;
    target = null;
    targetPending = false;
    mode = 'view';
    // A project's own sheet is not a list: it opens even when the filter keeps it out of it.
    if (wanted && wanted.id !== undefined) {
      selectedId = wanted.id;
      selectedKey = null;
    } else if (wanted && wanted.key !== undefined
      && sheetless.some((d) => d.machine === wanted.machine && d.key === wanted.key)) {
      selectedId = null;
      selectedKey = sheetlessId(wanted.machine, wanted.key);
    } else {
      selectedId = null;
      selectedKey = null;
    }
  }
  if (selectedKey !== null && !sheetless.some((d) => sheetlessId(d.machine, d.key) === selectedKey)) {
    selectedKey = null;
  }
  // Selected project sheet is read unfiltered even if the active context filter excludes it.
  if (selectedId !== null) {
    await refreshDetail(selectedId, opts);
    if (!detail) selectedId = null;
  } else {
    detail = null;
  }
  render();
}

/**
 * @param {number} repoId
 * @param {import('../core/core-pure.js').ReadOptions} [opts]
 */
async function refreshDetail(repoId, opts) {
  try {
    const [repoData, services] = await Promise.all([
      /** @type {Promise<Reply<'GET /api/v3/ui/projects/{repo_id}'>>} */ (
        api('GET', unfilteredPath(`/api/v3/ui/projects/${repoId}`), undefined, opts)),
      readServices(/** @type {Promise<import('../../../tests/front/types/api.generated.js').ServicesPayload>} */ (
        api('GET', unfilteredPath(`/api/v3/ui/services?repository_id=${repoId}`), undefined, opts))),
    ]);
    detail = repoData;
    repoServices = services;
  } catch (e) {
    detail = null;
    repoServices = [];
  }
}

/** @param {number} repoId */
async function selectRepo(repoId) {
  selectedId = repoId;
  selectedKey = null;
  mode = 'view';
  previewVersion = null;
  preflightResult = null;
  showMandateForm = false;
  feedbackMsg = null;
  await refreshDetail(repoId);
  render();
}

/** @param {string} id */
function selectSheetless(id) {
  selectedKey = id;
  selectedId = null;
  mode = 'view';
  previewVersion = null;
  preflightResult = null;
  showMandateForm = false;
  feedbackMsg = null;
  detail = null;
  createDraft = sheetless.find((d) => sheetlessId(d.machine, d.key) === id) || null;
  render();
}

function backToGrid() {
  selectedId = null;
  selectedKey = null;
  detail = null;
  createDraft = null;
  mode = 'view';
  previewVersion = null;
  preflightResult = null;
  showMandateForm = false;
  feedbackMsg = null;
  render();
}

// Refresh spaces first so a deleted active space falls back to 'all' before reading the list.
const reloadAfterSpacesChange = async () => {
  await refreshSpaces();
  await loadRepositories();
};

/** @param {string} query */
function activeWhoHandlesFor(query) {
  const q = String(query || '').trim();
  if (!q || !whoHandlesData || whoHandlesQuery !== q) return null;
  return whoHandlesData;
}

/**
 * @param {ProjectView[]} items
 * @param {string} filter
 * @param {string} query
 * @returns {ProjectRow[]}
 */
function visibleRepositories(items, filter, query) {
  return mergeWhoHandlesResults(items, activeWhoHandlesFor(query), filter, query);
}

/**
 * @param {string} query
 * @returns {void}
 */
function scheduleWhoHandlesSearch(query) {
  if (whoHandlesTimer) {
    clearTimeout(whoHandlesTimer);
    whoHandlesTimer = null;
  }
  const q = String(query || '').trim();
  if (q.length < 2) {
    whoHandlesQuery = '';
    whoHandlesData = null;
    return;
  }
  const seq = ++whoHandlesSeq;
  whoHandlesTimer = setTimeout(async () => {
    whoHandlesTimer = null;
    try {
      const res = await /** @type {Promise<Reply<'GET /api/v3/projects/who-handles'>>} */ (
        api('GET', `/api/v3/projects/who-handles?topic=${encodeURIComponent(q)}`));
      if (seq !== whoHandlesSeq || String(searchQuery || '').trim() !== q) return;
      whoHandlesQuery = q;
      whoHandlesData = res;
      const gridHost = $('#rp-catalog-body');
      if (gridHost) {
        clear(gridHost);
        const filtered = visibleRepositories((overview && overview.items) || [], activeFilter, searchQuery);
        catalog.renderCatalogBody(gridHost, filtered, searchQuery);
      }
    } catch (_) {
      // Local filtering remains active if who-handles fails.
    }
  }, 200);
}

/** @param {ProjectView} repo */
function openThreadForProject(repo) {
  const machinesList = (machinesOverview && machinesOverview.machines) || [];
  openNewThread(projectLaunchPrefill(repo, machinesList));
}

const tags = createRepositoriesTags({
  overview: () => overview,
  detail: () => detail,
  spacesList: () => spacesList,
  setSpacesList: (spaces) => { spacesList = spaces; },
  setFeedback,
  render: () => render(),
});

const viewCtx = {
  getOverview: () => overview,
  getMachinesOverview: () => machinesOverview,
  getSpacesList: () => spacesList,
  getSheetless: () => sheetless,
  getSelectedId: () => selectedId,
  setSelectedId: (/** @type {number} */ id) => { selectedId = id; },
  getSelectedKey: () => selectedKey,
  setSelectedKey: (/** @type {string | null} */ k) => { selectedKey = k; },
  getActiveFilter: () => activeFilter,
  setActiveFilter: (/** @type {string} */ f) => { activeFilter = f; },
  getSearchQuery: () => searchQuery,
  setSearchQuery: (/** @type {string} */ q) => { searchQuery = q; },
  getRenamingSpaceKey: () => renamingSpaceKey,
  setRenamingSpaceKey: (/** @type {string | null} */ k) => { renamingSpaceKey = k; },
  getPendingDeleteSpace: () => pendingDeleteSpace,
  setPendingDeleteSpace: (/** @type {typeof pendingDeleteSpace} */ v) => { pendingDeleteSpace = v; },
  getCreateDraft: () => createDraft,
  getPreviewVersion: () => previewVersion,
  setPreviewVersion: (/** @type {number | null} */ v) => { previewVersion = v; },
  getPreflightResult: () => preflightResult,
  setPreflightResult: (/** @type {typeof preflightResult} */ v) => { preflightResult = v; },
  getFeedbackMsg: () => feedbackMsg,
  getRepoServices: () => repoServices,
  getShowMandateForm: () => showMandateForm,
  setShowMandateForm: (/** @type {boolean} */ v) => { showMandateForm = v; },
  setDetail: (/** @type {ProjectView} */ d) => { detail = d; },
  setMode: (/** @type {string} */ m) => { mode = m; },
  setFeedback,
  activeWhoHandlesFor,
  visibleRepositories,
  scheduleWhoHandlesSearch,
  reloadAfterSpacesChange,
  loadRepositories,
  refreshDetail,
  selectRepo,
  selectSheetless,
  openThreadForProject,
  renderZdrPill: tags.renderZdrPill,
  renderContextLabel: tags.renderContextLabel,
  renderContextTags: tags.renderContextTags,
  render: () => render(),
};

const catalog = createRepositoriesCatalog(viewCtx);
const cards = createRepositoriesCards(viewCtx);
const governance = createRepositoriesGovernance(viewCtx);
const autoAnswers = createRepositoriesAutoAnswers(viewCtx);
const forms = createRepositoriesForms(viewCtx);

function render() {
  const root = $('#view-depots');
  if (!root) return;
  clear(root);

  const items = (overview && overview.items) || [];
  // The Work / Personal filter applies on the server: items and summary come filtered.
  const scoped = items;
  /** @type {Partial<import('../../../tests/front/types/api.generated.js').Apiv3ProjectListSummary>} */
  const summary = (overview && overview.summary) || {};
  const counts = filterCounts(scoped);
  const visible = mergeWhoHandlesResults(scoped, activeWhoHandlesFor(searchQuery), activeFilter, searchQuery);
  const inDetail = mode === 'create' || selectedId !== null || selectedKey !== null;

  const header = h('div', { class: 'rp-head' },
    h('div', { class: 'rp-head-left' },
      h('h1', { class: 'rp-title', text: tp('repos.title') }),
      h('span', { class: 'rp-sub', text: tp('repos.summary', {
        total: summary.total || 0,
        review: summary.to_review || 0,
        stale: summary.stale || 0,
      }) }),
    ),
    h('div', { class: 'rp-head-actions' },
      h('button', {
        class: `btn${showSpaces ? ' primary' : ''}`,
        type: 'button',
        text: `${tp('repos.spaces')} (${spacesList.length})`,
        onclick: () => {
          showSpaces = !showSpaces;
          renamingSpaceKey = null;
          pendingDeleteSpace = null;
          render();
        },
      }),
      h('button', {
        class: `btn${showAliases ? ' primary' : ''}`,
        type: 'button',
        text: `${tp('repos.forge_aliases')} (${((overview && overview.forge_aliases) || []).length})`,
        onclick: () => { showAliases = !showAliases; render(); },
      }),
      h('button', {
        class: `btn rp-btn-subtle${mode === 'create' ? ' primary' : ''}`,
        type: 'button',
        title: tp('repos.new_repo_help'),
        text: tp('repos.new_repo_manual'),
        onclick: () => {
          if (mode === 'create') {
            mode = 'view';
          } else {
            createDraft = null;
            mode = 'create';
          }
          preflightResult = null;
          feedbackMsg = null;
          render();
        },
      }),
    ),
  );

  root.appendChild(header);
  if (showSpaces) root.appendChild(catalog.renderSpacesManager());
  if (showAliases) root.appendChild(catalog.renderForgeAliases());

  if (inDetail) {
    const backBar = h('div', { class: 'rp-back-bar' },
      h('button', {
        class: 'btn rp-back-btn',
        type: 'button',
        text: tp('repos.back_to_projects'),
        onclick: backToGrid,
      }),
    );
    root.appendChild(h('div', { class: 'rp-main' }, backBar, renderMainPane()));
    return;
  }

  root.appendChild(catalog.renderCatalog(visible, counts));
}

function renderMainPane() {
  if (mode === 'create') return forms.renderCreateForm();
  if (selectedKey !== null) return cards.renderSheetlessPane();
  if (!detail) {
    return h('div', { class: 'empty', text: tp('repos.select_prompt') });
  }
  const top = renderDetailHeader(detail);
  const banner = feedbackMsg
    ? h('div', { class: `rp-banner rp-tone-${feedbackMsg.tone}`, role: 'status', text: feedbackMsg.text })
    : null;

  let body;
  if (mode === 'edit') body = forms.renderEditForm(detail);
  else if (mode === 'history') body = forms.renderHistory(detail);
  else if (mode === 'keys') body = forms.renderKeysForm(detail);
  else body = renderDetailView(detail);

  return h('div', { class: 'rp-detail' }, top, banner, body);
}

function closeColorPalette() {
  colorOpenFor = null;
  render();
  /** @type {HTMLElement | null} */ (document.querySelector('.rp-color-btn'))?.focus();
}

/**
 * @param {ProjectView} repo
 */
function renderColorControl(repo) {
  const open = colorOpenFor === repo.id;
  return h('span', { class: 'proj-color-control' },
    h('button', {
      class: 'btn rp-color-btn',
      type: 'button',
      'aria-expanded': open ? 'true' : 'false',
      text: tp('repos.color_change'),
      onclick: () => {
        colorOpenFor = open ? null : repo.id;
        render();
        if (colorOpenFor !== null) {
          /** @type {HTMLElement | null} */ (document.querySelector('.proj-color-palette .repo-color[aria-pressed="true"]')
            || document.querySelector('.proj-color-palette .repo-color'))?.focus();
        }
      },
    }),
  );
}

/** @param {ProjectView} repo */
function renderDetailHeader(repo) {
  const badges = repoBadges(repo);
  const versionsCount = (repo.versions && repo.versions.length) || repo.current_version || 0;
  const actText = formatActivitySummary(repo, tn);
  const hosts = cardMachines(repo, (machinesOverview && machinesOverview.machines) || []);
  return h('div', { class: 'rp-detail-head' },
    h('div', { class: 'rp-detail-titles' },
      h('h2', { class: 'rp-detail-h2' },
        projectColorDot(repo),
        h('span', { text: cardHeading(repo) }),
      ),
      h('div', { class: 'rp-detail-sub' },
        h('code', { text: repo.display_name }),
        ...hosts.map((host) => renderHostChip(host.machine, host.online, host.path)),
        tags.renderContextTags(repo, true),
        renderMandatePill(repo),
        tags.renderZdrPill(repo),
        actText ? pill(actText, (repo.activity && repo.activity.live_sessions > 0) ? 'live' : 'muted') : null,
        ...badges.map((b) => pill(badgeLabel(b.kind), b.tone)),
      ),
    ),
    ...(colorOpenFor === repo.id ? [projectColorPalette(repo, closeColorPalette)] : []),
    h('div', { class: 'rp-detail-actions' },
      renderColorControl(repo),
      h('button', {
        class: 'btn primary',
        type: 'button',
        text: tp('repos.open_thread'),
        onclick: () => openThreadForProject(repo),
      }),
      h('button', {
        class: `btn${mode === 'view' ? ' primary' : ''}`,
        type: 'button',
        text: tp('repos.tab_sheet'),
        onclick: () => { mode = 'view'; preflightResult = null; render(); },
      }),
      h('button', {
        class: `btn${mode === 'edit' ? ' primary' : ''}`,
        type: 'button',
        text: tp('repos.btn_edit'),
        onclick: () => { mode = 'edit'; preflightResult = null; render(); },
      }),
      repo.current_version > 0 ? h('button', {
        class: 'btn',
        type: 'button',
        text: tp('repos.btn_verify'),
        onclick: async () => {
          try {
            detail = await /** @type {Promise<Reply<'POST /api/v3/ui/projects/{repo_id}/verify'>>} */ (
              api('POST', `/api/v3/ui/projects/${repo.id}/verify`, {}));
            setFeedback(tp('repos.verified_ok'), 'ok');
            await loadRepositories();
          } catch (e) {
            setFeedback((e.body && e.body.why) || e.message, 'bad');
            render();
          }
        },
      }) : null,
      h('button', {
        class: `btn${mode === 'history' ? ' primary' : ''}`,
        type: 'button',
        text: `${tp('repos.tab_history')} (${versionsCount})`,
        onclick: () => {
          mode = 'history';
          previewVersion = (repo.versions && repo.versions[0] && repo.versions[0].version) || null;
          render();
        },
      }),
      h('button', {
        class: `btn${mode === 'keys' ? ' primary' : ''}`,
        type: 'button',
        text: tp('repos.tab_keys'),
        onclick: () => { mode = 'keys'; render(); },
      }),
      h('button', {
        class: 'btn',
        type: 'button',
        text: tp(repo.status === 'archived' ? 'repos.btn_unarchive' : 'repos.btn_archive'),
        onclick: async () => {
          const nextStatus = repo.status === 'archived' ? 'active' : 'archived';
          try {
            detail = await /** @type {Promise<Reply<'PUT /api/v3/ui/projects/{repo_id}/status'>>} */ (
              api('PUT', `/api/v3/ui/projects/${repo.id}/status`, { status: nextStatus }));
            setFeedback(tp(nextStatus === 'archived' ? 'repos.archived_ok' : 'repos.unarchived_ok'), 'ok');
            await loadRepositories();
          } catch (e) {
            setFeedback((e.body && e.body.why) || e.message, 'bad');
            render();
          }
        },
      }),
    ),
  );
}

/** @param {ProjectView} repo */
function renderDetailView(repo) {
  return h('div', { class: 'rp-sections' },
    cards.renderDriftsCard(repo),
    cards.renderActiveAgentsCard(repo),
    cards.renderShowableCard(repo),
    cards.renderInternalCard(repo),
    governance.renderMandateCard(repo),
    autoAnswers.renderAutoAnswerCard(repo),
    cards.renderMachinesCard(repo),
    governance.renderServicesCard(repo),
  );
}

// Re-fetch on context change because Work/Personal filtering is server-side.
addEventListener('odea:context-filter', () => { if ($('#view-depots') && overview) loadRepositories(); });
