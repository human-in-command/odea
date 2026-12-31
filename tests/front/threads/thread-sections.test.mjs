
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/threads/thread-sections-pure.ts', import.meta.url));
const P = await import(chemin);

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const MAINTENANT = Date.parse('2026-10-08T16:00:00Z');
const ilYa = (h) => new Date(MAINTENANT - h * 3600e3).toISOString();
const fil = (id, extra) => ({ id, state: 'open', pinned: false, me_participant: true,
  last_activity_at: ilYa(0.1), ...extra });
const opts = (extra) => ({ nowMs: MAINTENANT, takesPart: (t) => !!t.me_participant, ...extra });
const resume = (sections) => sections.map((s) => [s.key, s.items.map((t) => t.id)]);

cas('open: My threads, then Between agents; received order is preserved', () => {
  const r = P.classifyThreads([fil(1), fil(2, { me_participant: false }), fil(3)], opts());
  assert.deepEqual(resume(r), [['miens', [1, 3]], ['agents', [2]]]);
});

cas('Pinned first, regardless of recency, participation, or state', () => {
  const r = P.classifyThreads([
    fil(1),
    fil(2, { pinned: true, me_participant: false }),
    fil(3, { pinned: true, last_activity_at: ilYa(72) }),
    fil(4, { pinned: true, state: 'closed' }),
  ], opts());
  assert.deepEqual(resume(r), [['epingles', [2, 3, 4]], ['miens', [1]]]);
});

cas('Quiet: open participated threads with no activity for over 24 h; an agent-only thread stays Between agents', () => {
  const r = P.classifyThreads([
    fil(1, { last_activity_at: ilYa(23.9) }),
    fil(2, { last_activity_at: ilYa(26) }),
    fil(3, { last_activity_at: ilYa(30), me_participant: false }),
  ], opts());
  assert.deepEqual(resume(r), [['miens', [1]], ['calmes', [2]], ['agents', [3]]]);
});

cas('Quiet: the boundary is strict (exactly 24 h stays active)', () => {
  assert.equal(P.isQuiet(fil(1, { last_activity_at: ilYa(24) }), MAINTENANT), false);
  assert.equal(P.isQuiet(fil(1, { last_activity_at: ilYa(24.01) }), MAINTENANT), true);
});

cas('Quiet: a missing or unparseable date does not make a thread quiet', () => {
  assert.equal(P.isQuiet(fil(1, { last_activity_at: null }), MAINTENANT), false);
  assert.equal(P.isQuiet(fil(1, { last_activity_at: 'n/a' }), MAINTENANT), false);
});

cas('Quiet: a closed thread is not "quiet", it goes under Closed', () => {
  const r = P.classifyThreads([fil(1, { state: 'closed', last_activity_at: ilYa(90) }),
    fil(2, { state: 'archive' })], opts());
  assert.deepEqual(resume(r), [['clos', [1, 2]]]);
});

cas('a team thread the human has not joined is to join, never between agents', () => {
  const equipe = (rejoint) => P.classifyThreads([fil(1, { scope: 'team', me_participant: rejoint })], opts());
  assert.deepEqual(resume(equipe(false)), [['equipe', [1]]]);
  assert.deepEqual(resume(equipe(true)), [['miens', [1]]]);
});

cas('empty sections omitted; fixed order pinned, mine, quiet, closed, agents (at bottom)', () => {
  const r = P.classifyThreads([
    fil(5, { state: 'closed' }), fil(4, { last_activity_at: ilYa(48) }),
    fil(3, { me_participant: false }), fil(2), fil(1, { pinned: true }),
  ], opts());
  assert.deepEqual(r.map((s) => s.key), ['epingles', 'miens', 'calmes', 'clos', 'agents']);
  assert.deepEqual(P.classifyThreads([], opts()), []);
});

cas('folded by default: Between agents and Quiet only', () => {
  const r = P.classifyThreads([fil(1, { pinned: true }), fil(2), fil(3, { me_participant: false }),
    fil(4, { last_activity_at: ilYa(48) }), fil(5, { state: 'closed' })], opts());
  assert.deepEqual(r.map((s) => [s.key, s.foldedByDefault]),
    [['epingles', false], ['miens', false], ['calmes', true], ['clos', false], ['agents', true]]);
  assert.deepEqual(r.map((s) => s.title), ['Épinglés', 'Mes fils', 'Sans activité depuis 24 h', 'Clos', 'Entre agents']);
});

cas('nonLus: count of threads with unread messages, per section', () => {
  const nonLu = (t) => t.id % 2 === 1;
  const r = P.classifyThreads([fil(1, { me_participant: false }), fil(2, { me_participant: false }),
    fil(3, { me_participant: false }), fil(4)], opts({ isUnread: nonLu }));
  assert.deepEqual(r.map((s) => [s.key, s.unread]), [['miens', 0], ['agents', 2]]);
});

cas('without nonLu predicate, zero unread', () => {
  const r = P.classifyThreads([fil(1)], { nowMs: MAINTENANT, takesPart: () => true });
  assert.equal(r[0].unread, 0);
});

cas('takesPart: the received predicate decides (For You: a thread without `me_participant` is mine)', () => {
  const r = P.classifyThreads([fil(1, { me_participant: false })],
    { nowMs: MAINTENANT, takesPart: () => true });
  assert.deepEqual(resume(r), [['miens', [1]]]);
});

cas('classifyThreads mutates neither the list nor the received objects', () => {
  const items = [fil(2), fil(1, { pinned: true })];
  const copie = JSON.parse(JSON.stringify(items));
  P.classifyThreads(items, opts());
  assert.deepEqual(items, copie);
});

cas('isUnread: only when the latest message exceeds last seen', () => {
  assert.equal(P.isUnread(10, 9), true);
  assert.equal(P.isUnread(10, 10), false);
  assert.equal(P.isUnread(10, 12), false);
  assert.equal(P.isUnread(null, 0), false);
  assert.equal(P.isUnread(0, 0), false);
  assert.equal(P.isUnread(5, undefined), true);
});

cas('isFolded: saved preference wins, otherwise section default', () => {
  const s = { key: 'agents', foldedByDefault: true };
  assert.equal(P.isFolded(s, {}), true);
  assert.equal(P.isFolded(s, { agents: false }), false);
  assert.equal(P.isFolded({ key: 'miens', foldedByDefault: false }, { miens: true }), true);
  assert.equal(P.isFolded(s, null), true);
  assert.equal(P.isFolded(s, { agents: 'oui' }), true);
});

const marque = (kind, extra) => ({ mark: { kind, note: null, depuis: ilYa(1), ...extra } });

cas('marks: Waiting and Background have their own section, after My threads', () => {
  const r = P.classifyThreads([
    fil(1), fil(2, marque('attente')), fil(3, marque('fond')), fil(4, marque('epingle')),
    fil(5, { me_participant: false }), fil(6, { last_activity_at: ilYa(48) }), fil(7, { state: 'closed' }),
  ], opts());
  assert.deepEqual(resume(r), [['epingles', [4]], ['miens', [1]], ['attente', [2]], ['fond', [3]],
    ['calmes', [6]], ['clos', [7]], ['agents', [5]]]);
  assert.deepEqual(r.map((s) => s.title),
    ['Épinglés', 'Mes fils', 'En attente', 'De fond', 'Sans activité depuis 24 h', 'Clos', 'Entre agents']);
});

cas('marks: Waiting and Background folded by default', () => {
  const r = P.classifyThreads([fil(1, marque('attente')), fil(2, marque('fond'))], opts());
  assert.deepEqual(r.map((s) => [s.key, s.foldedByDefault]), [['attente', true], ['fond', true]]);
});

cas('marks: a marked thread never falls into Quiet or Between agents', () => {
  const vieux = { last_activity_at: ilYa(500) };
  const autrui = { me_participant: false };
  const r = P.classifyThreads([
    fil(1, { ...marque('attente'), ...vieux }), fil(2, { ...marque('fond'), ...autrui }),
    fil(3, { ...marque('epingle'), ...vieux, ...autrui }), fil(4, { ...marque('fond'), ...vieux, ...autrui }),
  ], opts());
  assert.deepEqual(resume(r), [['epingles', [3]], ['attente', [1]], ['fond', [2, 4]]]);
});

cas('marks: an incoming message does not move the thread out of its section (the dot shows it)', () => {
  const r = P.classifyThreads([fil(1, { ...marque('attente'), last_activity_at: ilYa(0) }), fil(2)],
    opts({ isUnread: (t) => t.id === 1 }));
  assert.deepEqual(r.map((s) => [s.key, s.items.map((t) => t.id), s.unread]),
    [['miens', [2], 0], ['attente', [1], 1]]);
});

cas('marks: the mark overrides the old boolean; without a mark, `epingle` means Pinned', () => {
  assert.equal(P.brandOf(fil(1, { pinned: true, ...marque('fond') })), 'fond');
  assert.equal(P.brandOf(fil(1, { pinned: true })), 'epingle');
  assert.equal(P.brandOf(fil(1)), null);
  assert.equal(P.brandOf(fil(1, { mark: null })), null);
  // "For You" serves the same marks in the contract words
  assert.deepEqual(['pin', 'waiting', 'background'].map((k) => P.brandOf(fil(1, marque(k)))),
    ['epingle', 'attente', 'fond']);
  assert.equal(P.brandOf(fil(1, marque('inconnue'))), null);
});

cas('marks: the menu — Pin, Waiting…, Background', () => {
  assert.deepEqual(P.MARKS.map((m) => [m.kind, m.action]),
    [['epingle', 'Épingler'], ['attente', 'En attente…'], ['fond', 'De fond']]);
  assert.equal(P.NOTE_MAX, 120);
});

cas('menu: without a mark, the three marks, none checked, no remove entry', () => {
  assert.deepEqual(P.brandItems(null).map((i) => [i.kind, i.action, i.checked]),
    [['epingle', 'Épingler', false], ['attente', 'En attente…', false], ['fond', 'De fond', false]]);
});

cas('menu: mark set — no remove entry, the set mark checked among the three marks', () => {
  assert.deepEqual(P.brandItems('epingle').map((i) => [i.kind, i.action, i.checked]),
    [['epingle', 'Épingler', true], ['attente', 'En attente…', false], ['fond', 'De fond', false]]);
  assert.deepEqual(P.brandItems('attente').map((i) => [i.kind, i.action, i.checked]),
    [['epingle', 'Épingler', false], ['attente', 'En attente…', true], ['fond', 'De fond', false]]);
  assert.deepEqual(P.brandItems('fond').map((i) => [i.kind, i.action, i.checked]),
    [['epingle', 'Épingler', false], ['attente', 'En attente…', false], ['fond', 'De fond', true]]);
  assert.equal(P.brandItems('epingle')[0].help, 'posée — cliquer pour la retirer');
  assert.equal(P.brandItems('attente')[1].help, 'posée — cliquer pour la retirer');
  assert.equal(P.brandItems('fond')[2].help, 'posée — cliquer pour la retirer');
});

cas('menu: click toggles — the ticked entry yields null gesture (DELETE expected)', () => {
  for (const k of ['epingle', 'attente', 'fond']) {
    const coche = P.brandItems(k).find((i) => i.checked);
    assert.equal(P.clickGesture(coche), null);
  }
  assert.deepEqual(P.brandItems(null).map((i) => P.clickGesture(i)), ['epingle', 'attente', 'fond']);
});

cas('sinceDays: "depuis N j" at full days, "depuis aujourd’hui" before', () => {
  assert.equal(P.sinceDays(ilYa(3), MAINTENANT), 'depuis aujourd’hui');
  assert.equal(P.sinceDays(ilYa(23.9), MAINTENANT), 'depuis aujourd’hui');
  assert.equal(P.sinceDays(ilYa(24), MAINTENANT), 'depuis 1 j');
  assert.equal(P.sinceDays(ilYa(3 * 24 + 5), MAINTENANT), 'depuis 3 j');
  assert.equal(P.sinceDays(null, MAINTENANT), '');
  assert.equal(P.sinceDays('n/a', MAINTENANT), '');
  assert.equal(P.sinceDays(ilYa(-2), MAINTENANT), 'depuis aujourd’hui');
  // The server returns microseconds: read, not unreadable.
  assert.equal(P.sinceDays('2026-10-05T10:00:00.123456Z', MAINTENANT), 'depuis 3 j');
});

cas('writing counts as reading: seen advances up to the message, never backward', () => {
  assert.equal(P.seenAfterReading(0, 12), 12);
  assert.equal(P.seenAfterReading(12, 10), 12);
  assert.equal(P.seenAfterReading(12, 12), 12);
  assert.equal(P.seenAfterReading(undefined, null), 0);
  assert.equal(P.seenAfterReading(4, 'non'), 4);
  assert.equal(P.isUnread(12, P.seenAfterReading(3, 12)), false);
  assert.equal(P.isUnread(13, P.seenAfterReading(3, 12)), true);
});

cas('"new" follows the last visible message, not the human’s', () => {
  const moi = 'emma@odea';
  const fil = (extra) => ({ last_message_id: 20, last_visible_message_id: 18, ...extra });
  assert.equal(P.isNew(fil({ last_message_author: 'autre@host', last_message_silent: false }), 17, moi), true);
  assert.equal(P.isNew(fil({ last_message_author: 'autre@host', last_message_silent: false }), 18, moi), false);
  assert.equal(P.isNew(fil({ last_visible_message_id: 20, last_message_author: moi, last_message_silent: false }), 10, moi), false);
  assert.equal(P.isNew(fil({ last_message_author: null, last_message_silent: true }), 17, moi), true);
  assert.equal(P.isNew(fil({ last_visible_message_id: null, last_message_author: null, last_message_silent: true }), 0, moi), false);
  // field absent: the former behaviour, on last_message_id
  assert.equal(P.isNew({ last_message_id: 20 }, 19, moi), true);
  assert.equal(P.isNew({ last_message_id: 20, last_message_author: moi }, 19, moi), true);
  assert.equal(P.isNew({ last_message_id: 20 }, 20, moi), false);
});

cas('a team thread I am not in — "Mes équipes · à rejoindre", unfolded', () => {
  const r = P.classifyThreads([fil(1), fil(2, { me_participant: false, scope: 'team' }),
    fil(3, { me_participant: false })], opts());
  assert.deepEqual(resume(r), [['miens', [1]], ['equipe', [2]], ['agents', [3]]]);
  assert.equal(P.isFolded(r[1], {}), false);
});

cas('render signatures detect thread list item & section header changes without rebuilding unchanged rows', () => {
  const baseRow = fil(42, {
    subject: 'Perf UI',
    goal: 'Eliminate freezes',
    messages_count: 10,
    participants: [{ handle: 'a@x', name: 'A', session_code: 'abcd', messages: 5 }],
  });
  const baseCtx = {
    selected: true,
    unread: false,
    working: true,
    bgJob: false,
    bgLabel: '',
    diamondState: 'actif',
    ageText: 'à l’instant',
    spaceLabel: 'odea',
    takesPart: true,
    lang: 'fr',
  };
  assert.equal(P.threadItemRenderSig(baseRow, baseCtx), P.threadItemRenderSig({ ...baseRow }, { ...baseCtx }));
  assert.notEqual(
    P.threadItemRenderSig(baseRow, baseCtx),
    P.threadItemRenderSig({ ...baseRow, messages_count: 11 }, baseCtx),
  );
  assert.notEqual(
    P.threadItemRenderSig(baseRow, baseCtx),
    P.threadItemRenderSig(baseRow, { ...baseCtx, unread: true }),
  );
  assert.notEqual(
    P.threadItemRenderSig(baseRow, baseCtx),
    P.threadItemRenderSig({ ...baseRow, access_reason: 'restricted' }, baseCtx),
  );
  assert.notEqual(
    P.threadItemRenderSig(baseRow, baseCtx),
    P.threadItemRenderSig({ ...baseRow, participants: [{ handle: 'a@x', name: 'A', session_code: 'abcd', repo: 'other', messages: 5 }] }, baseCtx),
  );
  const sec = { key: 'miens', items: [baseRow], unread: 1 };
  assert.equal(P.sectionHeaderRenderSig(sec, false, 'fr'), P.sectionHeaderRenderSig(sec, false, 'fr'));
  assert.notEqual(P.sectionHeaderRenderSig(sec, false, 'fr'), P.sectionHeaderRenderSig(sec, true, 'fr'));
});

console.log(`${n - echecs}/${n} cas`);
if (echecs) throw new Error(`${echecs} failure(s)`);
