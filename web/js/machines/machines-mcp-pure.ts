export type RawMCP = { project_mode?: unknown; global_scope?: unknown; detected_global_mcps?: unknown; global_unreadable?: unknown };
export type MCPFacts = { projectKey: string | null; globalKey: string | null; names: string[] };

const PROJECT_MODES = ['native', 'injected', 'translated', 'unsupported'];
const GLOBAL_SCOPES = ['isolated', 'auditable', 'unauditable'];

export function mcpOf(installation: { mcp?: RawMCP | null } | null | undefined): MCPFacts | null {
  const raw = installation && installation.mcp;
  if (!raw || typeof raw !== 'object') return null;
  const mode = typeof raw.project_mode === 'string' && PROJECT_MODES.includes(raw.project_mode) ? raw.project_mode : null;
  const scope = typeof raw.global_scope === 'string' && GLOBAL_SCOPES.includes(raw.global_scope) ? raw.global_scope : null;
  if (!mode && !scope) return null;
  const names = scope === 'auditable' && Array.isArray(raw.detected_global_mcps)
    ? raw.detected_global_mcps.filter((n) => typeof n === 'string' && n !== '') : [];
  let globalKey = scope ? `machines.mcp_global_${scope}` : null;
  if (scope === 'auditable' && raw.global_unreadable === true) globalKey = 'machines.mcp_global_unreadable';
  else if (scope === 'auditable' && !names.length) globalKey = 'machines.mcp_global_auditable_none';
  return {
    projectKey: mode ? `machines.mcp_project_${mode}` : null,
    globalKey,
    names,
  };
}

export function mcpForTool(host: { installations?: Array<{ tool?: string; mcp?: RawMCP | null }> | null } | null | undefined, tool: string): MCPFacts | null {
  const inst = ((host && host.installations) || []).find((i) => i && i.tool === tool);
  return mcpOf(inst);
}

export function mcpListReadAt(host: { connector?: unknown } | null | undefined): Date | null {
  const connector = host && host.connector;
  if (!connector || typeof connector !== 'object') return null;
  const declaredAt = (connector as { declared_at?: unknown }).declared_at;
  if (typeof declaredAt !== 'string') return null;
  const read = new Date(declaredAt);
  return Number.isNaN(read.getTime()) ? null : read;
}

export type RawGlobalMCP = { name?: unknown; tools?: unknown; state?: unknown; detected?: unknown; allowed_by_file?: unknown };
export type RawAllowlistHost = { global_mcps?: RawGlobalMCP[] | null; global_mcp_policy?: { server_audit?: boolean; file_audit?: boolean } | null };
export type GlobalMCPRow = {
  name: string; tools: string[]; statusKey: string; noteKeys: string[];
  canAllow: boolean; canExclude: boolean; excludeBlocked: boolean; canRemove: boolean;
};
export type GlobalMCPList = { auditKey: string; rows: GlobalMCPRow[] };
export type GlobalMCPDecision = 'confirmed' | 'excluded' | 'removed';

function allowlistRow(raw: RawGlobalMCP, audited: boolean): GlobalMCPRow {
  const state = raw.state === 'confirmed' || raw.state === 'excluded' ? raw.state : 'detected';
  const detected = raw.detected === true;
  const byFile = raw.allowed_by_file === true;
  let statusKey = audited ? 'machines.mcp_state_undecided' : 'machines.mcp_state_unchecked';
  if (state === 'confirmed') statusKey = 'machines.mcp_state_allowed';
  else if (state === 'excluded') statusKey = 'machines.mcp_state_excluded';
  else if (byFile) statusKey = 'machines.mcp_state_file';
  const noteKeys: string[] = [];
  if (byFile && state !== 'detected') noteKeys.push('machines.mcp_also_file');
  if (!detected) noteKeys.push('machines.mcp_not_detected');
  return {
    name: String(raw.name),
    tools: Array.isArray(raw.tools) ? raw.tools.filter((t) => typeof t === 'string') : [],
    statusKey,
    noteKeys,
    canAllow: detected && state !== 'confirmed',
    // Machine's file wins over an exclusion: button stays, disabled.
    canExclude: state !== 'excluded' && (detected || state === 'confirmed' || byFile),
    excludeBlocked: byFile,
    canRemove: state !== 'detected',
  };
}

export function globalMcpList(host: RawAllowlistHost | null | undefined): GlobalMCPList | null {
  const policy = (host && host.global_mcp_policy) || {};
  const audited = !!(policy.server_audit || policy.file_audit);
  const rows = ((host && host.global_mcps) || [])
    .filter((r) => r && typeof r.name === 'string' && r.name !== '')
    .map((r) => allowlistRow(r, audited));
  if (!rows.length && !audited) return null;
  return { auditKey: audited ? 'machines.mcp_list_on' : 'machines.mcp_list_off', rows };
}

export function globalMcpConfirm(body: { error?: unknown; details?: Record<string, unknown> | null } | null | undefined, name: string, decision: GlobalMCPDecision): { key: string; params: { name: string; names: string } } | null {
  if (!body || body.error !== 'confirmation_required') return null;
  const details = body.details || {};
  const join = (list: unknown): string => (Array.isArray(list) ? list.join(', ') : '');
  let key = 'machines.mcp_confirm_allow';
  let names = '';
  if ('refused_global_mcps' in details) {
    names = join(details.refused_global_mcps);
    key = `machines.mcp_confirm_first_${decision === 'confirmed' ? 'allow' : 'exclude'}${names ? '' : '_none'}`;
  } else if ('allowed_global_mcps' in details) {
    names = join(details.allowed_global_mcps);
    key = `machines.mcp_confirm_last${names ? '' : '_none'}`;
  }
  return { key, params: { name, names } };
}
