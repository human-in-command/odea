import test from 'node:test';
import assert from 'node:assert/strict';
import { awaitsDecision, commandsWaiting, firstDecisionTab, projectCommandGroups, refusedRowKey, visibleText, withCommandDecisions } from '../../../web/js/machines/machines-commands-pure.ts';

const row = (folder, state, fingerprint = 'f1', command = 'print-key') => ({
  project: '/repo', folder, state, fingerprint, approved_at: null,
  commands: [{ server: 'tracker', command, url: 'https://one.example/mcp' }],
});

test('rows sharing one project and command set show once, awaiting ones first', () => {
  const groups = projectCommandGroups([row('/repo', 'approved'), row('/repo/w1', 'pending', 'f2'),
    row('/repo/w2', 'pending', 'f2'), { ...row('/empty', 'pending'), commands: [] }]);
  assert.deepEqual(groups.map((group) => [group.folder, group.canApprove, group.canWithdraw]),
    [['/repo/w1', true, false], ['/repo', false, true]]);
});

test('a row away from the project folder names it, the project folder wins its group', () => {
  const groups = projectCommandGroups([row('/repo/w1', 'approved'), row('/repo', 'approved'), row('/repo/w2', 'changed', 'f2')]);
  assert.deepEqual(groups.map((group) => [group.folder, group.shownFolder]), [['/repo/w2', '/repo/w2'], ['/repo', '']]);
});

test('commands waiting for approval count with the other decisions of their machine', () => {
  const total = withCommandDecisions(new Map([[1, 2]]),
    [{ id: 1, pending_project_commands: 1 }, { id: 2, pending_project_commands: 3 }, { id: 3 }]);
  assert.deepEqual([...total], [[1, 3], [2, 3]]);
});

test('a refusal stays on the row of its project, or above the list once it is gone', () => {
  const groups = projectCommandGroups([row('/repo', 'approved'), row('/repo/w1', 'changed', 'f2')]);
  assert.equal(refusedRowKey(groups, { project: '/repo', folder: '/repo/w1' }), groups[0].key);
  assert.equal(refusedRowKey(groups, { project: '/repo', folder: '/repo/gone' }), groups[0].key);
  assert.equal(refusedRowKey(groups, { project: '/other', folder: '/other' }), null);
});

test('a changed set can only be approved again', () => {
  const [group] = projectCommandGroups([row('/repo', 'changed')]);
  assert.deepEqual([group.canApprove, group.canWithdraw, group.stateKey], [true, false, 'machines.commands_state_changed']);
});

test('a machine with commands to approve shows them first, else the tab of its first other decision', () => {
  assert.equal(awaitsDecision(projectCommandGroups([row('/repo', 'approved')])), false);
  assert.equal(awaitsDecision(projectCommandGroups([row('/repo', 'changed')])), true);
  assert.equal(firstDecisionTab(true, ['root']), 'tools');
  assert.equal(firstDecisionTab(false, ['enrollment', 'root', 'tool']), 'rights');
  assert.equal(firstDecisionTab(false, ['repository']), 'projects');
  assert.equal(firstDecisionTab(false, []), 'tools');
});

test('commands waiting are read from the server count, even when no project list was loaded yet', () => {
  const machines = [{ id: 1, pending_project_commands: 2 }, { id: 2, pending_project_commands: 0 }, { id: 3 }];
  assert.equal(commandsWaiting(machines, 1), true);
  assert.equal(commandsWaiting(machines, '1'), true);
  assert.equal(commandsWaiting(machines, 2), false);
  assert.equal(commandsWaiting(machines, 3), false);
  assert.equal(commandsWaiting(machines, 4), false);
  assert.equal(commandsWaiting(null, 1), false);
});

test('characters that would hide or reorder a command are written out', () => {
  assert.equal(visibleText('a b\n\u202e\u200b\u00a0é'), 'a b\\u{000A}\\u{202E}\\u{200B}\\u{00A0}é');
});
