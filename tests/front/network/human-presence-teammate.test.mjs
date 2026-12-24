// Human teammate presence (online / recent / offline) and golden human-to-thread links in the
// 3D Network view: i18n parity, formatting, thread links, teammate collection, tooltip/card
// presence rendering, and compass orientation.
//
// COMMAND (from the repository root):
//   node --test tests/front/network/human-presence-teammate.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { installFakeDom } from './network-test-helpers.mjs';

const js = (f) => fileURLToPath(new URL(`../../../web/js/${f}`, import.meta.url));
const I = await import(js('i18n/i18n-pure.js'));
const P = await import(js('participants/human-presence-pure.js'));
const G = await import(js('network/network-g5-pure.js'));
const S = await import(js('threads/share-pure.js'));

test('presence i18n keys exist in French and English', () => {
  for (const k of ['hp.online', 'hp.recent', 'hp.offline', 'hp.never']) {
    assert.ok(I.DICT.fr[k], `fr ${k}`);
    assert.ok(I.DICT.en[k], `en ${k}`);
  }
  assert.equal(I.translate('fr', 'hp.online'), 'En ligne');
  assert.equal(I.translate('en', 'hp.online'), 'Online');
  assert.equal(I.translate('fr', 'hp.offline'), 'Hors ligne');
  assert.equal(I.translate('en', 'hp.offline'), 'Offline');
});

test('humanPresenceLine formats online / recent / offline / never in both languages', () => {
  I.setAppLanguage('en');
  assert.equal(P.humanPresenceLine(null), null);
  assert.deepEqual(P.humanPresenceLine({ state: 'online', since_s: 5, online: true }), { etat: 'online', texte: 'Online' });
  assert.equal(P.humanPresenceLine({ state: 'recent', since_s: 720 }).texte, 'Seen 12 min ago');
  assert.equal(P.humanPresenceLine({ state: 'recent', since_s: 7300 }).texte, 'Seen 2 h ago');
  assert.equal(P.humanPresenceLine({ state: 'offline', last_seen_at: '2026-12-01T00:00:00Z' }).texte, 'Offline');
  assert.equal(P.humanPresenceLine({ state: 'offline', last_seen_at: null }).texte, 'Never seen');
  I.setAppLanguage('fr');
  assert.equal(P.humanPresenceLine({ state: 'online' }).texte, 'En ligne');
  assert.equal(P.humanPresenceLine({ state: 'recent', since_s: 720 }).texte, 'Vu il y a 12 min');
  assert.equal(P.humanPresenceLine({ state: 'offline', last_seen_at: 'x' }).texte, 'Hors ligne');
});

test('halo is gold-pulsing only while online', () => {
  assert.equal(P.presenceHaloOpacity(null, 1), 0);
  assert.equal(P.presenceHaloOpacity({ state: 'recent' }, 1), 0);
  assert.ok(P.presenceHaloOpacity({ state: 'online', online: true }, 1) > 0.09);
});

test('share model carries member presence to the teammate', () => {
  const m = S.collectB2SharingModel({
    sharing: { active: true },
    teams: [{ id: 1, name: 'T', is_default: false, members: [
      { user_id: 2, display_name: 'Peer Two', has_machine: false, presence: { state: 'online', since_s: 3 } },
    ] }],
  }, [], []);
  assert.equal(m.peers[0].userId, 2);
  assert.equal(m.peers[0].presence.state, 'online');
});

test('humanThreadIdsByUser links a teammate to every thread they joined, without agents', () => {
  const map = P.humanThreadIdsByUser([
    { id: 10, human_participants: [{ user_id: 2 }, { user_id: 3 }] },
    { id: 11, human_participants: [{ user_id: 2 }] },
    { id: 12, human_participants: [] },
  ]);
  assert.deepEqual([...map.get(2)].sort(), [10, 11]);
  assert.deepEqual([...map.get(3)], [10]);
});

test('a human-only teammate is oriented next to their shared thread', () => {
  const angularDistance = (a, b) => Math.abs(Math.atan2(Math.sin(a - b), Math.cos(a - b)));
  const d = G.layoutG5({
    sessions: [
      { id: 's:r1', repo: 'repo-east', working: true, pct: 50, isMine: true },
      { id: 's:r2', repo: 'repo-west', working: true, pct: 40, isMine: true },
    ],
    threads: [
      { id: 't:1', msgs: 10, members: ['s:r1'], human: false, shared: true, teamId: 10 },
      { id: 't:2', msgs: 8, members: ['s:r2'], human: true, shared: true, teamId: 20 },
    ],
    humans: [
      { id: 'h:me', invite: false, teammate: false },
      { id: 'h:peer-2', invite: false, teammate: true, peerName: 'Peer Two', threads: ['t:2'] },
    ],
    sharing: { teams: [
      { id: 10, name: 'A', peers: [] },
      { id: 20, name: 'B', peers: [{ handle: 'peer-2', name: 'Peer Two', hasMachine: false }] },
    ], standalonePeers: [], organization: { name: 'Org' } },
  });
  const il = d.islands.find((i) => i.repo === 'repo-west');
  const sat = d.b2.satellites.find((s) => s.name === 'Peer Two');
  assert.ok(angularDistance(sat.angle, Math.atan2(il.z, il.x)) < 0.45);
});

test('collectTeammates, showTipNode, and peopleCard wire teammate thread links and presence', async () => {
  const env = installFakeDom();
  try {
    env.mountNetworkDom();
    const { collectTeammates } = await import(js('network/network-update-read.js'));
    const { showTipNode } = await import(js('network/network-tips.js'));
    const { peopleCard } = await import(js('participants/participants.js'));
    I.setAppLanguage('en');

    const existingHuman = { handle: 'alice@box', name: 'Alice', display_name: 'Alice', is_me: false };
    const ov = {
      sharing: { active: true },
      teams: [{
        id: 1,
        name: 'Core',
        organization_name: 'Org',
        is_default: false,
        members: [
          { user_id: 2, display_name: 'Alice', handle: 'alice@box', has_machine: true, presence: { state: 'online', since_s: 2, online: true } },
          { user_id: 3, display_name: 'Bob', handle: 'bob@box', has_machine: false, presence: { state: 'recent', since_s: 600 } },
        ],
      }],
    };
    const threadList = [
      { id: 10, human_participants: [{ user_id: 2 }, { user_id: 3 }] },
      { id: 11, human_participants: [{ user_id: 3 }] },
    ];
    const collected = collectTeammates({
      ov,
      layers: { projects: true, teams: true, organization: true, sharedOnly: false },
      sessions: [],
      threadList,
      humans: [existingHuman],
    });
    assert.deepEqual(existingHuman.teamThreadIds, [10]);
    assert.deepEqual([...collected.teammateThreadsByHandle.get('alice@box')], [10]);
    assert.equal(collected.teammates.length, 1);
    assert.equal(collected.teammates[0].name, 'Bob');
    assert.deepEqual(collected.teammates[0].teamThreadIds.sort(), [10, 11]);
    assert.equal(collected.teammates[0].presence.state, 'recent');

    showTipNode({
      humain: { name: 'Bob', display_name: 'Bob' },
      teammate: true,
      teams: [{ id: 1, name: 'Core' }],
      presence: { state: 'online', since_s: 4, online: true },
    });
    const tip = env.doc.querySelector('#gtip');
    assert.equal(tip.hidden, false);
    const presTip = tip.querySelector('.tt-presence.tt-presence-online');
    assert.ok(presTip, 'teammate tooltip renders online presence');
    assert.equal(presTip.textContent, 'Online');

    const card = peopleCard({
      id: 10,
      state: 'open',
      participants: [
        { handle: 'bob@box', display_name: 'Bob', agent_type: 'human', is_me: false, presence: { state: 'online', since_s: 4, online: true } },
      ],
      sessions: [],
    }, new Map());
    assert.ok(card.textContent.includes('Online'), 'participants card renders human presence');
  } finally {
    env.restore();
  }
});

test('main human, teammates and external guests share the exact same elevation', () => {
  const base = {
    sessions: [{ id: 's:r1', repo: 'repo-east', working: true, pct: 50, isMine: true }],
    threads: [{ id: 't:1', msgs: 10, members: ['s:r1'], human: true, shared: true, teamId: 10 }],
  };
  const humans = [
    { id: 'h:me', invite: false, teammate: false },
    { id: 'h:peer-2', invite: false, teammate: true, peerName: 'Peer Two', threads: ['t:1'] },
    { id: 'h:guest', invite: true, teammate: false, threads: ['t:1'] },
    { id: 'h:free', invite: true, teammate: false, threads: [] },
  ];
  const sharing = { teams: [{ id: 10, name: 'A', peers: [{ handle: 'peer-2', name: 'Peer Two', hasMachine: false }] }],
    standalonePeers: [], organization: { name: 'Org' } };
  for (const entry of [{ ...base, humans, sharing }, { ...base, humans }]) {
    const d = G.layoutG5(entry);
    const me = d.humans.get('h:me');
    for (const id of ['h:peer-2', 'h:guest', 'h:free']) {
      const p = d.humans.get(id);
      if (p) assert.equal(p.y, me.y, `${id} elevation`);
    }
    assert.equal(d.humans.get('h:guest').y, G.G5.humanHeight);
  }
});
