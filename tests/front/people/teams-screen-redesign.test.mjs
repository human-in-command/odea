// Unit tests for the redesigned Teams & Organization screen (/teams):
// pure helpers, progressive disclosure architecture, the loans of the Manage
// drawer (read once for the screen, open to whoever lent an agent to the team),
// CSS color hygiene, and FR/EN i18n parity.
//
// COMMAND (from the repository root):
//   node --test tests/front/people/teams-screen-redesign.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';

import * as P from '../../../web/js/people/people-pure.js';
import { setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.js';

function installFakeDom(fetchHandler) {
  const saved = {
    window: globalThis.window,
    document: globalThis.document,
    Node: globalThis.Node,
    fetch: globalThis.fetch,
    location: globalThis.location,
    localStorage: globalThis.localStorage,
    CustomEvent: globalThis.CustomEvent,
    addEventListener: globalThis.addEventListener,
    removeEventListener: globalThis.removeEventListener,
    dispatchEvent: globalThis.dispatchEvent,
    matchMedia: globalThis.matchMedia,
    history: globalThis.history,
    getComputedStyle: globalThis.getComputedStyle,
    requestAnimationFrame: globalThis.requestAnimationFrame,
    cancelAnimationFrame: globalThis.cancelAnimationFrame,
  };
  class FakeNode {
    constructor(tag) {
      this.tagName = String(tag).toUpperCase();
      this.children = [];
      this.parentNode = null;
      this.attributes = {};
      this.dataset = {};
      this.style = { setProperty(k, v) { this[k] = v; } };
      this.hidden = false;
      this.disabled = false;
      this.id = '';
      this.className = '';
      this.textContent = '';
      this.listeners = {};
      this.classList = {
        add: (...cls) => {
          const set = new Set(this.className.split(/\s+/).filter(Boolean));
          for (const c of cls) set.add(c);
          this.className = [...set].join(' ');
        },
        remove: (...cls) => {
          const drop = new Set(cls);
          this.className = this.className.split(/\s+/).filter((c) => c && !drop.has(c)).join(' ');
        },
        contains: (c) => this.className.split(/\s+/).includes(c),
        toggle: (c, force) => {
          const has = this.classList.contains(c);
          const next = force === undefined ? !has : Boolean(force);
          if (next) this.classList.add(c);
          else this.classList.remove(c);
          return next;
        },
      };
    }
    appendChild(child) {
      if (child && child.tagName === '#DOCUMENT-FRAGMENT') {
        for (const grand of child.children) this.appendChild(grand);
        child.children = [];
        return child;
      }
      if (child) { child.parentNode = this; this.children.push(child); }
      return child;
    }
    append(...items) {
      for (const item of items) {
        if (item == null || item === false) continue;
        if (typeof item === 'string' || typeof item === 'number') {
          this.appendChild(globalThis.document.createTextNode(String(item)));
        } else {
          this.appendChild(item);
        }
      }
    }
    get firstChild() { return this.children[0] || null; }
    removeChild(child) {
      const idx = this.children.indexOf(child);
      if (idx !== -1) { this.children.splice(idx, 1); child.parentNode = null; }
      return child;
    }
    setAttribute(k, v) {
      this.attributes[k] = String(v);
      if (k === 'title') this.title = String(v);
      if (k === 'id') this.id = String(v);
      if (k.startsWith('data-')) {
        const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
        this.dataset[camel] = String(v);
      }
    }
    getAttribute(k) {
      if (k in this.attributes) return this.attributes[k];
      if (k.startsWith('data-')) {
        const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
        if (camel in this.dataset) return String(this.dataset[camel]);
      }
      return null;
    }
    removeAttribute(k) { delete this.attributes[k]; }
    addEventListener(t, fn) { (this.listeners[t] ||= []).push(fn); }
    removeEventListener(t, fn) {
      if (this.listeners[t]) this.listeners[t] = this.listeners[t].filter((f) => f !== fn);
    }
    click() {
      for (const fn of this.listeners.click || []) fn({ stopPropagation() {}, preventDefault() {}, target: this });
    }
    contains(other) {
      let cur = other;
      while (cur) { if (cur === this) return true; cur = cur.parentNode; }
      return false;
    }
    focus() {}
    querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
    querySelectorAll(sel) { return queryAll(this, sel); }
  }
  function matchesPart(node, part) {
    if (!part || !node || !node.tagName) return false;
    let rest = part;
    const attrMatches = [];
    rest = rest.replace(/\[([^\]]+)\]/g, (_, expr) => { attrMatches.push(expr); return ''; });
    if (rest.startsWith('#')) {
      if (node.id !== rest.slice(1)) return false;
    } else if (rest.includes('.')) {
      const [tag, ...classes] = rest.split('.');
      if (tag && node.tagName !== tag.toUpperCase()) return false;
      for (const c of classes) if (!node.classList.contains(c)) return false;
    } else if (rest && node.tagName !== rest.toUpperCase()) {
      return false;
    }
    for (const expr of attrMatches) {
      const [k, rawVal] = expr.split('=');
      const actual = node.getAttribute(k);
      if (rawVal === undefined) {
        if (actual === null) return false;
      } else if (actual !== rawVal.replace(/^['"]|['"]$/g, '')) {
        return false;
      }
    }
    return true;
  }
  function queryAll(root, sel, out = []) {
    for (const child of root.children || []) {
      if (matchesPart(child, sel.trim())) out.push(child);
      queryAll(child, sel, out);
    }
    return out;
  }

  const body = new FakeNode('body');
  const docEl = new FakeNode('html');
  docEl.appendChild(body);
  globalThis.window = globalThis;
  globalThis.Node = FakeNode;
  globalThis.CustomEvent = class CustomEvent {
    constructor(type, opts) { this.type = type; Object.assign(this, opts); }
  };
  globalThis.addEventListener = () => {};
  globalThis.removeEventListener = () => {};
  globalThis.dispatchEvent = () => true;
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, addListener() {} });
  globalThis.history = { replaceState() {}, pushState() {} };
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
  globalThis.requestAnimationFrame = (fn) => { fn(); return 1; };
  globalThis.cancelAnimationFrame = () => {};
  globalThis.location = { hash: '', pathname: '/teams', href: 'http://odea.test/teams', origin: 'http://odea.test' };
  globalThis.localStorage = {
    _m: new Map(),
    getItem(k) { return this._m.has(k) ? this._m.get(k) : null; },
    setItem(k, v) { this._m.set(k, String(v)); },
    removeItem(k) { this._m.delete(k); },
  };
  globalThis.fetch = fetchHandler;
  globalThis.document = {
    head: new FakeNode('head'),
    body,
    documentElement: docEl,
    createElement: (tag) => new FakeNode(tag),
    createElementNS: (_ns, tag) => new FakeNode(tag),
    createTextNode: (v) => { const t = new FakeNode('#text'); t.textContent = String(v); return t; },
    createDocumentFragment: () => new FakeNode('#document-fragment'),
    querySelector: (sel) => body.querySelector(sel),
    querySelectorAll: (sel) => body.querySelectorAll(sel),
    addEventListener: () => {},
    removeEventListener: () => {},
  };
  return {
    body,
    FakeNode,
    restore: () => {
      for (const [k, v] of Object.entries(saved)) {
        if (v === undefined) delete globalThis[k];
        else globalThis[k] = v;
      }
    },
  };
}

test('normalizePeopleTab defaults to teams and accepts members', () => {
  assert.equal(P.normalizePeopleTab('teams'), 'teams');
  assert.equal(P.normalizePeopleTab('members'), 'members');
  assert.equal(P.normalizePeopleTab('unknown'), 'teams');
  assert.equal(P.normalizePeopleTab(null), 'teams');
});

test('splitInvitations handles both explicit pending state and omitted server state', () => {
  const { pending, past } = P.splitInvitations([
    { id: 1, label: 'Alice' }, // Go server omits state for active pending invitations
    { id: 2, label: 'Bob', state: 'pending' },
    { id: 3, label: 'Carol', state: 'used' },
    { id: 4, label: 'Dave', state: 'revoked' },
  ]);
  assert.deepEqual(pending.map((i) => i.id), [1, 2]);
  assert.deepEqual(past.map((i) => i.id), [3, 4]);
});

test('defaultInviteTeamId prefers default General team and falls back to first team', () => {
  assert.equal(P.defaultInviteTeamId([
    { id: 2, name: 'Studio', is_default: false },
    { id: 1, name: 'Général', is_default: true },
  ]), '1');
  assert.equal(P.defaultInviteTeamId([
    { id: 5, name: 'Ops', is_default: false },
  ]), '5');
  assert.equal(P.defaultInviteTeamId([]), '');
});

test('resolveInvitationTeamName resolves team string or team_id with localized General', () => {
  const teams = [
    { id: 1, name: 'Général', is_default: true },
    { id: 2, name: 'Studio', is_default: false },
  ];
  assert.equal(P.resolveInvitationTeamName({ team_id: 1 }, teams, 'General'), 'General');
  assert.equal(P.resolveInvitationTeamName({ team_id: 2 }, teams, 'General'), 'Studio');
  assert.equal(P.resolveInvitationTeamName({ team: 'Général' }, teams, 'General'), 'General');
  assert.equal(P.resolveInvitationTeamName({ team: 'Design' }, teams, 'General'), 'Design');
  assert.equal(P.resolveInvitationTeamName({}, teams, 'General'), null);
});

test('formatMemberLabel prefers display_name and falls back to login', () => {
  const map = P.memberLookup([
    { login: 'alice', display_name: 'Alice Martin' },
    { login: 'bob', display_name: '' },
  ]);
  assert.equal(P.formatMemberLabel('alice', map).primary, 'Alice Martin');
  assert.equal(P.formatMemberLabel('bob', map).primary, 'bob');
  assert.equal(P.formatMemberLabel('unknown', map).primary, 'unknown');
});

test('orgSummaryStats counts teams, members, and pending invites for managers only', () => {
  const baseOrg = {
    can_manage: true,
    teams: [{ id: 1 }, { id: 2 }],
    members: [{ login: 'a' }, { login: 'b' }, { login: 'c' }],
    invitations: [{ id: 10 }, { id: 11, state: 'used' }],
  };
  assert.deepEqual(P.orgSummaryStats(baseOrg), {
    teamCount: 2,
    memberCount: 3,
    pendingInviteCount: 1,
  });
  assert.deepEqual(P.orgSummaryStats({ ...baseOrg, can_manage: false }), {
    teamCount: 2,
    memberCount: 3,
    pendingInviteCount: 0,
  });
});

test('permissions helpers guard member removal, org departure, and thread creation', () => {
  const org = {
    can_manage: true,
    my_role: 'admin',
    members: [
      { login: 'owner1', role: 'owner', is_me: false },
      { login: 'admin1', role: 'admin', is_me: true },
      { login: 'member1', role: 'member', is_me: false },
    ],
  };
  assert.equal(P.canManageMember(org, org.members[0]), false); // admin cannot remove owner
  assert.equal(P.canManageMember(org, org.members[1]), false); // cannot remove self
  assert.equal(P.canManageMember(org, org.members[2]), true);
  assert.equal(P.canLeaveOrganization(org), true);
  assert.equal(P.canLeaveOrganization({ ...org, my_role: 'owner' }), false); // last owner

  const team = { id: 1, members: ['owner1', 'member1'] };
  assert.equal(P.canOpenTeamThread(org, team, { login: 'member1' }), true);
  assert.equal(P.canOpenTeamThread(org, team, { login: 'admin1' }), false);
  assert.equal(P.canOpenTeamThread({ ...org, my_role: 'guest' }, team, { login: 'member1' }), false);
});

test('availableInviteRoles includes member, admin, guest and gates owner to owners', () => {
  const roles = ['owner', 'admin', 'member', 'guest'];
  assert.deepEqual(P.availableInviteRoles(roles, false), ['admin', 'member', 'guest']);
  assert.deepEqual(P.availableInviteRoles(roles, true), ['owner', 'admin', 'member', 'guest']);
});

test('loadPeople renders the 2-tab layout, fetches unfiltered people, and opens Manage for team loans', async () => {
  const calls = [];
  const jsonRes = (data) => ({
    ok: true,
    status: 200,
    headers: { get: () => 'application/json' },
    json: async () => data,
    text: async () => JSON.stringify(data),
  });
  const peoplePayload = {
    organizations: [{
      id: 1,
      name: 'Acme',
      can_manage: false,
      my_role: 'member',
      teams: [
        { id: 10, name: 'Studio', is_default: false, thread_count: 1, members: ['alice'] },
      ],
      members: [
        { login: 'alice', display_name: 'Alice', role: 'member', is_me: true },
      ],
      invitations: [],
      former_members: [],
    }],
  };
  const availabilitiesPayload = {
    items: [
      { id: 7, agent: { name: 'codex', machine: 'alpha' }, team: { id: 10, name: 'Studio' }, direction: 'both', active: true },
    ],
  };
  const dom = installFakeDom(async (url) => {
    const u = String(url);
    calls.push(u);
    if (u.includes('/api/v3/ui/availabilities')) return jsonRes(availabilitiesPayload);
    if (u.includes('/api/v3/ui/people')) return jsonRes(peoplePayload);
    return jsonRes({});
  });
  try {
    const view = new dom.FakeNode('div');
    view.id = 'view-personnes';
    dom.body.appendChild(view);

    const { loadPeople } = await import('../../../web/js/people/people.js');
    setAppLanguage('fr');
    await loadPeople();

    assert.ok(calls.some((u) => u.includes('/api/v3/ui/people')));
    assert.ok(calls.some((u) => u.includes('/api/v3/ui/availabilities')));
    assert.equal(calls.some((u) => /\/api\/v3\/ui\/teams\/\d+\/agents/.test(u)), false);
    assert.equal(calls.some((u) => u.includes('/api/v3/machines')), false);

    assert.ok(view.querySelector('[role="tablist"]'), '2-tab bar is rendered');
    assert.ok(view.querySelector('.pp-teams-grid'), 'teams grid is rendered');

    const manageBtn = view.querySelector('.pp-team-manage-btn');
    assert.ok(manageBtn, 'Manage button is shown for a member with a loan in the team');
    manageBtn.click();
    assert.ok(view.querySelector('.pp-team-manage'), 'Manage drawer opens with the team loans');
    assert.ok(view.querySelector('.team-agent-row'), 'Team loans are rendered in the drawer');
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});

test('needsTeamBeforeInvite detects organizations with 0 teams', () => {
  assert.equal(P.needsTeamBeforeInvite(null), true);
  assert.equal(P.needsTeamBeforeInvite({ teams: [] }), true);
  assert.equal(P.needsTeamBeforeInvite({ teams: [{ id: 3, name: 'Studio' }] }), false);
});

test('teamThreadCount and canDeleteTeam enforce manager role and 0 threads', () => {
  const managerOrg = { can_manage: true, my_role: 'owner' };
  const memberOrg = { can_manage: false, my_role: 'member' };

  assert.equal(P.teamThreadCount({ id: 1, thread_count: 0 }), 0);
  assert.equal(P.teamThreadCount({ id: 1, thread_count: 3 }), 3);
  assert.equal(P.teamThreadCount({ id: 1 }), 0);
  assert.equal(P.teamThreadCount({ id: 1, thread_count: -2 }), 0);

  assert.equal(P.canDeleteTeam(managerOrg, { id: 1, thread_count: 0 }), true);
  assert.equal(P.canDeleteTeam(managerOrg, { id: 1 }), true);
  assert.equal(P.canDeleteTeam(managerOrg, { id: 1, thread_count: 1 }), false);
  assert.equal(P.canDeleteTeam(memberOrg, { id: 1, thread_count: 0 }), false);
  assert.equal(P.canDeleteTeam(managerOrg, null), false);
});

test('new Teams screen i18n keys exist in both FR and EN', () => {
  const keys = [
    'people.cta_new_team',
    'people.cta_invite',
    'people.tabs_aria',
    'people.tab_teams',
    'people.tab_members',
    'people.team_member_badge',
    'people.team_open_thread_short',
    'people.team_manage',
    'people.team_manage_close',
    'people.team_default_note',
    'people.team_invite_copy',
    'people.new_team_title',
    'people.invite_generate',
    'people.invite_options',
    'people.invite_team_default',
    'people.invite_team',
    'people.invite_need_team',
    'people.private_space_note',
    'people.team_delete',
    'people.team_delete_confirm',
    'people.team_delete_not_empty',
    'people.revoke',
    'people.close',
  ];
  for (const lang of ['fr', 'en']) {
    setAppLanguage(lang);
    for (const key of keys) {
      const val = tp(key);
      assert.ok(val && val !== key, `Missing ${lang} translation for ${key}`);
    }
  }
  setAppLanguage('fr');
});

test('loadPeople displays unreadSentence when GET /api/v3/ui/people returns unread parts', async () => {
  const dom = installFakeDom(async (url) => {
    if (String(url).includes('/api/v3/ui/availabilities')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ items: [] }) };
    }
    return {
      ok: true,
      status: 200,
      headers: { get: () => null },
      json: async () => ({
        me: { login: 'alice' },
        roles: ['member'],
        organizations: [{
          id: 1, name: 'Org', my_role: 'member', can_manage: false,
          members: [{ login: 'alice', role: 'member' }],
          teams: [{ id: 10, name: 'Core', is_default: true, members: ['alice'] }],
          invitations: [],
        }],
        unread: ['project_index'],
      }),
    };
  });

  try {
    const view = new dom.FakeNode('div');
    view.id = 'view-personnes';
    dom.body.appendChild(view);

    const { loadPeople } = await import('../../../web/js/people/people.js');
    const { unreadSentence } = await import('../../../web/js/core/unread-pure.js');
    setAppLanguage('en');
    await loadPeople();

    const line = view.querySelector('.error-line');
    assert.ok(line, 'unread line rendered');
    assert.equal(line.attributes.role, 'status');
    assert.equal(line.textContent, unreadSentence(['project_index'], 'en'));
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});
