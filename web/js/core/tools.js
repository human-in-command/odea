/*
 * Odea — tools.js: metadata for each supported AI coding tool displayed by the UI.
 */

/**
 * @typedef {object} ToolSheet
 * @property {string} [family]
 * @property {string} name
 * @property {string} [icon]
 * @property {string} [account]
 * @property {string} [provider]
 * @property {boolean} [connectable]
 * @property {boolean} [auto_read]
 * @property {boolean} [free_name]
 * @property {import('../../../tests/front/types/api.generated.js').Apiv3CatalogPromptCache} [promptCache]
 */

/** @type {Record<string, ToolSheet>} */
const DEFAULT_TOOLS = {
  "claude-code": {"family": "claude", "name": "Claude Code", "icon": "claude", "provider": "anthropic", "connectable": true, "auto_read": true},
  "codex": {"family": "codex", "name": "Codex", "icon": "codex", "provider": "openai", "connectable": true},
  "claude-desktop": {"family": "claude", "name": "Claude (application)", "icon": "claude", "connectable": false},
  "cursor": {"name": "Cursor", "icon": "cursor", "connectable": false},
  "cursor-ide": {"family": "cursor", "name": "Cursor IDE", "icon": "cursor", "provider": "cursor", "connectable": false},
  "cursor-agent": {"family": "cursor", "name": "Cursor", "icon": "cursor", "provider": "cursor", "connectable": true},
  "copilot": {"name": "Copilot", "connectable": false},
  "gemini": {"family": "gemini", "name": "Gemini", "icon": "gemini", "provider": "google", "connectable": true, "auto_read": true},
  "opencode": {"family": "opencode", "name": "OpenCode", "icon": "opencode", "account": "openrouter", "provider": "opencode", "connectable": true, "auto_read": true},
  "pi": {"family": "pi", "name": "Pi", "icon": "pi", "account": "openrouter", "provider": "openrouter", "connectable": true, "auto_read": true},
  "dsh": {"family": "dsh", "name": "DeepSeek Harness", "icon": "dsh", "account": "openrouter", "provider": "openrouter", "connectable": true, "auto_read": true},
  "vibe": {"family": "vibe", "name": "Mistral Vibe", "icon": "vibe", "account": "mistral", "provider": "mistral", "connectable": true, "auto_read": true},
  "grok": {"family": "grok", "name": "Grok", "icon": "grok", "account": "xai", "provider": "xai", "connectable": true, "auto_read": true},
  "application": {"name": "application", "free_name": true, "connectable": false},
  "zcode": {"family": "zcode", "name": "ZCode", "icon": "zcode", "provider": "zai", "connectable": true, "auto_read": true}
};

/** @type {Record<string, {effort_tool?: string}>} */
const DEFAULT_FAMILIES = {
  "claude": {"effort_tool": "claude-code"},
  "codex": {"effort_tool": "codex"},
  "vibe": {"effort_tool": "vibe"}
};

/** @type {Record<string, {account: string}>} */
const DEFAULT_ICONS = {
  "claude": {"account": "claude"},
  "cursor": {"account": "groupe"},
  "zcode": {"account": "glm"},
  "codex": {"account": "openai"},
  "gemini": {"account": "google"},
  "opencode": {"account": "openrouter"},
  "pi": {"account": "openrouter"},
  "dsh": {"account": "openrouter"},
  "vibe": {"account": "mistral"},
  "grok": {"account": "xai"},
  "autre": {"account": "autre"}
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
export const TOOLS = {};
/** @type {Record<string, {effort_tool?: string}>} */
export const FAMILIES = {};
/** @type {Record<string, {account: string}>} */
export const ICONS = {};
/** @type {Record<string, string>} */
const PROVIDERS = {};
/** @type {string | null} */
let loadedVersion = null;

/** Restores the built-in pre-hydration tool, family, icon, and provider defaults. */
export function resetCatalog() {
  resetEntries(TOOLS, DEFAULT_TOOLS);
  resetEntries(FAMILIES, DEFAULT_FAMILIES);
  resetEntries(ICONS, DEFAULT_ICONS);
  resetEntries(PROVIDERS, DEFAULT_PROVIDERS);
  loadedVersion = null;
}

resetCatalog();

/** Returns the catalog version last applied by `hydrateCatalog`, or null before load. */
export function catalogVersion() {
  return loadedVersion;
}

/** Reports whether a server catalog payload has been hydrated into `tools.js`. */
export function isCatalogLoaded() {
  return loadedVersion !== null;
}

/**
 * Hydrates `TOOLS`, `ICONS`, and `PROVIDERS` in place from a `GET /api/v3/ui/catalog`
 * payload while preserving fallback-only fields (`account`, `free_name`) when omitted.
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
      const prev = Object.hasOwn(TOOLS, id) ? TOOLS[id] : {};
      const family = typeof spec.family === 'string' ? spec.family.trim() : '';
      const displayName = typeof spec.display_name === 'string' ? spec.display_name.trim() : '';
      const icon = typeof spec.icon === 'string' ? spec.icon.trim() : '';
      const provider = typeof spec.native_provider === 'string' ? spec.native_provider.trim() : '';
      const engine = typeof spec.engine === 'string' ? spec.engine.trim() : '';
      /** @type {ToolSheet} */
      const entry = {
        name: displayName || prev.name || id,
        connectable: typeof spec.connectable === 'boolean' ? spec.connectable : Boolean(prev.connectable),
      };
      if (family || prev.family) entry.family = family || prev.family;
      if (icon || prev.icon) entry.icon = icon || prev.icon;
      if (prev.account !== undefined) entry.account = prev.account;
      else if (spec.multi_provider && engine) entry.account = engine;
      if (provider || prev.provider) entry.provider = provider || prev.provider;
      if (prev.free_name) entry.free_name = true;
      if (typeof spec.auto_read === 'boolean' ? spec.auto_read : Boolean(prev.auto_read)) {
        entry.auto_read = true;
      }
      if (spec.prompt_cache) entry.promptCache = spec.prompt_cache;
      TOOLS[id] = entry;
      if (entry.icon && !Object.hasOwn(ICONS, entry.icon)) {
        ICONS[entry.icon] = { account: entry.account || entry.provider || 'autre' };
      }
    }
  }
  loadedVersion = typeof catalog.version === 'string' ? catalog.version : '';
  return true;
}

/** The tools Odea connects, by the name people know (those marked `connectable`), each once. */
export function connectableTools() {
  return [...new Set(
    Object.values(TOOLS)
      .filter((f) => f && (f.connectable === true || (f.connectable === undefined && f.provider)))
      .map((f) => f.name.replace(/ \(.*\)$/, '')),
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
  return (Object.hasOwn(TOOLS, key) && TOOLS[key].name) || key;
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
