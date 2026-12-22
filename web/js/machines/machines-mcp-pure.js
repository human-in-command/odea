// @ts-check
/*
 * Odea v2 — machines-mcp-pure.js: what a tool installation says of MCP (`installations[].mcp` of
 * GET /api/v3/machines): what Odea does with a project's `.mcp.json`, and what Odea checks of the
 * tool's global MCP servers. Read-only; a value outside the closed lists shows nothing.
 *
 * Pure logic: neither DOM nor network.
 */

/** @typedef {{project_mode?: unknown, global_scope?: unknown, detected_global_mcps?: unknown}} RawMCP */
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
  return {
    projectKey: mode ? `machines.mcp_project_${mode}` : null,
    globalKey: scope === 'auditable' && !names.length ? 'machines.mcp_global_auditable_none'
      : scope ? `machines.mcp_global_${scope}` : null,
    names,
  };
}

/**
 * The facts of one tool on one machine (an entry of GET /api/v3/machines).
 * @param {{installations?: Array<{tool?: string, mcp?: RawMCP|null}>}|null|undefined} host
 * @param {string} tool
 * @returns {MCPFacts|null}
 */
export function mcpForTool(host, tool) {
  const inst = ((host && host.installations) || []).find((i) => i && i.tool === tool);
  return mcpOf(inst);
}
