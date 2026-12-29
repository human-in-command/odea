import { FALLBACK_LANGUAGE, LANGUAGE_REGISTRY } from './languages-pure.ts';
import type { LanguageDef, LocaleCatalog } from './languages-pure.ts';

export { FALLBACK_LANGUAGE, LANGUAGE_REGISTRY };
export type { LanguageDef, LocaleCatalog };

export const KEY = 'odea.lang';

export const NOTICE_CODES = Object.freeze([
  'no_push_deliverer', 'no_open_or_spawn', 'no_active_connector', 'no_connector_host',
  'no_machine_reads_account', 'session_ended', 'not_declared', 'no_account_attached',
  'tool_to_confirm', 'tool_excluded',
]);

const BCP47_RE = /^[a-zA-Z]{2,3}(?:-[a-zA-Z0-9]{2,8})*$/;

export interface I18nEngineOptions {
  defaultLanguage?: string;
  fallbackLanguage?: string;
  onFallbackLoaded?: (() => void) | null;
}

interface RegistryIndex {
  readonly byLower: Map<string, LanguageDef>;
  readonly byBase: Map<string, LanguageDef[]>;
}

interface EngineState {
  readonly registry: readonly LanguageDef[];
  readonly index: RegistryIndex;
  readonly fallbackLang: string;
  readonly defaultLang: string;
  readonly dict: Record<string, LocaleCatalog>;
  readonly inFlight: Map<string, Promise<LocaleCatalog>>;
  readonly pluralRulesCache: Map<string, Intl.PluralRules>;
  appLanguage: string;
  onFallbackLoaded: (() => void) | null;
}

function buildRegistryIndex(registry: readonly LanguageDef[]): RegistryIndex {
  const byLower = new Map<string, LanguageDef>();
  const byBase = new Map<string, LanguageDef[]>();
  for (const def of registry) {
    const low = def.code.toLowerCase();
    byLower.set(low, def);
    const base = low.split('-')[0];
    const group = byBase.get(base) || [];
    group.push(def);
    byBase.set(base, group);
  }
  return { byLower, byBase };
}

function matchRegistryTag(cleaned: string, index: RegistryIndex): string | null {
  const parts = cleaned.toLowerCase().split('-');
  for (let len = parts.length; len >= 1; len -= 1) {
    const hit = index.byLower.get(parts.slice(0, len).join('-'));
    if (hit) return hit.code;
  }
  try {
    const max = new Intl.Locale(cleaned).maximize();
    const lang = max.language.toLowerCase();
    const script = max.script ? max.script.toLowerCase() : '';
    const region = max.region ? max.region.toLowerCase() : '';
    for (const c of [script && region ? `${lang}-${script}-${region}` : '', script ? `${lang}-${script}` : '', region ? `${lang}-${region}` : '', lang]) {
      const hit = c ? index.byLower.get(c) : undefined;
      if (hit) return hit.code;
    }
  } catch { /* non-canonical tag */ }
  const baseMatches = index.byBase.get(parts[0]);
  return baseMatches && baseMatches.length === 1 ? baseMatches[0].code : null;
}

function normalizeWithIndex(v: unknown, index: RegistryIndex): string | null {
  if (!v || typeof v !== 'string') return null;
  const cleaned = v.trim().replaceAll('_', '-');
  if (!cleaned || !BCP47_RE.test(cleaned)) return null;
  return matchRegistryTag(cleaned, index);
}

function defFor(state: EngineState, languageCode?: unknown): LanguageDef {
  const code = normalizeWithIndex(languageCode, state.index) || state.appLanguage;
  return state.index.byLower.get(code.toLowerCase())
    || state.index.byLower.get(state.fallbackLang.toLowerCase())
    || state.registry[0];
}

function interpolate(txt: string, vars?: object): string {
  if (!vars) return txt;
  let out = txt;
  for (const [k, v] of Object.entries(vars)) out = out.replaceAll(`{${k}}`, String(v));
  return out;
}

function resolvePluralKey(catalog: LocaleCatalog | undefined, base: string, category: Intl.LDMLPluralRule): string | null {
  if (!catalog) return null;
  const order: string[] = [
    `${base}_${category}`,
    ...(category === 'other' ? [`${base}_many`] : []),
    `${base}_other`,
    `${base}_many`,
    `${base}_one`,
  ];
  for (const key of order) {
    if (Object.hasOwn(catalog, key)) return key;
  }
  return null;
}

function loadFromState(state: EngineState, languageCode: unknown): Promise<LocaleCatalog> {
  const code = normalizeWithIndex(languageCode, state.index) || state.fallbackLang;
  if (Object.hasOwn(state.dict, code)) return Promise.resolve(state.dict[code]);
  const existing = state.inFlight.get(code);
  if (existing) return existing;
  const pending = defFor(state, code).load().then((catalog) => {
    state.dict[code] = catalog;
    state.inFlight.delete(code);
    return catalog;
  }, (err) => {
    state.inFlight.delete(code);
    throw err;
  });
  state.inFlight.set(code, pending);
  return pending;
}

function ensureFallbackFromState(state: EngineState): Promise<LocaleCatalog> {
  if (Object.hasOwn(state.dict, state.fallbackLang)) return Promise.resolve(state.dict[state.fallbackLang]);
  const wasPending = state.inFlight.has(state.fallbackLang);
  const p = loadFromState(state, state.fallbackLang);
  if (!wasPending) {
    p.then(() => { if (state.onFallbackLoaded) state.onFallbackLoaded(); }, () => {});
  }
  return p;
}

function pluralCategoryFromState(state: EngineState, languageCode: unknown, n: number): Intl.LDMLPluralRule {
  const loc = defFor(state, languageCode).locale;
  let pr = state.pluralRulesCache.get(loc);
  if (!pr) {
    pr = new Intl.PluralRules(loc);
    state.pluralRulesCache.set(loc, pr);
  }
  return pr.select(Math.abs(n));
}

function translateFromState(state: EngineState, languageCode: unknown, key: string, vars?: object): string {
  const l = normalizeWithIndex(languageCode, state.index) || state.fallbackLang;
  const primary = state.dict[l];
  if (primary && Object.hasOwn(primary, key)) return interpolate(primary[key], vars);
  if (l !== state.fallbackLang) {
    const fb = state.dict[state.fallbackLang];
    if (fb && Object.hasOwn(fb, key)) return interpolate(fb[key], vars);
    if (primary && !fb) void ensureFallbackFromState(state);
  }
  return interpolate(key, vars);
}

function translatePluralFromState(state: EngineState, languageCode: unknown, base: string, n: number, vars?: object): string {
  const l = normalizeWithIndex(languageCode, state.index) || state.fallbackLang;
  const mergedVars = { n, ...vars };
  const primary = state.dict[l];
  const cat = pluralCategoryFromState(state, l, n);
  const hit = resolvePluralKey(primary, base, cat);
  if (hit && primary) return interpolate(primary[hit], mergedVars);
  if (l !== state.fallbackLang) {
    const fb = state.dict[state.fallbackLang];
    if (fb) {
      const fbHit = resolvePluralKey(fb, base, pluralCategoryFromState(state, state.fallbackLang, n));
      if (fbHit) return interpolate(fb[fbHit], mergedVars);
    } else if (primary) {
      void ensureFallbackFromState(state);
    }
  }
  return interpolate(`${base}_${cat}`, mergedVars);
}

export function createI18nEngine(registry: readonly LanguageDef[], opts: I18nEngineOptions = {}) {
  const index = buildRegistryIndex(registry);
  const fallbackLang = (opts.fallbackLanguage && index.byLower.get(opts.fallbackLanguage.toLowerCase())?.code)
    || index.byLower.get(FALLBACK_LANGUAGE)?.code
    || registry[0].code;
  const defaultLang = (opts.defaultLanguage && index.byLower.get(opts.defaultLanguage.toLowerCase())?.code)
    || fallbackLang;
  const state: EngineState = {
    registry,
    index,
    fallbackLang,
    defaultLang,
    dict: {},
    inFlight: new Map(),
    pluralRulesCache: new Map(),
    appLanguage: defaultLang,
    onFallbackLoaded: opts.onFallbackLoaded ?? null,
  };
  const languages: readonly string[] = Object.freeze(registry.map((d) => d.code));
  const labels: Record<string, string> = {};
  for (const d of registry) labels[d.code] = d.nativeName;

  const normalizeLanguage = (v: unknown) => normalizeWithIndex(v, state.index);
  const tp = (key: string, vars?: object) => translateFromState(state, state.appLanguage, key, vars);
  const tn = (base: string, n: number, vars?: object) => translatePluralFromState(state, state.appLanguage, base, n, vars);

  return {
    registry,
    languages,
    labels,
    dict: state.dict,
    fallbackLanguage: fallbackLang,
    normalizeLanguage,
    languageDef: (code?: unknown) => defFor(state, code),
    languageLocale: (code?: unknown) => defFor(state, code).locale,
    effectiveLanguage(storedChoice: unknown, navLang: unknown, serverLang: unknown): string {
      const c = normalizeLanguage(storedChoice);
      if (c) return c;
      const srv = normalizeLanguage(serverLang);
      if (srv && srv !== state.fallbackLang) return srv;
      const nav = normalizeLanguage(navLang);
      if (nav) return nav;
      return srv || state.fallbackLang;
    },
    readLanguage(storage: { getItem(key: string): string | null } | null | undefined): string | null {
      try { return normalizeLanguage(storage ? storage.getItem(KEY) : null); } catch { return null; }
    },
    writeLanguage(
      storage: { setItem(key: string, value: string): void; removeItem(key: string): void } | null,
      languageCode: unknown,
    ): boolean {
      if (!storage) return false;
      try {
        const c = normalizeLanguage(languageCode);
        if (!c) storage.removeItem(KEY); else storage.setItem(KEY, c);
        return true;
      } catch { return false; }
    },
    isLanguageLoaded(languageCode: unknown): boolean {
      const code = normalizeLanguage(languageCode);
      return code !== null && Object.hasOwn(state.dict, code);
    },
    loadLanguage: (code: unknown) => loadFromState(state, code),
    ensureFallback: () => ensureFallbackFromState(state),
    whenFallbackReady(): Promise<void> {
      const pending = state.inFlight.get(state.fallbackLang);
      return pending ? pending.then(() => {}, () => {}) : Promise.resolve();
    },
    pluralCategory: (code: unknown, n: number) => pluralCategoryFromState(state, code, n),
    translate: (code: unknown, key: string, vars?: object) => translateFromState(state, code, key, vars),
    async translateWithFallback(code: unknown, key: string, vars?: object): Promise<string> {
      const l = normalizeLanguage(code) || state.fallbackLang;
      if (!Object.hasOwn(state.dict, l)) await loadFromState(state, l);
      if (!Object.hasOwn(state.dict[l], key)) {
        if (l !== state.fallbackLang && !Object.hasOwn(state.dict, state.fallbackLang)) {
          await ensureFallbackFromState(state);
        }
      }
      return translateFromState(state, l, key, vars);
    },
    translatePlural: (code: unknown, base: string, n: number, vars?: object) => translatePluralFromState(state, code, base, n, vars),
    setAppLanguage(languageCode: unknown): void {
      state.appLanguage = normalizeLanguage(languageCode) || state.defaultLang;
    },
    currentAppLanguage: () => state.appLanguage,
    tp,
    tn,
    noticeText(code: string | null | undefined, fallback?: string | null | undefined): string {
      if (typeof code === 'string' && NOTICE_CODES.includes(code)) return tp(`srv.${code}`);
      return fallback || '';
    },
    setOnFallbackLoaded(cb: (() => void) | null): void {
      state.onFallbackLoaded = cb;
    },
    unloadAll(): void {
      for (const k of Object.keys(state.dict)) delete state.dict[k];
      state.inFlight.clear();
    },
  };
}

const defaultEngine = createI18nEngine(LANGUAGE_REGISTRY, {
  defaultLanguage: 'fr',
  fallbackLanguage: FALLBACK_LANGUAGE,
});

// Preload under Node tests so synchronous pure tests run directly; browsers load one language dynamically.
const isNodeRuntime = Boolean(
  (globalThis as { process?: { versions?: { node?: string } } }).process?.versions?.node,
);
if (isNodeRuntime) {
  await Promise.all(LANGUAGE_REGISTRY.map((d) => defaultEngine.loadLanguage(d.code)));
}

export const LANGUAGES = defaultEngine.languages;
export const LABELS = defaultEngine.labels;
export const DICT = defaultEngine.dict;
export const normalizeLanguage = defaultEngine.normalizeLanguage;
export const languageDef = defaultEngine.languageDef;
export const languageLocale = defaultEngine.languageLocale;
export const effectiveLanguage = defaultEngine.effectiveLanguage;
export const readLanguage = defaultEngine.readLanguage;
export const writeLanguage = defaultEngine.writeLanguage;
export const isLanguageLoaded = defaultEngine.isLanguageLoaded;
export const loadLanguage = defaultEngine.loadLanguage;
export const ensureFallback = defaultEngine.ensureFallback;
export const whenFallbackReady = defaultEngine.whenFallbackReady;
export const pluralCategory = defaultEngine.pluralCategory;
export const translate = defaultEngine.translate;
export const translateWithFallback = defaultEngine.translateWithFallback;
export const translatePlural = defaultEngine.translatePlural;
export const setAppLanguage = defaultEngine.setAppLanguage;
export const currentAppLanguage = defaultEngine.currentAppLanguage;
export const tp = defaultEngine.tp;
export const tn = defaultEngine.tn;
export const noticeText = defaultEngine.noticeText;
export const setOnFallbackLoaded = defaultEngine.setOnFallbackLoaded;
export const unloadCatalogs = defaultEngine.unloadAll;
