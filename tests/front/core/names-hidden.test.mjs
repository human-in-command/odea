import test from 'node:test';
import assert from 'node:assert/strict';

const load = (path) => import(new URL(`../../../web/js/${path}`, import.meta.url));
const { createNameMask } = await load('core/names-hidden-pure.ts');
const { createNameBook } = await load('core/names-hidden-book-pure.ts');
const { WORDS, nameAt } = await load('core/names-hidden-words-pure.ts');
const { loadLanguage, translate } = await load('i18n/i18n-pure.ts');
await Promise.all([loadLanguage('fr'), loadLanguage('en')]);
const { G5, NO_REPOSITORY, layoutG5 } = await load('network/network-g5-pure.ts');
const repoG5 = (s) => (s.repo === 'aucun' ? NO_REPOSITORY : s.repo);

const PUBLIC = { tools: ['claude-code', 'codex', 'cursor', 'cursor-agent'], toolLabels: ['Claude Code', 'Codex'],
  providers: ['anthropic', 'openrouter'], models: ['claude-opus-4-8'] };
const maskOf = (known, language = 'en') => createNameMask(PUBLIC, (key, params) => translate(language, key, params), known);
const PLANTED = /zqx/i;
const AT = '2026-10-04T10:00:00Z';

const metrics = { model: 'claude-opus-4-8[1m]', nature: 'fill', state: 'ok', reason: 'zqx reason', context_used: 1200,
  context_max: 200000, context_max_source: 'catalogue', context_max_reliability: 'official', context_max_note: 'zqx note',
  percent: 12, stale: false, measured_at: AT, age_s: 4 };
const owned = { session_id: 41, code: 'zqx41', role: 'Zqx owner of payments', name: 'Zqx owner of payments', presence: 'busy',
  presence_note: 'zqx is at lunch', metrics, model: 'claude-opus-4-8', effort: 'high', level: 'expert',
  warning_code: 'no_push_deliverer', agent_handle: 'zqxshop-claude-code@zqxbox', agent_name: 'zqxshop-claude-code',
  owner_display_name: 'Zqxalice Zqxmartin', is_mine: true, repo: 'zqxshop', agent_type: 'claude-code', color_slot: 3,
  color_hex: '#a1b2c3', liaisons: [{ id: 5, name: 'Zqx core', organization: 'Zqx corp', context_tags: ['zqxtag'] }],
  state: 'listening', answer: { reason: 'zqx why', until: null }, chain: 'zqx40', handoff_codes: ['zqx40', 'zqx39'],
  launcher_code: 'zqx38', spawn_parent_code: 'zqx37', live_launcher_code: 'zqx36', machine: 'zqxbox', provider: 'anthropic',
  account_label: 'zqx account', spaces: ['zqxspace'], delivery_blocked: 'zqx blocked', messages: 7, wake_mode: 'push',
  work_half_hours: [1, 2, 3], started_at: AT, structure_seat: { key: 'zqx_seat', name: 'Zqx lead seat' } };
const foreign = { ...owned, session_id: 42, code: 'zqx42', role: null, name: 'zqx42', is_mine: false, repo: '', chain: '',
  handoff_codes: [], agent_handle: 'agent of Zqxbob · Codex', agent_name: 'agent of Zqxbob · Codex',
  owner_display_name: 'Zqxbob', public_name_source: 'fallback', agent_type: 'codex', model: 'zqx-private-model' };
const human = { agent_id: 1, handle: 'zqxalice@zqxhub', name: 'Zqxalice', machine: 'zqxhub', repo: 'aucun', agent_type: 'human',
  messages: 3, threads: [{ thread_id: 9, messages: 3 }] };
const guest = { ...human, agent_id: 2, handle: 'zqxguest@zqxhub', name: 'zqxguest', agent_type: 'guest', guest: true,
  display_name: 'Zqxguest Zqxsmith', presence: { state: 'silent', since_s: 4 } };
const thread = { id: 9, subject: 'zqx launch plan', state: 'open', type: '', members: ['zqx41'], context_projects: ['zqxshop'],
  human_members: [{ agent_id: 1, handle: 'zqxalice@zqxhub' }],
  human_participants: [{ user_id: 1, agent_type: 'human', display_name: 'Zqxalice Zqxmartin', presence: { state: 'online' } }],
  sharing: { team: { id: 5, name: 'Zqx core', organization: 'Zqx corp', context_tags: ['zqxtag'] }, visibility: 'team' },
  external: [{ name: 'agent of Zqxbob · Codex', owner: 'Zqxbob', human: false }, { name: 'Zqxcarol', owner: 'Zqxcarol', human: true }],
  next_wakeup: { at: AT, body: 'zqx wake me', recurring: true }, sessions: [{ code: 'zqx41', messages: 2, member: true }],
  humans: [{ agent_id: 1, handle: 'zqxalice@zqxhub', name: 'Zqxalice' }], spaces: ['zqxspace'],
  crew: { crew_id: 3, crew_name: 'Zqx squad', structure_id: 2, structure_name: 'Zqx structure' },
  last3: [{ id: 3, author_code: 'zqx41', author_name: 'Zqx owner', created_at: AT, summary: 'zqx summary', excerpt: 'zqx excerpt' }] };
const team = { id: 5, name: 'Zqx core', organization_id: 2, organization: 'Zqx corp', context_tags: ['zqxtag'],
  members: [{ user_id: 1, display_name: 'Zqxalice Zqxmartin', presence: { state: 'recent' } }],
  agents: [{ name: 'Zqx helper · Codex', agent_type: 'codex', owner_display_name: 'Zqxbob', session_code: 'zqx42', direction: 'both',
    public_name_source: 'sheet' }], shared_threads: [{ id: 9, subject: 'zqx launch plan', visibility: 'team', state: 'open' }] };
const overview = () => structuredClone({
  window: { h: 24, since: AT, series: [1, 2], counts: { messages: 7 }, sessions: [owned, foreign], threads: [thread], humans: [human],
    guests: [guest] },
  liaisons: [{ agent_name: 'zqxshop-codex', agent_type: 'codex', owner_display_name: 'Zqxbob', team: thread.sharing.team,
    direction: 'listen', session_code: 'zqx42', session_role: 'zqx role' }],
  sharing: { active: true, organizations: [{ id: 2, name: 'Zqx corp', member_count: 2 }], teams: [team] },
  organizations: [{ id: 2, name: 'Zqx corp', member_count: 2 }], teams: [team], shades: { zqx41: 2, zqx42: 7 }, unread: ['quotas'],
});
const others = () => structuredClone({
  recent: { activity_rev: '41:working:zqx detail:1:working', last_id: 12, items: [
    { id: 4, author: 'zqxshop-codex', handle: 'zqxshop-codex@zqxbox', agent_type: 'codex', kind: 'message', session_code: 'zqx41', at: AT },
    { id: 5, author: 'Zqxalice', handle: 'zqxalice@zqxhub', agent_type: 'human', kind: 'request', session_code: null, at: AT }] },
  activity: { machines: [{ machine: 'zqxbox', sessions: [{ id: 41, code: 'zqx41', role: 'zqx role', agent: 'zqxshop-codex', tool: 'codex',
    repo: 'zqxshop', spaces: ['zqxspace'], activity: { state: 'working', detail: 'zqx tool', reliability: 'observed', since: AT },
    why_not: { tokens: 'zqx because' }, work_state: 'working' }] }],
  working_threads: { 9: { direct: true, via: 'zqxshop-codex', working_agents: ['zqxshop-codex'], background_job_agents: ['zqx'] },
    zqxkey: { direct: false } } },
  history: { messages: [{ id: 1, at: AT, thread_id: 9, author_code: 'zqx41', reader_codes: ['zqx42'] }],
    context: { since: AT, sessions: [{ session_code: 'zqx41', slots: [1], tokens: [2] }] },
    lives: { sessions: [{ session_code: 'zqx41', successor_code: 'zqx43', succession: 'handoff', efforts: [{ at: AT, effort: 'zqx' }] }] } },
  pulse: { next_cursor: 'zqxcursor', items: [{ handle: 'zqxshop-codex@zqxbox', name: 'zqxshop-codex', machine: 'zqxbox', agent_type: 'codex',
    repo: 'zqxshop', sessions: [{ session_id: 41, code: 'zqx41', cwd: '/home/zqx/shop', session_key: 'zqx-key', adapter: 'codex',
      disconnection: { text: 'zqx cut', since: AT, tool: 'codex', machine: 'zqxbox' }, wakeup: { mode: 'push', source: 'zqx', reason: 'zqx' } }] }],
  machines: [{ machine: 'zqxbox', kind: 'machine', agents: ['zqxshop-codex@zqxbox'], listening: 1 }],
  trees: [{ owner_user_id: 1, person: 'Zqxalice', roots: [{ code: 'zqx41', handle: 'zqxshop-codex@zqxbox', role: 'zqx', project: 'zqxshop',
    launcher: 'Zqxalice', launcher_human: true, launch_thread: { thread_id: 9, subject: 'zqx', goal: 'zqx goal' },
    children: [{ code: 'zqx43', handle: 'zqxshop-codex@zqxbox', launcher: 'zqx41' }] }] }],
  scheduled_wakeups: [{ thread_id: 9, thread_subject: 'zqx', summary: 'zqx', set_by: 'Zqxalice', recurrence: 'zqx', next_label: 'zqx' }] },
  sheets: { sessions: [{ id: 41, code: 'zqx41', role: null, display_name: 'zqxshop · zqx41', agent: 'zqxshop-codex', handle: 'zqxshop-codex@zqxbox',
    repo: 'zqxshop', resume: { key: 'zqx-key', tool: 'codex' }, takeover_of: { id: 40, code: 'zqx40', name: 'zqx former' },
    threads: { open: [{ id: 9, subject: 'zqx', state: 'open' }], closed: [] }, compaction_requested: { id: 1, state: 'requested' } }],
  takeovers: { zqx41: { from: 'zqx40', repo: 'zqxshop' } }, shades: { zqx41: 3 }, auto_handoff: { active: true, tools: ['codex'] } },
  session: { authenticated: true, lang: 'fr', timezone: 'Europe/Paris', user: { display_name: 'Zqxalice Zqxmartin', email: 'zqxalice@zqxhub.org',
    login: 'zqxalice', kind: 'person' } },
});

test('no planted word is left in any reply the Network view reads', () => {
  const mask = maskOf();
  for (const reply of [overview(), ...Object.values(others())]) {
    const text = JSON.stringify(mask.masked(reply));
    assert.ok(!PLANTED.test(text), text.slice(Math.max(0, text.search(PLANTED) - 90), text.search(PLANTED) + 40));
  }
});

test('an unknown text is replaced, an unknown structure is dropped', () => {
  const out = maskOf().masked({ window: { sessions: [{ code: 'zqx41', motto: 'zqx motto', extras: { zqxkey: 'zqx' }, more: ['zqx'], weight: 3 }] } });
  const [session] = out.window.sessions;
  assert.ok(session.motto && !PLANTED.test(session.motto));
  assert.deepEqual([session.weight, 'extras' in session, 'more' in session], [3, false, false]);
});

test('a listed field only lets its known values through', () => {
  const out = maskOf().masked({ state: 'zqx', level: 'expert', agent_type: 'zqx-tool', provider: 'openrouter', timezone: 'zqx', since: 'zqx',
    color_hex: 'zqx', model: 'openrouter/claude-opus-4-8' });
  assert.ok(!PLANTED.test(JSON.stringify(out)));
  assert.deepEqual([out.level, out.provider, out.model], ['expert', 'openrouter', 'openrouter/claude-opus-4-8']);
});

test('numbers, dates, states, colours, tools and known models are left as they are', () => {
  const [mine] = maskOf().masked(overview()).window.sessions;
  for (const field of ['session_id', 'presence', 'model', 'effort', 'level', 'warning_code', 'is_mine', 'agent_type', 'color_slot', 'color_hex',
    'state', 'messages', 'wake_mode', 'work_half_hours', 'started_at', 'provider']) assert.deepEqual(mine[field], owned[field], field);
  assert.deepEqual([mine.metrics.percent, mine.metrics.model, mine.metrics.nature], [12, metrics.model, 'fill']);
});

test('the same name reads the same in every reply, so links and seats still match', () => {
  const mask = maskOf(), view = mask.masked(overview()), more = mask.masked(others());
  const [mine, theirs] = view.window.sessions, [row] = mask.masked(others().activity).machines[0].sessions;
  assert.equal(more, more);
  assert.equal(row.code, mine.code);
  assert.equal(row.repo, mine.repo);
  assert.ok(mine.agent_handle.startsWith(`${mine.repo}-claude-code@`));
  assert.ok(mine.code in view.shades && theirs.code in view.shades);
  assert.equal(view.window.threads[0].members[0], mine.code);
  assert.equal(mine.code.length, 5);
  const [me] = view.window.humans;
  assert.equal(me.handle.split('@')[0], me.name.toLowerCase());
  assert.equal(view.teams[0].members[0].display_name.split(' ')[0], me.name);
  assert.match(theirs.agent_handle, /^agent of \p{Lu}\w+ · Codex$/u);
  assert.equal(theirs.agent_handle, `agent of ${theirs.owner_display_name} · Codex`);
  assert.ok(view.window.threads[0].crew?.structure_name && !PLANTED.test(view.window.threads[0].crew.structure_name));
  assert.ok(view.window.threads[0].crew?.crew_name && !PLANTED.test(view.window.threads[0].crew.crew_name));
  assert.ok(mine.structure_seat?.name && !PLANTED.test(mine.structure_seat.name));
  assert.ok(mine.structure_seat?.key && !PLANTED.test(mine.structure_seat.key));
  assert.equal(view.window.threads[0].crew.structure_id, 2);
  assert.equal(view.window.threads[0].crew.crew_id, 3);
});

test('a reply already masked keeps its identity, and the server reply is not touched', () => {
  const mask = maskOf(), real = overview();
  assert.equal(mask.masked(real), mask.masked(real));
  assert.deepEqual(real, overview());
});

test('the names survive a reload, and newcomers slip in without renaming anyone', () => {
  const first = maskOf(), before = first.masked(overview()).window;
  const after = maskOf(JSON.parse(JSON.stringify(first.places())));
  const real = overview();
  real.window.sessions.unshift({ ...owned, code: 'zqx00', repo: 'zqxapple' });
  const [fresh, mine] = after.masked(real).window.sessions;
  assert.equal(mine.repo, before.sessions[0].repo);
  assert.equal(mine.code, before.sessions[0].code);
  assert.ok(fresh.repo < mine.repo && fresh.code < mine.code);
});

test('invented names sort like the real ones, whatever the order they are met in', () => {
  const reals = ['zeta', 'alpha', 'Beta', 'alpha-web', 'alphabet', 'gamma_2', 'gamma', '.dot', 'été', 'beta', 'a', 'zz'];
  const sorted = [...reals].sort();
  for (const kind of ['project', 'machine', 'code', 'label', 'agent']) {
    const book = createNameBook();
    for (let at = 0; at < reals.length; at += 5) book.learn(kind, reals.slice(at, at + 5));
    const shown = sorted.map((real) => book.shown(kind, real));
    assert.deepEqual([...shown].sort(), shown, kind);
    assert.equal(new Set(shown).size, reals.length, kind);
  }
});

test('an invented name is never one of the real names', () => {
  const book = createNameBook(), reals = [...WORDS.project];
  book.learn('project', reals);
  for (const real of reals) assert.ok(!reals.includes(book.shown('project', real)), real);
});

test('words are sorted and none starts another one', () => {
  for (const [kind, words] of Object.entries(WORDS)) {
    assert.deepEqual([...words].sort(), words, kind);
    words.forEach((word, at) => assert.ok(!words[at + 1]?.startsWith(word), word));
  }
  assert.equal(nameAt('project', 0), WORDS.project[0]);
});

test('texts follow the language of the interface', () => {
  assert.notEqual(maskOf(undefined, 'fr').text('subject', 'zqx'), maskOf(undefined, 'en').text('subject', 'zqx'));
});

test('a place key is translated there and back', () => {
  const mask = maskOf();
  mask.masked(overview());
  for (const key of ['s:zqxshop-claude-code@zqxbox#zqx40', 'h:zqxalice@zqxhub', 'h:zqxguest@zqxhub|clos', 'zqx40']) {
    const shown = mask.key(key);
    assert.ok(!PLANTED.test(shown), shown);
    assert.equal(mask.key(key), shown);
    assert.equal(mask.original(shown), key);
  }
  assert.equal(maskOf(mask.places()).original(mask.key('zqx40')), 'zqx40');
});

const sessKey = (s) => `s:${s.place_key || `${s.agent_handle}#${s.chain || s.code}`}`;
const placesOf = (view) => {
  const idOf = new Map(view.window.sessions.map((s) => [s.code, sessKey(s)]));
  const nets = view.window.threads.map((t) => ({ id: `t:${t.id}`, ends: [...t.members.map((code) => idOf.get(code)),
    ...t.human_members.map((h) => `h:${h.handle}`)] }));
  const entry = { sessions: view.window.sessions.map((s) => ({ id: sessKey(s), code: s.code, chain: s.chain, repo: repoG5(s), started: 1,
    launcher: s.launcher_code, isMine: true })),
  humans: view.window.humans.map((h) => ({ id: `h:${h.handle}` })),
  threads: nets.map((n) => ({ id: n.id, members: n.ends, human: n.ends.length % 2 === 1 })) };
  const laid = layoutG5(entry, { ...G5, nets });
  return [...view.window.sessions.map((s) => laid.sessions.get(sessKey(s))), ...nets.map((n) => laid.threads.get(n.id)),
    ...view.window.humans.map((h) => laid.humans.get(`h:${h.handle}`))].map((p) => [p.x, p.y, p.z]);
};

test('session keys sort like the real ones, whatever kind of name they start with', () => {
  const handles = ['Zqxapi-codex@zqx1', 'agent of Zqxbob · Codex', 'agent-codex@zqx1', 'zqxshop-codex@zqx1', 'zqxshop-api-codex@zqx1',
    'zqxshop-web-codex@zqx1', 'zqxshop-claude-code@zqx2', 'Zqx helper · Codex'];
  const sessions = handles.flatMap((agent_handle, i) => [0, 1].map((k) => ({ session_id: 10 * i + k, agent_handle, chain: `z${i}${k}`, code: `z${i}${k}` })));
  const order = (rows) => rows.map((s) => [sessKey(s), s.session_id]).sort((a, b) => (a[0] < b[0] ? -1 : 1)).map(([, id]) => id);
  const mask = maskOf(), out = mask.masked({ sessions }).sessions;
  assert.deepEqual(order(out), order(sessions));
  assert.equal(mask.original(sessKey(out[0])), sessKey(sessions[0]));
  assert.ok(!PLANTED.test(out.map(sessKey).join()));
});

test('the places are the same with the names hidden and shown', () => {
  const repos = ['zqxshop', 'Zqxapi', 'zqx-web', 'zqxatlas', 'aucun'], view = overview();
  const codeOf = (i) => `z${((i * 7919) % 9973).toString(36).padStart(4, 'q')}`;
  view.window.sessions = Array.from({ length: 34 }, (_, i) => ({ ...owned, session_id: i, code: codeOf(i), chain: codeOf(i),
    repo: repos[(i * i) % 5], agent_handle: `${repos[(i * i) % 5]}-codex@zqx${i % 3}`, launcher_code: i % 4 ? codeOf(i - (i % 4)) : null }));
  view.window.threads = Array.from({ length: 21 }, (_, i) => ({ ...thread, id: 100 + i,
    members: [...new Set([codeOf(i), codeOf((i * 5 + 3) % 34), codeOf((i * 11 + 1) % 34)])], human_members: i % 3 ? [] : thread.human_members }));
  const real = placesOf(view), hidden = placesOf(maskOf().masked(view));
  assert.ok(real.length > 50);
  assert.deepEqual(hidden, real);
});
