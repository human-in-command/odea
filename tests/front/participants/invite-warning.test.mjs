import assert from 'node:assert/strict';
import { test } from 'node:test';
import { installFakeDom } from '../network/network-test-helpers.mjs';
import { currentAppLanguage, setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { TEXTS as en } from '../../../web/js/i18n/locales/en/participants-pure.ts';
import { TEXTS as fr } from '../../../web/js/i18n/locales/fr/participants-pure.ts';
import { inviteWarningText } from '../../../web/js/participants/participant-picker-pure.ts';

const { createSubmit } = await import('../../../web/js/participants/participant-picker-submit.ts');

const CODES = [
  ['history_withheld', 'cp.warn_history_withheld'],
  ['already_present_without_history', 'cp.warn_already_present_without_history'],
  ['waiting_for_session', 'cp.warn_waiting_for_session'],
  ['non_zdr_in_client_zdr_thread', 'cp.warn_non_zdr_in_client_zdr'],
  ['non_zdr_in_client_zdr_thread_with_history', 'cp.warn_non_zdr_in_client_zdr_history'],
  ['client_zdr_in_non_zdr_thread', 'cp.warn_client_zdr_in_non_zdr'],
];

async function invite(body) {
  installFakeDom({
    fetchHandler: async () => ({ ok: true, status: 200, headers: new Headers(), json: async () => body, text: async () => JSON.stringify(body) }),
  });
  const status = { textContent: '' };
  let closed = false;
  await createSubmit({
    lines: [{ id: 1, state: 'existante', ref: 'agent@host' }],
    status,
    go: { disabled: false },
    histo: { checked: true },
    opts: { tid: 5 },
    why: () => '',
    embeddedDraft: () => false,
    withdraw: () => {},
    close: () => { closed = true; },
    updateSentenceAndFooter: () => {},
  }).append();
  return { closed, text: status.textContent };
}

test('every closed warning code localizes in French and English without parsing the server sentence', async () => {
  const before = currentAppLanguage();
  try {
    for (const [lang, catalog] of [['fr', fr], ['en', en]]) {
      setAppLanguage(lang);
      for (const [code, key] of CODES) {
        assert.equal(inviteWarningText({ warning: 'raw server text', warning_codes: [code] }), catalog[key]);
      }
      const res = await invite({ added: true, warning: 'raw server text', warning_codes: ['history_withheld'] });
      assert.deepEqual(res, { closed: false, text: catalog['cp.warn_history_withheld'] });
    }
  } finally {
    setAppLanguage(before);
  }
});

test('multiple warning codes keep their order and localize each sentence', async () => {
  const before = currentAppLanguage();
  try {
    setAppLanguage('fr');
    const res = await invite({
      added: true,
      warning: 'English combined warning',
      warning_codes: ['history_withheld', 'non_zdr_in_client_zdr_thread'],
    });
    assert.deepEqual(res, {
      closed: false,
      text: `${fr['cp.warn_history_withheld']} ${fr['cp.warn_non_zdr_in_client_zdr']}`,
    });
  } finally {
    setAppLanguage(before);
  }
});

test('a pending invitation hides waiting_for_session but still shows history_withheld', async () => {
  const before = currentAppLanguage();
  try {
    setAppLanguage('fr');
    assert.equal(
      (await invite({ added: false, pending_invitation: true, warning: 'waiting', warning_codes: ['waiting_for_session'] })).closed,
      true,
    );
    assert.deepEqual(
      await invite({
        added: false,
        pending_invitation: true,
        warning: 'English withheld + waiting',
        warning_codes: ['history_withheld', 'waiting_for_session'],
      }),
      { closed: false, text: fr['cp.warn_history_withheld'] },
    );
  } finally {
    setAppLanguage(before);
  }
});

test('missing warning_codes or an unknown future code falls back safely to the server sentence', async () => {
  const warning = 'This agent is already in the thread and still reads from its entry.';
  assert.deepEqual(await invite({ added: false, warning }), { closed: false, text: warning });
  assert.deepEqual(await invite({ added: false, warning, warning_codes: [] }), { closed: false, text: warning });
  assert.deepEqual(await invite({ added: true, warning: 'Future server warning.', warning_codes: ['future_code'] }), {
    closed: false,
    text: 'Future server warning.',
  });
  assert.equal((await invite({ added: true })).closed, true);
  assert.equal((await invite({ added: false, pending_invitation: true, warning: 'waiting' })).closed, true);
});
