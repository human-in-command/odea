/*
 * Odea v2 — repositories-tags.js:
 * the spaces and compliance marks of a project: the pills of its card and sheet header, and the
 * clicks that save them.
 *
 * Native ES module, no build tool; imported by repositories.js.
 */

import { api, h } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { spacePills, nextProjectSpaces, contextLabels, projectSpaceLabel } from '../core/context-filter-pure.js';
import { currentSpaces, refreshSpaces } from '../core/context-filter.js';

/** @typedef {import('./repositories-pure.js').ProjectView} ProjectView */
/** @typedef {import('../core/context-filter-pure.js').ContextSpace} ContextSpace */
/** @typedef {'client_zdr' | 'no_supervised'} Mark */
/**
 * @typedef {object} TagsState what the pills read and change in the Projects controller
 * @property {() => import('../../../tests/front/types/api.generated.js').Apiv3ProjectListResponse | null} overview
 * @property {() => ProjectView | null} detail
 * @property {() => ContextSpace[]} spacesList
 * @property {(spaces: ContextSpace[]) => void} setSpacesList
 * @property {(text: string, tone?: string) => void} setFeedback
 * @property {() => void} render
 */

/** @param {Partial<ProjectView> | null | undefined} repo */
function renderZdrPill(repo) {
  if (!repo || repo.client_zdr !== true) return null;
  return h('span', { class: 'rp-pill rp-zdr-pill', title: tp('repos.client_zdr_tip'), text: tp('repos.client_zdr') });
}

/**
 * The project of the list with this id, if the list was read.
 * @param {TagsState} state
 * @param {number} id
 */
function projectInList(state, id) {
  const overview = state.overview();
  return overview && Array.isArray(overview.items) ? overview.items.find((x) => x.id === id) : undefined;
}

/**
 * One click on a space pill (or "All") saves the project's spaces on the server.
 * @param {TagsState} state
 * @param {ProjectView} repo
 * @param {string} clickedKey
 */
async function setContextTags(state, repo, clickedKey) {
  const payload = nextProjectSpaces(repo.spaces, repo.all_spaces, clickedKey, state.spacesList());
  try {
    const updated = await /** @type {Promise<import('../../../tests/front/types/api.generated.js').Reply<'PUT /api/v3/ui/projects/{repo_id}/spaces'>>} */ (
      api('PUT', `/api/v3/ui/projects/${repo.id}/spaces`, payload));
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
    state.setFeedback((e.body && e.body.why) || e.message, 'bad');
  }
  state.render();
}

/**
 * The controls of a project card or its sheet, in one row: the space pills (+ "All"),
 * then its compliance marks ("Client ZDR", plus "No supervised subscription" on the sheet).
 * Two aria groups on purpose: spaces read as spaces, compliance as compliance.
 * @param {TagsState} state
 * @param {ProjectView} repo
 * @param {boolean} [onSheet]
 */
function renderContextTags(state, repo, onSheet = false) {
  const spaceGroup = h('span', { class: 'rp-ctx-tags', role: 'group', 'aria-label': contextLabels().tag_group },
    ...spacePills(repo.spaces, repo.all_spaces, state.spacesList()).map((p) => h('button', {
      class: 'rp-ctx-pill' + (p.on ? ' on' : ''), type: 'button', 'aria-pressed': p.on ? 'true' : 'false',
      'data-space-key': p.key,
      onclick: (/** @type {Event} */ ev) => { ev.stopPropagation(); setContextTags(state, repo, p.key); },
      onkeydown: (/** @type {Event} */ ev) => ev.stopPropagation(),
    }, h('span', { class: 'rp-ctx-check', 'aria-hidden': 'true', text: p.on ? '✓' : '+' }), p.label)));
  const policy = [renderClientZdrSwitch(state, repo), onSheet ? renderMarkSwitch(state, repo, 'no_supervised') : null].filter(Boolean);
  const policyGroup = policy.length ? h('span', { class: 'rp-policy-tags', role: 'group', 'aria-label': tp('repos.zdr_badge') }, ...policy) : null;
  return h('span', { class: 'rp-card-controls' }, spaceGroup, policyGroup);
}

/**
 * One click on "Client ZDR" or "No supervised subscription" turns that mark of the project
 * on or off.
 * @param {TagsState} state
 * @param {ProjectView} repo
 * @param {Mark} field
 */
async function setProjectMark(state, repo, field) {
  const path = field.replace('_', '-');
  try {
    // The path names one of the two mark routes, so `Reply<route>` cannot: both answer the project view.
    const updated = await /** @type {Promise<ProjectView>} */ (
      api('PUT', `/api/v3/ui/projects/${repo.id}/${path}`, { [field]: repo[field] !== true }));
    const next = updated && updated[field] === true;
    repo[field] = next;
    const detail = state.detail();
    if (detail && detail.id === repo.id) detail[field] = next;
    const inList = projectInList(state, repo.id);
    if (inList) inList[field] = next;
    state.setFeedback('');
  } catch (e) {
    state.setFeedback((e.body && e.body.why) || e.message, 'bad');
  }
  state.render();
}

/**
 * @param {TagsState} state
 * @param {ProjectView} repo
 * @param {Mark} field
 */
function renderMarkSwitch(state, repo, field) {
  const on = repo[field] === true;
  return h('button', {
    class: 'rp-policy-pill' + (on ? ' on' : ''), type: 'button', 'aria-pressed': on ? 'true' : 'false',
    title: tp(`repos.${field}_tip`),
    onclick: (/** @type {Event} */ ev) => { ev.stopPropagation(); setProjectMark(state, repo, field); },
    onkeydown: (/** @type {Event} */ ev) => ev.stopPropagation(),
  }, h('span', { class: 'rp-policy-check', 'aria-hidden': 'true', text: on ? '✓' : '+' }), tp(`repos.${field}`));
}

/**
 * Not offered on a project that is only personal: it has no client.
 * @param {TagsState} state
 * @param {ProjectView} repo
 */
function renderClientZdrSwitch(state, repo) {
  const sp = Array.isArray(repo.spaces) ? repo.spaces : [];
  if (repo.client_zdr !== true && repo.all_spaces !== true && sp.length === 1 && sp[0] === 'personal') return null;
  return renderMarkSwitch(state, repo, 'client_zdr');
}

/**
 * The read-only space label of a card header (All, or resolved space labels), in the
 * accent tint (ZDR marks carry the warn tint); nothing when the project carries no space.
 * @param {TagsState} state
 * @param {Partial<ProjectView> | null | undefined} repo
 */
function renderContextLabel(state, repo) {
  const text = projectSpaceLabel(repo && repo.spaces, repo && repo.all_spaces, state.spacesList());
  return text ? h('span', { class: 'rp-pill rp-ctx-label', title: contextLabels().tag_group, text }) : null;
}

/**
 * The pill renderers of the Projects screen.
 * @param {TagsState} state
 */
export function createRepositoriesTags(state) {
  return {
    renderZdrPill,
    renderContextLabel: (/** @type {Partial<ProjectView> | null | undefined} */ repo) => renderContextLabel(state, repo),
    renderContextTags: (/** @type {ProjectView} */ repo, /** @type {boolean | undefined} */ onSheet = false) => renderContextTags(state, repo, onSheet),
  };
}
