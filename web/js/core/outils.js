/*
 * Odea — outils.js: metadata for each supported AI coding tool displayed by the UI.
 */

/**
 * @typedef {object} ToolSheet
 * @property {string} [famille]
 * @property {string} nom
 * @property {string} [icone]
 * @property {string} [compte]
 * @property {string} [fournisseur]
 * @property {boolean} [connectable]
 * @property {boolean} [releve_auto]
 * @property {boolean} [nom_libre]
 * @property {import('../../../tests/front/types/api.generated.js').Apiv3CatalogPromptCache} [promptCache]
 */

/** @type {Record<string, ToolSheet>} */
const DEFAULT_TOOLS = {
  "claude-code": {"famille": "claude", "nom": "Claude Code", "icone": "claude", "fournisseur": "anthropic", "connectable": true, "releve_auto": true},
  "codex": {"famille": "codex", "nom": "Codex", "icone": "codex", "fournisseur": "openai", "connectable": true},
  "claude-desktop": {"famille": "claude", "nom": "Claude (application)", "icone": "claude", "connectable": false},
  "cursor": {"nom": "Cursor", "icone": "cursor", "connectable": false},
  "cursor-ide": {"famille": "cursor", "nom": "Cursor IDE", "icone": "cursor", "fournisseur": "cursor", "connectable": false},
  "cursor-agent": {"famille": "cursor", "nom": "Cursor", "icone": "cursor", "fournisseur": "cursor", "connectable": true},
  "copilot": {"nom": "Copilot", "connectable": false},
  "gemini": {"famille": "gemini", "nom": "Gemini", "icone": "gemini", "fournisseur": "google", "connectable": true, "releve_auto": true},
  "opencode": {"famille": "opencode", "nom": "OpenCode", "icone": "opencode", "compte": "openrouter", "fournisseur": "opencode", "connectable": true, "releve_auto": true},
  "pi": {"famille": "pi", "nom": "Pi", "icone": "pi", "compte": "openrouter", "fournisseur": "openrouter", "connectable": true, "releve_auto": true},
  "dsh": {"famille": "dsh", "nom": "DeepSeek Harness", "icone": "dsh", "compte": "openrouter", "fournisseur": "openrouter", "connectable": true, "releve_auto": true},
  "vibe": {"famille": "vibe", "nom": "Mistral Vibe", "icone": "vibe", "compte": "mistral", "fournisseur": "mistral", "connectable": true, "releve_auto": true},
  "grok": {"famille": "grok", "nom": "Grok", "icone": "grok", "compte": "xai", "fournisseur": "xai", "connectable": true, "releve_auto": true},
  "application": {"nom": "application", "nom_libre": true, "connectable": false},
  "zcode": {"famille": "zcode", "nom": "ZCode", "icone": "zcode", "fournisseur": "zai", "connectable": true, "releve_auto": true}
};

/** @type {Record<string, {outil_effort?: string}>} */
const DEFAULT_FAMILIES = {
  "claude": {"outil_effort": "claude-code"},
  "codex": {"outil_effort": "codex"},
  "vibe": {"outil_effort": "vibe"}
};

/** @type {Record<string, {compte: string}>} */
const DEFAULT_ICONS = {
  "claude": {"compte": "claude"},
  "cursor": {"compte": "groupe"},
  "zcode": {"compte": "glm"},
  "codex": {"compte": "openai"},
  "gemini": {"compte": "google"},
  "opencode": {"compte": "openrouter"},
  "pi": {"compte": "openrouter"},
  "dsh": {"compte": "openrouter"},
  "vibe": {"compte": "mistral"},
  "grok": {"compte": "xai"},
  "autre": {"compte": "autre"}
};

/** @type {Record<string, string>} */
const DEFAULT_PROVIDERS = {
  "anthropic": "Claude",
  "google": "Google",
  "zai": "GLM",
  "openai": "OpenAI",
  "cursor": "Cursor",
  "openrouter": "OpenRouter",
  "opencode": "OpenCode Zen",
  "kilo": "Kilo Gateway",
  "requesty": "Requesty",
  "mistral": "Mistral",
  "xai": "xAI",
  "deepseek": "DeepSeek",
  "groq": "Groq",
  "local": "Local",
  "ollama": "Ollama",
  "lmstudio": "LM Studio",
  "vllm": "vLLM"
};

/**
 * @template T
 * @param {Record<string, T>} target
 * @param {Record<string, T>} source
 */
function resetEntries(target, source) {
  for (const key of Object.keys(target)) delete target[key];
  for (const [key, value] of Object.entries(source)) {
    target[key] = value && typeof value === 'object' ? { ...value } : value;
  }
}

/** @type {Record<string, ToolSheet>} */
export const OUTILS = {};
/** @type {Record<string, {outil_effort?: string}>} */
export const FAMILLES = {};
/** @type {Record<string, {compte: string}>} */
export const ICONES = {};
/** @type {Record<string, string>} */
const PROVIDERS = {};
/** @type {string | null} */
let loadedVersion = null;

/** Restores the built-in pre-hydration tool, family, icon, and provider defaults. */
export function resetCatalog() {
  resetEntries(OUTILS, DEFAULT_TOOLS);
  resetEntries(FAMILLES, DEFAULT_FAMILIES);
  resetEntries(ICONES, DEFAULT_ICONS);
  resetEntries(PROVIDERS, DEFAULT_PROVIDERS);
  loadedVersion = null;
}

resetCatalog();

/** Returns the catalog version last applied by `hydrateCatalog`, or null before load. */
export function catalogVersion() {
  return loadedVersion;
}

/** Reports whether a server catalog payload has been hydrated into `outils.js`. */
export function isCatalogLoaded() {
  return loadedVersion !== null;
}

/**
 * Hydrates `OUTILS`, `ICONES`, and `PROVIDERS` in place from a `GET /api/v3/ui/catalog`
 * payload while preserving fallback-only fields (`compte`, `nom_libre`) when omitted.
 * @param {import('../../../tests/front/types/api.generated.js').Apiv3ModelCatalogResponse | null | undefined} catalog
 * @returns {boolean}
 */
export function hydrateCatalog(catalog) {
  if (!catalog || typeof catalog !== 'object') return false;
  if (catalog.providers && typeof catalog.providers === 'object') {
    for (const [id, spec] of Object.entries(catalog.providers)) {
      if (!spec || typeof spec !== 'object') continue;
      const name = typeof spec.display_name === 'string' ? spec.display_name.trim() : '';
      if (name) PROVIDERS[id] = name;
    }
  }
  if (catalog.tools && typeof catalog.tools === 'object') {
    for (const [id, spec] of Object.entries(catalog.tools)) {
      if (!spec || typeof spec !== 'object') continue;
      /** @type {Partial<ToolSheet>} */
      const prev = Object.hasOwn(OUTILS, id) ? OUTILS[id] : {};
      const family = typeof spec.family === 'string' ? spec.family.trim() : '';
      const displayName = typeof spec.display_name === 'string' ? spec.display_name.trim() : '';
      const icon = typeof spec.icon === 'string' ? spec.icon.trim() : '';
      const provider = typeof spec.native_provider === 'string' ? spec.native_provider.trim() : '';
      const engine = typeof spec.engine === 'string' ? spec.engine.trim() : '';
      /** @type {ToolSheet} */
      const entry = {
        nom: displayName || prev.nom || id,
        connectable: typeof spec.connectable === 'boolean' ? spec.connectable : Boolean(prev.connectable),
      };
      if (family || prev.famille) entry.famille = family || prev.famille;
      if (icon || prev.icone) entry.icone = icon || prev.icone;
      if (prev.compte !== undefined) entry.compte = prev.compte;
      else if (spec.multi_provider && engine) entry.compte = engine;
      if (provider || prev.fournisseur) entry.fournisseur = provider || prev.fournisseur;
      if (prev.nom_libre) entry.nom_libre = true;
      if (typeof spec.auto_read === 'boolean' ? spec.auto_read : Boolean(prev.releve_auto)) {
        entry.releve_auto = true;
      }
      if (spec.prompt_cache) entry.promptCache = spec.prompt_cache;
      OUTILS[id] = entry;
      if (entry.icone && !Object.hasOwn(ICONES, entry.icone)) {
        ICONES[entry.icone] = { compte: entry.compte || entry.fournisseur || 'autre' };
      }
    }
  }
  loadedVersion = typeof catalog.version === 'string' ? catalog.version : '';
  return true;
}

/** The tools Odea connects, by the name people know (those marked `connectable`), each once. */
export function connectableTools() {
  return [...new Set(
    Object.values(OUTILS)
      .filter((f) => f && (f.connectable === true || (f.connectable === undefined && f.fournisseur)))
      .map((f) => f.nom.replace(/ \(.*\)$/, '')),
  )];
}

/**
 * The name of a provider, as the filters and the charts write it.
 * @param {string | null | undefined} provider
 * @returns {string}
 */
export function providerName(provider) {
  return (provider && PROVIDERS[provider]) || String(provider || '');
}

/**
 * Display name of a CLI tool identifier ("claude-code" -> "Claude Code").
 * @param {string | null | undefined} tool
 * @returns {string}
 */
export function toolDisplayName(tool) {
  const key = String(tool || '').trim();
  if (!key) return '';
  return (Object.hasOwn(OUTILS, key) && OUTILS[key].nom) || key;
}

/**
 * Formats a `subscription · tool` pair cleanly, avoiding duplication when both sides share
 * the exact same display name (e.g. Cursor).
 * @param {string | null | undefined} subscription
 * @param {string | null | undefined} tool
 * @returns {string}
 */
export function subscriptionToolPair(subscription, tool) {
  const sub = String(subscription || '').trim();
  const tl = toolDisplayName(tool);
  if (sub && tl) {
    return sub.toLowerCase() === tl.toLowerCase() ? sub : `${sub} · ${tl}`;
  }
  return sub || tl || '';
}
