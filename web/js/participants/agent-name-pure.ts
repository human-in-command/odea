export type AgentNameSource = {
  human?: boolean;
  external?: boolean;
  author_external?: boolean;
  is_mine?: boolean;
  agent_type?: string|null;
  author_type?: string|null;
  owner_display_name?: string|null;
  author_owner_display_name?: string|null;
  owner?: string|{display_name?: string, login?: string}|null;
  public_name_source?: string|null;
  author_public_name_source?: string|null;
  display_name?: string|null;
  name?: string|null;
  agent_name?: string|null;
  author_name?: string|null;
  agent?: string|null;
  who?: string|null;
  author_handle?: string|null;
  ref?: string|null;
  author_ref?: string|null;
};

import { tp } from '../i18n/i18n-pure.js';

const TOOL_LABELS: Readonly<Record<string, string>> = Object.freeze({
  'claude-code': 'Claude Code',
  claude: 'Claude Code',
  codex: 'Codex',
  'cursor-agent': 'Cursor',
  'cursor-ide': 'Cursor IDE',
  gemini: 'Gemini',
  grok: 'Grok',
  zcode: 'ZCode',
});

function isHumanOrGuestType(t: string|null|undefined): boolean {
  const s = String(t || '').trim().toLowerCase();
  return s === 'human' || s === 'guest';
}

export function isExternalAgent(x: AgentNameSource|null|undefined): boolean {
  if (!x || typeof x !== 'object') return false;
  if (x.human === true) return false;
  if (isHumanOrGuestType(x.agent_type || x.author_type)) return false;
  return !!(x.external || x.author_external || x.is_mine === false);
}

function publicToolLabel(agentType: string|null|undefined): string {
  const s = String(agentType || '').trim().toLowerCase();
  if (!s || s === 'app' || s === 'application' || isHumanOrGuestType(s)) return '';
  return TOOL_LABELS[s] || String(agentType).trim();
}

function extractOwnerName(x: AgentNameSource|null|undefined): string {
  if (!x || typeof x !== 'object') return '';
  if (x.owner_display_name) return String(x.owner_display_name).trim();
  if (x.author_owner_display_name) return String(x.author_owner_display_name).trim();
  if (typeof x.owner === 'string') return x.owner.trim();
  if (x.owner && typeof x.owner === 'object') {
    return String(x.owner.display_name || x.owner.login || '').trim();
  }
  return '';
}

export function neutralAgentLabel(owner: string|null|undefined, agentType: string|null|undefined): string {
  const who = String(owner || '').trim();
  const tool = publicToolLabel(agentType);
  if (who && tool) return tp('agent.neutral_owner_tool', { qui: who, outil: tool });
  if (who) return tp('agent.neutral_owner', { qui: who });
  if (tool) return tp('agent.neutral_tool', { outil: tool });
  return tp('agent.neutral');
}

// Translates English server neutral labels into the active UI language.
export function localizedPublicName(name: string): string {
  const m = /^(?:agent of (.+?)|external agent)(?: · (.+))?$/.exec(name);
  return m ? neutralAgentLabel(m[1], m[2]) : name;
}

export function publicNameSource(x: AgentNameSource|null|undefined): string {
  if (!x || typeof x !== 'object') return '';
  const raw = x.public_name_source || x.author_public_name_source || '';
  return String(raw).trim().toLowerCase();
}

// False on fallback labels, which already include the owner's name.
export function shouldAppendOwner(x: AgentNameSource|null|undefined): boolean {
  if (!x || typeof x !== 'object') return true;
  if (publicNameSource(x) === 'fallback') return false;
  return true;
}

// Safe public display name for external agents; never derives from handle, repo, or machine.
export function externalAgentDisplayName(x: AgentNameSource|null|undefined): string {
  if (!x || typeof x !== 'object') return neutralAgentLabel('', '');
  const owner = extractOwnerName(x);
  const agentType = x.agent_type || x.author_type || '';
  const src = publicNameSource(x);

  if (src === 'fallback') {
    return neutralAgentLabel(owner, agentType);
  }

  const candidate = String(
    x.display_name || x.name || x.agent_name || x.author_name || x.agent || x.who || x.author_handle || '',
  ).trim();

  // Never render a raw "folder-tool@machine" handle for an external agent.
  if (candidate && !candidate.includes('@')) {
    return candidate;
  }
  return neutralAgentLabel(owner, agentType);
}

// Opaque server ref only for external agents; never exposes handle, machine, or session_code.
export function externalAgentAddress(x: AgentNameSource|null|undefined): string {
  if (!x || typeof x !== 'object') return '';
  const ref = String(x.ref || x.author_ref || '').trim();
  if (ref && !ref.includes('@')) return ref;
  return '';
}
