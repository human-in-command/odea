import { test as nodeTest } from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

function test(name, fn) {
  return nodeTest(name, async (t) => {
    const prevAdd = Object.getOwnPropertyDescriptor(globalThis, 'addEventListener');
    const prevRemove = Object.getOwnPropertyDescriptor(globalThis, 'removeEventListener');
    const { restore } = installDom();
    globalThis.addEventListener ??= () => {};
    globalThis.removeEventListener ??= () => {};
    const { chooseLanguage } = await import('../../../web/js/i18n/i18n.ts');
    await chooseLanguage('en');
    try {
      return await fn(t);
    } finally {
      await chooseLanguage('fr');
      restore();
      if (prevAdd) Object.defineProperty(globalThis, 'addEventListener', prevAdd);
      else delete globalThis.addEventListener;
      if (prevRemove) Object.defineProperty(globalThis, 'removeEventListener', prevRemove);
      else delete globalThis.removeEventListener;
    }
  });
}

function findAll(node, pred, out = []) {
  if (!node || typeof node !== 'object') return out;
  if (pred(node)) out.push(node);
  for (const c of node.children || []) findAll(c, pred, out);
  return out;
}

test('pastCard renders settled questions and all non-question history entry kinds read-only', async () => {
  const { dom, restore } = installDom();
  const navigated = [];
  const savedGlobals = {
    location: globalThis.location,
    history: globalThis.history,
    dispatchEvent: globalThis.dispatchEvent,
  };
  globalThis.location = { pathname: '/', search: '', hash: '' };
  globalThis.history = {
    pushState: (_s, _t, path) => navigated.push(String(path)),
    replaceState: (_s, _t, path) => navigated.push(String(path)),
  };
  globalThis.dispatchEvent = () => true;
  try {
    const { setAppLanguage } = await import('../../../web/js/i18n/i18n-pure.ts');
    setAppLanguage('en');
    globalThis.window.addEventListener ??= () => {};
    globalThis.removeEventListener ??= () => {};
    const { pastCard } = await import('../../../web/js/for-you/for-you-past-card.ts');
    const { dressCard } = await import('../../../web/js/for-you/for-you-card-dress.ts');

    const questionCard = pastCard({
      request_id: 42,
      thread_id: 7,
      thread_subject: 'Deploy',
      author_handle: 'agent@box',
      author_session_role: 'Builder',
      content: '**Ship now?**\nAll checks are green.',
      options: ['Yes — merge', 'Wait — tomorrow'],
      answer_options: [0],
      answered_at: '2026-01-02T10:00:00Z',
      answered_by_name: 'Sam',
      created_at: '2026-01-02T09:00:00Z',
      waiting: false,
      all_spaces: false,
      spaces: null,
    });
    assert.ok(questionCard.classList.contains('pt-fr-past'));
    assert.equal(questionCard.classList.contains('pt-fr-past-entry'), false);
    assert.equal(questionCard.querySelector('.pt-ctitle').textContent, 'Ship now?');
    assert.ok(questionCard.querySelector('.pt-cwho .pt-cage'), 'past question shows its timestamp in the header');
    dressCard(questionCard, undefined);
    assert.ok(questionCard.querySelector('.pt-oc-side .pt-copts'), 'settled choice questions keep their right column');
    assert.ok(questionCard.querySelector('.pt-actions .pt-fr-open'), 'open thread action sits in the top action bar');

    const deckCard = pastCard({
      kind: 'deck',
      id: 9,
      sub_state: 'decide',
      outcome: 'answered',
      title: 'Architecture review',
      summary: 'Pick one option per panel.',
      actor_session_role: 'Architect',
      thread_id: 12,
      thread_subject: 'Architecture',
      deck_round: 2,
      deck_blocks_total: 4,
      deck_blocks_decided: 4,
      created_at: '2026-01-02T08:00:00Z',
      decided_at: '2026-01-02T11:00:00Z',
      all_spaces: false,
      spaces: null,
    });
    assert.ok(deckCard.textContent.includes('Version 2'));
    assert.ok(deckCard.textContent.includes('4/4 panels decided'));
    assert.ok(deckCard.querySelector('.pt-fr-deck-meta'), 'past deck renders compact meta line instead of table');
    assert.equal(deckCard.querySelector('.pt-fr-facts'), null);
    assert.equal(deckCard.querySelector('.pt-fr-open').textContent, 'Open thread');
    deckCard.querySelector('.pt-fr-open').dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });
    assert.equal(navigated.at(-1), '/threads/12');
    dressCard(deckCard, undefined);
    assert.ok(deckCard.querySelector('.pt-oc-side .pt-fr-open-doc'), 'past deck pins Open the document in the sticky bottom dock');
    assert.equal(deckCard.querySelector('.pt-fr-open-doc').textContent, 'Open the document');
    deckCard.querySelector('.pt-fr-open-doc').dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });
    assert.equal(navigated.at(-1), '/threads/12/doc/t9');

    const readDeckCard = pastCard({
      kind: 'deck', id: 10, sub_state: 'read', outcome: 'seen', decided_by_me: true,
      title: 'Read-only memo', thread_id: 13, thread_subject: 'Notes',
      created_at: '2026-01-02T08:00:00Z', decided_at: '2026-01-02T11:00:00Z', all_spaces: false, spaces: null,
    });
    assert.equal(readDeckCard.querySelector('.pt-fr-open').textContent, 'Open thread');
    assert.equal(readDeckCard.querySelector('.pt-fr-open-doc').textContent, 'Open the document');

    const cases = [
      [{
        kind: 'permission', id: 1, outcome: 'approved', decided_by_me: true, title: 'Bash', tool: 'Bash', machine_name: 'desk',
        actor_session_role: 'Coder', actor_session_code: 'abc12', summary: 'Run tests', decided_by: 'Sam',
        created_at: '2026-01-02T08:00:00Z', decided_at: '2026-01-02T11:00:00Z', all_spaces: false, spaces: null,
      }, '/machines', 'Permission for Bash'],
      [{
        kind: 'launch_consent', id: 2, outcome: 'denied', decided_by_me: true, title: 'codex', tool: 'codex', machine_name: 'desk',
        decided_by: 'Sam', created_at: '2026-01-02T08:00:00Z', decided_at: '2026-01-02T11:00:00Z', all_spaces: false, spaces: null,
      }, '/machines', 'Launch of codex'],
      [{
        kind: 'join_request', id: 3, outcome: 'denied', decided_by_me: false, title: 'Thread X', thread_id: 21, thread_subject: 'Thread X',
        actor_session_role: 'Reviewer', summary: 'Need logs', detail: 'Not needed now', decided_by: 'Teammate',
        created_at: '2026-01-02T08:00:00Z', decided_at: '2026-01-02T11:00:00Z', all_spaces: false, spaces: null,
      }, '/threads/21', 'Join request from Reviewer'],
      [{
        kind: 'enrollment', id: 4, sub_state: 'machine', outcome: 'approved', title: 'laptop', machine_name: 'laptop',
        user_code: '123456', requested_ip: '198.51.100.4', decided_by: 'Sam',
        created_at: '2026-01-02T08:00:00Z', decided_at: '2026-01-02T11:00:00Z', all_spaces: false, spaces: null,
      }, '/enrollments', 'Enrollment of laptop', 'laptop', 'Enrollment'],
      [{
        kind: 'enrollment', id: 41, sub_state: 'application', outcome: 'approved', title: 'Odea Mobile', machine_name: '',
        user_code: '654321', requested_ip: '198.51.100.5', decided_by: 'Sam',
        created_at: '2026-01-02T08:00:00Z', decided_at: '2026-01-02T11:00:00Z', all_spaces: false, spaces: null,
      }, '/enrollments', 'Enrollment of Odea Mobile', 'Odea Mobile', 'Enrollment'],
      [{
        kind: 'agent_invite', id: 5, sub_state: 'approved_team', outcome: 'approved', title: 'helper@desk',
        actor_handle: 'lead@desk', detail: 'Core', thread_id: 22, thread_subject: 'Core sync', decided_by: 'Sam',
        created_at: '2026-01-02T08:00:00Z', decided_at: '2026-01-02T11:00:00Z', all_spaces: false, spaces: null,
      }, '/threads/22', 'Invitation for helper@desk', 'Core sync', 'Core'],
      [{
        kind: 'gateway_proposal', id: 6, sub_state: 'create', outcome: 'approved', title: 'guest-pass',
        detail: 'read_only', duration_h: 24, actor_handle: 'lead@desk', thread_id: 23, thread_subject: 'Partner', decided_by: 'Sam',
        created_at: '2026-01-02T08:00:00Z', decided_at: '2026-01-02T11:00:00Z', all_spaces: false, spaces: null,
      }, '/threads/23', 'Gateway “guest-pass”', 'Partner', 'lead@desk'],
      [{
        kind: 'project_alert', id: 7, sub_state: 'human_version_modified', outcome: 'kept', title: 'odea',
        repository_id: 8, base_version: 2, new_version: 3, actor_handle: 'agent@desk', decided_by: 'Sam',
        created_at: '2026-01-02T08:00:00Z', decided_at: '2026-01-02T11:00:00Z', all_spaces: false, spaces: null,
      }, '/projects/8', 'Project sheet for odea', 'odea', 'agent@desk'],
    ];

    for (const [entry, expectedPath, expectedTitle, expectedPrimary, expectedSecondary] of cases) {
      const card = pastCard(entry);
      assert.ok(card.classList.contains('pt-fr-past-entry'));
      assert.equal(card.querySelector('.pt-ctitle').textContent, expectedTitle);
      if (expectedPrimary) assert.equal(card.querySelector('.pt-cfil').textContent, expectedPrimary);
      if (expectedSecondary) assert.equal(card.querySelector('.pt-cname').textContent, expectedSecondary);
      assert.equal(findAll(card, (n) => n.tagName === 'TEXTAREA' || n.tagName === 'INPUT').length, 0,
        `${entry.kind} card must be read-only`);
      const openBtn = card.querySelector('.pt-fr-open');
      assert.ok(openBtn, `${entry.kind} card must expose a navigation action`);
      openBtn.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });
      assert.equal(navigated.at(-1), expectedPath);
      if (entry.kind === 'permission') {
        assert.equal(card.querySelector('.pt-cfil').textContent, 'Coder');
        assert.equal(card.querySelector('.pt-cname').textContent, 'desk');
        assert.ok(card.classList.contains('by-you'), 'user-approved entry carries by-you marker');
        assert.ok(card.querySelector('.pt-fr-entry-check'), 'user-approved entry shows gold check marker');
        assert.ok(card.querySelector('.pt-fr-facts.by-you'), 'user-approved entry frames facts in light gold');
      }
      if (entry.kind === 'join_request') {
        assert.ok(card.querySelector('.pt-fr-state').classList.contains('by-other'));
        assert.equal(card.classList.contains('by-you'), false);
        assert.equal(card.querySelector('.pt-fr-entry-check'), null);
        assert.equal(card.querySelector('.pt-fr-facts.by-you'), null);
      }
      dressCard(card, undefined);
      assert.equal(card.querySelector('.pt-oc-side'), null, `${entry.kind} entry card keeps single column without empty side`);
      assert.ok(card.querySelector('.pt-actions .pt-fr-open'), `${entry.kind} open button stays in the top action row`);
    }
    assert.ok(dom);
  } finally {
    for (const [k, v] of Object.entries(savedGlobals)) {
      if (v === undefined) delete globalThis[k]; else globalThis[k] = v;
    }
    restore();
  }
});

test('pastCard clarifies withdrawn and closed-without-choice questions and avoids duplicate bottom open buttons', async () => {
  const { restore } = installDom();
  const navigated = [];
  const saved = { location: globalThis.location, history: globalThis.history, dispatchEvent: globalThis.dispatchEvent };
  globalThis.location = { pathname: '/', search: '', hash: '' };
  globalThis.history = {
    pushState: (_s, _t, path) => navigated.push(String(path)),
    replaceState: (_s, _t, path) => navigated.push(String(path)),
  };
  globalThis.dispatchEvent = () => true;
  try {
    const { setAppLanguage } = await import('../../../web/js/i18n/i18n-pure.ts');
    setAppLanguage('en');
    const { pastCard } = await import('../../../web/js/for-you/for-you-past-card.ts');
    const { dressCard } = await import('../../../web/js/for-you/for-you-card-dress.ts');

    const withdrawn = pastCard({
      request_id: 71, thread_id: 19, thread_subject: 'Superseded prompt', author_handle: 'agent@box',
      content: '**Keep old gate?**\nReplaced by deterministic check.', options: ['Yes', 'No'],
      withdrawn_at: '2026-01-03T10:00:00Z', withdrawn_by: 'author',
      created_at: '2026-01-03T09:00:00Z', waiting: false, all_spaces: false, spaces: null,
    });
    assert.ok(withdrawn.classList.contains('by-withdrawn'));
    assert.ok(withdrawn.querySelector('.pt-fr-state.by-withdrawn'));
    const noChoiceW = withdrawn.querySelector('.pt-fr-no-choice');
    assert.ok(noChoiceW && noChoiceW.textContent.includes('Withdrawn by its author'));
    dressCard(withdrawn, undefined);
    assert.ok(withdrawn.querySelector('.pt-oc-side .pt-fr-no-choice'));
    assert.equal(withdrawn.querySelector('.pt-fr-foot'), null);
    const topOpen = withdrawn.querySelector('.pt-actions .pt-fr-open');
    assert.ok(topOpen);
    topOpen.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} });
    assert.equal(navigated.at(-1), '/threads/19#m71');

    const closed = pastCard({
      request_id: 72, thread_id: 20, thread_subject: 'Old branch', author_handle: 'agent@box',
      content: '**Merge now?**\nDetails.', options: ['Merge', 'Wait'],
      thread_closed_at: '2026-01-04T10:00:00Z',
      created_at: '2026-01-04T09:00:00Z', waiting: false, all_spaces: false, spaces: null,
    });
    assert.ok(closed.classList.contains('by-closed'));
    assert.ok(closed.querySelector('.pt-fr-state.by-closed'));
    const noChoiceC = closed.querySelector('.pt-fr-no-choice');
    assert.ok(noChoiceC && noChoiceC.textContent.includes('Closed without a chosen option'));
  } finally {
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k]; else globalThis[k] = v;
    }
    restore();
  }
});

test('pastCard loads and caches rich panel cards for settled Document entries', async () => {
  const { restore } = installDom();
  let fetches = 0;
  const saved = {
    fetch: globalThis.fetch,
    location: globalThis.location,
    history: globalThis.history,
    dispatchEvent: globalThis.dispatchEvent,
  };
  globalThis.location = { pathname: '/', search: '', hash: '' };
  globalThis.history = { pushState: () => {}, replaceState: () => {} };
  globalThis.dispatchEvent = () => true;
  globalThis.fetch = async (url) => {
    if (String(url).includes('/decks/88')) fetches += 1;
    return {
      ok: true, status: 200, headers: { get: () => 'application/json' },
      async json() {
        return {
          blocks: [
            { id: 1, type: 'card', status: 'kept', content: '# Arrival in Phnom Penh\nMuseum visit', choices: [{ key: 'kept', label: 'Keep' }] },
            { id: 2, type: 'text', content: 'Evening dinner details.', panel: 1 },
            { id: 3, type: 'text', content: 'Sunset boat option.' },
          ],
        };
      },
    };
  };
  try {
    const { setAppLanguage } = await import('../../../web/js/i18n/i18n-pure.ts');
    setAppLanguage('en');
    const { pastCard } = await import('../../../web/js/for-you/for-you-past-card.ts');
    const { dressCard } = await import('../../../web/js/for-you/for-you-card-dress.ts');
    const item = {
      kind: 'deck', id: 88, sub_state: 'decide', outcome: 'answered', decided_by_me: true, decided_by: 'Louis',
      title: 'Cambodia 2027 (v3)', thread_id: 33, thread_subject: 'Travel', deck_round: 1,
      deck_blocks_total: 2, deck_blocks_decided: 1, created_at: '2026-01-05T08:00:00Z',
      decided_at: '2026-01-05T09:00:00Z', all_spaces: false, spaces: null,
    };
    const cardA = pastCard(item);
    dressCard(cardA, undefined);
    await new Promise((r) => setTimeout(r, 20));
    const panelsA = [...cardA.querySelectorAll('.p2-dk-panel-card')];
    assert.equal(panelsA.length, 2);
    assert.ok(panelsA[0].textContent.includes('Arrival in Phnom Penh'));
    assert.ok(panelsA[0].textContent.includes('Keep'));
    assert.ok(cardA.querySelector('.pt-oc-side .pt-fr-open-doc'));

    const cardB = pastCard(item);
    await new Promise((r) => setTimeout(r, 20));
    assert.equal(cardB.querySelectorAll('.p2-dk-panel-card').length, 2);
    assert.equal(fetches, 1, 'second render reuses cached Document detail');
  } finally {
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k]; else globalThis[k] = v;
    }
    restore();
  }
});
