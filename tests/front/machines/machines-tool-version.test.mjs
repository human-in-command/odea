import test from 'node:test';
import assert from 'node:assert/strict';

import { COMPAT, toolVersionNote } from '../../../web/js/machines/machines-tool-version-pure.js';

test('supported: nothing is shown, the normal case stays quiet', () => {
  assert.equal(toolVersionNote({ status: COMPAT.SUPPORTED, version: '1.4.0', min: '1.0.0', max: '1.9.0' }), null);
});

test('unknown: nothing is shown', () => {
  assert.equal(toolVersionNote({ status: COMPAT.UNKNOWN, version: '1.4.0', min: '1.0.0', max: '1.9.0' }), null);
});

test('untested_newer: a faint note, the tip gives the tested range', () => {
  assert.deepEqual(
    toolVersionNote({ status: COMPAT.UNTESTED_NEWER, version: '2.0.0', min: '1.0.0', max: '1.9.0' }),
    { kind: 'newer', labelKey: 'machines.tool_newer', tipKey: 'machines.tool_newer_tip', tipArgs: { min: '1.0.0', max: '1.9.0' } },
  );
});

test('unsupported_older: a warning note, the tip gives the oldest version tested', () => {
  assert.deepEqual(
    toolVersionNote({ status: COMPAT.UNSUPPORTED_OLDER, version: '0.8.0', min: '1.0.0', max: '1.9.0' }),
    { kind: 'older', labelKey: 'machines.tool_older', tipKey: 'machines.tool_older_tip', tipArgs: { min: '1.0.0' } },
  );
});

test('untested_newer without a tested range: the note stays, the tip drops the range', () => {
  assert.deepEqual(
    toolVersionNote({ status: COMPAT.UNTESTED_NEWER, version: '2.0.0', min: '', max: null }),
    { kind: 'newer', labelKey: 'machines.tool_newer', tipKey: 'machines.tool_newer_tip_open', tipArgs: {} },
  );
});

test('unsupported_older without a tested minimum: the note stays, the tip drops the version', () => {
  assert.deepEqual(
    toolVersionNote({ status: COMPAT.UNSUPPORTED_OLDER, version: '0.8.0', min: null, max: '1.9.0' }),
    { kind: 'older', labelKey: 'machines.tool_older', tipKey: 'machines.tool_older_tip_open', tipArgs: {} },
  );
});

test('a missing version: nothing to compare, nothing is shown', () => {
  assert.equal(toolVersionNote({ status: COMPAT.UNTESTED_NEWER, version: null, min: '1.0.0', max: '1.9.0' }), null);
  assert.equal(toolVersionNote({ status: COMPAT.UNSUPPORTED_OLDER, version: '', min: '1.0.0', max: '1.9.0' }), null);
});

test('a status outside the closed list, or none, shows nothing', () => {
  assert.equal(toolVersionNote({ status: 'something_else', version: '1.0.0' }), null);
  assert.equal(toolVersionNote({ status: null, version: '1.0.0' }), null);
  assert.equal(toolVersionNote({}), null);
});
