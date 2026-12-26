// @ts-check

import { currentAppLanguage, translate } from '../i18n/i18n-pure.js';
import { filteredViewIds } from '../shell/screens-pure.js';

export const STORAGE_KEY = 'odea.context_filter';
export const SPACE_ALL = 'all';

/**
 * @typedef {object} ContextSpace
 * @property {string} key
 * @property {string} [label]
 * @property {boolean} [is_default]
 * @property {number} [project_count]
 */

/**
 * @typedef {object} ContextFilterInput
 * @property {unknown} [mode]
 * @property {unknown} [work]
 * @property {unknown} [personal]
 */

/**
 * @typedef {object} ContextStorage
 * @property {(key: string) => string | null} getItem
 * @property {(key: string, value: string) => void} setItem
 */

const FILTERED_VIEWS = filteredViewIds();

/** @param {string|null|undefined} view @returns {boolean} */
export function filterAppliesTo(view) {
  return view != null && FILTERED_VIEWS.includes(view);
}

/** @param {string} path @param {ContextFilterInput|null|undefined} filter @returns {string} */
export function withContextParam(path, filter) {
  if (typeof path !== 'string' || !path.startsWith('/api/v3/')) return path;
  const mode = contextMode(filter);
  if (mode === SPACE_ALL) return path;
  if (/[?&]context=/.test(path)) return path;
  return path + (path.includes('?') ? '&' : '?') + 'context=' + encodeURIComponent(mode);
}

// Read with context=all for anything giving an item's state or deciding an action: the filter only hides list items.
/** @param {string} path @returns {string} */
export function unfilteredPath(path) {
  if (typeof path !== 'string' || /[?&]context=/.test(path)) return path;
  return path + (path.includes('?') ? '&' : '?') + 'context=all';
}

const LABELS = {
  en: { all: 'All', group: 'Space filter', tag_group: 'Project spaces', spaces_tag: 'Spaces' },
  fr: { all: 'Tous', group: 'Filtre d’espace', tag_group: 'Espaces du projet', spaces_tag: 'Espaces' },
};

/** @param {string|null} [lang] */
export function contextLabels(lang) {
  const l = lang || currentAppLanguage();
  return LABELS[l === 'en' ? 'en' : 'fr'];
}

/** @returns {{mode: string}} */
export function defaultFilter() {
  return { mode: SPACE_ALL };
}

/** @param {unknown} raw @returns {string} */
function cleanModeKey(raw) {
  if (typeof raw !== 'string') return SPACE_ALL;
  const k = raw.trim().toLowerCase();
  if (!k || k === SPACE_ALL || k === 'both') return SPACE_ALL;
  if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(k) || /^[0-9]+$/.test(k) || k.length > 40) return SPACE_ALL;
  return k;
}

/** @param {ContextFilterInput|null|undefined} raw @returns {{mode: string}} */
export function normalizeFilter(raw) {
  if (!raw || typeof raw !== 'object') return defaultFilter();
  if (typeof raw.mode === 'string') {
    return { mode: cleanModeKey(raw.mode) };
  }
  if ('work' in raw || 'personal' in raw) {
    const work = raw.work !== false;
    const personal = raw.personal !== false;
    if (work && !personal) return { mode: 'work' };
    if (!work && personal) return { mode: 'personal' };
    return defaultFilter();
  }
  return defaultFilter();
}

/** @param {ContextFilterInput|null|undefined} filter @param {ContextSpace[]|null|undefined} spaces @returns {{changed: boolean, filter: {mode: string}}} */
export function reconcileFilter(filter, spaces) {
  const cur = normalizeFilter(filter);
  if (cur.mode === SPACE_ALL) return { changed: false, filter: cur };
  if (!Array.isArray(spaces) || spaces.length === 0) return { changed: false, filter: cur };
  const exists = spaces.some((s) => s && s.key === cur.mode);
  if (!exists) return { changed: true, filter: defaultFilter() };
  return { changed: false, filter: cur };
}

/** @param {ContextStorage|null|undefined} storage @returns {{mode: string}} */
export function loadFilter(storage) {
  try {
    const text = storage && storage.getItem(STORAGE_KEY);
    return normalizeFilter(text ? JSON.parse(text) : null);
  } catch {
    return defaultFilter();
  }
}

/** @param {ContextStorage} storage @param {ContextFilterInput|null|undefined} filter @returns {boolean} */
export function saveFilter(storage, filter) {
  try {
    storage.setItem(STORAGE_KEY, JSON.stringify(normalizeFilter(filter)));
    return true;
  } catch {
    return false;
  }
}

/** @param {ContextFilterInput|null|undefined} prevFilter @param {ContextStorage|null|undefined} storage @param {string|null|undefined} key @param {ContextSpace[]|null|undefined} spaces @returns {{changed: boolean, filter: {mode: string}}} */
export function nextFilterFromStorage(prevFilter, storage, key, spaces) {
  const prev = normalizeFilter(prevFilter);
  if (key != null && key !== STORAGE_KEY) {
    return { changed: false, filter: prev };
  }
  let next = loadFilter(storage);
  if (Array.isArray(spaces) && spaces.length > 0) {
    next = reconcileFilter(next, spaces).filter;
  }
  return { changed: contextMode(next) !== contextMode(prev), filter: next };
}

/** @param {ContextFilterInput|null|undefined} filter @returns {string} */
export function contextMode(filter) {
  return normalizeFilter(filter).mode;
}

/** @param {unknown} mode @returns {{mode: string}} */
export function filterForMode(mode) {
  return { mode: cleanModeKey(mode) };
}

/** @param {ContextFilterInput|null|undefined} filter @returns {boolean} */
export function isFiltering(filter) {
  return contextMode(filter) !== SPACE_ALL;
}

// Keep default space when project_count is omitted (fixtures) or when no other space exists.
/** @param {ContextSpace[]|null|undefined} spaces @param {string[]|null|undefined} [keepKeys] @returns {ContextSpace[]} */
export function visibleSpaces(spaces, keepKeys = []) {
  const list = Array.isArray(spaces) ? spaces : [];
  const keep = new Set(Array.isArray(keepKeys) ? keepKeys : []);
  const hasOtherSpace = list.some((s) => s && typeof s.key === 'string' && s.is_default !== true);
  if (!hasOtherSpace) return [...list];
  return list.filter((s) => !(s && s.is_default === true && s.project_count === 0 && !keep.has(s.key)));
}

/** @param {ContextSpace | null | undefined} space @param {string | null} [lang] @returns {string} */
export function spaceDisplayLabel(space, lang) {
  if (!space || typeof space.key !== 'string') return '';
  const raw = typeof space.label === 'string' ? space.label.trim() : '';
  if (space.is_default && (!raw || raw === 'Défaut' || raw === 'Default')) {
    return translate(lang || currentAppLanguage(), 'repos.space_default');
  }
  return raw || space.key;
}

/** @param {ContextFilterInput|null|undefined} filter @param {ContextSpace[]|null|undefined} spaces @param {string|null} [lang] @returns {{mode: string, label: string, on: boolean}[]} */
export function spaceChoices(filter, spaces, lang) {
  const cur = contextMode(filter);
  const labels = contextLabels(lang);
  const list = visibleSpaces(spaces, cur !== SPACE_ALL ? [cur] : []);
  return [
    { mode: SPACE_ALL, label: labels.all, on: cur === SPACE_ALL },
    ...list.filter((s) => s && typeof s.key === 'string' && s.key !== SPACE_ALL).map((s) => ({
      mode: s.key,
      label: spaceDisplayLabel(s, lang),
      on: cur === s.key,
    })),
  ];
}

/** @param {ContextFilterInput|null|undefined} filter @param {ContextSpace[]|null|undefined} spaces @param {string|null} [lang] @returns {string} */
export function activeSpaceLabel(filter, spaces, lang) {
  const mode = contextMode(filter);
  const labels = contextLabels(lang);
  if (mode === SPACE_ALL) return labels.all;
  const list = Array.isArray(spaces) ? spaces : [];
  const found = list.find((s) => s && s.key === mode);
  return found ? spaceDisplayLabel(found, lang) : mode;
}

/** @param {string[]|null|undefined} projectSpaces @param {boolean|null|undefined} allSpaces @param {ContextSpace[]|null|undefined} spaces @param {string|null} [lang] */
export function spacePills(projectSpaces, allSpaces, spaces, lang) {
  const labels = contextLabels(lang);
  const list = visibleSpaces(spaces, Array.isArray(projectSpaces) ? projectSpaces : []);
  const selected = new Set(Array.isArray(projectSpaces) ? projectSpaces : []);
  const isAll = allSpaces === true;
  return [
    ...list.filter((s) => s && typeof s.key === 'string' && s.key !== SPACE_ALL).map((s) => ({
      key: s.key,
      label: spaceDisplayLabel(s, lang),
      on: !isAll && selected.has(s.key),
      isAll: false,
    })),
    { key: SPACE_ALL, label: labels.all, on: isAll, isAll: true },
  ];
}

/** @param {string[]|null|undefined} projectSpaces @param {boolean|null|undefined} allSpaces @param {string} clickedKey @param {ContextSpace[]|null|undefined} spaces @returns {{spaces: string[], all_spaces: boolean}} */
export function nextProjectSpaces(projectSpaces, allSpaces, clickedKey, spaces) {
  const list = Array.isArray(spaces) ? spaces : [];
  const validKeys = new Set(list.filter((s) => s && typeof s.key === 'string' && s.key !== SPACE_ALL).map((s) => s.key));
  const defaultSpace = list.find((s) => s && s.is_default);
  const cur = Array.isArray(projectSpaces) ? projectSpaces.filter((k) => validKeys.has(k)) : [];

  if (clickedKey === SPACE_ALL) {
    if (allSpaces === true) {
      // Leaving "All" lands on default space, or first non-default if default is unused.
      if (defaultSpace && defaultSpace.project_count === 0) {
        const fallback = visibleSpaces(list, cur).find((s) => s && typeof s.key === 'string' && s.key !== SPACE_ALL && s.is_default !== true);
        if (fallback) return { spaces: [fallback.key], all_spaces: false };
      }
      return { spaces: defaultSpace ? [defaultSpace.key] : [], all_spaces: false };
    }
    return { spaces: [], all_spaces: true };
  }
  if (!validKeys.has(clickedKey)) {
    return { spaces: [...new Set(cur)].sort(), all_spaces: allSpaces === true };
  }
  const base = allSpaces === true ? [] : cur;
  const next = base.includes(clickedKey)
    ? base.filter((k) => k !== clickedKey)
    : [...base, clickedKey];
  return { spaces: [...new Set(next)].sort(), all_spaces: false };
}

/** @param {string[]|null|undefined} projectSpaces @param {boolean|null|undefined} allSpaces @param {ContextSpace[]|null|undefined} spaces @param {string|null} [lang] @returns {string|null} */
export function projectSpaceLabel(projectSpaces, allSpaces, spaces, lang) {
  const labels = contextLabels(lang);
  if (allSpaces === true) return labels.all;
  const keys = Array.isArray(projectSpaces) ? projectSpaces.filter((k) => typeof k === 'string' && k.trim() !== '') : [];
  if (!keys.length) return null;
  const byKey = new Map((Array.isArray(spaces) ? spaces : []).filter((s) => s && s.key).map((s) => [s.key, spaceDisplayLabel(s, lang)]));
  return keys.map((k) => byKey.get(k) || k).join(' · ');
}

/** @param {ContextSpace[]|null|undefined} spaces @returns {string} */
export function spacesCatalogSig(spaces) {
  if (!Array.isArray(spaces) || !spaces.length) return '';
  return spaces
    .filter((s) => s && typeof s.key === 'string' && s.key !== '')
    .map((s) => `${s.key}:${spaceDisplayLabel(s)}`)
    .join('|');
}

/** @param {{all_spaces?: boolean|null, spaces?: string[]|null}|null|undefined} item @param {string} surface @param {ContextSpace[]|null|undefined} spaces @param {string|null} [lang] @returns {{label: string, isAll: boolean, tooltip: string}|null} */
export function spaceBadgeView(item, surface, spaces, lang) {
  if (!item || typeof item !== 'object') return null;
  const allSpaces = item.all_spaces === true;
  if (allSpaces && surface === 'thread-list') return null;
  const label = projectSpaceLabel(item.spaces, allSpaces, spaces, lang);
  if (!label) return null;
  const labels = contextLabels(lang);
  return {
    label,
    isAll: allSpaces,
    tooltip: `${labels.spaces_tag} · ${label}`,
  };
}
