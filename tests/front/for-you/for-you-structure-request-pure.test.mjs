import assert from 'node:assert/strict';
import nodeTest from 'node:test';
import { currentAppLanguage, setAppLanguage, tn, tp } from '../../../web/js/i18n/i18n-pure.ts';
import {
  installFillToast, isFirstValidation, plansMissing, requestLines, requestRows, requestTitle, sendAnswer,
  structureOverview, structureRequestsHeroKey,
} from '../../../web/js/for-you/for-you-structure-request-pure.ts';
import { entryText, entryTitle, systemCardRows } from '../../../web/js/for-you/for-you-frieze-pure.ts';
import { systemViews } from '../../../web/js/for-you/for-you-system-pure.ts';

const test = (name, body) => nodeTest(name, async () => {
  const previous = currentAppLanguage();
  setAppLanguage('en');
  try {
    await body();
  } finally {
    setAppLanguage(previous);
  }
});

const version = (plan, more = {}) => ({ plan, name: 'Support', purpose: 'Answers', documents: {}, ...more });
const plan = (heldBy) => version({ seats: [{ key: 'dev', name: 'Developer', held_by: heldBy }], threads: [], templates: [] });
const limit = { kind: 'edited', object: 'seat', key: 'dev', field: 'held_by', effect: '' };
const card = (more = {}) => ({
  id: 3, gesture: 'edit_draft', structure_id: 5, structure_name: 'Support', reason: 'Opening',
  created_at: '2027-01-04T09:00:00Z', before: { structure_id: 5, version: 2 }, after: { structure_id: 5, version: 3 },
  comparison: { effect: '', changes: [limit], ready: [] }, sessions_before: 2, sessions_after: 4,
  crews: [{ id: 1, name: 'Shop' }, { id: 2, name: 'Desk' }], held_seats: [], open_threads: [],
  plans: { before: plan(2), after: plan(4) }, ...more,
});
const held = (sessions) => [{ crew_id: 1, crew_name: 'Shop', seats: [{ key: 'dev', name: 'Developer', sessions }] }];
const refusal = (error, details) => Object.assign(new Error(error), { body: { error, details } });

test('a single limit change is named in the title, with what accepting does', () => {
  assert.equal(requestTitle(card()), 'Take Developer from 2 to 4 agents?');
  assert.equal(requestLines(card())[0],
    'At the Developer seat, up to 4 agents instead of 2. If you accept, the crews Shop and Desk follow version 3. The structure stays a draft.');
});

test('the rows give the total per crew and for every crew', () => {
  assert.deepEqual(requestRows(card()).map((row) => [row.before, row.after]), [['2', '4'], ['2', '4'], ['4', '8']]);
  assert.deepEqual(requestRows(card({ sessions_after: 'unlimited' })).at(-1).after, 'unlimited');
  assert.equal(requestRows(card({ crews: [] })).length, 2);
});

test('a change of mode says both modes and what the new one does', () => {
  const mode = card({ gesture: 'switch_mode', mode_before: 'observe', mode_after: 'block',
    comparison: { effect: '', changes: [], ready: [] }, crews: [{ id: 1, name: 'Shop' }] });
  assert.equal(requestLines(mode)[0], 'The mode of Shop goes from “observes” to “blocks”. It blocks what leaves the plan.');
  assert.deepEqual(requestRows(mode)[0], { label: 'Mode', before: 'observes', after: 'blocks' });
});

const first = (more) => requestLines(card(more))[0];
const one = [{ id: 1, name: 'Shop' }];

test('one crew and several crews are each said in their own number', () => {
  assert.match(first({ gesture: 'replace', crews: one }), /The crew Shop would move to “Support”\. If you accept, it follows/);
  assert.match(first({ gesture: 'replace' }), /The crews Shop and Desk would move to “Support”\. If you accept, they follow/);
  assert.equal(first({ gesture: 'remove', crews: one }), 'Shop: crew removed. If you accept, sessions launched for the crew stop and its threads close while remaining readable.');
  assert.equal(first({ gesture: 'remove' }), 'Shop and Desk: crews removed. If you accept, sessions launched for these crews stop and their threads close while remaining readable.');
  assert.match(first({ crews: one }), /the crew Shop follows version 3/);
});

test('no short limit sentence when a side has no limit', () => {
  const plans = { before: plan(2), after: plan('unlimited') };
  assert.equal(requestTitle(card({ plans })), 'Change the draft of “Support”?');
  assert.match(first({ plans }), /^1 setting changes\./);
});

test('validating and replacing keep their own title and sentence for a single limit', () => {
  assert.equal(requestTitle(card({ gesture: 'validate' })), 'Validate “Support”?');
  assert.match(first({ gesture: 'validate', crews: one }), /version 3 is validated, and the crew Shop follows it\./);
  assert.equal(requestTitle(card({ gesture: 'replace', crews: one })), 'Move Shop to “Support”?');
});

const seat = (more = {}) => ({ key: 'dev', name: 'Developer', levels: { highest: 'standard' }, held_by: 2,
  questions_owner: false, answer_within: '1h', sessions_end: 'when_stopped', ...more });
const change = (field, object = 'seat', key = 'dev', kind = 'edited') => ({ kind, object, key, field, effect: '' });
const comparing = (changes, before, after) => card({ comparison: { effect: '', changes, ready: [] }, plans: { before, after } });
const seats = (...list) => version({ seats: list, threads: [], templates: [] });

test('each setting shows its real value before and after', () => {
  const rows = requestRows(comparing([change('levels'), change('questions_owner'), change('reinforce_at')],
    seats(seat()), seats(seat({ levels: { highest: 'max' }, questions_owner: true, reinforce_at: 3 }))));
  assert.deepEqual(rows.slice(0, 3).map((row) => [row.before, row.after]),
    [['≤ standard', '≤ max'], ['no', 'yes'], ['No reinforcement', '+1 above 3']]);
  assert.equal(requestRows(card())[0].label, 'Agents at the Developer seat, at most');
  assert.ok(rows.slice(0, 3).every((row) => !row.label.includes('other setting')));
});

test('a new seat lists its settings, a removed one keeps its name', () => {
  const added = requestRows(comparing([change(undefined, 'seat', 'dev', 'added')], seats(), seats(seat())));
  assert.ok(added.some((row) => row.label.startsWith('Seat Developer · ') && row.after === '≤ standard'));
  const removed = requestRows(comparing([change(undefined, 'seat', 'dev', 'removed')], seats(seat()), seats()));
  assert.equal(removed[0].label, 'Seat Developer');
});

test('held seats are said once, and nothing waits for a seat', () => {
  const held_seats = [{ crew_id: 1, crew_name: 'Shop', seats: [{ key: 'dev', name: 'Developer', sessions: 1 }, { key: 'lead', name: 'Lead', sessions: 1 }] }];
  const comparison = { effect: '', changes: [limit], ready: [{ seat: 'dev' }] };
  assert.deepEqual(requestLines(card({ held_seats, comparison })).slice(1),
    ['These seats are held and lose something: Developer (1) and Lead (1) in Shop. Their crew does not change until they are ready.']);
});

test('the documents a crew chose replace the defaults, and crews that differ are both named', () => {
  const open_threads = [{ key: 'daily', name: 'Daily', documents: [{ key: 'rules', id: 7, title: 'Rules' }] }];
  const line = (crews) => requestLines(card({ open_threads, crews })).at(-1);
  const crew = (id, documents) => ({ id, name: `Crew ${id}`, documents });
  const opening = 'The outside may enter the thread “Daily”. Pinned documents: ';
  assert.equal(line([crew(1, { rules: { id: 9, title: 'Shop rules' } })]), `${opening}Shop rules.`);
  assert.equal(line([crew(1, { rules: { id: 9, title: 'Shop rules' } }), crew(2)]), `${opening}Shop rules, Rules.`);
  assert.equal(line([crew(1, { rules: { id: 9, title: 'Rules' } }), crew(2)]), `${opening}Rules (#9), Rules (#7).`);
  assert.equal(line([crew(1, { rules: { id: 9 } }), crew(2, { rules: { id: 9 } })]), `${opening}#9.`);
});

test('the outside may enter a thread, which gives it nothing to read', () => {
  const open_threads = [{ key: 'daily', name: 'Daily', documents: [{ key: 'rules', id: 7, title: 'Rules' }] }];
  assert.equal(requestLines(card({ open_threads })).at(-1), 'The outside may enter the thread “Daily”. Pinned documents: Rules.');
});

test('the counts are filled in, and an install names the repository', () => {
  assert.match(first({ comparison: { effect: '', changes: [limit, change('name')], ready: [] } }), /^2 settings change\./);
  assert.equal(tn('structures.req_waiting', 2), '2 decisions are waiting for you');
  assert.match(first({ gesture: 'install', setup: { name: 'Crew', repository_id: 4, mode: 'block' }, repository: 'ledger' }),
    /for the project ledger\./);
});

test('a default document and the structure itself show what they become', () => {
  const changes = [change('default', 'document', 'rules'), change(undefined, 'document', 'added', 'added'),
    change(undefined, 'document', 'gone', 'removed'), change('name', 'structure', ''), change('purpose', 'structure', '')];
  const documents = (rules, more) => ({ rules: { id: 1, title: rules }, ...more });
  const before = version(seats().plan, { documents: documents('Rules 2026', { gone: { id: 2 } }) });
  const after = version(seats().plan, { name: 'Support France', purpose: 'Helps', documents: documents('Rules 2027', { added: { id: 3, title: 'Guide' } }) });
  assert.deepEqual(requestRows(comparing(changes, before, after)).slice(0, 5).map((row) => [row.label, row.before, row.after]), [
    ['Document rules', 'Rules 2026', 'Rules 2027'], ['Document added', '—', 'Guide'], ['Document gone', '#2', '—'],
    ['The structure · Name', 'Support', 'Support France'], ['The structure · What it is for', 'Answers', 'Helps']]);
});

test('two documents of one title are told apart by their numbers', () => {
  const named = (id) => version(seats().plan, { documents: { rules: { id, title: 'Rules' } } });
  const [row] = requestRows(comparing([change('default', 'document', 'rules')], named(12), named(31)));
  assert.deepEqual([row.before, row.after], ['Rules (#12)', 'Rules (#31)']);
});

test('the filter of the cards names the structure, not the author', () => {
  const author = { role: 'Support lead', agent: 'claude', session_code: 'ab' };
  const [row] = systemCardRows(systemViews({ structure_requests: [card({ author })] }, { session: (p) => p.role, agent: (a) => a }));
  assert.equal(row.project, 'Support');
});

test('installing and removing say nothing of the structure, which does not change', () => {
  const changes = [change('name', 'structure', ''), change('purpose', 'structure', '')];
  for (const gesture of ['install', 'remove']) {
    const shown = { ...comparing(changes, undefined, seats()), gesture, before: undefined, crews: [] };
    assert.equal(requestRows(shown).length, 1);
  }
});

test('an install whose repository could not be read says so once read, and nothing while loading', () => {
  assert.match(first({ gesture: 'install', setup: { name: 'Crew', repository_id: 4, mode: 'block' } }),
    /for a project whose name could not be read\./);
  assert.equal(first({ gesture: 'install', setup: { name: 'Crew', repository_id: 4, mode: 'block' }, plans: undefined }),
    'A crew “Crew” would be created on “Support”. It blocks what leaves the plan.');
});

test('unreadable plans give no dashes, only the totals', () => {
  const missing = card({ plans: {} });
  assert.ok(plansMissing(missing));
  assert.equal(requestRows(missing).length, 2);
});

test('the card is headed by the structure, the author beside it', () => {
  const author = { role: 'Support lead', agent: 'claude', session_code: 'ab' };
  const [view] = systemViews({ structure_requests: [card({ author })] }, { session: (p) => p.role, agent: (a) => a });
  assert.deepEqual([view.who, view.project], ['Support', 'Support lead']);
});

test('the card answers on its own routes, a reason always offered', () => {
  const [view] = systemViews({ structure_requests: [card()] }, { session: (p) => p.role, agent: (a) => a });
  assert.deepEqual(view.choices.map((choice) => choice.path), [
    '/api/v3/ui/structure-requests/3/accept', '/api/v3/ui/structure-requests/3/refuse']);
  assert.ok(view.choices.every((choice) => choice.reason.always));
  assert.equal(view.close.path, '/api/v3/ui/structure-requests/3/close');
});

test('a remove request offers graceful dissolution, immediate dissolution, and refusal', () => {
  const [view] = systemViews({ structure_requests: [card({ gesture: 'remove', crews: one })] }, { session: (p) => p.role, agent: (a) => a });
  assert.deepEqual(view.choices.map((choice) => [choice.id, choice.path, choice.body]), [
    ['accept', '/api/v3/ui/structure-requests/3/accept', { apply_now: false }],
    ['accept_now', '/api/v3/ui/structure-requests/3/accept', { apply_now: true }],
    ['refuse', '/api/v3/ui/structure-requests/3/refuse', {}],
  ]);
  assert.ok(view.choices.every((choice) => choice.reason.always));
});

const answer = async (first) => {
  const sent = [];
  const outcome = await sendAnswer(async (body) => {
    sent.push(body);
    if (first) throw first;
  }, { reason: null });
  return { outcome, sent };
};

test('a request is answered once, overtaken it is gone, any other refusal is thrown', async () => {
  assert.deepEqual(await answer(), { outcome: 'done', sent: [{ reason: null }] });
  assert.equal((await answer(refusal('stale_version'))).outcome, 'gone');
  assert.equal((await answer(refusal('already_resolved'))).outcome, 'answered');
  await assert.rejects(answer(refusal('forbidden')));
});

test('a request that drops a seat a crew holds names it', () => {
  const comparison = { effect: '', ready: [], changes: [{ object: 'seat', key: 'dev', kind: 'removed' }] };
  const plans = { before: { plan: { seats: [{ key: 'dev', name: 'Developer' }] } } };
  const line = 'The seat Developer goes away: its sessions stop.';
  assert.ok(requestLines(card({ gesture: 'replace', comparison, plans })).includes(line));
  for (const gesture of ['validate', 'edit_draft']) {
    assert.ok(requestLines(card({ gesture, comparison, plans })).includes(line));
    assert.ok(!requestLines(card({ gesture, comparison, plans, crews: [] })).includes(line));
  }
});

test('history names the structure and says when nothing was applied', () => {
  const entry = { kind: 'structure_request', title: 'Support', sub_state: 'outdated', summary: 'Opening' };
  assert.equal(entryTitle(entry), 'Structure “Support”');
  assert.equal(entryText(entry), 'The structure changed in the meantime: nothing is applied.');
});

test('a request to archive says what leaves, and that it comes back', () => {
  const asked = card({ gesture: 'archive', crews: [], after: undefined, plans: {}, comparison: { effect: '', changes: [], ready: [] } });
  assert.equal(requestTitle(asked), 'Archive “Support”?');
  assert.equal(requestLines(asked)[0], 'The structure leaves the list. Nothing is erased, and you can restore it.');
  assert.deepEqual(requestRows(asked), []);
});

const firstValidation = (more = {}) => card({
  gesture: 'validate',
  before: undefined,
  after: { structure_id: 5, version: 1 },
  sessions_before: 0,
  sessions_after: 4,
  crews: [],
  comparison: { effect: '', changes: [], ready: [] },
  plans: {
    after: version({
      seats: [
        seat({ key: 'lead', name: 'Lead', levels: { highest: 'expert' }, held_by: 1, sessions_under: 3 }),
        seat({ key: 'dev', name: 'Developer', above: 'lead', levels: { lowest: 'standard', highest: 'advanced' }, held_by: 2, reinforce_at: 3 }),
      ],
      threads: [{ key: 'main', name: 'Main thread', participants: [], end: { kind: 'never' } }],
      templates: [{ key: 'task', name: 'Task thread', participants: [], end: { kind: 'freely' } }],
    }, { purpose: 'Answers customer requests.' }),
  },
  ...more,
});

test('isFirstValidation only matches validate requests with no before version', () => {
  assert.equal(isFirstValidation(firstValidation()), true);
  assert.equal(isFirstValidation(firstValidation({ before: null })), true);
  assert.equal(isFirstValidation(card({ gesture: 'validate' })), false);
  for (const gesture of ['edit_draft', 'install', 'replace', 'remove', 'archive', 'switch_mode']) {
    assert.equal(isFirstValidation(firstValidation({ gesture })), false, gesture);
  }
});

test('first validation uses dedicated title, sober intro line, and no before/after rows in EN and FR', () => {
  const enCard = firstValidation();
  assert.equal(requestTitle(enCard), 'Validate the new structure “Support”?');
  assert.equal(requestLines(enCard)[0], 'This is a new structure. If you accept, version 1 is validated; no crew follows it.');
  assert.doesNotMatch(requestLines(enCard)[0], /0 settings change|1 setting changes/);
  assert.deepEqual(requestRows(enCard), []);
  assert.deepEqual(requestRows(firstValidation({ comparison: { effect: '', changes: [limit], ready: [] } })), []);

  setAppLanguage('fr');
  assert.equal(requestTitle(enCard), 'Valider la nouvelle structure « Support » ?');
  assert.equal(requestLines(enCard)[0], 'C’est une nouvelle structure. Si tu acceptes, la version 1 est validée ; aucune équipe ne la suit.');
  assert.doesNotMatch(requestLines(enCard)[0], /0 réglage change|\d+ réglages changent/);
  assert.deepEqual(requestRows(enCard), []);
});

test('hero key switches to new-structure wording only when every pending request is a first validation', () => {
  assert.equal(structureRequestsHeroKey([]), 'structures.req_hero');
  assert.equal(structureRequestsHeroKey(null), 'structures.req_hero');
  assert.equal(structureRequestsHeroKey([firstValidation()]), 'structures.req_hero_new');
  assert.equal(structureRequestsHeroKey([firstValidation(), firstValidation({ id: 9 })]), 'structures.req_hero_new');
  assert.equal(structureRequestsHeroKey([firstValidation(), card({ gesture: 'validate' })]), 'structures.req_hero');
  assert.equal(structureRequestsHeroKey([firstValidation(), card()]), 'structures.req_hero');
  assert.equal(tp('structures.req_hero_new'), 'An agent proposes a new structure to validate.');
  setAppLanguage('fr');
  assert.equal(tp('structures.req_hero_new'), 'Un agent te propose une nouvelle structure à valider.');
});

test('structureOverview summarizes purpose, max agents, hierarchical seats, threads, and templates', () => {
  assert.equal(structureOverview(card({ gesture: 'validate' })), null);
  assert.equal(structureOverview(firstValidation({ plans: undefined })), null);
  assert.equal(structureOverview(firstValidation({ plans: {} })), null);

  const overview = structureOverview(firstValidation());
  assert.deepEqual(overview, {
    purpose: 'Answers customer requests.',
    maxAgents: '4',
    seats: [
      { key: 'lead', name: 'Lead', depth: 0, levels: '≤ expert', limits: ['1 agent', 'under it: 3'] },
      { key: 'dev', name: 'Developer', depth: 1, levels: 'standard → advanced', limits: ['2 agents', '+1 above 3'] },
    ],
    threads: ['Main thread'],
    templates: ['Task thread'],
  });

  setAppLanguage('fr');
  const frOverview = structureOverview(firstValidation({ sessions_after: 'unlimited' }));
  assert.equal(frOverview.maxAgents, 'sans limite');
  assert.deepEqual(frOverview.seats[0].limits, ['1 agent', 'sous lui : 3']);
  assert.deepEqual(frOverview.seats[1].limits, ['2 agents', '+1 au-delà de 3']);
  assert.equal(frOverview.seats[1].levels, 'standard → avancé');
});

test('structureOverview orders children under their parent and guards against cycles and orphans', () => {
  const planData = version({
    seats: [
      seat({ key: 'qa', name: 'QA', above: 'dev', held_by: 'unlimited' }),
      seat({ key: 'dev', name: 'Developer', above: 'lead', held_by: 2 }),
      seat({ key: 'lead', name: 'Lead', held_by: 1 }),
      seat({ key: 'orphan', name: 'Orphan', above: 'ghost', held_by: 1 }),
      seat({ key: 'self', name: 'Self', above: 'self', held_by: 1 }),
      seat({ key: 'loopA', name: 'Loop A', above: 'loopB', held_by: 1 }),
      seat({ key: 'loopB', name: 'Loop B', above: 'loopA', held_by: 1 }),
    ],
    threads: [],
    templates: [],
  }, { purpose: '   ' });
  const overview = structureOverview(firstValidation({ plans: { after: planData } }));
  assert.equal(overview.purpose, '');
  assert.deepEqual(overview.threads, []);
  assert.deepEqual(overview.templates, []);
  assert.deepEqual(overview.seats.map((item) => [item.key, item.depth]), [
    ['lead', 0],
    ['dev', 1],
    ['qa', 2],
    ['orphan', 0],
    ['self', 0],
    ['loopA', 0],
    ['loopB', 1],
  ]);
  assert.deepEqual(overview.seats.find((item) => item.key === 'qa').limits, ['unlimited']);
});

test('accepting an install request summarizes launched and failed seats for a toast', () => {
  const fill = {
    crew_id: 7,
    seats: [
      { seat: 'lead', seat_name: 'Lead', status: 'launched', machine: 'workstation', level: 'standard' },
      { seat: 'dev', seat_name: 'Developer', status: 'failed', reason: 'no_machine' },
    ],
  };
  assert.equal(installFillToast('install', 'accept', { fill }), '1 agent launched, 1 seat left empty.');
  assert.equal(installFillToast('install', 'accept', { fill: { crew_id: 7, seats: [] } }), '');
  assert.equal(installFillToast('install', 'accept', { ok: true }), '');
  assert.equal(installFillToast('install', 'refuse', { fill }), '');
  assert.equal(installFillToast('validate', 'accept', { fill }), '');
});

test('a thread that leaves the plan is said to stay open', () => {
  const lines = requestLines(card({ staying_threads: ['Log'] }));
  assert.ok(lines.includes('The thread “Log” leaves the crew and stays open.'), lines.join('\n'));
});
