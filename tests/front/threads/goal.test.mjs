import test, { afterEach } from 'node:test';
import assert from 'node:assert/strict';

import { goalStaleLine, goalReminderLine, canConfirmGoal, goalCardSig } from '../../../web/js/threads/goal-pure.ts';
import { eventRendering } from '../../../web/js/events/events-pure.ts';
import * as I from '../../../web/js/i18n/i18n-pure.ts';

const tpFor = (lang) => (key, params) => {
  I.setAppLanguage(lang);
  return I.tp(key, params);
};

afterEach(() => I.setAppLanguage('fr'));

test('goalStaleLine formats sober FR and EN status lines with date and message count', () => {
  try {
    const staleThread = {
      goal: 'Keep one canonical goal rule',
      goal_stale: true,
      goal_date: '02/12',
      goal_messages_since: 47,
      state: 'open',
    };
    assert.equal(goalStaleLine(staleThread, tpFor('fr')), 'Non revu depuis le 02/12 (47 messages)');
    assert.equal(goalStaleLine(staleThread, tpFor('en')), 'Not reviewed since 02/12 (47 messages)');

    const oneMsg = { ...staleThread, goal_messages_since: 1 };
    assert.equal(goalStaleLine(oneMsg, tpFor('fr')), 'Non revu depuis le 02/12 (1 message)');
    assert.equal(goalStaleLine(oneMsg, tpFor('en')), 'Not reviewed since 02/12 (1 message)');

    const noCount = { goal: 'Keep it', goal_stale: true, goal_date: '02/12', state: 'open' };
    assert.equal(goalStaleLine(noCount, tpFor('fr')), 'Non revu depuis le 02/12');
    assert.equal(goalStaleLine(noCount, tpFor('en')), 'Not reviewed since 02/12');

    const fresh = { ...staleThread, goal_stale: false };
    assert.equal(goalStaleLine(fresh, tpFor('fr')), null);
    assert.equal(goalStaleLine({ goal: '', goal_stale: true }, tpFor('fr')), null);
  } finally {
    I.setAppLanguage('fr');
  }
});

test('goalReminderLine says how often the pilot was reminded of a stale goal', () => {
  const tnFor = (lang) => (base, n) => {
    I.setAppLanguage(lang);
    return I.tn(base, n);
  };
  try {
    const t = { goal: 'Keep it', goal_stale: true, goal_reminders: 3 };
    assert.equal(goalReminderLine(t, tnFor('en')), 'The pilot was reminded 3 times');
    assert.equal(goalReminderLine(t, tnFor('fr')), 'Le pilote a été relancé 3 fois');
    assert.equal(goalReminderLine({ ...t, goal_reminders: 1 }, tnFor('en')), 'The pilot was reminded 1 time');
    assert.equal(goalReminderLine({ ...t, goal_reminders: 0 }, tnFor('en')), null);
    assert.equal(goalReminderLine({ ...t, goal_stale: false }, tnFor('en')), null);
    assert.notEqual(goalCardSig(t), goalCardSig({ ...t, goal_reminders: 4 }));
  } finally {
    I.setAppLanguage('fr');
  }
});

test('canConfirmGoal and goalCardSig reflect staleness, count, and archive state', () => {
  const base = {
    goal: 'Ship v1',
    goal_stale: true,
    goal_date: '01/12',
    goal_messages_since: 42,
    state: 'open',
  };
  assert.equal(canConfirmGoal(base), true);
  assert.equal(canConfirmGoal({ ...base, goal_stale: false }), false);
  assert.equal(canConfirmGoal({ ...base, state: 'archived' }), false);
  assert.equal(canConfirmGoal({ ...base, goal: '' }), false);

  assert.notEqual(goalCardSig(base), goalCardSig({ ...base, goal_stale: false }));
  assert.notEqual(goalCardSig(base), goalCardSig({ ...base, goal_messages_since: 43 }));
  assert.notEqual(goalCardSig(base), goalCardSig({ ...base, goal_date: '05/12' }));
});

test('eventRendering renders goal confirmation system line in FR and EN', () => {
  try {
    const msg = {
      id: 42,
      kind: 'system',
      event: 'goal',
      event_data: { actor: { name: 'demo-claude@box' }, goal: 'Ship v1', confirmed: true },
    };
    I.setAppLanguage('fr');
    const fr = eventRendering(msg);
    assert.equal(fr.texte, 'demo-claude a confirmé le but : « Ship v1 »');

    I.setAppLanguage('en');
    const en = eventRendering(msg);
    assert.equal(en.texte, 'demo-claude confirmed the goal: “Ship v1”');
  } finally {
    I.setAppLanguage('fr');
  }
});
