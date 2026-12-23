// Unit tests for Team Sharing pending agent invites (Frontend UI):
// 1-click approval card data/badge helpers, invite_pending thread event rendering,
// and team thread Participants "Pending" group helpers.
//
// COMMAND (from the repository root):
//   node --test tests/front/for-you/pending-team-invites.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const FY = await import(STATIC + 'js/for-you/for-you-pure.js');
const EV = await import(STATIC + 'js/events/events-pure.js');
const L = await import(STATIC + 'js/core/layout-pure.js');
const { setAppLanguage } = await import(STATIC + 'js/i18n/i18n-pure.js');

test('pendingInviteView formats requester, agent, context strip, and localized title in FR and EN', () => {
  const sample = {
    id: 42,
    thread_id: 99,
    thread_subject: 'Combat Engine Review',
    team_id: 7,
    team_name: 'Game Studio',
    target_agent_id: 12,
    target_agent_name: 'claude-code',
    target_machine_name: 'workstation',
    target_session_id: null,
    requester_handle: 'gemini@workstation',
    reason: 'Better suited for Go review',
    created_at: '2026-12-04T05:00:00Z',
  };

  setAppLanguage('fr');
  const fr = FY.pendingInviteView(sample);
  assert.equal(fr.id, 42);
  assert.equal(fr.requester, 'gemini');
  assert.equal(fr.agentName, 'claude-code');
  assert.equal(fr.machineName, 'workstation');
  assert.equal(fr.title, 'gemini veut faire entrer claude-code dans « Combat Engine Review »');
  assert.equal(fr.agentMeta, 'workstation · privé');
  assert.equal(fr.teamMeta, 'équipe Game Studio');
  assert.equal(fr.reason, 'Better suited for Go review');

  setAppLanguage('en');
  const en = FY.pendingInviteView(sample);
  assert.equal(en.title, 'gemini wants to add claude-code to “Combat Engine Review”');
  assert.equal(en.agentMeta, 'workstation · private');
  assert.equal(en.teamMeta, 'team Game Studio');

  setAppLanguage('fr');
});

test('forYouBadgeCount includes pending_agent_invites when badge is absent or behind', () => {
  const inv = { id: 1, thread_id: 10, target_agent_id: 5, team_id: 2, reason: '' };
  assert.equal(FY.forYouBadgeCount({ pending_agent_invites: [inv] }, 2), 3);
  assert.equal(FY.forYouBadgeCount({ badge: 0, pending_agent_invites: [inv] }, 0), 1);
  assert.equal(FY.forYouBadgeCount({ badge: 4, pending_agent_invites: [inv] }, 1), 4);
  assert.equal(FY.forYouBadgeCount({ badge: 0, pending_agent_invites: [] }, 0), 0);
});

test('forYouParts detects the newcomer guide changing and leaving', () => {
  const g = (state) => ({ guide: { steps: [{ id: 'connect', state }] } });
  assert.notEqual(FY.forYouParts(g('current'), new Set()).top, FY.forYouParts(g('done'), new Set()).top);
  assert.notEqual(FY.forYouParts(g('done'), new Set()).top, FY.forYouParts({ guide: null }, new Set()).top);
});

test('forYouParts detects changes in pending_agent_invites', () => {
  const base = { questions: [], threads: [], pending_agent_invites: [] };
  const withInvite = {
    questions: [],
    threads: [],
    pending_agent_invites: [
      { id: 11, thread_id: 20, target_agent_id: 3, team_id: 4, reason: 'review' },
    ],
  };
  const p1 = FY.forYouParts(base, new Set());
  const p2 = FY.forYouParts(withInvite, new Set());
  assert.notEqual(p1.top, p2.top);
  assert.equal(p1.threads, p2.threads);
});

test('eventRendering and classifyEvent handle invite_pending in FR and EN with warn tone', () => {
  const msg = {
    id: 500,
    kind: 'system',
    event: 'invite_pending',
    event_data: {
      invite_id: 77,
      agent_id: 12,
      agent_name: 'claude-code',
      owner_user_id: 5,
      owner_name: 'OwnerOne',
      requester_handle: 'gemini@host',
      team_name: 'Game Studio',
    },
    content: 'fallback',
  };

  setAppLanguage('fr');
  const rFr = EV.eventRendering(msg);
  assert.equal(rFr.famille, 'arrivee');
  assert.equal(rFr.ton, 'warn');
  assert.equal(rFr.qui, null);
  assert.equal(rFr.texte, 'Invitation en attente de OwnerOne : claude-code demandé par Gemini');

  const cFr = EV.classifyEvent(msg);
  assert.equal(cFr.niveau, 'alerte');
  assert.equal(cFr.action, 'Invitation en attente de OwnerOne');
  assert.equal(cFr.sousTitre, 'claude-code demandé par Gemini');

  setAppLanguage('en');
  const rEn = EV.eventRendering(msg);
  assert.equal(rEn.ton, 'warn');
  assert.equal(rEn.texte, 'Invitation pending from OwnerOne: claude-code requested by Gemini');

  const cEn = EV.classifyEvent(msg);
  assert.equal(cEn.niveau, 'alerte');
  assert.equal(cEn.action, 'Invitation pending from OwnerOne');
  assert.equal(cEn.sousTitre, 'claude-code requested by Gemini');

  setAppLanguage('fr');
});

test('isPendingInviteForCurrentUser matches owner_user_id and falls back to owner_name', () => {
  const ev = { owner_user_id: 5, owner_name: 'OwnerOne' };
  assert.equal(EV.isPendingInviteForCurrentUser(ev, { id: 5, login: 'other', display_name: 'Other' }), true);
  assert.equal(EV.isPendingInviteForCurrentUser(ev, { id: 9, login: 'ownerone', display_name: 'OwnerOne' }), false);
  assert.equal(EV.isPendingInviteForCurrentUser(ev, { id: null, login: 'ownerone', display_name: 'Other' }), true);
  assert.equal(EV.isPendingInviteForCurrentUser(ev, { id: null, login: 'other', display_name: 'OwnerOne' }), true);
  assert.equal(EV.isPendingInviteForCurrentUser(ev, { id: null, login: 'other', display_name: 'Other' }), false);
  assert.equal(EV.isPendingInviteForCurrentUser(ev, null), false);
});

test('groupTeamParticipants and pendingInviteMeta build the 3rd Pending group cleanly', () => {
  setAppLanguage('fr');
  const participants = [
    { handle: 'member1', agent_type: 'human' },
    { handle: 'gemini@host', agent_type: 'gemini' },
  ];
  const pendingInvites = [
    {
      id: 88,
      target_agent_id: 12,
      target_agent_name: 'claude-code',
      owner_user_id: 5,
      owner_name: 'OwnerOne',
      requester_handle: 'gemini@host',
      created_at: '2026-12-04T05:10:00Z',
      can_decide: true,
    },
  ];
  const grouped = L.groupTeamParticipants(participants, 'human', pendingInvites);
  assert.equal(grouped.humans.length, 1);
  assert.equal(grouped.agents.length, 1);
  assert.equal(grouped.pending.length, 1);
  assert.equal(grouped.pending[0].agentName, 'claude-code');
  assert.equal(grouped.pending[0].canDecide, true);
  assert.equal(grouped.pending[0].subtitle, 'privé · demandé par gemini · attend OwnerOne');

  setAppLanguage('en');
  const enMeta = L.pendingInviteMeta(pendingInvites[0]);
  assert.equal(enMeta.subtitle, 'private · requested by gemini · awaiting OwnerOne');
  setAppLanguage('fr');
});

test('UI modules decide pending-invites via API and render /for-you links in participants and event pills', async () => {
  class FakeNode {
    constructor() {
      this.children = [];
      this._textContent = '';
      this.parentNode = null;
    }
    get textContent() {
      if (this.nodeType === 3) return this._textContent;
      return this._textContent + this.children.map((c) => c.textContent).join('');
    }
    set textContent(v) {
      this._textContent = String(v ?? '');
      this.children = [];
    }
    get firstChild() { return this.children[0] || null; }
    appendChild(c) { c.parentNode = this; this.children.push(c); return c; }
    removeChild(c) {
      const i = this.children.indexOf(c);
      if (i >= 0) this.children.splice(i, 1);
      c.parentNode = null;
      return c;
    }
    append(...ns) {
      for (const n of ns) {
        if (n == null || n === false) continue;
        this.appendChild(n instanceof FakeNode ? n : createTextNode(String(n)));
      }
    }
    remove() {
      if (this.parentNode) this.parentNode.removeChild(this);
    }
  }
  const createTextNode = (t) => Object.assign(new FakeNode(), { nodeType: 3, textContent: String(t) });
  function makeEl(tag) {
    const el = new FakeNode();
    el.nodeType = 1;
    el.tagName = tag.toUpperCase();
    el.attrs = {};
    el.dataset = {};
    el.style = { setProperty: (k, v) => { el.style[k] = String(v); } };
    el._classes = new Set();
    el._listeners = new Map();
    el.hidden = false;
    el.disabled = false;
    el.classList = {
      add: (...cs) => cs.forEach((c) => el._classes.add(c)),
      remove: (...cs) => cs.forEach((c) => el._classes.delete(c)),
      toggle: (c, f) => {
        const on = f === undefined ? !el._classes.has(c) : !!f;
        if (on) el._classes.add(c); else el._classes.delete(c);
        return on;
      },
      contains: (c) => el._classes.has(c),
    };
    Object.defineProperty(el, 'className', {
      get: () => [...el._classes].join(' '),
      set: (v) => { el._classes = new Set(String(v || '').split(/\s+/).filter(Boolean)); },
    });
    el.setAttribute = (k, v) => { el.attrs[k] = String(v); };
    el.removeAttribute = (k) => { delete el.attrs[k]; };
    el.getAttribute = (k) => (k in el.attrs ? el.attrs[k] : null);
    el.addEventListener = (type, fn) => {
      if (!el._listeners.has(type)) el._listeners.set(type, []);
      el._listeners.get(type).push(fn);
    };
    el.removeEventListener = () => {};
    el.click = async () => {
      for (const fn of el._listeners.get('click') || []) await fn({ preventDefault: () => {}, stopPropagation: () => {} });
    };
    el.querySelector = () => null;
    el.querySelectorAll = () => [];
    return el;
  }
  const findAll = (root, pred, out = []) => {
    if (!root || !root.children) return out;
    for (const c of root.children) {
      if (c.nodeType === 1 && pred(c)) out.push(c);
      findAll(c, pred, out);
    }
    return out;
  };

  const prevDoc = globalThis.document;
  const prevWin = globalThis.window;
  const prevNode = globalThis.Node;
  const prevFetch = globalThis.fetch;
  const prevAdd = globalThis.addEventListener;
  const prevLocalStorage = globalThis.localStorage;
  const prevMatchMedia = globalThis.matchMedia;

  const posts = [];
  globalThis.Node = FakeNode;
  globalThis.document = {
    createElement: makeEl,
    createElementNS: (_ns, tag) => makeEl(tag),
    createTextNode,
    querySelector: () => null,
    querySelectorAll: () => [],
    addEventListener: () => {},
  };
  globalThis.window = {
    addEventListener: () => {},
    removeEventListener: () => {},
    matchMedia: () => ({ matches: false, addEventListener: () => {}, removeEventListener: () => {} }),
  };
  globalThis.matchMedia = globalThis.window.matchMedia;
  if (!globalThis.addEventListener) globalThis.addEventListener = () => {};
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.fetch = async (url, init = {}) => {
    posts.push({ url: String(url), method: init.method || 'GET', body: init.body ? JSON.parse(init.body) : null });
    return {
      ok: true,
      status: 200,
      headers: new Headers({ 'content-type': 'application/json' }),
      json: async () => ({ ok: true }),
    };
  };

  try {
    const { setCurrentUser } = await import(STATIC + 'js/shell/state.js');
    const { ptState } = await import(STATIC + 'js/for-you/for-you-shared.js');
    const { ptPendingInvites } = await import(STATIC + 'js/for-you/for-you-governance.js');
    const { peopleCard } = await import(STATIC + 'js/participants/participants.js');
    const { createEventPills } = await import(STATIC + 'js/messages/messages-events.js');

    ptState.callbacks.refreshForYou = () => {};

    // 1. Governance pending-invite decision buttons call POST .../decide with expected payloads.
    const makeInv = (id) => ({
      id,
      thread_id: 99,
      thread_subject: 'Combat Engine Review',
      team_id: 7,
      team_name: 'Game Studio',
      target_agent_id: 12,
      target_agent_name: 'claude-code',
      target_machine_name: 'workstation',
      requester_handle: 'gemini@workstation',
      reason: 'Better suited for Go review',
      created_at: '2026-12-04T05:00:00Z',
    });
    const wrap1 = ptPendingInvites([makeInv(42)]);
    const btns1 = findAll(wrap1, (n) => n.classList.contains('pt-pinv-btn'));
    assert.equal(btns1.length, 3);
    await btns1[0].click();
    const wrap2 = ptPendingInvites([makeInv(43)]);
    await findAll(wrap2, (n) => n.classList.contains('pt-pinv-btn'))[1].click();
    const wrap3 = ptPendingInvites([makeInv(44)]);
    await findAll(wrap3, (n) => n.classList.contains('pt-pinv-btn'))[2].click();

    assert.deepEqual(posts, [
      { url: '/api/v3/ui/pending-invites/42/decide', method: 'POST', body: { action: 'thread_only' } },
      { url: '/api/v3/ui/pending-invites/43/decide', method: 'POST', body: { action: 'lend_team', direction: 'both' } },
      { url: '/api/v3/ui/pending-invites/44/decide', method: 'POST', body: { action: 'refuse' } },
    ]);

    // 2. Participants card renders .ppl-group-pending with a /for-you link when can_decide is true.
    const card = peopleCard({
      id: 99,
      scope: 'team',
      team_id: 7,
      participants: [{ handle: 'member1', agent_type: 'human' }],
      pending_invites: [{
        id: 88,
        target_agent_id: 12,
        target_agent_name: 'claude-code',
        owner_user_id: 5,
        owner_name: 'OwnerOne',
        requester_handle: 'gemini@host',
        created_at: '2026-12-04T05:10:00Z',
        can_decide: true,
      }],
    }, new Map());
    assert.equal(findAll(card, (n) => n.classList.contains('ppl-group-pending')).length, 1);
    assert.ok(findAll(card, (n) => n.tagName === 'A' && n.attrs.href === '/for-you').length >= 1);

    // 3. Event pill for invite_pending renders a /for-you link for the target owner.
    setCurrentUser({ id: 5, login: 'ownerone', display_name: 'OwnerOne' });
    const pills = createEventPills({
      getMsgsById: () => new Map(),
      renderText: (txt) => [document.createTextNode(txt)],
      renderMessageEl: () => makeEl('div'),
    });
    const invMsg = {
      id: 500,
      thread_id: 99,
      kind: 'system',
      event: 'invite_pending',
      event_data: {
        invite_id: 77,
        agent_id: 12,
        agent_name: 'claude-code',
        owner_user_id: 5,
        owner_name: 'OwnerOne',
        requester_handle: 'gemini@host',
        team_name: 'Game Studio',
      },
      content: 'fallback',
    };
    const pill = pills.pillEl({ m: invMsg, members: [invMsg], rendering: EV.eventRendering(invMsg) });
    assert.ok(findAll(pill, (n) => n.tagName === 'A' && n.attrs.href === '/for-you').length >= 1);
  } finally {
    if (prevDoc === undefined) delete globalThis.document; else globalThis.document = prevDoc;
    if (prevWin === undefined) delete globalThis.window; else globalThis.window = prevWin;
    if (prevNode === undefined) delete globalThis.Node; else globalThis.Node = prevNode;
    if (prevFetch === undefined) delete globalThis.fetch; else globalThis.fetch = prevFetch;
    if (prevAdd === undefined) delete globalThis.addEventListener; else globalThis.addEventListener = prevAdd;
    if (prevLocalStorage === undefined) delete globalThis.localStorage; else globalThis.localStorage = prevLocalStorage;
    if (prevMatchMedia === undefined) delete globalThis.matchMedia; else globalThis.matchMedia = prevMatchMedia;
  }
});
