// Pure unit tests: the one cap of a human message — the server bound, the code-point
// counting (an emoji is one character, as on the server), the boundary at 32,000, the
// localized refusal naming both numbers, and the bound read back from a server refusal.
//
// COMMAND (from the repository root):
//   node --test tests/front/composer/message-length.test.mjs

import test from 'node:test';
import assert from 'node:assert/strict';

import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';
import { formatInteger } from '../../../web/js/core/formats-pure.js';
import {
  MESSAGE_MAX,
  messageLength,
  messageLimitErrorText,
  messageLimitFromError,
  messageTooLong,
} from '../../../web/js/composer/message-length-pure.js';

const FR_MAX = formatInteger(MESSAGE_MAX);

test('count matches the server: code points, not UTF-16 code units', () => {
  assert.equal(messageLength('a'.repeat(32000)), 32000);
  // An emoji is one code point / one rune, not two UTF-16 code units.
  assert.equal(messageLength('😀'.repeat(32000)), 32000);
  assert.equal(messageLength('  ' + 'a'.repeat(32000) + '  '), 32000, 'leading and trailing whitespace trimmed like the server');
  assert.equal(messageLength(''), 0);
  assert.equal(messageLength(null), 0);
});

test('boundary: 32,000 passes, 32,001 is rejected', () => {
  assert.equal(messageTooLong('a'.repeat(MESSAGE_MAX)).tooLong, false);
  assert.equal(messageTooLong('😀'.repeat(MESSAGE_MAX)).tooLong, false);
  const over = messageTooLong('a'.repeat(MESSAGE_MAX + 1));
  assert.equal(over.tooLong, true);
  assert.equal(over.length, MESSAGE_MAX + 1);
  assert.equal(over.max, MESSAGE_MAX);
  assert.ok(over.text.includes(FR_MAX));
  assert.ok(over.text.includes(formatInteger(MESSAGE_MAX + 1)));
});

test('refusal text is bilingual and names both numbers', (t) => {
  t.after(() => setAppLanguage('fr'));
  setAppLanguage('fr');
  const fr = messageTooLong('x'.repeat(MESSAGE_MAX + 1), MESSAGE_MAX, 'pt.msg_too_long');
  assert.ok(fr.text.includes(formatInteger(MESSAGE_MAX + 1)));
  assert.ok(fr.text.includes(FR_MAX));

  setAppLanguage('en');
  const en = messageTooLong('x'.repeat(MESSAGE_MAX + 1), MESSAGE_MAX, 'pt.msg_too_long');
  assert.ok(en.text.includes(formatInteger(MESSAGE_MAX + 1)));
  assert.ok(en.text.includes(formatInteger(MESSAGE_MAX)));
});

test('limit read from a server refusal comes from the server, not a copy', () => {
  const fromField = messageLimitFromError({
    body: { fields: [{ name: 'content', problem: 'must be between 1 and 32000 characters' }] },
  });
  assert.equal(fromField, 32000);

  const fromWhy = messageLimitFromError({
    body: { why: 'Message content must be between 1 and 32000 characters.' },
  });
  assert.equal(fromWhy, 32000);

  const fromAtMost = messageLimitFromError({
    body: { fields: [{ name: 'content', problem: 'must be at most 200000 characters' }] },
  });
  assert.equal(fromAtMost, 200000);

  assert.equal(messageLimitFromError({ body: { why: 'Something else happened.' } }), null);
  assert.equal(messageLimitFromError(null), null);
  assert.equal(messageLimitFromError({ body: { fields: [{ name: 'title', problem: 'must be between 1 and 32000 characters' }] } }), null);
});

test('too-long server refusal returns localized text, otherwise null', (t) => {
  t.after(() => setAppLanguage('fr'));
  setAppLanguage('fr');
  const e = { body: { fields: [{ name: 'content', problem: 'must be between 1 and 32000 characters' }] } };
  const text = messageLimitErrorText(e, 'x'.repeat(MESSAGE_MAX + 1));
  assert.ok(text && text.includes(FR_MAX));
  assert.equal(messageLimitErrorText(e, 'x'.repeat(MESSAGE_MAX)), null);
  assert.equal(messageLimitErrorText({ body: { why: 'Network hiccup.' } }, 'x'.repeat(MESSAGE_MAX + 1)), null);
});