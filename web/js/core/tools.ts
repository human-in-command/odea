export interface ToolSheet {
  family?: string;
  name: string;
  icon?: string;
  account?: string;
  provider?: string;
  connectable?: boolean;
  auto_read?: boolean;
  free_name?: boolean;
  promptCache?: import('../../../tests/front/types/api.generated.js').Apiv3CatalogPromptCache;
}

const DEFAULT_TOOLS: Record<string, ToolSheet> = {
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

const DEFAULT_FAMILIES: Record<string, { effort_tool?: string }> = {
  "claude": {"effort_tool": "claude-code"},
  "codex": {"effort_tool": "codex"},
  "vibe": {"effort_tool": "vibe"}
};

const DEFAULT_ICONS: Record<string, { account: string }> = {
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

const DEFAULT_PROVIDERS: Record<string, string> = {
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

function resetEntries<T>(target: Record<string, T>, source: Record<string, T>) {
  for (const key of Object.keys(target)) delete target[key];
  for (const [key, value] of Object.entries(source)) {
    target[key] = value && typeof value === 'object' ? { ...value } : value;
  }
}

export const TOOLS: Record<string, ToolSheet> = {};
export const FAMILIES: Record<string, { effort_tool?: string }> = {};
export const ICONS: Record<string, { account: string }> = {};
const PROVIDERS: Record<string, string> = {};
export type ProviderCache = {
  promptCache?: Record<string, import('../../../tests/front/types/api.generated.js').Apiv3CatalogProviderCache>;
  cacheRatios?: import('../../../tests/front/types/api.generated.js').Apiv3CatalogCacheRatios;
};
const PROVIDER_CACHE: Record<string, ProviderCache> = {};
const API_KEY_PROVIDERS: Set<string> = new Set();
let loadedVersion: string | null = null;

export function resetCatalog() {
  resetEntries(TOOLS, DEFAULT_TOOLS);
  resetEntries(FAMILIES, DEFAULT_FAMILIES);
  resetEntries(ICONS, DEFAULT_ICONS);
  resetEntries(PROVIDERS, DEFAULT_PROVIDERS);
  for (const key of Object.keys(PROVIDER_CACHE)) delete PROVIDER_CACHE[key];
  API_KEY_PROVIDERS.clear();
  loadedVersion = null;
}

resetCatalog();

export function catalogVersion() {
  return loadedVersion;
}

export function isCatalogLoaded() {
  return loadedVersion !== null;
}

export function hydrateCatalog(catalog: import('../../../tests/front/types/api.generated.js').Apiv3ModelCatalogResponse | null | undefined): boolean {
  if (!catalog || typeof catalog !== 'object') return false;
  if (catalog.providers && typeof catalog.providers === 'object') {
    for (const [id, spec] of Object.entries(catalog.providers)) {
      if (!spec || typeof spec !== 'object') continue;
      const name = typeof spec.display_name === 'string' ? spec.display_name.trim() : '';
      if (name) PROVIDERS[id] = name;
      if ((spec.access_modes || []).includes('api_key')) API_KEY_PROVIDERS.add(id);
      else API_KEY_PROVIDERS.delete(id);
      const cache: ProviderCache = {};
      if (spec.prompt_cache) cache.promptCache = spec.prompt_cache;
      if (spec.cache_ratios) cache.cacheRatios = spec.cache_ratios;
      if (cache.promptCache || cache.cacheRatios) PROVIDER_CACHE[id] = cache;
    }
  }
  if (catalog.tools && typeof catalog.tools === 'object') {
    for (const [id, spec] of Object.entries(catalog.tools)) {
      if (!spec || typeof spec !== 'object') continue;
      const prev: Partial<ToolSheet> = Object.hasOwn(TOOLS, id) ? TOOLS[id] : {};
      const family = typeof spec.family === 'string' ? spec.family.trim() : '';
      const displayName = typeof spec.display_name === 'string' ? spec.display_name.trim() : '';
      const icon = typeof spec.icon === 'string' ? spec.icon.trim() : '';
      const provider = typeof spec.native_provider === 'string' ? spec.native_provider.trim() : '';
      const account = typeof spec.account === 'string' ? spec.account.trim() : '';
      const entry: ToolSheet = {
        name: displayName || prev.name || id,
        connectable: typeof spec.connectable === 'boolean' ? spec.connectable : Boolean(prev.connectable),
      };
      if (family || prev.family) entry.family = family || prev.family;
      if (icon || prev.icon) entry.icon = icon || prev.icon;
      if (account) entry.account = account;
      else if (prev.account !== undefined) entry.account = prev.account;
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

export function connectableTools() {
  return [...new Set(
    Object.values(TOOLS)
      .filter((f) => f && (f.connectable === true || (f.connectable === undefined && f.provider)))
      .map((f) => f.name.replace(/ \(.*\)$/, '')),
  )];
}

export function providerCache(provider: string | null | undefined): ProviderCache | null {
  return (provider && Object.hasOwn(PROVIDER_CACHE, provider) && PROVIDER_CACHE[provider]) || null;
}

export function providerName(provider: string | null | undefined): string {
  return (provider && PROVIDERS[provider]) || String(provider || '');
}

export function apiKeyProviders(): Array<{id: string, name: string}> {
  return [...API_KEY_PROVIDERS]
    .map((id) => ({ id, name: providerName(id) }))
    .sort((a, b) => a.name.localeCompare(b.name));
}

export function toolDisplayName(tool: string | null | undefined): string {
  const key = String(tool || '').trim();
  if (!key) return '';
  return (Object.hasOwn(TOOLS, key) && TOOLS[key].name) || key;
}

export function subscriptionToolPair(subscription: string | null | undefined, tool: string | null | undefined): string {
  const sub = String(subscription || '').trim();
  const tl = toolDisplayName(tool);
  if (sub && tl) {
    return sub.toLowerCase() === tl.toLowerCase() ? sub : `${sub} · ${tl}`;
  }
  return sub || tl || '';
}
