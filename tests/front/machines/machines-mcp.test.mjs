import test from 'node:test';
import assert from 'node:assert/strict';
import { globalMcpConfirm, globalMcpList, mcpForTool, mcpListReadAt, mcpOf } from '../../../web/js/machines/machines-mcp-pure.ts';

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
  const { DICT } = await import('../../../web/js/i18n/i18n-pure.ts');
  let seen = 0;
  for (const catalog of Object.values(DICT)) {
    for (const [key, label] of Object.entries(catalog)) {
      if (!key.startsWith('machines.mcp_')) continue;
      seen++;
      assert.ok(!label.includes('`'), key);
    }
  }
  assert.equal(seen, 60);
});

test('mcpListReadAt: the declaration time of the machine, nothing when absent or invalid', () => {
  assert.equal(mcpListReadAt(null), null);
  assert.equal(mcpListReadAt({}), null);
  assert.equal(mcpListReadAt({ connector: { declared_at: 'not a date' } }), null);
  assert.equal(mcpListReadAt({ connector: { declared_at: 42 } }), null);
  assert.equal(mcpListReadAt({ connector: { declared_at: '2027-01-01T09:03:00Z' } }).toISOString(), '2027-01-01T09:03:00.000Z');
});

test('globalMcpList: nothing to show without rows nor audit', () => {
  assert.equal(globalMcpList(null), null);
  assert.equal(globalMcpList({ global_mcps: [], global_mcp_policy: {} }), null);
  assert.equal(globalMcpList({ global_mcp_policy: { file_audit: true } }).auditKey, 'machines.mcp_list_on');
});

test('globalMcpList: actions follow the decision, the detection and the machine file', () => {
  const list = globalMcpList({ global_mcps: [
    { name: 'new', state: 'detected', detected: true, tools: ['gemini'] },
    { name: 'both', state: 'excluded', detected: true, allowed_by_file: true },
    { name: 'file', state: 'detected', detected: true, allowed_by_file: true },
    { name: 'gone', state: 'excluded', detected: false },
  ] });
  assert.equal(list.auditKey, 'machines.mcp_list_off');
  const [fresh, both, file, gone] = list.rows;
  assert.deepEqual([fresh.statusKey, fresh.canAllow, fresh.canExclude, fresh.canRemove],
    ['machines.mcp_state_unchecked', true, true, false]);
  assert.deepEqual([both.canExclude, both.canRemove, both.noteKeys], [false, true, ['machines.mcp_also_file']]);
  assert.deepEqual([file.statusKey, file.canExclude, file.excludeBlocked], ['machines.mcp_state_file', true, true]);
  assert.deepEqual([gone.canAllow, gone.canRemove, gone.noteKeys], [false, true, ['machines.mcp_not_detected']]);
});

test('globalMcpConfirm: one question per kind of 409, with the servers named by the server', () => {
  const body = (details) => ({ error: 'confirmation_required', details });
  assert.equal(globalMcpConfirm({ error: 'not_found' }, 'a', 'confirmed'), null);
  assert.equal(globalMcpConfirm(body(undefined), 'a', 'confirmed').key, 'machines.mcp_confirm_allow');
  assert.deepEqual(globalMcpConfirm(body({ refused_global_mcps: ['b', 'c'] }), 'a', 'confirmed'),
    { key: 'machines.mcp_confirm_first_allow', params: { name: 'a', names: 'b, c' } });
  assert.equal(globalMcpConfirm(body({ refused_global_mcps: [] }), 'a', 'excluded').key,
    'machines.mcp_confirm_first_exclude_none');
  assert.equal(globalMcpConfirm(body({ allowed_global_mcps: null }), 'a', 'removed').key, 'machines.mcp_confirm_last_none');
});

test('mcpOf: unreadable settings read unknown, never none', () => {
  const unreadable = { mcp: { global_scope: 'auditable', global_unreadable: true } };
  assert.equal(mcpOf(unreadable).globalKey, 'machines.mcp_global_unreadable');
});
