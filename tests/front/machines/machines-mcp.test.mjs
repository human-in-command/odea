import test from 'node:test';
import assert from 'node:assert/strict';
import { mcpForTool, mcpOf } from '../../../web/js/machines/machines-mcp-pure.js';

test('mcpOf: absent or unknown values show nothing', () => {
  assert.equal(mcpOf(null), null);
  assert.equal(mcpOf({}), null);
  assert.equal(mcpOf({ mcp: { project_mode: 'bogus', global_scope: 'bogus' } }), null);
});

test('mcpOf: each chip is independent', () => {
  const f = mcpOf({ mcp: { project_mode: 'bogus', global_scope: 'unauditable' } });
  assert.equal(f.projectKey, null);
  assert.equal(f.globalKey, 'machines.mcp_global_unauditable');
});

test('mcpOf: names only for an auditable tool, "none" without names', () => {
  const a = mcpOf({ mcp: { project_mode: 'injected', global_scope: 'auditable', detected_global_mcps: ['a', 'b', 3, ''] } });
  assert.deepEqual(a.names, ['a', 'b']);
  assert.equal(a.globalKey, 'machines.mcp_global_auditable');
  assert.equal(a.projectKey, 'machines.mcp_project_injected');
  assert.equal(mcpOf({ mcp: { project_mode: 'native', global_scope: 'auditable' } }).globalKey, 'machines.mcp_global_auditable_none');
  assert.deepEqual(mcpOf({ mcp: { project_mode: 'native', global_scope: 'unauditable', detected_global_mcps: ['x'] } }).names, []);
});

test('mcpForTool picks the installation of the tool', () => {
  const host = { installations: [{ tool: 'a' }, { tool: 'b', mcp: { project_mode: 'unsupported', global_scope: 'isolated' } }] };
  assert.equal(mcpForTool(host, 'a'), null);
  assert.equal(mcpForTool(host, 'b').projectKey, 'machines.mcp_project_unsupported');
  assert.equal(mcpForTool(null, 'b'), null);
});

test('MCP labels are plain text: no backtick in any language', async () => {
  const { TEXTS } = await import('../../../web/js/i18n/i18n-machines-ops-pure.js');
  let seen = 0;
  for (const catalog of Object.values(TEXTS)) {
    for (const [key, label] of Object.entries(catalog)) {
      if (!key.startsWith('machines.mcp_')) continue;
      seen++;
      assert.ok(!label.includes('`'), key);
    }
  }
  assert.equal(seen, 16);
});
