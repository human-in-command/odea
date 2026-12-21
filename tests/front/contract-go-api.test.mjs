import test from 'node:test';
import assert from 'node:assert/strict';

import { eventRendering } from '../../web/js/events/events-pure.js';
import { threadLineSign } from '../../web/js/documents/documents-pure.js';
import { handoffNoteItem } from '../../web/js/sessions/handoff-pure.js';
import { tags as autoHandoffTags } from '../../web/js/sessions/auto-handoff-pure.js';

test('Go handoff invited event renders cleanly without undefined', () => {
  const m = {
    id: 1001,
    kind: 'system',
    event: 'invited',
    event_data: { cause: 'handoff', handoff: { predecessor: 'claude-code@host-a#old12', predecessor: 'claude-code@host-a#old12', successor: 'claude-code@host-a#new34', trigger: 'auto', handoff_id: 852 }, invited: 'claude-code@host-a#new34', trigger: 'auto' },
    content: 'handoff: claude-code@host-a#old12 handed over to claude-code@host-a#new34',
  };
  const r = eventRendering(m);
  assert.ok(r && r.texte, 'expected rendered text');
  assert.ok(!r.texte.includes('undefined'), `unexpected undefined in ${r.texte}`);
  assert.equal(r.qui, 'claude-code', 'an unnamed session goes by its agent, not its code');
});

test('threadLineSign recognizes canonical English read/decide natures', () => {
  const readSign = threadLineSign({ event: 'document', event_data: { files: 2, nature: 'read' } });
  const decideSign = threadLineSign({ event: 'document', event_data: { files: 0, nature: 'decide' } });
  assert.notEqual(readSign, decideSign);
  assert.equal(readSign, threadLineSign({ event: 'document', event_data: { nature: 'lire' } }));
  assert.equal(decideSign, threadLineSign({ event: 'document', event_data: { nature: 'trancher' } }));
});

test('handoffNoteItem and autoHandoffTags work with Go session handoff payload', () => {
  const session = {
    id: 42,
    handoff: {
      id: 852,
      state: 'handoff_note',
      has_note: true,
      trigger: 'auto',
    },
  };
  const item = handoffNoteItem(session);
  assert.ok(item, 'expected handoffNoteItem to be enabled when has_note=true');
  const tags = autoHandoffTags(session);
  assert.ok(Array.isArray(tags) && tags.length > 0, 'expected auto-handoff tag when trigger=auto');
});
