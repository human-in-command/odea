import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { briefLabel, modelPill } from '../../../web/js/participants/model-pure.ts';
import { threadSessionItems } from '../../../web/js/sessions/session-actions-pure.ts';
import { layerPath, refFromPath, validRef } from '../../../web/js/documents/documents-screen-pure.ts';
import { eventRendering } from '../../../web/js/events/events-pure.ts';
import { sortActiveWakeups } from '../../../web/js/wakeups/wakeups-display-pure.ts';
import { splitThreadDecisions } from '../../../web/js/threads/one-to-one-thread-pure.ts';
import { codesSessions, threadParticipantsLayoutSig, threadParticipantsSig } from '../../../web/js/threads/thread-sheet-pure.ts';

describe('clean right column (2 useful cards, 0 greyed-out line)', () => {
  it('cleanly formats Gemini model identifiers without repeating medium', () => {
    assert.equal(briefLabel('gemini-4-carbon-medium'), 'Carbon 4');
    assert.equal(briefLabel('gemini-4-neon-medium'), 'Neon 4');
    assert.equal(briefLabel('gemini-3.1-flash-lite'), 'Flash 3.1 Lite');
    assert.equal(
      modelPill('gemini-4-carbon-medium', { level: 'medium', source: 'metric' }).texte,
      'Carbon 4 · medium',
    );
  });

  it('keeps only the 4 useful thread actions in threadSessionItems, with no greyed-out item', () => {
    const f = () => {};
    const s = { id: 12, code: 'xiroc', tool: 'gemini', end: { mode: 'process', via: 'lancement' } };
    const items = threadSessionItems(s, { relayer: f, renommer: f, retirer: f, terminer: f });
    const boutons = items.filter((x) => x !== '-');
    assert.equal(boutons.every((x) => !x.desactive), true);
    assert.deepEqual(
      boutons.map((x) => x.label),
      ['Passer le relais…', 'Renommer…', 'Retirer de ce fil', 'Terminer la session…'],
    );

    const itemsAgent = threadSessionItems(null, { agent: true, retirer: f });
    assert.deepEqual(itemsAgent.map((x) => x.label), ['Retirer de ce fil']);
  });

  it('routes /threads/<id>/docs to the full-screen thread documents layer', () => {
    assert.equal(validRef('docs'), true);
    assert.equal(layerPath(42, 'docs'), '/threads/42/docs');
    assert.equal(refFromPath(['threads', '42', 'docs']), 'docs');
  });

  it('sorts active wakeups by next actual due date and separates real decisions from log', () => {
    const tries = sortActiveWakeups([
      { number: 25, next_at: '2026-12-08T17:00:00Z', body: 'Dentiste' },
      { number: 31, next_at: '2026-11-24T16:30:00Z', body: 'Pharmacie' },
      { number: 26, next_at: '2026-11-28T09:00:00Z', body: 'Spotify' },
    ]);
    assert.deepEqual(tries.map((r) => r.number), [31, 26, 25]);

    const part = splitThreadDecisions([
      { id: 1, kind: 'renommage', text: 'Fil renommé' },
      { id: 2, kind: 'decision', text: 'Garder 2 boutons côte à côte' },
      { id: 3, kind: 'reouverture', text: 'Fil rouvert' },
    ]);
    assert.deepEqual(part.decisions.map((d) => d.id), [2]);
    assert.deepEqual(part.historique.map((d) => d.id), [1, 3]);
  });
});

describe('subtle system pill for feedback sent to the thread', () => {
  it('renders a concise centered sentence with summary for Emma', () => {
    const r = eventRendering({
      kind: 'system',
      event: 'document',
      event_data: { actor: { name: 'Emma' }, title: 'Audit de la colonne de droite', deck: true, feedback: true, summary: '1 remarque', document_id: 1069, thread_id: 42 },
    });
    assert.equal(r.famille, 'document');
    assert.equal(r.qui, 'Emma');
    assert.equal(r.texte, 'Emma a envoyé ses retours sur « Audit de la colonne de droite » (1 remarque)');
  });
});

describe('participants layout signature skips full card rebuild on metrics-only updates', () => {
  it('changes both participant signatures when a seat is renamed', () => {
    const line = (name) => ({ participants: [{ session_id: 1, structure_seat: { key: 'tech', name } }], pending_invites: [] });
    for (const sig of [threadParticipantsSig, threadParticipantsLayoutSig]) {
      assert.notEqual(sig(line('Technical'), new Map()), sig(line('Support'), new Map()));
    }
  });

  it('keeps threadParticipantsLayoutSig stable when only metrics change', () => {
    const codes = codesSessions([]);
    const p1 = {
      handle: 'odea-gemini@sentinel',
      name: 'Gemini',
      machine: 'sentinel',
      agent_type: 'gemini',
      repo: 'odea',
      session_id: 10,
      session_code: '2brwx',
      session_role: 'Perf',
      role: 'member',
      metrics: { state: 'ok', percent: 15, context_used: 150000 },
    };
    const p2 = { ...p1, metrics: { state: 'ok', percent: 25, context_used: 250000 } };
    const t1 = { participants: [p1], pending_invites: [] };
    const t2 = { participants: [p2], pending_invites: [] };
    assert.equal(threadParticipantsLayoutSig(t1, codes), threadParticipantsLayoutSig(t2, codes));
    assert.notEqual(threadParticipantsSig(t1, codes), threadParticipantsSig(t2, codes));
    const p3 = { ...p1, session_role: 'Lead' };
    assert.notEqual(threadParticipantsLayoutSig(t1, codes), threadParticipantsLayoutSig({ participants: [p3], pending_invites: [] }, codes));
  });
});
