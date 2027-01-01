import assert from 'node:assert/strict';
import { test } from 'node:test';

import { eventRendering } from '../../../web/js/events/events-pure.ts';
import { seriesInlineLabel } from '../../../web/js/events/events-series-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { lineageSharedCode, lineageStepRef } from '../../../web/js/usage/usage-explore-pure.ts';

const line = (data) => eventRendering({ kind: 'system', event: 'invited', event_data: { cause: 'handoff', handoff: {
  handoff_id: 42, predecessor: 'app-gemini@laptop#k7m2p', ...data } } });

test('a handoff that keeps the code names the relay and what changed', () => {
  setAppLanguage('en');
  const sameTool = line({ successor: 'app-gemini@laptop#k7m2p', relay: 7 });
  assert.equal(sameTool.texte, `${sameTool.qui}: relay 7`);
  const otherTool = line({ successor: 'app-claude@laptop#k7m2p', relay: 7, changes: { tool: ['gemini', 'claude-code'], effort: ['low', 'high'] } });
  assert.match(otherTool.texte, /: relay 7, Gemini → Claude Code · [^·]*low → high$/);
  assert.equal(otherTool.texte.match(/→/g).length, 2);
  const otherCodes = line({ successor: 'app-gemini@laptop#a1b2c' });
  assert.equal(otherCodes.texte, `${otherCodes.qui} starts again in a fresh session`);

  const compact = seriesInlineLabel({ entries: [{ msg: { event: 'invited' }, iconKind: 'handoff_relais', rendering: otherTool }] });
  assert.equal(compact, `${otherTool.qui}: relay 7, Gemini → Claude Code`);

  setAppLanguage('fr');
  assert.match(line({ successor: 'app-gemini@laptop#k7m2p', relay: 7 }).texte, / : relais 7$/);
});

test('the usage history shows relays under one code', () => {
  setAppLanguage('en');
  const same = [{ session_id: 1, code: 'k7m2p', relay: 1 }, { session_id: 2, code: 'k7m2p', relay: 2 }];
  assert.equal(lineageSharedCode(same), 'k7m2p');
  assert.deepEqual(same.map((step) => lineageStepRef(step, same)), ['relay 1', 'relay 2']);
  const different = [{ session_id: 1, code: 'aaaaa', relay: 1 }, { session_id: 2, code: 'bbbbb', relay: 2 }];
  assert.equal(lineageSharedCode(different), '');
  assert.deepEqual(different.map((step) => lineageStepRef(step, different)), ['#aaaaa', '#bbbbb']);
  assert.equal(lineageStepRef({ session_id: 3, code: null }, different), '#3');
});

test('a replaced session is named with its successor', () => {
  const line = eventRendering({
    id: 1, kind: 'system', event: 'invited',
    event_data: { cause: 'handoff', handoff: { stage: 'replaced', predecessor: 'codex@box#aaaaa', successor: 'codex@box#bbbbb' } },
    content: 'handoff: codex@box#bbbbb took over from codex@box#aaaaa, which was paused',
  });
  assert.match(line.texte, /bbbbb.*aaaaa/);
});
