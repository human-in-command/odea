import test from 'node:test';
import assert from 'node:assert/strict';
import { classifyEvent, eventRendering } from '../../../web/js/events/events-pure.ts';
import { indexThreadDocuments, threadLineDocumentStatus } from '../../../web/js/documents/documents-pure.ts';
import { instanceDateTime } from '../../../web/js/core/core-pure.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';

const sys = (event, event_data = {}) => ({ id: 1, kind: 'system', event, event_data, content: '' });

test('Level 1 (action) — files added, deck opened, document deposited, new version', () => {
  setAppLanguage('fr');
  const f = classifyEvent(sys('document', { actor: { name: 'cartes-gemini@host' }, title: 'Plateau Grimdark', files: 3 }));
  assert.equal(f.niveau, 'action');
  assert.equal(f.qui, 'cartes-gemini');
  assert.match(f.action, /3 fichiers/);
  assert.equal(f.subtitle, 'Plateau Grimdark');

  const t = classifyEvent(sys('document', { actor: { name: 'agora-gemini@host' }, title: 'Maquettes', deck: true }));
  assert.equal(t.niveau, 'action');
  assert.equal(t.subtitle, 'Maquettes');

  const d = classifyEvent(sys('document', { actor: { name: 'agora-gemini@host' }, title: 'Étude #835' }));
  assert.equal(d.niveau, 'action');
  assert.equal(d.subtitle, 'Étude #835');

  const v = classifyEvent(sys('document', { actor: { name: 'agora-gemini@host' }, title: 'Plan', version: 2 }));
  assert.equal(v.niveau, 'action');
  assert.match(v.action, /version 2/);
});

test('Level 2 (alert) — credit exhausted, launch/end failure, cold close, expired invite', () => {
  setAppLanguage('fr');
  const c = classifyEvent(sys('invited', { cause: 'credit_exhausted', credit: { session: 'web-portal-zcode@host « Dev T-2425 »', provider: 'zai', provider_label: 'GLM Coding Plan', window: '5h', utilization: 100.2, reset_time: '01:29', target_tool: 'gemini' } }));
  assert.equal(c.niveau, 'alerte');
  assert.match(c.action, /GLM Coding Plan/);
  assert.match(c.subtitle, /01:29/);
  assert.equal(eventRendering(sys('invited', { cause: 'credit_exhausted', credit: { session: 'web-portal-zcode@host « Dev T-2425 »', provider: 'zai', provider_label: 'GLM Coding Plan', window: '5h', utilization: 100 } })).ton, 'warn');

  const suspended = sys('invited', { cause: 'credit_exhausted', credit: { session: 'worker@host#abcde', provider: 'google', suspended: true } });
  assert.match(eventRendering(suspended).texte, /Google suspendu/);
  assert.match(classifyEvent(suspended).action, /Google suspendu/);

  const raw = eventRendering(sys('invited', { cause: 'credit_exhausted', credit: { session: 'worker@host#abcde', provider: 'anthropic', window: 'week', utilization: 100, resets_at: '2026-12-10T05:00:00Z' } }));
  assert.match(raw.texte, /Claude/);
  assert.match(raw.texte, /semaine/);
  assert.match(raw.texte, /10\/12.* 06:00/);

  assert.equal(classifyEvent(sys('launch_failed', { reason: 'poste muet', machine: 'host' })).niveau, 'alerte');
  assert.equal(classifyEvent(sys('end_failed', { reason: 'timeout', session: 's@m « R »' })).niveau, 'alerte');
  assert.equal(classifyEvent(sys('closed_cold', { days: 7 })).niveau, 'alerte');
  assert.equal(classifyEvent(sys('invited', { invitee: 'a@m', actor: { name: 'emma@odea' }, pending: 'expired' })).niveau, 'alerte');
});

test('Level 3 (discreet -> null) — human feedback, archives, notes, handoffs, joins/leaves', () => {
  assert.equal(classifyEvent(sys('document', { actor: { name: 'emma@odea' }, title: 'Maquettes', feedback: true })), null);
  assert.equal(classifyEvent(sys('document', { actor: { name: 'emma@odea' }, title: 'Maquettes', archive_action: 'archive' })), null);
  assert.equal(classifyEvent(sys('document', { actor: { name: 'a@m' }, title: 'Brief interne', audience: 'note' })), null);
  assert.equal(classifyEvent(sys('invited', { cause: 'handoff', handoff: { predecessor: 'a@m', successor: 'b@m' } })), null);
  assert.equal(classifyEvent(sys('block_status', { actor: { name: 'emma@odea' }, excerpt: 'X', status: 'kept' })), null);
  assert.equal(classifyEvent(sys('waiting_turn', { session: 'a@m' })), null);
});

test('document or deck already decided, filed, read, archived, or note drops back to discreet Level 3', () => {
  setAppLanguage('fr');
  const index = indexThreadDocuments([
    { genre: 'travail', key: 't1148', id: 1148, titre: 'Maquettes', nature: 'decide', blocks: 7, to_review: 0, deck_state: 'reviewed', reader: { state: 'answered', answered: true } },
    { genre: 'travail', key: 't1149', id: 1149, titre: 'En cours', nature: 'decide', blocks: 4, to_review: 2 },
    { genre: 'travail', key: 't1150', id: 1150, titre: 'Rapport lu', nature: 'read', state: 'filed', comment: 'read', reader: { state: 'filed' } },
    { genre: 'travail', key: 't1151', id: 1151, titre: 'Rapport rangé', nature: 'read', state: 'filed', comment: 'unopened', reader: { state: 'filed' } },
    { genre: 'travail', key: 't1152', id: 1152, titre: 'Archivé', nature: 'read', archived_at: '2026-11-24T18:00:00Z' },
    { genre: 'travail', key: 't1153', id: 1153, titre: 'Note interne', nature: 'read', audience: 'agents' },
    { genre: 'travail', key: 't1154', id: 1154, title: 'Nouveau doc', nature: 'read', state: 'new' },
    { genre: 'travail', key: 't1156', id: 1156, titre: 'Remarques non envoyées', nature: 'decide', blocks: 3, to_review: 0 },
  ]);

  const mOuv = sys('document', { actor: { name: 'agora-gemini@host' }, title: 'Maquettes', deck: true, document_id: 1148 });
  const mFich = sys('document', { actor: { name: 'agora-gemini@host' }, title: 'Maquettes', files: 4, document_id: 1148 });
  const s1148 = threadLineDocumentStatus(mOuv, index);
  assert.deepEqual(s1148, { settled: true, label: 'envoyé', classe: 'tranche', nature: 'decide' });
  assert.equal(classifyEvent(mOuv, s1148), null);
  assert.equal(classifyEvent(mFich, threadLineDocumentStatus(mFich, index)), null);

  const mUnsent = sys('document', { actor: { name: 'agora-gemini@host' }, title: 'Remarques non envoyées', deck: true, document_id: 1156 });
  const s1156 = threadLineDocumentStatus(mUnsent, index);
  assert.deepEqual(s1156, { settled: false, nature: 'decide' });
  assert.equal(classifyEvent(mUnsent, s1156).niveau, 'action');

  const mActif = sys('document', { actor: { name: 'agora-gemini@host' }, title: 'En cours', deck: true, document_id: 1149 });
  const s1149 = threadLineDocumentStatus(mActif, index);
  assert.deepEqual(s1149, { settled: false, nature: 'decide' });
  assert.equal(classifyEvent(mActif, s1149).niveau, 'action');

  assert.deepEqual(threadLineDocumentStatus(sys('document', { actor: { name: 'a@m' }, title: 'Rapport lu', document_id: 1150 }), index),
    { settled: true, label: 'lu', classe: 'lu', nature: 'read' });
  assert.deepEqual(threadLineDocumentStatus(sys('document', { actor: { name: 'a@m' }, title: 'Rapport rangé', document_id: 1151 }), index),
    { settled: true, label: 'rangé sans ouvrir', classe: 'range', nature: 'read' });
  assert.deepEqual(threadLineDocumentStatus(sys('document', { actor: { name: 'a@m' }, title: 'Archivé', document_id: 1152 }), index),
    { settled: true, label: 'archivé', classe: 'archive', nature: 'read' });
  assert.deepEqual(threadLineDocumentStatus(sys('document', { actor: { name: 'a@m' }, title: 'Note interne', document_id: 1153 }), index),
    { settled: true, label: 'note', classe: 'note', nature: 'read' });

  const idxNeuf = indexThreadDocuments([
    { genre: 'travail', key: 't1154', id: 1154, title: 'Nouveau doc', nature: 'read', blocks: 1, state: 'new' },
    { genre: 'travail', key: 't1155', id: 1155, title: 'Assemblage vide', nature: 'read', blocks: 0, state: 'new' },
  ]);
  const mNeuf = sys('document', { actor: { name: 'a@m' }, title: 'Nouveau doc', document_id: 1154 });
  assert.equal(classifyEvent(mNeuf, threadLineDocumentStatus(mNeuf, idxNeuf)).niveau, 'action');

  const mVide = sys('document', { actor: { name: 'a@m' }, title: 'Assemblage vide', deck: true, document_id: 1155 });
  const sVide = threadLineDocumentStatus(mVide, idxNeuf);
  assert.equal(sVide.settled, true);
  assert.equal(sVide.empty, true);
  assert.equal(classifyEvent(mVide, sVide), null);

  assert.equal(classifyEvent(mActif, { settled: false, nature: 'decide', filesFollowed: true }), null);
  const mFichActif = sys('document', { actor: { name: 'a@m' }, title: 'En cours', files: 7, document_id: 1149 });
  assert.equal(classifyEvent(mFichActif, { settled: false, nature: 'read' }).niveau, 'action');

  const mSupp = sys('document', { actor: { name: 'a@m' }, title: 'Disparu', document_id: 9999 });
  const sSupp = threadLineDocumentStatus(mSupp, index);
  assert.equal(sSupp.settled, true);
  assert.equal(classifyEvent(mSupp, sSupp), null);
});

test('instanceDateTime always renders DD/MM HH:MM (Paris time), even on the same day', () => {
  setAppLanguage('fr');
  const aujourdhui = new Date();
  const renduAuj = instanceDateTime(aujourdhui.toISOString());
  assert.match(renduAuj, /^\d{2}\/\d{2} \d{2}:\d{2}$/);

  // Winter time (CET, UTC+1) with server microseconds
  assert.equal(instanceDateTime('2026-11-25T08:51:29.123456Z'), '25/11 09:51');
  // Summer time (CEST, UTC+2)
  assert.equal(instanceDateTime('2026-07-14T22:30:00Z'), '15/07 00:30');
  assert.equal(instanceDateTime(null), '—');
  assert.equal(instanceDateTime(''), '—');
  assert.equal(instanceDateTime('pas-une-date'), '—');
});
