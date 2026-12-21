// the two-door "Participants" window — the pure logic of machines-pure.js (grouping
// of cards, filter, door count, index of spawnable repositories, sentence and
// footer). Neither DOM nor network.
//
// COMMAND (from the repository root):
//   node tests/front/machines/participants-modal-doors.test.mjs

import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL(
  '../../../web/js/machines/machines-pure.js', import.meta.url)));

// -- nomAgent -------------------------------------------------------------------------------

test('agentName: tool is stripped from name, address stays on hover', () => {
  assert.equal(P.agentName({ name: 'demo-ops-zcode', agent_type: 'zcode' }), 'demo-ops');
  assert.equal(P.agentName({ name: 'acme-cloud', agent_type: 'claude-code' }), 'acme-cloud');
  assert.equal(P.agentName({ name: '', handle: 'x@host', agent_type: '' }), 'x@host');
});

// -- cartesInviter / filtrerCartes -------------------------------------------------------

const CARTES = [
  { ref: 'a#1', titre: 'T-513 présentations', sous: 'web-portal · Claude Code',
    depot: 'web-portal', outil: 'Claude Code', machine: 'host', session_id: 1 },
  { ref: 'b#2', titre: 'Conducteur du cycle', sous: 'web-portal · Claude Code',
    depot: 'web-portal', outil: 'Claude Code', machine: 'host', session_id: 2 },
  { ref: 'c', titre: 'Assistant personnel', sous: 'demo-ops · ZCode',
    depot: 'demo-ops', outil: 'ZCode', machine: 'host', session_id: null },
  { ref: 'd#3', titre: 'Expert UX', sous: 'demo-ops · Claude Code',
    depot: 'demo-ops', outil: 'Claude Code', machine: 'host', session_id: 3 },
  { ref: 'emma@host', titre: 'Emma', sous: 'humain', depot: null, outil: null,
    machine: 'host', humain: true, session_id: null },
  { ref: 'e', titre: 'Vagabond', sous: '—', depot: null, outil: 'Cursor',
    machine: 'nomade', session_id: null },
];

test('inviteCards: three groups — live, no-session, humans', () => {
  const g = P.inviteCards(CARTES);
  assert.deepEqual(g.vivantes.map((x) => x.ref), ['d#3', 'b#2', 'a#1']); // by repository, then title
  assert.deepEqual(g.sans.map((x) => x.ref), ['c', 'e']);   // without repository last
  assert.deepEqual(g.humains.map((x) => x.ref), ['emma@host']);
});

test('inviteCards: within a group, sorted by repository then title', () => {
  const g = P.inviteCards([
    { ref: 'x', titre: 'Zébulon', depot: 'zeta', outil: 'ZCode', machine: 'm' },
    { ref: 'y', titre: 'Alpha', depot: 'alpha', outil: 'ZCode', machine: 'm' },
    { ref: 'z', titre: 'Aa', depot: 'alpha', outil: 'ZCode', machine: 'm' },
  ]);
  assert.deepEqual(g.sans.map((c) => c.ref), ['z', 'y', 'x']);
});

test('filterCards: role, repository, tool, machine — accent- and case-insensitive', () => {
  const g = P.inviteCards(CARTES);
  assert.deepEqual(P.filterCards(g, 'présentations').vivantes.map((x) => x.ref), ['a#1']);
  assert.deepEqual(P.filterCards(g, 'WEB-PORTAL').vivantes.map((x) => x.ref), ['b#2', 'a#1']);
  assert.deepEqual(P.filterCards(g, 'zcode').sans.map((x) => x.ref), ['c']);
  assert.deepEqual(P.filterCards(g, 'nomade').sans.map((x) => x.ref), ['e']);
  assert.equal(P.filterCards(g, '').sans.length, 2);
  const ready = { pretes: [{ ref: 'ready', titre: 'Ready' }] };
  assert.deepEqual(P.filterCards(ready, 'read').pretes.map((x) => x.ref), ['ready']);
  assert.deepEqual(P.filterCards(g, 'emma').humains.map((x) => x.ref), ['emma@host']);
  assert.equal(P.filterCards(g, 'rien du tout').vivantes.length, 0);
});

// -- indexDepots -------------------------------------------------------------------------

const OFFRES = [
  { machine: 'host', tool: 'claude-code',
    repository_details: [
      { name: 'web-portal', path: '/home/alice/web-portal', source: 'session', to_approve: false },
      { name: 'demo-ops', path: '/home/alice/demo-ops', source: 'session', to_approve: true },
    ] },
  { machine: 'host', tool: 'zcode', repositories: ['web-portal'] },
  { machine: 'nomade', tool: 'claude-code',
    repository_details: [
      { name: 'web-portal', path: '/x/web-portal', source: 'racine', to_approve: false },
      { name: 'parti', path: '/gone', source: 'racine', to_approve: false, missing: true },
    ] },
];

test('repositoryIndex: one entry per repository, its machines, sorted by name', () => {
  const idx = P.repoIndex(OFFRES);
  assert.deepEqual(idx.depots.map((d) => d.nom), ['demo-ops', 'parti', 'web-portal']);
  const sm = idx.depots.find((d) => d.nom === 'web-portal');
  assert.deepEqual(sm.machines, ['host', 'nomade']);
  assert.equal(sm.chemin, '/home/alice/web-portal');
  assert.equal(sm.manquant, false);
  assert.equal(sm.a_approuver, false);
});

test('repositoryIndex: missing only if all listings are; to approve if any is', () => {
  const idx = P.repoIndex([...OFFRES,
    { machine: 'nomade', tool: 'zcode', repository_details: [{ name: 'parti', missing: false }] }]);
  const parti = idx.depots.find((d) => d.nom === 'parti');
  assert.equal(parti.manquant, false);          // one live listing is enough
  const sc = idx.depots.find((d) => d.nom === 'demo-ops');
  assert.equal(sc.a_approuver, true);
});

test('repositoryIndex: tools per machine, in server order', () => {
  const idx = P.repoIndex(OFFRES);
  assert.deepEqual(idx.outils.get('host'), ['claude-code', 'zcode']);
  assert.deepEqual(idx.outils.get('nomade'), ['claude-code']);
  assert.equal(idx.outils.size, 2);
});

// -- phraseLancement --------------------------------------------------------------------

test('launchSentence: "Une session Claude Code sur host, dans…"', () => {
  assert.equal(P.launchSentence({ outil: 'Claude Code', machine: 'host',
    depot: 'web-portal', role: 'Relecteur du lot' }),
    'Une session Claude Code sur host, dans web-portal, entrera dans le fil comme « Relecteur du lot ».');
});

test('launchSentence: chosen folder, another thread, expected role', () => {
  assert.equal(P.launchSentence({ outil: 'ZCode', machine: 'nomade',
    dossier: '/tmp/essaix', role: 'Essayeur', dansFil: 'ce fil' }),
    'Une session ZCode sur nomade, dans le dossier /tmp/essaix, entrera dans ce fil comme « Essayeur ».');
  assert.equal(P.launchSentence({ outil: 'Cursor', machine: 'host',
    depot: 'forge-demo', role: '  ' }),
    'Une session Cursor sur host, dans forge-demo, entrera dans le fil comme « … ».');
});

test('launchSentence: without repository or folder, nothing to say', () => {
  assert.equal(P.launchSentence({ outil: 'ZCode', machine: 'host', role: 'Rien' }), null);
});

// -- textePied --------------------------------------------------------------------------

test('footerText: on creation without launch, "réveillé à la création"', () => {
  assert.equal(P.footerText({ participants: 1, lancees: 0, creation: true }),
    '1 participant · réveillé à la création');
  assert.equal(P.footerText({ participants: 2, lancees: 0, creation: true }),
    '2 participants · réveillés à la création');
});

test('footerText: with launches, creation and add behave identically', () => {
  assert.equal(P.footerText({ participants: 2, lancees: 1, creation: true }),
    '2 participants · 1 session sera lancée');
  assert.equal(P.footerText({ participants: 3, lancees: 2, creation: false }),
    '3 participants · 2 sessions seront lancées');
});

test('footerText: on add without launch, no "réveillé"; empty, sober', () => {
  assert.equal(P.footerText({ participants: 2, lancees: 0, creation: false }), '2 participants');
  assert.equal(P.footerText({ participants: 0, lancees: 0, creation: true }),
    'aucun participant pour l’instant');
});

// -- repliSansSession (acceptance testing) --------------------------------------------------

test('noSessionFold: collapsed by default, open stays open', () => {
  assert.equal(P.noSessionFold(false, ''), true);
  assert.equal(P.noSessionFold(true, ''), false);
});

test('noSessionFold: non-empty filter expands and searches inside', () => {
  assert.equal(P.noSessionFold(false, 'demo'), false);
  assert.equal(P.noSessionFold(false, '  demo-control  '), false);
  assert.equal(P.noSessionFold(true, 'demo'), false);
});

test('first thread: collapsed only when no thread exists yet (#1039)', () => {
  assert.equal(P.isFirstThread(false), true);
  assert.equal(P.isFirstThread(true), false);
  assert.equal(P.isFirstThread(undefined), false);
  assert.equal(P.isFirstThread(null), false);
});

test('connected machine without offer: line states the machine and what it lacks (#1039)', () => {
  assert.equal(P.connectedMachineBlockerLine([]), null);
  assert.equal(P.connectedMachineBlockerLine(null), null);
  const noAgent = P.connectedMachineBlockerLine([{ machine: 'host-a', reason_code: 'connected_no_agent' }]);
  assert.match(noAgent, /host-a/);
  assert.match(noAgent, /aucun agent/);
  const noTool = P.connectedMachineBlockerLine([{ machine: 'host-b', reason_code: 'connected_no_accepted_tool' }]);
  assert.match(noTool, /host-b/);
  assert.match(noTool, /aucun outil accepté/);
});

test('an agent lent to the team is in its own group, neither a person nor an idle agent', () => {
  const g = P.inviteCards([{ ref: 'dispo:4', titre: 'Atlas', prete: true, humain: false, session_id: null },
    { ref: 'emma', titre: 'Emma', humain: true, session_id: null }]);
  assert.deepEqual(g.pretes.map((x) => x.ref), ['dispo:4']);
  assert.deepEqual(g.humains.map((x) => x.ref), ['emma']);
  assert.equal(g.sans.length, 0);
});
