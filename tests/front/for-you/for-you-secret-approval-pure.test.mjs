import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  secretApprovalsSignature, secretRecipientText, secretThreadName,
} from '../../../web/js/for-you/for-you-secret-approval-pure.ts';
import { TEXTS as EN } from '../../../web/js/i18n/locales/en/for-you-ops-pure.ts';
import { TEXTS as FR } from '../../../web/js/i18n/locales/fr/for-you-ops-pure.ts';

const card = (over = {}) => ({
  id: 7, label: 'deploy key', sender: 'builder@poste', sender_session_code: 'ab12', sender_role: null,
  recipient: '', recipient_session_id: 9, recipient_tool: 'claude-code', recipient_owner: 'Bob', recipient_teams: [],
  thread_id: 42, thread_subject: 'Release', requested_at: '2026-12-30T09:00:00Z', expires_at: '2026-12-30T10:00:00Z', ...over,
});

test('the recipient is named by its handle, its owner or as unknown, with its team', () => {
  assert.equal(secretRecipientText(card(), 'Claude Code').key, 'sa.to_other');
  assert.equal(secretRecipientText(card({ recipient_owner: '' }), 'Claude Code').key, 'sa.to_unknown');
  const own = secretRecipientText(card({ recipient: 'taker@poste', recipient_teams: ['Core', 'Ops'] }), 'Claude Code');
  assert.equal(own.key, 'sa.to_own_team');
  assert.deepEqual(own.values, { name: 'taker@poste', owner: 'Bob', tool: 'Claude Code', teams: 'Core, Ops' });
});

test('every recipient sentence exists in both languages', () => {
  for (const recipient of ['', 'taker@poste']) {
    for (const recipient_owner of ['', 'Bob']) {
      for (const recipient_teams of [null, ['Core']]) {
        const { key } = secretRecipientText(card({ recipient, recipient_owner, recipient_teams }), 'Claude Code');
        assert.ok(EN[key], `${key} in English`);
        assert.ok(FR[key], `${key} in French`);
      }
    }
  }
});

test('the thread is named by its subject, or by its number without one', () => {
  assert.equal(secretThreadName(card()), 'Release');
  assert.equal(secretThreadName(card({ thread_subject: '' })), '#42');
});

test('the signature changes when a card arrives or leaves', () => {
  assert.equal(secretApprovalsSignature([card()]), secretApprovalsSignature([card()]));
  assert.notEqual(secretApprovalsSignature([card()]), secretApprovalsSignature([]));
});
