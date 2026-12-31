import test from 'node:test';
import assert from 'node:assert/strict';
import { projectCommandGroups, visibleText } from '../../../web/js/machines/machines-commands-pure.ts';

const row = (folder, state, fingerprint = 'f1', command = 'print-key') => ({
  project: '/repo', folder, state, fingerprint, approved_at: null,
  commands: [{ server: 'tracker', command, url: 'https://one.example/mcp' }],
});

test('folders sharing one project and command set show once, awaiting ones first', () => {
  const groups = projectCommandGroups([row('/repo', 'approved'), row('/repo/w1', 'pending', 'f2'),
    row('/repo/w2', 'pending', 'f2'), { ...row('/empty', 'pending'), commands: [] }]);
  assert.deepEqual(groups.map((group) => [group.folders, group.canApprove, group.canWithdraw]),
    [[['/repo/w1', '/repo/w2'], true, false], [['/repo'], false, true]]);
});

test('a changed set can only be approved again', () => {
  const [group] = projectCommandGroups([row('/repo', 'changed')]);
  assert.deepEqual([group.canApprove, group.canWithdraw, group.stateKey], [true, false, 'machines.commands_state_changed']);
});

test('characters that would hide or reorder a command are written out', () => {
  assert.equal(visibleText('a b\n\u202e\u200b\u00a0é'), 'a b\\u{000A}\\u{202E}\\u{200B}\\u{00A0}é');
});
