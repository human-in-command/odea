import test from 'node:test';
import assert from 'node:assert/strict';

const load = (path) => import(new URL(`../../../web/js/network/${path}`, import.meta.url));
const { layoutG5 } = await load('network-g5-pure.ts');
const { mendProjects } = await load('network-circuit-project-tidy-pure.ts');

const FIRST = [['atlas', 14], ['boreal', 10], ['cedar', 7], ['delta', 5], ['ember', 4]];
const REACH = 120;

function draws(seed) {
  let state = seed;
  return (size) => {
    state = (Math.imul(state, 1664525) + 1013904223) >>> 0;
    return Math.floor(state / 4294967296 * size);
  };
}

function replay(seed) {
  const pick = draws(seed), ways = [];
  let sessions = [], shared = [], seats = null, count = 0;
  const join = (repo) => {
    const peers = sessions.filter((one) => one.repo === repo), code = `${repo}${count += 1}`;
    sessions = [...sessions, { id: `s:${code}`, code, chain: code, repo, launcher: peers.length ? peers[pick(4) ? 0 : pick(peers.length)].code : null, started: count, isMine: true, pct: 20 }];
  };
  const nets = () => {
    const here = new Set(sessions.map(({ id }) => id));
    const launched = sessions.map(({ id, launcher }) => ({ id: `l:${id}`, ends: [id, `s:${launcher}`] }));
    return [...launched, ...shared].filter(({ ends }) => ends.every((end) => here.has(end)));
  };
  const draw = () => { ({ seats } = layoutG5({ sessions, threads: [], humans: [{ id: 'h:me' }] }, { nets: nets(), ...(seats && { seats }) })); };
  const tidy = () => {
    for (const { repo, name, to } of mendProjects({ repos: [...seats.keys()], sessions, seats, nets: nets(), human: 'h:me' })) {
      const ground = seats.get(repo), was = ground.seats.get(name);
      ways.push(Math.hypot(to.x - was.x, to.z - was.z));
      ground.seats.set(name, { ...was, ...to });
    }
    draw();
  };
  for (const [repo, size] of FIRST) for (let i = 0; i < size; i++) join(repo);
  draw();
  for (let i = 0; i < 24; i++) {
    const what = pick(3), one = sessions[pick(sessions.length)], other = sessions[pick(sessions.length)];
    if (what === 0) join(one.repo);
    else if (what === 1) sessions = sessions.filter(({ id, launcher }) => id !== one.id || sessions.some((kid) => kid.launcher === one.code) || !launcher);
    else if (one !== other) shared = [...shared, { id: `t:${i}`, ends: [one.id, other.id] }];
    draw();
    tidy();
  }
  return ways;
}

test('in a view that has already lived, the tidying never sends a tower far away', () => {
  const ways = [1, 2, 3].flatMap(replay);
  assert.ok(ways.length > 0, 'towers are still tidied');
  assert.deepEqual(ways.filter((way) => way > REACH + 1e-6).map(Math.round), []);
});
