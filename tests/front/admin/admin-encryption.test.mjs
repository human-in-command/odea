import test from 'node:test';
import assert from 'node:assert/strict';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import {
  ENCRYPTION_LABEL_KEYS,
  buildEncryptionCardModel,
  encryptionT,
  sanitizeEncryption,
} from '../../../web/js/admin/admin-encryption-pure.ts';

test('sanitizeEncryption drops unknown fields and rejects invalid payloads', () => {
  assert.equal(sanitizeEncryption(null), null);
  assert.equal(sanitizeEncryption({ mode: 'bogus' }), null);
  const clean = sanitizeEncryption({
    mode: 'on',
    target: 'encrypt',
    key_state: 'lasting',
    active_key_id: 'v2',
    state: 'rotating',
    plain_rows: 0,
    plain_attachments: 0,
    active_key_rows: 12,
    active_key_attachments: 3,
    old_key_rows: 4,
    old_key_attachments: 1,
    encrypted_content_rows: 16,
    encrypted_content_attachments: 4,
    unknown_key_items: 0,
    unknown_key_ids: [],
    former_keys: [
      { key_id: 'v1', remaining_rows: 4, remaining_attachments: 1, safe_to_remove: false, secret_material: 'leaked' },
      { key_id: '', remaining_rows: 9, remaining_attachments: 0, safe_to_remove: false },
    ],
    former_key_removal: 'keep',
    can_remove_former_keys: false,
    ready_for_downgrade: false,
    raw_key_hex: 'deadbeef',
  });
  assert.ok(clean);
  assert.equal(clean.mode, 'on');
  assert.equal(clean.state, 'rotating');
  assert.equal(clean.former_keys.length, 1);
  assert.equal(clean.former_keys[0].key_id, 'v1');
  const flat = JSON.stringify(clean);
  assert.ok(!flat.includes('deadbeef'));
  assert.ok(!flat.includes('leaked'));
});

test('buildEncryptionCardModel handles unavailable, encrypted, rotating, and unknown key states', () => {
  setAppLanguage('en');
  const empty = buildEncryptionCardModel(null);
  assert.equal(empty.available, false);
  assert.deepEqual(empty.cards, []);

  const encrypted = buildEncryptionCardModel(sanitizeEncryption({
    mode: 'on',
    target: 'encrypt',
    key_state: 'lasting',
    active_key_id: 'v2',
    state: 'encrypted',
    plain_rows: 0,
    plain_attachments: 0,
    active_key_rows: 20,
    active_key_attachments: 5,
    old_key_rows: 0,
    old_key_attachments: 0,
    encrypted_content_rows: 20,
    encrypted_content_attachments: 5,
    unknown_key_items: 0,
    unknown_key_ids: [],
    former_keys: [{ key_id: 'v1', remaining_rows: 0, remaining_attachments: 0, safe_to_remove: true }],
    former_key_removal: 'safe',
    can_remove_former_keys: true,
    ready_for_downgrade: false,
  }));
  assert.equal(encrypted.available, true);
  assert.equal(encrypted.unknownAlert, null);
  assert.equal(encrypted.decryptHint, null);
  const byKey = Object.fromEntries(encrypted.cards.map((card) => [card.key, card]));
  assert.equal(byKey.state.tone, 'ok');
  assert.equal(byKey.plain_remaining.tone, 'ok');
  assert.equal(byKey.old_key_remaining.tone, 'ok');
  assert.equal(byKey.former_removal.tone, 'ok');
  assert.equal(encrypted.formerKeys.length, 1);
  assert.equal(encrypted.formerKeys[0].statusTone, 'ok');

  const missing = buildEncryptionCardModel(sanitizeEncryption({
    mode: 'on',
    target: 'encrypt',
    key_state: 'lasting',
    active_key_id: 'v2',
    state: 'unknown_key',
    plain_rows: 2,
    plain_attachments: 1,
    active_key_rows: 5,
    active_key_attachments: 0,
    old_key_rows: 3,
    old_key_attachments: 0,
    encrypted_content_rows: 8,
    encrypted_content_attachments: 0,
    unknown_key_items: 3,
    unknown_key_ids: ['v0'],
    former_keys: [{ key_id: 'v1', remaining_rows: 0, remaining_attachments: 0, safe_to_remove: true }],
    former_key_removal: 'keep',
    can_remove_former_keys: false,
    ready_for_downgrade: false,
  }));
  const missingByKey = Object.fromEntries(missing.cards.map((card) => [card.key, card]));
  assert.equal(missingByKey.state.tone, 'bad');
  assert.equal(missingByKey.former_removal.tone, 'warn');
  assert.ok(missing.unknownAlert && missing.unknownAlert.includes('v0'));
});

test('buildEncryptionCardModel reports downgrade readiness and decrypt hint when off', () => {
  setAppLanguage('en');
  const pending = buildEncryptionCardModel(sanitizeEncryption({
    mode: 'off',
    target: 'secrets',
    key_state: 'lasting',
    active_key_id: 'v1',
    state: 'decrypting',
    plain_rows: 10,
    plain_attachments: 0,
    active_key_rows: 4,
    active_key_attachments: 1,
    old_key_rows: 0,
    old_key_attachments: 0,
    encrypted_content_rows: 4,
    encrypted_content_attachments: 1,
    unknown_key_items: 0,
    unknown_key_ids: [],
    former_keys: [],
    former_key_removal: 'none',
    can_remove_former_keys: false,
    ready_for_downgrade: false,
  }));
  const pendingByKey = Object.fromEntries(pending.cards.map((card) => [card.key, card]));
  assert.equal(pendingByKey.downgrade.tone, 'warn');
  assert.ok(pending.decryptHint && pending.decryptHint.includes('ODEA_CONTENT_ENCRYPTION=off'));

  const ready = buildEncryptionCardModel(sanitizeEncryption({
    mode: 'off',
    target: 'plain',
    key_state: 'ephemeral',
    active_key_id: 'v1',
    state: 'plain',
    plain_rows: 14,
    plain_attachments: 1,
    active_key_rows: 0,
    active_key_attachments: 0,
    old_key_rows: 0,
    old_key_attachments: 0,
    encrypted_content_rows: 0,
    encrypted_content_attachments: 0,
    unknown_key_items: 0,
    unknown_key_ids: [],
    former_keys: [],
    former_key_removal: 'none',
    can_remove_former_keys: false,
    ready_for_downgrade: true,
  }));
  const readyByKey = Object.fromEntries(ready.cards.map((card) => [card.key, card]));
  assert.equal(readyByKey.downgrade.tone, 'ok');
  assert.equal(readyByKey.active_key.tone, 'warn');
  assert.equal(ready.decryptHint, null);
});

test('EN and FR encryption catalogs cover every key', () => {
  for (const key of ENCRYPTION_LABEL_KEYS) {
    setAppLanguage('en');
    const enVal = encryptionT(key, { id: 'v1', rows: 1, attachments: 2, count: 3, ids: 'v0' });
    setAppLanguage('fr');
    const frVal = encryptionT(key, { id: 'v1', rows: 1, attachments: 2, count: 3, ids: 'v0' });
    assert.notEqual(enVal, key, `missing en translation for ${key}`);
    assert.notEqual(frVal, key, `missing fr translation for ${key}`);
  }
  setAppLanguage('fr');
});
