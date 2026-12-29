
import { $, api, clear, errorBox, h } from '../core/core.ts';
import { errorWhy } from '../core/core-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { unfilteredPath } from '../core/context-filter-pure.ts';
import { refreshSpaces } from '../core/context-filter.ts';
import {
  cardHeading,
  cardMachines,
  filterCounts,
  formatActivitySummary,
  mergeWhoHandlesResults,
  projectLaunchPrefill,
  repoBadges,
} from './repositories-pure.ts';
import { placeRepositories, sheetlessId } from './repositories-machines-pure.ts';
import { readServices } from './repositories-services-pure.ts';
import { openNewThread } from '../participants/participants.ts';
import { badgeLabel, pill, renderHostChip, renderMandatePill } from './repositories-shared.ts';
import { createRepositoriesCatalog } from './repositories-catalog.ts';
import { createRepositoriesCards } from './repositories-cards.ts';
import { createRepositoriesGovernance } from './repositories-governance.ts';
import { createRepositoriesAutoAnswers } from './repositories-auto-answers.ts';
import { createRepositoriesForms } from './repositories-forms.ts';
import { createRepositoriesTags } from './repositories-tags.ts';
import { projectColorDot, projectColorPalette } from './repositories-color.ts';
import { COLOR_EVENT } from './project-catalog.ts';

import type { Reply } from '../../../tests/front/types/api.generated.js';
export type ProjectView = import('./repositories-pure.ts').ProjectView;
export type SheetlessRepository = import('./repositories-pure.ts').SheetlessRepository;
export type ProjectRow = ProjectView & {_match?: import('./repositories-pure.ts').WhoHandlesMatch};
export type Target = ReturnType<typeof import('./repositories-pure.ts').projectsTarget>;
export type RepositoriesCtx = typeof viewCtx;

let colorOpenFor: number | null = null;

window.addEventListener(COLOR_EVENT, (ev) => {
  const d = (ev as CustomEvent<{repo: string, slot: number | null, color: string | null}>).detail;
  if (!d) return;
  const repaint = (p: ProjectRow) => {
    if (p.color_key !== d.repo) return;
    p.color_slot = d.slot ?? p.color_slot;
    p.color_hex = d.color;
  };
  ((overview && overview.items) || []).forEach(repaint);
  if (detail) repaint(detail);
});

let overview: Reply<'GET /api/v3/ui/projects'> | null = null;
let selectedId: number | null = null;
let detail: ProjectView | null = null;
let activeFilter = 'all';
let searchQuery = '';
let mode = 'view';
let previewVersion: number | null = null;
let showAliases = false;
let showSpaces = false;
let spacesList: import('../core/context-filter-pure.ts').ContextSpace[] = [];
let renamingSpaceKey: string | null = null;
let pendingDeleteSpace: {key: string, label?: string, why: string} | null = null;
let preflightResult: {ok: boolean, issues?: import('../../../tests/front/types/api.generated.js').Apiv3PreflightIssue[] | null} | null = null;
let feedbackMsg: {text: string, tone: string} | null = null;
let machinesOverview: Reply<'GET /api/v3/machines'> | null = null;
let sheetless: SheetlessRepository[] = [];
let selectedKey: string | null = null;
let target: Target = null;
let targetPending = false;
let createDraft: SheetlessRepository | null = null;
let whoHandlesQuery = '';
let whoHandlesData: Reply<'GET /api/v3/projects/who-handles'> | null = null;
let whoHandlesTimer: ReturnType<typeof setTimeout> | null = null;
let whoHandlesSeq = 0;
let repoServices: import('../../../tests/front/types/api.generated.js').ServiceItemJSON[]|null = [];
let showMandateForm = false;

export function askProject(wanted: Target) {
  target = wanted;
  targetPending = true;
}

function setFeedback(text: string, tone: string = 'ok') {
  feedbackMsg = text ? { text, tone } : null;
}

export async function loadRepositories(opts?: import('../core/core-pure.ts').ReadOptions) {
  const root = $('#view-depots');
  if (!root) return;
  let directory;
  let machines;
  let spacesRes;
  try {
    // Show presences without approval checkboxes if machines fail to load.
    [directory, machines, spacesRes] = await Promise.all([
      ((api('GET', '/api/v3/ui/projects', undefined, opts)) as Promise<Reply<'GET /api/v3/ui/projects'>>),
      api('GET', '/api/v3/machines', undefined, opts).catch(() => null),
      ((api('GET', unfilteredPath('/api/v3/ui/spaces'), undefined, opts)) as Promise<Reply<'GET /api/v3/ui/spaces'>>)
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

async function refreshDetail(repoId: number, opts?: import('../core/core-pure.ts').ReadOptions) {
  try {
    const [repoData, services] = await Promise.all([
      ((
        api('GET', unfilteredPath(`/api/v3/ui/projects/${repoId}`), undefined, opts)) as Promise<Reply<'GET /api/v3/ui/projects/{repo_id}'>>),
      readServices(((
        api('GET', unfilteredPath(`/api/v3/ui/services?repository_id=${repoId}`), undefined, opts)) as Promise<import('../../../tests/front/types/api.generated.js').ServicesPayload>)),
    ]);
    detail = repoData;
    repoServices = services;
  } catch (e) {
    detail = null;
    repoServices = [];
  }
}

async function selectRepo(repoId: number) {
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

function selectSheetless(id: string) {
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

function activeWhoHandlesFor(query: string) {
  const q = String(query || '').trim();
  if (!q || !whoHandlesData || whoHandlesQuery !== q) return null;
  return whoHandlesData;
}

function visibleRepositories(items: ProjectView[], filter: string, query: string): ProjectRow[] {
  return mergeWhoHandlesResults(items, activeWhoHandlesFor(query), filter, query);
}

function scheduleWhoHandlesSearch(query: string): void {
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
      const res = await ((
        api('GET', `/api/v3/projects/who-handles?topic=${encodeURIComponent(q)}`)) as Promise<Reply<'GET /api/v3/projects/who-handles'>>);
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

function openThreadForProject(repo: ProjectView) {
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
  setSelectedId: (id: number) => { selectedId = id; },
  getSelectedKey: () => selectedKey,
  setSelectedKey: (k: string | null) => { selectedKey = k; },
  getActiveFilter: () => activeFilter,
  setActiveFilter: (f: string) => { activeFilter = f; },
  getSearchQuery: () => searchQuery,
  setSearchQuery: (q: string) => { searchQuery = q; },
  getRenamingSpaceKey: () => renamingSpaceKey,
  setRenamingSpaceKey: (k: string | null) => { renamingSpaceKey = k; },
  getPendingDeleteSpace: () => pendingDeleteSpace,
  setPendingDeleteSpace: (v: typeof pendingDeleteSpace) => { pendingDeleteSpace = v; },
  getCreateDraft: () => createDraft,
  getPreviewVersion: () => previewVersion,
  setPreviewVersion: (v: number | null) => { previewVersion = v; },
  getPreflightResult: () => preflightResult,
  setPreflightResult: (v: typeof preflightResult) => { preflightResult = v; },
  getFeedbackMsg: () => feedbackMsg,
  getRepoServices: () => repoServices,
  getShowMandateForm: () => showMandateForm,
  setShowMandateForm: (v: boolean) => { showMandateForm = v; },
  setDetail: (d: ProjectView) => { detail = d; },
  setMode: (m: string) => { mode = m; },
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
  const summary: Partial<import('../../../tests/front/types/api.generated.js').Apiv3ProjectListSummary> = (overview && overview.summary) || {};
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
  ((document.querySelector('.rp-color-btn')) as HTMLElement | null)?.focus();
}

function renderColorControl(repo: ProjectView) {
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
          ((document.querySelector('.proj-color-palette .repo-color[aria-pressed="true"]')
            || document.querySelector('.proj-color-palette .repo-color')) as HTMLElement | null)?.focus();
        }
      },
    }),
  );
}

function renderDetailHeader(repo: ProjectView) {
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
            detail = await ((
              api('POST', `/api/v3/ui/projects/${repo.id}/verify`, {})) as Promise<Reply<'POST /api/v3/ui/projects/{repo_id}/verify'>>);
            setFeedback(tp('repos.verified_ok'), 'ok');
            await loadRepositories();
          } catch (e) {
            setFeedback(errorWhy(e), 'bad');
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
            detail = await ((
              api('PUT', `/api/v3/ui/projects/${repo.id}/status`, { status: nextStatus })) as Promise<Reply<'PUT /api/v3/ui/projects/{repo_id}/status'>>);
            setFeedback(tp(nextStatus === 'archived' ? 'repos.archived_ok' : 'repos.unarchived_ok'), 'ok');
            await loadRepositories();
          } catch (e) {
            setFeedback(errorWhy(e), 'bad');
            render();
          }
        },
      }),
    ),
  );
}

function renderDetailView(repo: ProjectView) {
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
