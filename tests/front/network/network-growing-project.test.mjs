import test from 'node:test';
import assert from 'node:assert/strict';

const { layoutG5 } = await import(new URL('../../../web/js/network/network-g5-pure.ts', import.meta.url));

const FIRST = [['atlas', 14], ['boreal', 10], ['cedar', 7], ['delta', 5], ['ember', 4], ['fjord', 3], ['grove', 2], ['harbor', 2]];
const PASTS = {
  'two small projects came': ['+iris', '+atlas', '+boreal', '-cedar5', '+juniper', '+ember', '+atlas', '-fjord2'],
  'the projects already there grew': ['+ember', '+ember', '+cedar', '+iris', '+cedar', '-boreal8', '+fjord', '+delta'],
};

function live() {
  let sessions = [], seats = null, count = 0;
  const draw = () => {
    const threads = sessions.flatMap(({ id, launcher }) => {
      const lead = sessions.find((one) => one.code === launcher);
      return lead ? [{ id: `t:${id}`, ends: [lead.id, id] }] : [];
    });
    const drawn = layoutG5({ sessions, threads: [], humans: [{ id: 'h:me' }] }, { nets: threads, ...(seats && { seats }) });
    seats = drawn.seats;
    return drawn;
  };
  const join = (repo, lead = `${repo}0`) => {
    const taken = sessions.some((one) => one.repo === repo), code = `${repo}${taken ? (count += 1) + 100 : 0}`;
    sessions = [...sessions, { id: `s:${code}`, code, chain: code, repo, launcher: lead === code ? null : lead, started: sessions.length + count, isMine: true, pct: 20 }];
    return code;
  };
  const leave = (code) => { sessions = sessions.filter((one) => one.code !== code); };
  return { draw, join, leave };
}

const movedOutside = (repo, from, to) => [...to.sessions].filter(([id, at]) => {
  const was = from.sessions.get(id);
  return was && !id.startsWith(`s:${repo}`) && Math.hypot(at.x - was.x, at.z - was.z) > 0.05;
}).map(([id]) => id);

function afterPast(past) {
  const view = live();
  for (const [repo, size] of FIRST) for (let i = 0; i < size; i++) view.join(repo);
  view.draw();
  for (const step of past) {
    if (step[0] === '+') view.join(step.slice(1)); else view.leave(step.slice(1));
    view.draw();
  }
  return view;
}

for (const [name, past] of Object.entries(PASTS)) {
  test(`a new project grows to three levels, then shrinks, and moves no other project: ${name}`, () => {
    const view = afterPast(past), kids = [];
    let was = view.draw(), chief = '', subs = [];
    const steps = [
      () => { chief = view.join('novel'); },
      () => { subs = [view.join('novel', chief), view.join('novel', chief)]; },
      () => { kids.push(view.join('novel', subs[0]), view.join('novel', subs[0]), view.join('novel', subs[1])); },
      () => { view.leave(kids[0]); view.leave(kids[1]); },
    ];
    for (const [index, step] of steps.entries()) {
      step();
      const now = view.draw();
      assert.deepEqual(movedOutside('novel', was, now), [], `step ${index}`);
      was = now;
    }
  });
}

test('two projects are pushed apart only when they almost touch', () => {
  const sessions = ['near', 'far'].flatMap((repo) => Array.from({ length: 3 }, (_, i) => ({ id: `s:${repo}${i}`, code: `${repo}${i}`,
    chain: `${repo}${i}`, repo, launcher: i ? `${repo}0` : null, started: i, isMine: true, pct: 20 })));
  const entry = { sessions, threads: [], humans: [{ id: 'h:me' }] }, first = layoutG5(entry, { nets: [] });
  const [one, two] = first.islands, apart = Math.hypot(two.x - one.x, two.z - one.z);
  const gapAfter = (gap) => {
    const pull = (one.R + two.R + gap) / apart, ground = first.seats.get(two.repo);
    const at = { x: ground.at.x + (two.x - one.x) * (pull - 1), z: ground.at.z + (two.z - one.z) * (pull - 1) };
    const [left, right] = layoutG5(entry, { nets: [], seats: new Map(first.seats).set(two.repo, { ...ground, at }) }).islands;
    return Math.hypot(right.x - left.x, right.z - left.z) - left.R - right.R;
  };
  assert.ok(Math.abs(gapAfter(20) - 20) < 1e-6);
  assert.ok(Math.abs(gapAfter(4) - 12) < 1e-3);
});
