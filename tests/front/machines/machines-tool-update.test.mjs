import test from 'node:test';
import assert from 'node:assert/strict';

import { toolUpdateView } from '../../../web/js/machines/machines-tool-update-pure.ts';

const facts = { available: '2.4.0', capable: true, mine: true };
const offer = { labelKey: 'machines.update_available', labelArgs: { version: '2.4.0' }, tone: 'offer', button: 'update', tipKey: null, warning: null };
const quiet = { labelArgs: {}, button: null, tipKey: null, warning: null };

test('a newer version: the line offers the update', () => {
  assert.deepEqual(toolUpdateView(facts), offer);
});

test('no available version: nothing is shown', () => {
  assert.equal(toolUpdateView({ ...facts, available: null }), null);
});

test('a tool Odea cannot update: the version without a button, the tip says why', () => {
  assert.deepEqual(toolUpdateView({ ...facts, capable: false }), { ...offer, button: null, tipKey: 'machines.update_unsupported_tip' });
});

test('a machine of someone else: the version without a button', () => {
  assert.deepEqual(toolUpdateView({ ...facts, mine: false }), { ...offer, button: null, tipKey: 'machines.update_not_owner_tip' });
});

test('a version newer than the tested range: the button stays and the warning comes with it', () => {
  assert.deepEqual(
    toolUpdateView({ ...facts, availableCompat: 'untested_newer', testedMin: '1.0.0', testedMax: '2.0.0' }),
    { ...offer, warning: { labelKey: 'machines.update_untested', labelArgs: { min: '1.0.0', max: '2.0.0' } } },
  );
  assert.deepEqual(
    toolUpdateView({ ...facts, availableCompat: 'untested_newer' }).warning,
    { labelKey: 'machines.update_untested_open', labelArgs: {} },
  );
});

test('requested or in progress: waiting, no button', () => {
  for (const state of ['requested', 'in_progress']) {
    assert.deepEqual(toolUpdateView({ ...facts, update: { state } }), { ...quiet, labelKey: 'machines.update_waiting', tone: 'waiting' });
  }
});

test('done: the version the machine reported', () => {
  const done = { ...quiet, labelKey: 'machines.update_done', labelArgs: { version: '2.4.0' }, tone: 'done' };
  assert.deepEqual(toolUpdateView({ ...facts, update: { state: 'done', version_after: '2.4.0' } }), done);
  assert.deepEqual(toolUpdateView({ ...facts, available: null, update: { state: 'done', version_after: '2.4.0' } }), done);
});

test('done, then a still newer version: the update is offered again', () => {
  assert.deepEqual(toolUpdateView({ ...facts, update: { state: 'done', version_after: '2.3.0' } }), offer);
});

test('failed: one sentence per cause, with a retry button', () => {
  const keys = {
    tool_busy: 'machines.update_failed_tool_busy',
    update_failed: 'machines.update_failed',
    version_unchanged: 'machines.update_failed_version_unchanged',
  };
  for (const [cause, labelKey] of Object.entries(keys)) {
    assert.deepEqual(toolUpdateView({ ...facts, update: { state: 'failed', cause } }),
      { ...offer, labelKey, labelArgs: {}, tone: 'failed', button: 'retry' });
  }
});

test('failed but no newer version any more: nothing is shown', () => {
  assert.equal(toolUpdateView({ ...facts, available: null, update: { state: 'failed', cause: 'update_failed' } }), null);
});
