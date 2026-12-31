import test from 'node:test';
import assert from 'node:assert/strict';
import { TIMING, eased, fadeAt, glideAt, glideClock, glidePlan, groundAt, islandSessionsForTidy, itemAt, lookingClose, noteSharing, pending, reaimGlide, sharingOf, stepClock, tidyDue } from '../../../web/js/network/network-circuit-tidy-pure.ts';
import { mendProjects, reorderMoves } from '../../../web/js/network/network-circuit-project-tidy-pure.ts';
import { circuitRadius } from '../../../web/js/network/network-circuit-size-pure.ts';
import { G5, layoutG5 } from '../../../web/js/network/network-g5-pure.ts';

const session = (i) => ({ id: `s:${i}`, code: `${i}`, chain: `${i}`, launcher: i ? '0' : null, started: i + 1 });
const day = (n = 24) => Array.from({ length: n }, (_, i) => session(i));
const NETS = Array.from({ length: 8 }, (_, i) => ({ id: `t${i}`, ends: [`s:${i + 1}`, `s:${i + 13}`] }));
const filled = (members) => members.reduce((kept, _, i) => layoutG5({ sessions: members.slice(0, i + 1).map((s) => ({ ...s, repo: 'atlas' })), humans: [], threads: [] },
  { ...G5, seats: new Map(kept ? [['atlas', kept]] : []) }).seats.get('atlas'), undefined);

const sessionsOf = (ids) => ids.map((id) => ({ id, repo: 'atlas' }));
const tidyings = (arrivals) => {
  const p = pending(), out = [];
  noteSharing(p, sharingOf([], []), 0);
  for (let now = 500, n = 0; now <= 200_000; now += 500) {
    if (arrivals[n] !== undefined && now >= arrivals[n]) noteSharing(p, sharingOf(sessionsOf(Array.from({ length: ++n }, (_, i) => `s:${i}`)), []), now);
    if (tidyDue(p, now)) { p.since = null; out.push(now); }
  }
  return out;
};

test('changes close together make one tidying, 30 seconds at most', () => {
  assert.deepEqual(tidyings([1000]), [6000]);
  assert.deepEqual(tidyings([1000, 3000, 5000]), [10_000]);
  assert.equal(tidyings(Array.from({ length: 10 }, (_, i) => 1000 + i * 4000)).length, 2);
  assert.equal(tidyings(Array.from({ length: 20 }, (_, i) => 1000 + i * 4000))[0], 31_000);
});

test('only arrivals, departures, projects and shared threads count', () => {
  const two = sessionsOf(['s:0', 's:1']), sig = sharingOf(two, []);
  assert.equal(sharingOf(two.map((s) => ({ ...s, working: true, pct: 80 })), [{ ends: ['s:0', 'me'] }]), sig);
  assert.notEqual(sharingOf(two, [{ ends: ['s:0', 's:1'] }]), sig);
  assert.notEqual(sharingOf([two[0]], []), sig);
  assert.notEqual(sharingOf([two[0], { id: 's:1', repo: 'boreal' }], []), sig);
  const p = pending();
  assert.equal(noteSharing(p, sig, 0), false);
  assert.equal(tidyDue(p, 100_000), false, 'what stands at load is not tidied');
});

const run = (clock, ms, looked) => {
  for (let t = 0; t < ms; t += 16) stepClock(clock, 16, looked);
  return eased(clock);
};

test('a glide takes about 7 seconds with a soft start and end', () => {
  const clock = glideClock();
  assert.ok(run(clock, 700, false) < 0.02);
  assert.ok(run(clock, 6000, false) < 1);
  assert.equal(run(clock, 1000, false), 1);
});

test('under a look the glide stops within 0.3 s, and starts again a second after', () => {
  const clock = glideClock();
  run(clock, 3000, false);
  const stopped = run(clock, TIMING.STOP + 16, true);
  assert.equal(clock.speed, 0);
  assert.equal(run(clock, 5000, true), stopped);
  assert.equal(run(clock, TIMING.RESUME - 32, false), stopped);
  assert.ok(run(clock, 500, false) > stopped);
  const fresh = glideClock();
  assert.equal(run(fresh, 2000, true), 0, 'a look before the start holds it');
});

const laid = (a, b, points) => ({ sig: `${a[0]}@${a[1]} ${b[0]}@${b[1]}`, pad: null, cells: [], tracks: [{ net: 't', end: a[0], points }] });
const xz = (x, z) => ({ x, z });

const points = (scene) => scene.board.get('t').tracks[0].points;
const still = () => xz(0, 0);

test('a track bends with its two ends, and its round goes from the old spot to the new', () => {
  const was = new Map([['t', { ...laid(['a', 0], ['b', 0], [xz(0, 0), xz(100, 0)]), spot: 0.2 }]]);
  const now = new Map([['t', { ...laid(['a', 1], ['b', 0], [xz(0, 40), xz(100, 0)]), spot: 0.6 }]]);
  const plan = glidePlan(was, now, (end) => (end === 'a' ? xz(0, 40) : xz(0, 0)));
  assert.deepEqual(plan.map((p) => p.phase), ['kept']);
  assert.deepEqual(points(glideAt(plan, 0.5)), [xz(0, 20), xz(100, 0)]);
  assert.deepEqual(points(glideAt(plan, 1)), now.get('t').tracks[0].points);
  assert.deepEqual(points(glideAt(plan, 0)), was.get('t').tracks[0].points);
  assert.deepEqual(glideAt(plan, 0).hubs.get('t'), xz(20, 0));
  assert.equal(glideAt(plan, 0.5).board.get('t').spot, 0.4);
  assert.deepEqual(glideAt(plan, 1).hubs.get('t'), glideAt(plan, 1).ways.get('t|a').at(-1));
});

test('where the way changes, the old track and its round fade out as the new ones fade in', () => {
  const was = new Map([['t', laid(['a', 0], ['b', 0], [xz(0, 0), xz(100, 0)])]]);
  const now = new Map([['t', laid(['a', 0], ['b', 0], [xz(0, 0), xz(0, 80), xz(100, 80), xz(100, 0)])]]);
  const plan = glidePlan(was, now, still);
  assert.deepEqual(plan.map((p) => p.phase), ['old', 'new']);
  assert.deepEqual([plan[0].hubFrom, plan[1].hubFrom], [xz(50, 0), xz(50, 80)]);
  assert.deepEqual([fadeAt(0.2), fadeAt(0.5), fadeAt(0.8)].map((f) => Math.round(f * 100) / 100), [0, 0.5, 1]);
  assert.deepEqual(glideAt(plan, 0.49).hubs.get('t'), xz(50, 0), 'the name stays with the old round');
  assert.deepEqual(glideAt(plan, 0.51).hubs.get('t'), xz(50, 80), 'then passes to the new one');
});

test('near is a look only well under the distance of the overview', () => {
  assert.equal(lookingClose(1000, 599), true);
  assert.equal(lookingClose(1000, 600), false);
  assert.equal(lookingClose(1000, 1000), false);
  assert.equal(lookingClose(undefined, 1), false);
});

test('one slow frame does not carry the glide to its end', () => {
  const clock = glideClock();
  run(clock, 2000, false);
  const before = stepClock(clock, 0, false);
  assert.ok(stepClock(clock, 60_000, false) - before < 0.05);
});

const request = (ground, nets = NETS, members = day()) => ({ repos: ['atlas'], sessions: members.map((s) => ({ ...s, repo: 'atlas' })), seats: new Map([['atlas', ground]]), nets, human: null });
const strayed = (name, by) => {
  const ground = filled(day());
  ground.at = { x: 1000, z: 0 };
  ground.seats.set(name, { ...ground.seats.get(name), x: ground.seats.get(name).x + by });
  return ground;
};

test('a tower far from what it talks to comes back, two at most, counted from the middle of its project', () => {
  const ground = strayed('16', -115), was = ground.seats.get('16'), partner = ground.seats.get('4');
  const moves = mendProjects(request(ground));
  assert.ok(moves.length >= 1 && moves.length <= 2);
  const back = moves.find((m) => m.name === '16');
  assert.ok(Math.hypot(back.to.x - partner.x, back.to.z - partner.z) < Math.hypot(was.x - partner.x, was.z - partner.z) / 2);
});

test('mending comes to rest, and never puts a tower on another nor on the place of one out of sight', () => {
  const ground = strayed('16', -115), members = day().filter((s) => s.chain !== '20');
  let rounds = 0;
  for (; rounds < 20; rounds++) {
    const moves = mendProjects(request(ground, NETS, members));
    if (!moves.length) break;
    for (const m of moves) Object.assign(ground.seats.get(m.name), m.to);
    const seats = [...ground.seats.values()];
    seats.forEach((a, i) => seats.slice(i + 1).forEach((b) => assert.ok(Math.hypot(a.x - b.x, a.z - b.z) > 2 * circuitRadius(0))));
  }
  assert.ok(rounds > 0 && rounds < 20, `${rounds}`);
});

test('a mended tower goes out of its project only where no neighbour stands', () => {
  const alone = day().map((s) => ({ ...s, launcher: null })), small = circuitRadius(0);
  const reachOf = ({ seats }) => Math.max(...[...seats.values()].map((p) => Math.hypot(p.x, p.z)));
  const grownBeside = (neighbour) => {
    const ground = layoutG5({ sessions: alone.map((s) => ({ ...s, repo: 'atlas' })), humans: [], threads: [] }, G5).seats.get('atlas');
    const was = reachOf(ground), [right] = [...ground.seats].sort((a, b) => a[1].x - b[1].x)[18];
    ground.at = { x: 0, z: 0 };
    const asked = request(ground, Array.from({ length: 8 }, (_, i) => ({ id: `x${i}`, ends: [`s:${right}`, 's:90'] })), alone);
    const aside = (name, away) => [name, { size: 60, at: { x: was + small + 78 + away, z: 0 }, seats: new Map([[name, { x: 0, z: 0 }]]) }];
    const others = [aside('90', 120), ...(neighbour ? [aside('91', 42)] : [])];
    const moves = mendProjects({ ...asked, sessions: [...asked.sessions, ...others.map(([name]) => ({ ...session(Number(name)), launcher: null, repo: name }))], seats: new Map([...asked.seats, ...others]) });
    for (const { repo, name, to } of moves) if (repo === 'atlas') Object.assign(ground.seats.get(name), to);
    return reachOf(ground) - was;
  };
  assert.ok(grownBeside(false) > 20);
  assert.ok(grownBeside(true) < 5);
});

test('islandSessionsForTidy excludes external and team-lent sessions when B2 sharing is active', () => {
  const sharing = { teams: [{ id: 2, name: 'Core' }], organization: { name: 'Acme' } };
  const all = [
    { id: 's:mine', repo: 'app', isMine: true, liaisonTeams: [] },
    { id: 's:ext', repo: '', isMine: false, liaisonTeams: [] },
    { id: 's:lent', repo: 'app', isMine: true, liaisonTeams: [2] },
    { id: 's:multi', repo: 'app', isMine: true, liaisonTeams: [2, 3] },
    { id: 's:unknown-team', repo: 'app', isMine: true, liaisonTeams: [99] },
  ];
  assert.deepEqual(islandSessionsForTidy(all, null).map((s) => s.id), all.map((s) => s.id));
  assert.deepEqual(islandSessionsForTidy(all, sharing).map((s) => s.id), ['s:mine', 's:multi', 's:unknown-team']);
});

test('reaimGlide preserves displayed positions at k, spawns newcomers inside their circle, and lands on the new targets at k=1', () => {
  const items = [
    { id: 's:0', from: { x: 0, z: 0 }, to: { x: 100, z: 0 } },
    { id: 's:departed', from: { x: 10, z: 10 }, to: { x: 20, z: 20 } },
  ];
  const grounds = new Map([
    ['atlas', { from: { x: 0, z: 0, R: 80 }, to: { x: 100, z: 0, R: 90 } }],
    ['gone', { from: { x: -200, z: 0, R: 50 }, to: { x: -200, z: 0, R: 50 } }],
  ]);
  const clock = glideClock();
  const k = run(clock, 3500, false);
  const shownTower = itemAt(items[0], k);
  const shownGround = groundAt(grounds.get('atlas'), k);

  const end = {
    sessions: new Map([
      ['s:0', { x: 120, z: 15 }],
      ['s:new', { x: 225, z: 15 }],
      ['s:fresh-repo', { x: -300, z: 50 }],
      ['s:lent', { x: 0, z: 400 }],
    ]),
    islands: [
      { repo: 'atlas', x: 130, z: 15, R: 120, members: ['s:0', 's:new'] },
      { repo: 'echo', x: -300, z: 50, R: 60, members: ['s:fresh-repo'] },
    ],
  };

  const next = reaimGlide(items, grounds, clock, k, end);
  assert.equal(next.k, k);
  assert.equal(next.grounds.has('gone'), false);
  assert.equal(next.items.some((i) => i.id === 's:departed'), false);

  const afterTower = itemAt(next.items.find((i) => i.id === 's:0'), next.k);
  const afterGround = groundAt(next.grounds.get('atlas'), next.k);
  assert.ok(Math.hypot(afterTower.x - shownTower.x, afterTower.z - shownTower.z) < 1e-9);
  assert.ok(Math.hypot(afterGround.x - shownGround.x, afterGround.z - shownGround.z) < 1e-9);
  assert.ok(Math.abs(afterGround.R - shownGround.R) < 1e-9);

  const newcomer = next.items.find((i) => i.id === 's:new');
  for (let step = 0; step <= 40; step++) {
    const u = next.k + (1 - next.k) * (step / 40);
    const p = itemAt(newcomer, u), c = groundAt(next.grounds.get('atlas'), u);
    assert.ok(Math.hypot(p.x - c.x, p.z - c.z) <= c.R + 1e-9, `newcomer stayed inside circle at u=${u}`);
  }
  assert.deepEqual(itemAt(next.items.find((i) => i.id === 's:0'), 1), end.sessions.get('s:0'));
  assert.deepEqual(itemAt(newcomer, 1), end.sessions.get('s:new'));
  assert.deepEqual(itemAt(next.items.find((i) => i.id === 's:fresh-repo'), 1), end.sessions.get('s:fresh-repo'));
  assert.deepEqual(itemAt(next.items.find((i) => i.id === 's:lent'), 1), end.sessions.get('s:lent'));
  assert.deepEqual(groundAt(next.grounds.get('atlas'), 1), { x: 130, z: 15, R: 120 });
  assert.deepEqual(groundAt(next.grounds.get('echo'), 1), { x: -300, z: 50, R: 60 });
});

test('arrivals at several moments of a tidying keep per-frame moves bounded and arriving sessions inside their circles', () => {
  const team = (repo, n) => Array.from({ length: n }, (_, i) => ({
    id: `s:${repo}${i}`, code: `${repo}${i}`, chain: `${repo}${i}`, repo,
    launcher: i ? `${repo}0` : null, started: i + 1, isMine: true, working: false, pct: 40,
  }));
  const baseSessions = [...team('atlas', 9), ...team('boreal', 6), ...team('cedar', 4), ...team('delta', 3)];
  const thread = (id, ...ends) => ({ id: `t:${id}`, ends: ends.map((e) => `s:${e}`) });
  const beforeNets = [thread(1, 'atlas1', 'atlas5'), thread(2, 'boreal0', 'cedar0')];
  const afterNets = [
    ...beforeNets,
    thread(3, 'atlas2', 'delta0'),
    thread(4, 'atlas3', 'atlas7'),
    thread(5, 'boreal2', 'delta1'),
    thread(6, 'atlas4', 'delta2'),
  ];
  const lay = (sessions, nets, seats) => layoutG5(
    { sessions: sessions.map((s) => ({ ...s })), threads: [], humans: [{ id: 'h:me' }] },
    { ...G5, nets, seats },
  );
  const cloneSeats = (seats) => new Map([...seats].map(([repo, g]) => [
    repo, { ...g, seats: new Map([...g.seats].map(([name, at]) => [name, { ...at }])) },
  ]));
  const applyCommit = (seats, sessions, answer) => {
    for (const m of answer.moves) {
      const s = seats.get(m.repo)?.seats.get(m.name);
      if (s) Object.assign(s, m.to);
    }
    for (const [repo, stand] of answer.stands) {
      const g = seats.get(repo);
      if (!g) continue;
      Object.assign(g, stand);
      const here = new Set(sessions.filter((s) => s.repo === repo).map((s) => s.chain || s.id));
      for (const name of [...g.seats.keys()]) if (!here.has(name)) g.seats.delete(name);
    }
  };

  for (const repo of ['atlas', 'cedar', 'delta']) {
    for (const arriveMs of [500, 2000, 4500, 6500, 6900]) {
      const initial = lay(baseSessions, beforeNets, undefined);
      const live = lay(baseSessions, afterNets, initial.seats);
      const answer = reorderMoves(lay(baseSessions, afterNets, undefined).seats);
      const arrivalOf = (sessions, seats) => {
        const copy = cloneSeats(seats);
        applyCommit(copy, sessions, answer);
        return lay(sessions, afterNets, copy);
      };

      const startEnd = arrivalOf(baseSessions, live.seats);
      let items = [...startEnd.sessions].map(([id, to]) => {
        const from = live.sessions.get(id);
        return { id, from: { x: from.x, z: from.z }, to: { x: to.x, z: to.z } };
      });
      let grounds = new Map(live.islands.map((i) => {
        const to = startEnd.islands.find((o) => o.repo === i.repo);
        return [i.repo, { from: { x: i.x, z: i.z, R: i.R }, to: { x: to.x, z: to.z, R: to.R } }];
      }));

      const clock = glideClock();
      let k = 0;
      for (let t = 0; t < arriveMs; t += 16) k = stepClock(clock, 16, false);

      const snapshot = (list, map, atK) => ({
        items: new Map(list.map((i) => [i.id, itemAt(i, atK)])),
        grounds: new Map([...map].map(([r, w]) => [r, groundAt(w, atK)])),
      });
      let prev = snapshot(items, grounds, k);

      const arrived = {
        id: `s:${repo}new`, code: `${repo}new`, chain: `${repo}new`, repo,
        launcher: `${repo}0`, started: 99, isMine: true, working: false, pct: 40,
      };
      const nextSessions = [...baseSessions, arrived];
      const refreshed = lay(nextSessions, afterNets, live.seats);
      const nextEnd = arrivalOf(nextSessions, refreshed.seats);
      const reaimed = reaimGlide(items, grounds, clock, k, nextEnd);
      items = reaimed.items;
      grounds = reaimed.grounds;
      k = reaimed.k;

      let maxCircleStep = 0, maxTowerStep = 0, maxOutside = 0;
      const measure = (cur, atArrival) => {
        for (const [r, c] of cur.grounds) {
          const was = prev.grounds.get(r);
          if (!was) continue;
          const step = Math.max(Math.hypot(c.x - was.x, c.z - was.z), Math.abs(c.R - was.R));
          if (atArrival) assert.ok(step < 1e-9, `${repo} at ${arriveMs}ms: circle ${r} jumped ${step} at arrival`);
          maxCircleStep = Math.max(maxCircleStep, step);
        }
        for (const [id, p] of cur.items) {
          const was = prev.items.get(id);
          if (!was) continue;
          const step = Math.hypot(p.x - was.x, p.z - was.z);
          if (atArrival) assert.ok(step < 1e-9, `${repo} at ${arriveMs}ms: tower ${id} jumped ${step} at arrival`);
          maxTowerStep = Math.max(maxTowerStep, step);
        }
        const circle = cur.grounds.get(repo), tower = cur.items.get(arrived.id);
        maxOutside = Math.max(maxOutside, Math.hypot(tower.x - circle.x, tower.z - circle.z) - circle.R);
        prev = cur;
      };

      measure(snapshot(items, grounds, k), true);
      while (k < 1) {
        k = stepClock(clock, 16, false);
        measure(snapshot(items, grounds, k), false);
      }

      const finalSeats = cloneSeats(refreshed.seats);
      applyCommit(finalSeats, nextSessions, answer);
      const settledEnd = lay(nextSessions, afterNets, finalSeats);
      measure({
        items: new Map([...settledEnd.sessions].map(([id, p]) => [id, { x: p.x, z: p.z }])),
        grounds: new Map(settledEnd.islands.map((i) => [i.repo, { x: i.x, z: i.z, R: i.R }])),
      }, false);

      assert.ok(maxCircleStep < 1.5, `${repo} at ${arriveMs}ms: max circle step ${maxCircleStep.toFixed(2)}`);
      assert.ok(maxTowerStep < 1.5, `${repo} at ${arriveMs}ms: max tower step ${maxTowerStep.toFixed(2)}`);
      assert.ok(maxOutside <= 0, `${repo} at ${arriveMs}ms: arriving session outside by ${maxOutside.toFixed(2)}`);
    }
  }
});
