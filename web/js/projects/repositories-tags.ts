
import { api, h } from '../core/core.ts';
import { errorWhy } from '../core/core-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { spacePills, nextProjectSpaces, contextLabels, projectSpaceLabel } from '../core/context-filter-pure.ts';
import { currentSpaces, refreshSpaces } from '../core/context-filter.ts';

export type ProjectView = import('./repositories-pure.ts').ProjectView;
export type ContextSpace = import('../core/context-filter-pure.ts').ContextSpace;
export type Mark = 'client_zdr' | 'no_supervised';
export type TagsState = {
  overview: () => import('../../../tests/front/types/api.generated.js').Apiv3ProjectListResponse | null;
  detail: () => ProjectView | null;
  spacesList: () => ContextSpace[];
  setSpacesList: (spaces: ContextSpace[]) => void;
  setFeedback: (text: string, tone?: string) => void;
  render: () => void;
};

function renderZdrPill(repo: Partial<ProjectView> | null | undefined) {
  if (!repo || repo.client_zdr !== true) return null;
  return h('span', { class: 'rp-pill rp-zdr-pill', title: tp('repos.client_zdr_tip'), text: tp('repos.client_zdr') });
}

function projectInList(state: TagsState, id: number) {
  const overview = state.overview();
  return overview && Array.isArray(overview.items) ? overview.items.find((x) => x.id === id) : undefined;
}

async function setContextTags(state: TagsState, repo: ProjectView, clickedKey: string) {
  const payload = nextProjectSpaces(repo.spaces, repo.all_spaces, clickedKey, state.spacesList());
  try {
    const updated = await ((
      api('PUT', `/api/v3/ui/projects/${repo.id}/spaces`, payload)) as Promise<import('../../../tests/front/types/api.generated.js').Reply<'PUT /api/v3/ui/projects/{repo_id}/spaces'>>);
    const next = Array.isArray(updated && updated.spaces) ? updated.spaces : [];
    const nextAll = !!(updated && updated.all_spaces);
    repo.spaces = next;
    repo.all_spaces = nextAll;
    const detail = state.detail();
    if (detail && detail.id === repo.id) {
      detail.spaces = next;
      detail.all_spaces = nextAll;
    }
    const inList = projectInList(state, repo.id);
    if (inList) {
      inList.spaces = next;
      inList.all_spaces = nextAll;
    }
    state.setFeedback('');
    state.render();
    // Refresh header spaces and local counts from the server without optimistic state.
    await refreshSpaces();
    const refreshed = currentSpaces();
    if (Array.isArray(refreshed) && refreshed.length) {
      state.setSpacesList(refreshed);
    }
  } catch (e) {
    state.setFeedback(errorWhy(e), 'bad');
  }
  state.render();
}

/** Separate aria groups so screen readers distinguish spaces from compliance marks. */
function renderContextTags(state: TagsState, repo: ProjectView, onSheet: boolean = false) {
  const spaceGroup = h('span', { class: 'rp-ctx-tags', role: 'group', 'aria-label': contextLabels().tag_group },
    ...spacePills(repo.spaces, repo.all_spaces, state.spacesList()).map((p) => h('button', {
      class: 'rp-ctx-pill' + (p.on ? ' on' : ''), type: 'button', 'aria-pressed': p.on ? 'true' : 'false',
      'data-space-key': p.key,
      onclick: (ev: Event) => { ev.stopPropagation(); setContextTags(state, repo, p.key); },
      onkeydown: (ev: Event) => ev.stopPropagation(),
    }, h('span', { class: 'rp-ctx-check', 'aria-hidden': 'true', text: p.on ? '✓' : '+' }), p.label)));
  const policy = [renderClientZdrSwitch(state, repo), onSheet ? renderMarkSwitch(state, repo, 'no_supervised') : null].filter(Boolean);
  const policyGroup = policy.length ? h('span', { class: 'rp-policy-tags', role: 'group', 'aria-label': tp('repos.zdr_badge') }, ...policy) : null;
  return h('span', { class: 'rp-card-controls' }, spaceGroup, policyGroup);
}

async function setProjectMark(state: TagsState, repo: ProjectView, field: Mark) {
  const path = field.replace('_', '-');
  try {
    // The path names one of the two mark routes, so `Reply<route>` cannot: both answer the project view.
    const updated = await ((
      api('PUT', `/api/v3/ui/projects/${repo.id}/${path}`, { [field]: repo[field] !== true })) as Promise<ProjectView>);
    const next = updated && updated[field] === true;
    repo[field] = next;
    const detail = state.detail();
    if (detail && detail.id === repo.id) detail[field] = next;
    const inList = projectInList(state, repo.id);
    if (inList) inList[field] = next;
    state.setFeedback('');
  } catch (e) {
    state.setFeedback(errorWhy(e), 'bad');
  }
  state.render();
}

function renderMarkSwitch(state: TagsState, repo: ProjectView, field: Mark) {
  const on = repo[field] === true;
  return h('button', {
    class: 'rp-policy-pill' + (on ? ' on' : ''), type: 'button', 'aria-pressed': on ? 'true' : 'false',
    title: tp(`repos.${field}_tip`),
    onclick: (ev: Event) => { ev.stopPropagation(); setProjectMark(state, repo, field); },
    onkeydown: (ev: Event) => ev.stopPropagation(),
  }, h('span', { class: 'rp-policy-check', 'aria-hidden': 'true', text: on ? '✓' : '+' }), tp(`repos.${field}`));
}

/** Hidden on personal-only projects (no client). */
function renderClientZdrSwitch(state: TagsState, repo: ProjectView) {
  const sp = Array.isArray(repo.spaces) ? repo.spaces : [];
  if (repo.client_zdr !== true && repo.all_spaces !== true && sp.length === 1 && sp[0] === 'personal') return null;
  return renderMarkSwitch(state, repo, 'client_zdr');
}

function renderContextLabel(state: TagsState, repo: Partial<ProjectView> | null | undefined) {
  const text = projectSpaceLabel(repo && repo.spaces, repo && repo.all_spaces, state.spacesList());
  return text ? h('span', { class: 'rp-pill rp-ctx-label', title: contextLabels().tag_group, text }) : null;
}

export function createRepositoriesTags(state: TagsState) {
  return {
    renderZdrPill,
    renderContextLabel: (repo: Partial<ProjectView> | null | undefined) => renderContextLabel(state, repo),
    renderContextTags: (repo: ProjectView, onSheet: boolean | undefined = false) => renderContextTags(state, repo, onSheet),
  };
}
