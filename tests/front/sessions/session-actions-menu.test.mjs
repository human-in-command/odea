// Pure unit tests: coherent session actions — the full ⋯ menu everywhere (items
// without object greyed with their reason, never absent), "Quitter ce fil" in the ⋯
// of one's own pill, the requested end read from the server, orphan sessions offered
// when closing a thread, the thread where to add a session, the existing 1:1
// (session-actions-pure.js: neither DOM nor network). "Changer l'effort…" in the same
// menu — active for zcode on the fly, greyed with its reason for the families that
// cannot (claude: at spawn; cursor: through the model), a closed session, a change
// already requested.
//
// COMMAND (from the repository root):
//   node --test tests/front/sessions/session-actions-menu.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL(
  '../../../web/js/sessions/session-actions-pure.js', import.meta.url)));

const f = () => {};
const session = (x) => ({ id: 10, code: 'bobaj', handle: 'nexus-claude@host', ended_at: null,
  tool: 'zcode', hot_effort: true, requested_effort: null,
  end: { mode: 'process', via: 'lancement' }, threads: { open: [], closed: [] }, handoff: null, ...x });
const tous = { openThread: f, addToThread: f, renommer: f, effort: f, relayer: f, passation: f,
  bienvenue: f, retirer: f, terminer: f };
const labels = (items) => items.filter((i) => i !== '-').map((i) => i.label);
const item = (items, debut) => items.find((i) => i !== '-' && i.label.startsWith(debut));

// -- C1: the full menu, the same everywhere ---------------------------------------------

const ORDRE = ['Ouvrir un fil avec elle…', 'Ajouter à un fil…', 'Renommer la session…',
  'Changer l’effort…', 'Passer le relais…', 'Ce que l’agent a lu', 'Retirer de ce fil',
  'Terminer la session…'];

test('full menu: same verbs in the same order, with or without thread', () => {
  assert.deepEqual(labels(P.sessionItems(session(), tous)), ORDRE);
  const horsFil = P.sessionItems(session(), { ...tous, retirer: null });
  assert.deepEqual(labels(horsFil), ORDRE);
  const r = item(horsFil, 'Retirer');
  assert.equal(r.desactive, true);
  assert.match(r.aide, /depuis le fil/);
});

test('a separator before End, never at the top', () => {
  const items = P.sessionItems(session(), tous);
  assert.equal(items[items.length - 2], '-');
  assert.notEqual(items[0], '-');
});

test('ended session: everything disabled with its reason (except removing from thread), no more "Resume"', () => {
  const items = P.sessionItems(session({ ended_at: '2026-10-09T10:00:00Z',
    end: { mode: 'none', reason_code: 'session_ended' } }), tous);
  assert.deepEqual(labels(items), ORDRE);
  assert.equal(item(items, 'Retirer').desactive, false);
  // the welcome sheet of an ended session stays readable (its record is kept).
  assert.equal(item(items, 'Ce que l’agent a lu').desactive, false);
  for (const i of items) {
    if (i === '-' || i.label === 'Retirer de ce fil' || i.label.startsWith('Ce que l’agent a lu')) continue;
    assert.equal(i.desactive, true, i.label);
    assert.ok(i.aide, i.label);
  }
  assert.ok(!labels(items).some((l) => /Reprendre/.test(l)));
  assert.match(item(items, 'Terminer').aide, /déjà terminée/);
});

test('no "Request compact" anywhere anymore', () => {
  const items = P.sessionItems(session({ metrics: { context_used: 1 } }), { ...tous, compacter: f });
  assert.ok(!labels(items).some((l) => /ompact/.test(l)));
});

test('session without code: Rename disabled with reason', () => {
  const r = item(P.sessionItems(session({ code: null }), tous), 'Renommer');
  assert.equal(r.desactive, true);
  assert.match(r.aide, /code/);
});

test('session unknown to view (null): handoff, add, effort and end disabled', () => {
  const items = P.sessionItems(null, tous);
  assert.deepEqual(labels(items), ORDRE);
  for (const l of ['Ajouter', 'Changer', 'Passer', 'Terminer']) assert.equal(item(items, l).desactive, true, l);
  assert.match(item(items, 'Changer').aide, /inconnue de la vue/);
  assert.equal(item(items, 'Retirer').desactive, false);
});

test('handoff in progress: handoff item keeps its state label, disabled', () => {
  const items = P.sessionItems(session({ handoff: { id: 5, state: 'handoff_note' } }), tous);
  assert.equal(item(items, 'Relais en cours').desactive, true);
});

test('handoff note deposited: "Read handoff" added after handoff', () => {
  const items = P.sessionItems(session({ handoff: { id: 5, state: 'done', has_note: true, successor: { name: 'b#x' } } }), tous);
  const ls = labels(items);
  assert.equal(ls.indexOf('Lire la passation'), ls.indexOf('Relayée') + 1);
  assert.match(item(items, 'Lire').aide, /relevée par b#x/);
});

test('missing action disables the item instead of removing it', () => {
  const items = P.sessionItems(session(), { terminer: f });
  assert.deepEqual(labels(items), ORDRE);
  assert.equal(item(items, 'Ouvrir').desactive, true);
  assert.equal(item(items, 'Terminer').desactive, false);
});

// -- changing the effort ---------------------------------------------------------------

test('change effort: active live (zcode), help says "applied on next turn"', () => {
  const e = item(P.sessionItems(session(), tous), 'Changer');
  assert.equal(e.desactive, false);
  assert.match(e.aide, /prochain tour/);
});

test('change effort: disabled for claude-code — set at spawn, handoff carries it', () => {
  const e = item(P.sessionItems(session({ tool: 'claude-code', hot_effort: false }), tous), 'Changer');
  assert.equal(e.desactive, true);
  assert.match(e.aide, /se pose à son lancement/);
  assert.match(e.aide, /relève le reprend tel quel/);
});

test('change effort: disabled for cursor — level belongs to spawn model', () => {
  const e = item(P.sessionItems(session({ tool: 'cursor-agent', hot_effort: false }), tous), 'Changer');
  assert.equal(e.desactive, true);
  assert.match(e.aide, /tient au modèle choisi au lancement/);
});

test('change effort: disabled when a change is already pending', () => {
  const e = item(P.sessionItems(session({ requested_effort: { action: 9, state: 'requested' } }), tous), 'Changer');
  assert.equal(e.desactive, true);
  assert.match(e.aide, /changement déjà demandé/);
});

test('change effort: without action in ctx (and eligible), disabled "unavailable here"', () => {
  const e = item(P.sessionItems(session(), { ...tous, effort: null }), 'Changer');
  assert.equal(e.desactive, true);
  assert.equal(e.aide, 'indisponible ici');
});

// -- C8: the line of the whole agent ----------------------------------------------------

test('"agent" row: only Remove is active, and it states it removes all its sessions', () => {
  const items = P.sessionItems(null, { agent: true, retirer: f });
  assert.deepEqual(labels(items), ORDRE);
  for (const i of items) {
    if (i === '-' || i.label === 'Retirer de ce fil') continue;
    assert.equal(i.desactive, true, i.label);
    assert.match(i.aide, /agent entier/, i.label);
  }
  const r = item(items, 'Retirer');
  assert.equal(r.desactive, false);
  assert.match(r.aide, /toutes ses sessions/);
});

// -- C4: the requested end, read from the server -----------------------------------------

test('end requested: End disabled, "fin demandée", without "impossible"', () => {
  const s = session({ requested_end: { action: 7, at: '2026-10-09T18:00:00Z', state: 'requested' } });
  const e = P.endEffect(s);
  assert.equal(e.actif, false);
  assert.equal(e.mode, 'requested');
  const t = item(P.sessionItems(s, tous), 'Terminer');
  assert.equal(t.desactive, true);
  assert.match(t.aide, /déjà demandée/);
  assert.doesNotMatch(t.aide, /impossible/);
  assert.equal(P.endText(e), e.long);
});

test('end requested: handoff is also disabled', () => {
  const s = session({ requested_end: { action: 7, state: 'in_progress' } });
  const r = item(P.sessionItems(s, tous), 'Passer');
  assert.equal(r.desactive, true);
  assert.match(r.aide, /fin déjà demandée/);
});

test('end impossible: cause is a server code, wording is written here', () => {
  const finie = P.endEffect(session({ end: { mode: 'none', reason_code: 'session_ended' } }));
  assert.equal(P.endText(finie), 'impossible : la session est déjà terminée');
  const autre = P.endEffect(session({ end: { mode: 'none', reason_code: 'inconnu' } }));
  assert.equal(P.endText(autre), 'impossible : fin impossible');
  const muet = P.endEffect(session({ end: { mode: 'none' } }));
  assert.equal(P.endText(muet), 'impossible : fin impossible');
});

test('endEffect: it leaves only threads under its own name', () => {
  const s = session({ threads: { open: [
    { id: 1, sujet: 'a', participating: true, by_session: true },
    { id: 2, sujet: 'b', participating: true, by_session: false },
    { id: 3, sujet: 'c', participating: false } ], closed: [] } });
  assert.match(P.endEffect(s).long, /quittera 1 fil ouvert$/);
  assert.equal(P.openThreads(s).length, 2);
});

// -- #1000: a sleeping session is ended, a finished one is not ---------------------------

test('hibernated session: End remains possible, server says so', () => {
  const s = session({ ended_at: '2026-12-17T09:00:00Z',
    end: { mode: 'odea_only', reason_code: 'session_asleep' } });
  const e = P.endEffect(s);
  assert.equal(e.actif, true);
  assert.equal(e.mode, 'odea_only');
  assert.doesNotMatch(P.endText(e), /déjà terminée/);
});

test('hibernated session: "End" stays active in menu, disabled on ended session', () => {
  const veille = item(P.sessionItems(session({ ended_at: '2026-12-17T09:00:00Z',
    end: { mode: 'odea_only', reason_code: 'session_asleep' } }), tous), 'Terminer');
  assert.equal(veille.desactive, false);
  const finie = item(P.sessionItems(session({ ended_at: '2026-12-17T09:00:00Z',
    end: { mode: 'none', reason_code: 'session_ended' } }), tous), 'Terminer');
  assert.equal(finie.desactive, true);
  assert.match(finie.aide, /déjà terminée/);
});

test('hibernated session: cause says "hibernée", never "terminée"', () => {
  const veille = P.sessionItems(session({ ended_at: '2026-12-17T09:00:00Z',
    handoff: { id: 3, state: 'hibernated' } }), tous);
  assert.match(item(veille, 'Ouvrir').aide, /hibernée, réveillée par un message/);
  assert.doesNotMatch(item(veille, 'Ouvrir').aide, /session terminée/);
  // a truly ended session keeps its wording
  const finie = P.sessionItems(session({ ended_at: '2026-12-17T09:00:00Z' }), tous);
  assert.match(item(finie, 'Ouvrir').aide, /session terminée/);
});

test('ended session: nothing ends it, server cause is stated', () => {
  const s = session({ ended_at: '2026-12-17T09:00:00Z',
    end: { mode: 'none', reason_code: 'session_ended' } });
  const e = P.endEffect(s);
  assert.equal(e.actif, false);
  assert.equal(P.endText(e), 'impossible : la session est déjà terminée');
  assert.equal(P.canEndEffect(e), false);
});

test('canEndEffect reads actif from endEffect and stays false when null or ended', () => {
  assert.equal(P.canEndEffect(null), false);
  assert.equal(P.canEndEffect(P.endEffect(session({ end: { mode: 'process' } }))), true);
  assert.equal(P.canEndEffect(P.endEffect(session({ end: { mode: 'odea_only' } }))), true);
  assert.equal(P.canEndEffect(P.endEffect(session({ requested_end: { id: 1 } }))), false);
});

// -- C3: orphan sessions when closing a thread ------------------------------------------

const fil = { id: 88, participants: [
  { agent_type: 'human', handle: 'emma', session_id: null },
  { agent_type: 'claude-code', handle: 'nexus-claude@host', session_id: 10 },
  { agent_type: 'claude-code', handle: 'nexus-claude@host', session_id: 11 },
  { agent_type: 'claude-code', handle: 'lien-claude@host', session_id: 12 },
  { agent_type: 'claude-code', handle: 'source-claude@host', session_id: null },
  { agent_type: 'claude-code', handle: 'glm@host', session_id: 14 },
] };
const dans = (...ids) => ({ open: ids.map((id) => ({ id, sujet: `f${id}`, participating: true, by_session: true })), closed: [] });

test('orphans: without another open thread, offered; in another open thread, never', () => {
  const sessions = [
    session({ id: 10, threads: dans(88) }),                             // only this thread: orphan
    session({ id: 11, threads: dans(88, 90) }),                         // also in 90: no
    session({ id: 12, handle: 'lien-claude@host', threads: dans() }),  // thread already closed (re-read afterwards): orphan
    session({ id: 13, handle: 'source-claude@host', threads: dans(88) }), // through the line of its agent: orphan
    session({ id: 15, handle: 'source-claude@host', threads: dans(91) }), // agent line, but elsewhere too
    session({ id: 14, handle: 'glm@host', ended_at: '2026-10-09T10:00:00Z', threads: dans() }), // ended
    session({ id: 20, handle: 'autre@host', threads: dans() }),        // not of this thread
  ];
  assert.deepEqual(P.orphanSessions(fil, sessions).map((s) => s.id), [10, 12, 13]);
});

test('orphans: an open thread where it participates via its agent row keeps it', () => {
  const s = session({ id: 10, threads: { open: [
    { id: 88, sujet: 'x', participating: true, by_session: true },
    { id: 95, sujet: 'y', participating: true, by_session: false }], closed: [] } });
  assert.deepEqual(P.orphanSessions(fil, [s]), []);
});

test('orphans: a thread where it only wrote does not keep it', () => {
  const s = session({ id: 10, threads: { open: [
    { id: 88, sujet: 'x', participating: true }, { id: 95, sujet: 'y', participating: false }], closed: [] } });
  assert.deepEqual(P.orphanSessions(fil, [s]).map((x) => x.id), [10]);
});

test('orphans: nothing without thread or sessions', () => {
  assert.deepEqual(P.orphanSessions(null, []), []);
  assert.deepEqual(P.orphanSessions(fil, null), []);
});

test('checked end: only checked and endable sessions leave', () => {
  const a = session({ id: 10 });
  const b = session({ id: 12, end: { mode: 'none', reason_code: 'session_ended' } });
  const c = session({ id: 13, requested_end: { action: 1 } });
  const d = session({ id: 16 });
  assert.deepEqual(P.toTerminate([a, b, c, d], new Set([10, 12, 13])).map((s) => s.id), [10]);
  assert.deepEqual(P.toTerminate([a, b, c, d], new Set()), []);
});

// -- C1: add to a thread, open a thread with it ------------------------------------------

const fils = [
  { id: 90, subject: 'Ancien', state: 'open', last_activity_at: '2026-10-08T10:00:00Z', participants: [] },
  { id: 91, subject: 'Récent', state: 'open', last_activity_at: '2026-10-09T10:00:00Z', participants: [] },
  { id: 92, subject: 'Déjà', state: 'open', last_activity_at: '2026-10-09T11:00:00Z', participants: [] },
  { id: 93, subject: 'Clos', state: 'ferme', last_activity_at: '2026-10-09T12:00:00Z', participants: [] },
  { id: 94, subject: 'Par code', state: 'open', last_activity_at: '2026-10-09T09:00:00Z',
    participants: [{ agent_type: 'claude-code', handle: 'nexus-claude@host', session_code: 'bobaj' }] },
];

test('threads to add it to: open, excluding those it is already in, most recent first', () => {
  const s = session({ threads: dans(92) });
  assert.deepEqual(P.addableThreads(fils, s).map((x) => x.id), [91, 90]);
  assert.deepEqual(P.addableThreads(null, s), []);
});

test('reference of session to add: handle#code', () => {
  assert.equal(P.refSession(session()), 'nexus-claude@host#bobaj');
  assert.equal(P.refSession({ handle: 'x@y' }), null);
});

test('existing 1:1: the human and this session only', () => {
  const ts = [
    { id: 1, participants: [{ agent_type: 'human' }, { agent_type: 'claude-code', handle: 'a@s', session_code: 'zzzzz' }] },
    { id: 2, participants: [{ agent_type: 'human' }, { agent_type: 'claude-code', handle: 'a@s', session_code: 'bobaj' },
      { agent_type: 'claude-code', handle: 'b@s', session_code: 'q' }] },
    { id: 3, participants: [{ agent_type: 'human' }, { agent_type: 'claude-code', handle: 'a@s', session_code: 'bobaj' }] },
  ];
  assert.equal(P.oneToOneThread(ts, 'a@s', 'bobaj').id, 3);
  assert.equal(P.oneToOneThread(ts, 'a@s', 'nope'), null);
});

// -- C2: Quitter ce fil in the ⋯ of one's own pill ----------------------------------------------

test('Leave: on my pill only, never on someone else’s', () => {
  assert.equal(P.isMyLine({ id: 1, scope: 'personnel' }, { agent_type: 'human', handle: 'emma' }), true);
  assert.equal(P.isMyLine({ id: 1, scope: 'team', me_participant: true }, { agent_type: 'human', handle: 'emma' }), true);
  assert.equal(P.isMyLine({ id: 1, scope: 'team', me_participant: true }, { agent_type: 'human', handle: null, external: true }), false);
  assert.equal(P.isMyLine({ id: 1, scope: 'team', me_participant: false }, { agent_type: 'human', handle: 'emma' }), false);
  assert.equal(P.isMyLine({ id: 1, scope: 'personnel' }, { agent_type: 'claude-code', handle: 'x' }), false);
  // (G4): someone else's (masked) human is not me, even outside a team.
  assert.equal(P.isMyLine({ id: 1, scope: 'personnel' }, { agent_type: 'human', handle: null, external: true }), false);
});

test('Leave: single active item stating effect; disabled in archive', () => {
  const [q] = P.humanItems({ state: 'open' }, f);
  assert.equal(q.label, 'Quitter ce fil');
  assert.equal(q.danger, true);
  assert.equal(q.desactive, false);
  assert.match(q.aide, /plus réveillé/);
  const [a] = P.humanItems({ state: 'archived' }, f);
  assert.equal(a.desactive, true);
});
