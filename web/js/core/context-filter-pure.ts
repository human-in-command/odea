import { currentAppLanguage, translate } from '../i18n/i18n-pure.ts';
import { filteredViewIds } from '../shell/screens-pure.ts';

export const STORAGE_KEY = 'odea.context_filter';
export const SPACE_ALL = 'all';

export interface ContextSpace {
  key: string;
  label?: string;
  is_default?: boolean;
  project_count?: number;
}

export interface ContextFilterInput {
  mode?: unknown;
  work?: unknown;
  personal?: unknown;
}

export interface ContextStorage {
  getItem: (key: string) => string | null;
  setItem: (key: string, value: string) => void;
}

const FILTERED_VIEWS = filteredViewIds();

export function filterAppliesTo(view: string | null | undefined): boolean {
  return view != null && FILTERED_VIEWS.includes(view);
}

export function withContextParam(path: string, filter: ContextFilterInput | null | undefined): string {
  if (typeof path !== 'string' || !path.startsWith('/api/v3/')) return path;
  const mode = contextMode(filter);
  if (mode === SPACE_ALL) return path;
  if (/[?&]context=/.test(path)) return path;
  return path + (path.includes('?') ? '&' : '?') + 'context=' + encodeURIComponent(mode);
}

// Read with context=all for anything giving an item's state or deciding an action: the filter only hides list items.
export function unfilteredPath(path: string): string {
  if (typeof path !== 'string' || /[?&]context=/.test(path)) return path;
  return path + (path.includes('?') ? '&' : '?') + 'context=all';
}

const LABELS = {
  en: { all: 'All', group: 'Space filter', tag_group: 'Project spaces', spaces_tag: 'Spaces' },
  fr: { all: 'Tous', group: 'Filtre d’espace', tag_group: 'Espaces du projet', spaces_tag: 'Espaces' },
};

export function contextLabels(lang?: string | null) {
  const l = lang || currentAppLanguage();
  return LABELS[l === 'en' ? 'en' : 'fr'];
}

export function defaultFilter(): { mode: string } {
  return { mode: SPACE_ALL };
}

function cleanModeKey(raw: unknown): string {
  if (typeof raw !== 'string') return SPACE_ALL;
  const k = raw.trim().toLowerCase();
  if (!k || k === SPACE_ALL || k === 'both') return SPACE_ALL;
  if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(k) || /^[0-9]+$/.test(k) || k.length > 40) return SPACE_ALL;
  return k;
}

export function normalizeFilter(raw: ContextFilterInput | null | undefined): { mode: string } {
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

export function reconcileFilter(filter: ContextFilterInput | null | undefined, spaces: ContextSpace[] | null | undefined): { changed: boolean; filter: { mode: string } } {
  const cur = normalizeFilter(filter);
  if (cur.mode === SPACE_ALL) return { changed: false, filter: cur };
  if (!Array.isArray(spaces) || spaces.length === 0) return { changed: false, filter: cur };
  const exists = spaces.some((s) => s && s.key === cur.mode);
  if (!exists) return { changed: true, filter: defaultFilter() };
  return { changed: false, filter: cur };
}

export function loadFilter(storage: ContextStorage | null | undefined): { mode: string } {
  try {
    const text = storage && storage.getItem(STORAGE_KEY);
    return normalizeFilter(text ? JSON.parse(text) : null);
  } catch {
    return defaultFilter();
  }
}

export function saveFilter(storage: ContextStorage, filter: ContextFilterInput | null | undefined): boolean {
  try {
    storage.setItem(STORAGE_KEY, JSON.stringify(normalizeFilter(filter)));
    return true;
  } catch {
    return false;
  }
}

export function nextFilterFromStorage(prevFilter: ContextFilterInput | null | undefined, storage: ContextStorage | null | undefined, key: string | null | undefined, spaces: ContextSpace[] | null | undefined): { changed: boolean; filter: { mode: string } } {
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

export function contextMode(filter: ContextFilterInput | null | undefined): string {
  return normalizeFilter(filter).mode;
}

export function filterForMode(mode: unknown): { mode: string } {
  return { mode: cleanModeKey(mode) };
}

export function isFiltering(filter: ContextFilterInput | null | undefined): boolean {
  return contextMode(filter) !== SPACE_ALL;
}

// Keep default space when project_count is omitted (fixtures) or when no other space exists.
export function visibleSpaces(spaces: ContextSpace[] | null | undefined, keepKeys: string[] | null | undefined = []): ContextSpace[] {
  const list = Array.isArray(spaces) ? spaces : [];
  const keep = new Set(Array.isArray(keepKeys) ? keepKeys : []);
  const hasOtherSpace = list.some((s) => s && typeof s.key === 'string' && s.is_default !== true);
  if (!hasOtherSpace) return [...list];
  return list.filter((s) => !(s && s.is_default === true && s.project_count === 0 && !keep.has(s.key)));
}

export function spaceDisplayLabel(space: ContextSpace | null | undefined, lang?: string | null): string {
  if (!space || typeof space.key !== 'string') return '';
  const raw = typeof space.label === 'string' ? space.label.trim() : '';
  if (space.is_default && (!raw || raw === 'Défaut' || raw === 'Default')) {
    return translate(lang || currentAppLanguage(), 'repos.space_default');
  }
  return raw || space.key;
}

export function spaceChoices(filter: ContextFilterInput | null | undefined, spaces: ContextSpace[] | null | undefined, lang?: string | null): { mode: string; label: string; on: boolean }[] {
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

export function activeSpaceLabel(filter: ContextFilterInput | null | undefined, spaces: ContextSpace[] | null | undefined, lang?: string | null): string {
  const mode = contextMode(filter);
  const labels = contextLabels(lang);
  if (mode === SPACE_ALL) return labels.all;
  const list = Array.isArray(spaces) ? spaces : [];
  const found = list.find((s) => s && s.key === mode);
  return found ? spaceDisplayLabel(found, lang) : mode;
}

export function spacePills(projectSpaces: string[] | null | undefined, allSpaces: boolean | null | undefined, spaces: ContextSpace[] | null | undefined, lang?: string | null) {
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

export function nextProjectSpaces(projectSpaces: string[] | null | undefined, allSpaces: boolean | null | undefined, clickedKey: string, spaces: ContextSpace[] | null | undefined): { spaces: string[]; all_spaces: boolean } {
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

export function projectSpaceLabel(projectSpaces: string[] | null | undefined, allSpaces: boolean | null | undefined, spaces: ContextSpace[] | null | undefined, lang?: string | null): string | null {
  const labels = contextLabels(lang);
  if (allSpaces === true) return labels.all;
  const keys = Array.isArray(projectSpaces) ? projectSpaces.filter((k) => typeof k === 'string' && k.trim() !== '') : [];
  if (!keys.length) return null;
  const byKey = new Map((Array.isArray(spaces) ? spaces : []).filter((s) => s && s.key).map((s) => [s.key, spaceDisplayLabel(s, lang)]));
  return keys.map((k) => byKey.get(k) || k).join(' · ');
}

export function spacesCatalogSig(spaces: ContextSpace[] | null | undefined): string {
  if (!Array.isArray(spaces) || !spaces.length) return '';
  return spaces
    .filter((s) => s && typeof s.key === 'string' && s.key !== '')
    .map((s) => `${s.key}:${spaceDisplayLabel(s)}`)
    .join('|');
}

export function spaceBadgeView(item: { all_spaces?: boolean | null; spaces?: string[] | null } | null | undefined, surface: string, spaces: ContextSpace[] | null | undefined, lang?: string | null): { label: string; isAll: boolean; tooltip: string } | null {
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
