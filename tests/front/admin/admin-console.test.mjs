
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import { setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.ts';

const chemin = fileURLToPath(new URL('../../../web/js/admin/admin-console-pure.ts', import.meta.url));
const P = await import(chemin);

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`FAIL: ${nom}\n  ${e.message}`); }
}

function stockage() {
  const m = new Map();
  return {
    getItem: (k) => (m.has(k) ? m.get(k) : null),
    setItem: (k, v) => m.set(k, String(v)),
    removeItem: (k) => m.delete(k),
  };
}
const refus = { getItem() { throw new Error('SecurityError'); },
  setItem() { throw new Error('QuotaExceeded'); }, removeItem() { throw new Error('x'); } };

cas('view mode: defaults to admin, reads and writes, never throws', () => {
  const st = stockage();
  assert.equal(P.readViewMode(st), 'admin', 'default shows the admin chrome');
  assert.equal(P.readViewMode(null), 'admin');
  assert.equal(P.readViewMode(refus), 'admin', 'a refusing storage keeps the default');
  assert.equal(P.writeViewMode(st, 'standard'), true);
  assert.equal(P.readViewMode(st), 'standard');
  assert.equal(st.getItem(P.VIEW_MODE_KEY), 'standard');
  assert.equal(P.writeViewMode(st, 'admin'), true);
  assert.equal(st.getItem(P.VIEW_MODE_KEY), null, 'back to admin clears the key');
  assert.equal(P.readViewMode(st), 'admin');
  assert.equal(P.writeViewMode(refus, 'standard'), false, 'a refused write says so');
  assert.equal(P.writeViewMode(null, 'standard'), false);
});

cas('chrome state: the Admin tab follows the session flag and the mode', () => {
  const st = stockage();
  const admin = { platform_admin: true };
  const member = { platform_admin: false };
  let s = P.adminViewState(admin, st);
  assert.equal(s.adminTab, true);
  assert.equal(s.reentry, false);
  assert.equal(s.consoleAllowed, true);
  P.writeViewMode(st, 'standard');
  s = P.adminViewState(admin, st);
  assert.equal(s.adminTab, false, 'standard-user view hides the admin chrome');
  assert.equal(s.reentry, true, 'the Options menu keeps the way back');
  assert.equal(s.consoleAllowed, true);
  s = P.adminViewState(member, st);
  assert.equal(s.adminTab, false);
  assert.equal(s.reentry, false);
  assert.equal(s.consoleAllowed, false);
  P.writeViewMode(st, 'admin');
  s = P.adminViewState(member, st);
  assert.equal(s.adminTab, false, 'even in admin mode, a non-admin sees no admin tab');
  assert.equal(s.reentry, false);
  s = P.adminViewState(null, st);
  assert.equal(s.adminTab, false);
  assert.equal(s.reentry, false);
});

cas('an administration account never enters the standard user view', () => {
  const st = stockage();
  P.writeViewMode(st, 'standard');
  const state = P.adminViewState({ kind: 'administration' }, st);
  assert.equal(state.adminTab, true);
  assert.equal(state.reentry, false);
});

cas('health cards: one tile per fact, the tone follows the state', () => {
  const cards = P.healthCards({
    version: '0.1.240', commit: 'ab12cd3', db_ok: true,
    active_sessions: 4, active_machines: 2, pending_enrollments: 0,
  });
  assert.deepEqual(cards.map((c) => c.key), ['version', 'db', 'sessions', 'machines', 'pending']);
  const byKey = Object.fromEntries(cards.map((c) => [c.key, c]));
  assert.equal(byKey.version.tone, '');
  assert.ok(byKey.version.value.includes('0.1.240'));
  assert.ok(byKey.version.value.includes('ab12cd3'));
  assert.equal(byKey.db.tone, 'ok');
  assert.equal(byKey.sessions.tone, 'ok');
  assert.equal(byKey.pending.tone, '', 'no pending enrollment stays neutral');
  assert.equal(byKey.sessions.value, '4');

  const degraded = P.healthCards({ version: '0.1.240', db_ok: false, pending_enrollments: 3 });
  const d = Object.fromEntries(degraded.map((c) => [c.key, c]));
  assert.equal(d.db.tone, 'bad', 'an unreachable database is the bad tone');
  assert.equal(d.pending.tone, 'warn', 'waiting enrollments draw the eye');
  assert.equal(d.machines.value, '0', 'a missing counter reads zero');

  const vide = P.healthCards(null);
  assert.equal(vide.length, 5, 'even without a system object the board keeps its shape');
  assert.equal(Object.fromEntries(vide.map((c) => [c.key, c])).db.tone, '');
});

cas('health cards: a database newer than the server is named, and survives the allowlist', () => {
  const out = P.sanitizeOverview({ system: { db_ok: true, unknown_migrations: ['999999_later.sql'] } });
  const card = P.healthCards(out.system).find((c) => c.key === 'schema');
  assert.equal(card.tone, 'warn');
  assert.ok(card.value.includes('999999_later.sql'));
  assert.equal(P.healthCards({ unknown_migrations: [] }).find((c) => c.key === 'schema'), undefined);
});

const USERS = [
  { id: 3, login: 'zoe', display_name: 'Zoe Late', machine_count: 0, session_count: 0 },
  { id: 1, login: 'root', display_name: 'Root Admin', machine_count: 4, session_count: 9 },
  { id: 2, login: 'marc', display_name: 'Marc Maker', machine_count: 2, session_count: 1 },
];

cas('users: query on login and display name, every word must match', () => {
  assert.deepEqual(P.filterUsers(USERS, { query: '' }).map((u) => u.login), ['root', 'marc', 'zoe']);
  assert.deepEqual(P.filterUsers(USERS, { query: 'marc' }).map((u) => u.login), ['marc']);
  assert.deepEqual(P.filterUsers(USERS, { query: 'ZOE' }).map((u) => u.login), ['zoe'], 'the query is case-insensitive');
  assert.deepEqual(P.filterUsers(USERS, { query: 'maker marc' }).map((u) => u.login), ['marc'], 'multi-word');
  assert.deepEqual(P.filterUsers(USERS, { query: 'marc zoe' }), [], 'all words must match');
  assert.deepEqual(P.filterUsers(null, {}), []);
});

cas('users: sorts oldest-first by default, then login, machines, sessions', () => {
  assert.deepEqual(P.filterUsers(USERS).map((u) => u.id), [1, 2, 3]);
  assert.deepEqual(P.filterUsers(USERS, { sort: 'login' }).map((u) => u.login), ['marc', 'root', 'zoe']);
  assert.deepEqual(P.filterUsers(USERS, { sort: 'machines' }).map((u) => u.login), ['root', 'marc', 'zoe']);
  assert.deepEqual(P.filterUsers(USERS, { sort: 'sessions' }).map((u) => u.login), ['root', 'marc', 'zoe']);
  assert.deepEqual(P.filterUsers(USERS, { sort: 'nonsense' }).map((u) => u.id), [1, 2, 3], 'unknown sort falls back');
});

const MACHINES = [
  { name: 'alpha', owner_login: 'root', owner_name: 'Root Admin', online: true, retired: false },
  { name: 'beta', owner_login: 'marc', owner_name: 'Marc Maker', online: false, retired: false },
  { name: 'oldbox', owner_login: 'root', owner_name: 'Root Admin', online: false, retired: true },
];

cas('machines: state filter and query on name or owner', () => {
  assert.deepEqual(P.filterMachines(MACHINES, { filter: 'all' }).map((m) => m.name), ['alpha', 'beta', 'oldbox']);
  assert.deepEqual(P.filterMachines(MACHINES, { filter: 'online' }).map((m) => m.name), ['alpha']);
  assert.deepEqual(P.filterMachines(MACHINES, { filter: 'retired' }).map((m) => m.name), ['oldbox']);
  assert.deepEqual(P.filterMachines(MACHINES, { query: 'root' }).map((m) => m.name), ['alpha', 'oldbox']);
  assert.deepEqual(P.filterMachines(MACHINES, { query: 'beta marc' }).map((m) => m.name), ['beta']);
  assert.deepEqual(P.filterMachines(null, {}), []);
});

cas('allowlist: unknown fields never survive the sanitize step', () => {
  const out = P.sanitizeOverview({
    system: { version: '0.1.240', commit: 'c1', db_ok: true, active_sessions: 1,
      active_machines: 1, pending_enrollments: 0, root_password: 'hunter2' },
    users: [{ id: 1, login: 'root', display_name: 'Root', platform_admin: true, state: 'active',
      machine_count: 1, session_count: 0, created_at: '2026-12-08T00:00:00Z',
      email: 'root@example.test', private_thread_subject: 'secret subject' }],
    organizations: [{ id: 1, name: 'Org', member_count: 2, team_count: 1, invite_code: 'abc123' }],
    machines: [{ name: 'alpha', owner_login: 'root', owner_name: 'Root', online: true,
      retired: false, last_seen_at: null, is_operator: false, token_hash: 'deadbeef',
      identities: [{ name: 'agent@alpha' }] }],
    messages: [{ content: 'private message body' }],
    threads: [{ subject: 'private thread subject' }],
  });
  assert.deepEqual(Object.keys(out.system).sort(),
    ['active_machines', 'active_sessions', 'commit', 'db_ok', 'pending_enrollments', 'version']);
  assert.deepEqual(Object.keys(out.users[0]).sort(),
    ['created_at', 'display_name', 'id', 'login', 'machine_count', 'platform_admin', 'session_count', 'state']);
  assert.deepEqual(Object.keys(out.organizations[0]).sort(),
    ['id', 'member_count', 'name', 'team_count']);
  assert.deepEqual(Object.keys(out.machines[0]).sort(),
    ['last_seen_at', 'name', 'online', 'owner_login', 'owner_name', 'retired']);
  const flat = JSON.stringify(out);
  for (const leaked of ['hunter2', 'secret subject', 'private message body', 'private thread subject',
    'deadbeef', 'root@example.test', 'invite_code', 'identities']) {
    assert.ok(!flat.includes(leaked), `the console must never carry ${leaked}`);
  }
  assert.equal(out.users[0].login, 'root', 'the known fields stay');
});

cas('allowlist: a missing or malformed overview becomes an empty, renderable one', () => {
  const out = P.sanitizeOverview(null);
  assert.deepEqual(out, { system: {}, update: null, users: [], organizations: [], machines: [] });
  const weird = P.sanitizeOverview({ system: 3, users: 'nope', machines: [null, 7] });
  assert.deepEqual(weird.users, []);
  assert.deepEqual(weird.machines, []);
});

cas('labels: EN and FR both carry every key of the console', () => {
  const en = {}; const fr = {};
  const before = P.admT('adm.title');
  setAppLanguage('en');
  const enTitle = P.admT('adm.title');
  const enSwitch = P.admT('adm.switch_standard');
  const enSeen = P.admT('adm.machine_seen', { quand: '2 min' });
  setAppLanguage('fr');
  const frTitle = P.admT('adm.title');
  const frSwitch = P.admT('adm.switch_standard');
  const frSeen = P.admT('adm.machine_seen', { quand: '2 min' });
  assert.equal(enTitle, 'Administration');
  assert.equal(enSwitch, 'Standard user view');
  assert.match(enSeen, /seen 2 min/);
  assert.equal(frTitle, 'Administration');
  assert.notEqual(frSwitch, enSwitch, 'the two languages say it each their way');
  assert.match(frSeen, /vue 2 min/);
  setAppLanguage('en');
  assert.equal(P.admT('adm.user_machines', { n: 3 }), '3 machine(s)');
  setAppLanguage('fr');
  assert.equal(P.admT('adm.user_machines', { n: 3 }), '3 machine(s)');
  assert.equal(before, frTitle);
});

cas('labels: an unknown key is returned as is, the language falls back to fr', () => {
  setAppLanguage('en');
  assert.equal(P.admT('adm.not_a_key'), 'adm.not_a_key');
  setAppLanguage('fr');
});

cas('labels: the update stamp carries its own label, the console adds none (#1028)', () => {
  for (const lang of ['en', 'fr']) {
    setAppLanguage(lang);
    assert.equal(P.admT('adm.updated', { quand: 'x' }), 'adm.updated', `${lang}: no second label in the console catalog`);
    const stamp = tp('network.updated', { heure: '21:12' });
    assert.equal(stamp, lang === 'en' ? 'updated 21:12' : 'mis à jour 21:12', `${lang}: the label appears once`);
  }
  setAppLanguage('fr');
});

const release = { version: '1.4.0', published_at: '2027-03-01T10:00:00Z', notes_url: 'https://example.test/n' };

cas('update line: one sentence per state, up to date only when the server says so', () => {
  setAppLanguage('en');
  const line = (update) => P.updateLine(update);
  assert.equal(line(null), null, 'a server without the field shows nothing');
  assert.match(line({ state: 'disabled' }).text, /ODEA_UPDATE_CHECK/);
  assert.match(line({ state: 'unchecked' }).text, /no answer yet/);
  assert.match(line({ state: 'up_to_date', checked_at: '2027-03-01T10:00:00Z' }).text, /^No newer version/);
  const available = line({ state: 'update_available', release });
  assert.equal(available.tone, 'warn');
  assert.match(available.text, /1\.4\.0 is available, published .*Mar/);
  assert.equal(available.link.href, release.notes_url);
  assert.match(line({ state: 'not_comparable', release }).text, /cannot be compared/);
  const failing = line({ state: 'unavailable', failing_since: '2027-03-02T10:00:00Z' });
  assert.match(failing.text, /^Could not check since .*Mar/);
  assert.doesNotMatch(failing.text, /No newer/);
  assert.equal(failing.link, null);
  assert.match(line({ state: 'unavailable', failing_since: '2027-03-02T10:00:00Z', release }).text, /was already announced/);
  assert.match(line({ state: 'unavailable' }).text, /^Could not check for/);
  setAppLanguage('fr');
  assert.match(line({ state: 'unavailable', failing_since: '2027-03-02T10:00:00Z' }).text, /Impossible de vérifier depuis/);
});

cas('update line: only an https link, and only allowlisted fields reach the screen', () => {
  const bad = { ...release, notes_url: 'javascript:alert(1)' };
  assert.equal(P.updateLine({ state: 'update_available', release: bad }).link, null);
  const clean = P.sanitizeOverview({ update: { state: 'update_available', secret: 'x', release: { ...release, secret: 'y' } } });
  assert.deepEqual(clean.update, { state: 'update_available', release });
  assert.equal(P.sanitizeOverview({}).update, null);
});

cas('missing settings: one row per missing code with its env var and localized effect, none when complete', () => {
  assert.deepEqual(P.missingSettings(null), []);
  assert.deepEqual(P.missingSettings({}), []);
  assert.deepEqual(P.missingSettings({ missing_settings: [] }), []);

  const out = P.sanitizeOverview({
    system: { db_ok: true, missing_settings: ['public_url', 'passkey_rp_id', 'timezone', 'secret_key'] },
  });
  setAppLanguage('en');
  const enRows = P.missingSettings(out.system);
  assert.deepEqual(enRows.map((r) => r.envVar), [
    'ODEA_PUBLIC_URL',
    'ODEA_PASSKEY_RP_ID',
    'ODEA_TIMEZONE',
    'ODEA_SECRET_KEY',
  ]);
  assert.match(enRows[0].effect, /Guest links/);
  assert.match(enRows[2].effect, /UTC/);

  setAppLanguage('fr');
  const frRows = P.missingSettings(out.system);
  assert.match(frRows[0].effect, /liens d’accès invité/);
  assert.match(frRows[3].effect, /ne peuvent pas être enregistrées/);
  assert.deepEqual(P.missingSettings({ missing_settings: ['unknown_code'] }), []);
});

console.log(`${n - echecs}/${n} cas`);
if (echecs) throw new Error(`${echecs} failure(s)`);
