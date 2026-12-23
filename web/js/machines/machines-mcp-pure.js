// @ts-check
/*
 * Odea v2 — machines-mcp-pure.js: what a tool installation says of MCP (`installations[].mcp` of
 * GET /api/v3/machines): what Odea does with a project's `.mcp.json`, and what Odea checks of the
 * tool's global MCP servers. A value outside the closed lists shows nothing. Also the machine's
 * global MCP allowlist (`global_mcps`, `global_mcp_policy`): rows, actions and confirmations.
 *
 * Pure logic: neither DOM nor network.
 */

/** @typedef {{project_mode?: unknown, global_scope?: unknown, detected_global_mcps?: unknown, global_unreadable?: unknown}} RawMCP */
/** @typedef {{projectKey: string|null, globalKey: string|null, names: string[]}} MCPFacts */

const PROJECT_MODES = ['native', 'injected', 'translated', 'unsupported'];
const GLOBAL_SCOPES = ['isolated', 'auditable', 'unauditable'];

/**
 * The facts to show for an installation, null when there is nothing to show. Names are listed
 * only for an auditable tool.
 * @param {{mcp?: RawMCP|null}|null|undefined} installation
 * @returns {MCPFacts|null}
 */
export function mcpOf(installation) {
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

/**
 * The facts of one tool on one machine (an entry of GET /api/v3/machines).
 * @param {{installations?: Array<{tool?: string, mcp?: RawMCP|null}> | null}|null|undefined} host
 * @param {string} tool
 * @returns {MCPFacts|null}
 */
export function mcpForTool(host, tool) {
  const inst = ((host && host.installations) || []).find((i) => i && i.tool === tool);
  return mcpOf(inst);
}

/** @typedef {{name?: unknown, tools?: unknown, state?: unknown, detected?: unknown, allowed_by_file?: unknown}} RawGlobalMCP */
/** @typedef {{global_mcps?: RawGlobalMCP[]|null, global_mcp_policy?: {server_audit?: boolean, file_audit?: boolean}|null}} RawAllowlistHost */
/**
 * @typedef {{name: string, tools: string[], statusKey: string, noteKeys: string[],
 *   canAllow: boolean, canExclude: boolean, excludeBlocked: boolean, canRemove: boolean}} GlobalMCPRow
 */
/** @typedef {{auditKey: string, rows: GlobalMCPRow[]}} GlobalMCPList */
/** @typedef {'confirmed'|'excluded'|'removed'} GlobalMCPDecision */

/**
 * @param {RawGlobalMCP} raw
 * @param {boolean} audited
 * @returns {GlobalMCPRow}
 */
function allowlistRow(raw, audited) {
  const state = raw.state === 'confirmed' || raw.state === 'excluded' ? raw.state : 'detected';
  const detected = raw.detected === true;
  const byFile = raw.allowed_by_file === true;
  let statusKey = audited ? 'machines.mcp_state_undecided' : 'machines.mcp_state_unchecked';
  if (state === 'confirmed') statusKey = 'machines.mcp_state_allowed';
  else if (state === 'excluded') statusKey = 'machines.mcp_state_excluded';
  else if (byFile) statusKey = 'machines.mcp_state_file';
  const noteKeys = [];
  if (byFile && state !== 'detected') noteKeys.push('machines.mcp_also_file');
  if (!detected) noteKeys.push('machines.mcp_not_detected');
  return {
    name: String(raw.name),
    tools: Array.isArray(raw.tools) ? raw.tools.filter((t) => typeof t === 'string') : [],
    statusKey,
    noteKeys,
    canAllow: detected && state !== 'confirmed',
    // The machine's file wins over an exclusion: the button stays, disabled.
    canExclude: state !== 'excluded' && (detected || state === 'confirmed' || byFile),
    excludeBlocked: byFile,
    canRemove: state !== 'detected',
  };
}

/**
 * The global MCP allowlist of a machine, null when there is nothing to show.
 * @param {RawAllowlistHost|null|undefined} host
 * @returns {GlobalMCPList|null}
 */
export function globalMcpList(host) {
  const policy = (host && host.global_mcp_policy) || {};
  const audited = !!(policy.server_audit || policy.file_audit);
  const rows = ((host && host.global_mcps) || [])
    .filter((r) => r && typeof r.name === 'string' && r.name !== '')
    .map((r) => allowlistRow(r, audited));
  if (!rows.length && !audited) return null;
  return { auditKey: audited ? 'machines.mcp_list_on' : 'machines.mcp_list_off', rows };
}

/**
 * What to ask before a decision the server answered with 409 `confirmation_required`, null for
 * another refusal. The server names the affected servers in `details`.
 * @param {{error?: unknown, details?: Record<string, unknown>|null}|null|undefined} body
 * @param {string} name
 * @param {GlobalMCPDecision} decision
 * @returns {{key: string, params: {name: string, names: string}}|null}
 */
export function globalMcpConfirm(body, name, decision) {
  if (!body || body.error !== 'confirmation_required') return null;
  const details = body.details || {};
  /** @param {unknown} list */
  const join = (list) => (Array.isArray(list) ? list.join(', ') : '');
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
