import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const P = await import(fileURLToPath(new URL('../../../web/js/machines/machines-cards-pure.ts', import.meta.url)));

const session = (id, repo, atWork = true, tool = 'codex') => ({ session_id: id, repo, atWork, agent_type: tool, role: `role ${id}` });

test('up to three sessions are named one by one, from four they are counted by project', () => {
  const three = P.workOf([session(3, 'a'), session(1, 'b', false), session(2, 'a')], null);
  assert.deepEqual(three.sessions.map((row) => [row.title, row.working]), [['role 1', false], ['role 2', true], ['role 3', true]]);
  assert.deepEqual(three.projects, []);
  const four = P.workOf([session(1, 'a'), session(2, 'a'), session(3, 'b'), session(4, 'b', false)], null);
  assert.deepEqual(four.sessions, []);
  assert.deepEqual(four.projects.map((row) => [row.name, row.working, row.resting]), [['a', 2, 0], ['b', 1, 1]]);
});

test('three projects have a row each; from four, the third row adds up the others', () => {
  const three = P.workOf([session(1, 'c'), session(2, 'b'), session(3, 'a'), session(4, 'a')], null);
  assert.deepEqual(three.projects.map((row) => row.name), ['a', 'b', 'c']);
  const four = P.workOf([session(1, 'd'), session(2, 'c', true, 'pi'), session(3, 'b'), session(4, 'a'), session(5, 'a')], null);
  assert.deepEqual(four.projects.map((row) => [row.name, row.others, row.working]), [['a', 0, 2], ['b', 0, 1], [null, 2, 2]]);
  assert.deepEqual(four.projects[2].tools.sort(), ['codex', 'pi']);
});

test('projects are ordered by open sessions then name, never by who is at work', () => {
  const sessions = (first) => [session(1, 'beta', first), session(2, 'alpha', false), session(3, 'gamma'), session(4, 'gamma')];
  for (const first of [true, false]) {
    assert.deepEqual(P.workOf(sessions(first), null).projects.map((row) => row.name), ['gamma', 'alpha', 'beta']);
  }
});

test('all at rest, no session, and the activity measure deciding over the session state', () => {
  assert.equal(P.workOf([session(1, 'a', false)], null).working, 0);
  assert.deepEqual(P.workOf([], null), { sessions: [], projects: [], total: 0, working: 0 });
  const marks = new Map([[1, { working: false, since: '5 min' }], [2, { working: true, since: '42 min' }]]);
  const rows = P.workOf([session(1, 'a'), session(2, 'a', false)], marks).sessions;
  assert.deepEqual(rows.map((row) => [row.working, row.since]), [[false, null], [true, '42 min']]);
});

test('a bar has one segment per project up to twelve, then is filled in proportion', () => {
  assert.deepEqual(P.barOf(2, 1, 5).segments.map((part) => part.state), ['on', 'on', 'new', 'off', 'off']);
  assert.equal(P.barOf(12, 0, 12).joined, false);
  assert.deepEqual(P.barOf(10, 1, 13), { joined: true, segments: [{ state: 'on', grow: 10 }, { state: 'new', grow: 1 }, { state: 'off', grow: 2 }] });
});

test('a right the server could not read is unknown, never shown as closed', () => {
  assert.equal(P.launchRight({}).key, 'machines.card_launch_unknown');
  assert.equal(P.launchRight({}).known, false);
  assert.equal(P.newProjectsRight({}).key, 'machines.card_new_unknown');
});

test('the launch sentence and its bar read the same server numbers', () => {
  const some = P.launchRight({ launch_state: 'some', launchable_projects: 1, counted_projects: 3,
    repositories: [{ launch_state: 'to_approve' }, { launch_state: 'excluded' }] });
  assert.deepEqual([some.key, some.count, some.vars], ['machines.card_launch_some', 1, { total: 3 }]);
  assert.deepEqual(some.bar.segments.map((part) => part.state), ['on', 'new', 'off']);
  assert.equal(P.launchRight({ launch_state: 'all', launchable_projects: 2, counted_projects: 2 }).key, 'machines.card_launch_all');
  assert.equal(P.launchRight({ launch_state: 'none', counted_projects: 0 }).key, 'machines.card_launch_empty');
  assert.equal(P.newProjectsRight({ new_projects_state: 'some', trusted_folders: 1, counted_folders: 2 }).bar.segments.length, 2);
});

test('machines that wait come first, then the others that are on, then those that are off', () => {
  const cards = [['off', 'away', 2], ['calm', 'live', 0], ['waiting', 'live', 1]];
  const ordered = P.orderCards(cards.map(([name, health, decisions]) => ({ name, health, decisions })), (card) => card.decisions);
  assert.deepEqual(ordered.map((card) => card.name), ['waiting', 'calm', 'off']);
  const tied = P.orderCards([{ name: 'b', health: 'live' }, { name: 'a', health: 'live' }], () => 0);
  assert.deepEqual(tied.map((card) => card.name), ['b', 'a']);
});

test('each column keeps its cards: the next one goes under the shorter column', () => {
  const [left, right] = P.splitColumns(['portable', 'atelier', 'serveur', 'studio'],
    (name) => ({ portable: 400, atelier: 320, serveur: 240, studio: 250 })[name]);
  assert.deepEqual([left, right], [['portable', 'studio'], ['atelier', 'serveur']]);
});

test('bold words come from the catalogue, and the first newer version is announced', () => {
  assert.deepEqual(P.emphasisParts('a **b** c'), [{ text: 'a ', strong: false }, { text: 'b', strong: true }, { text: ' c', strong: false }]);
  assert.deepEqual(P.updateOf([{ tool: 'pi', version: '1', available_version: '1' }, { tool: 'codex', version: '1', available_version: '2' }]),
    { tool: 'codex', version: '2' });
});

test('unfolding a right closes the one already open on that machine, and a second click folds it', () => {
  assert.deepEqual(P.toggledRight({ 2: 'new' }, 1, 'launch'), { 1: 'launch', 2: 'new' });
  assert.deepEqual(P.toggledRight({ 1: 'launch', 2: 'new' }, 1, 'new'), { 1: 'new', 2: 'new' });
  assert.deepEqual(P.toggledRight({ 1: 'new', 2: 'new' }, 1, 'new'), { 2: 'new' });
});

test('an unfolded list keeps its rows in place and leaves out what was dismissed or has gone', () => {
  const repos = [
    { key: 'c', name: 'c' }, { key: 'b', name: 'b', launch_state: 'to_approve' }, { key: 'a', name: 'a', checked: true },
    { key: 'x', name: 'x', ignored: true }, { key: 'y', name: 'y', missing: true },
  ];
  assert.deepEqual(P.listedProjects(repos, undefined).map((repo) => repo.key), ['a', 'b', 'c']);
  assert.deepEqual(P.listedProjects(repos, ['c', 'b', 'a']).map((repo) => repo.key), ['c', 'b', 'a']);
});

test('the address of an opened machine reads back to its id', () => {
  assert.deepEqual(P.openedTarget(['m', '12']), { machine: '12' });
  assert.equal(P.openedPath(12), '/machines/m/12');
  assert.equal(P.openedTarget(['tools']), null);
  assert.equal(P.openedTarget(['m', '%']), null);
});
