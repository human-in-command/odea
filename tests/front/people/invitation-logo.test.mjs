import assert from 'node:assert/strict';
import { test } from 'node:test';

import { installFakeDom } from '../network/network-test-helpers.mjs';

test('openInvitation renders the current logo on the invitation screen', async () => {
  installFakeDom();
  globalThis.location ??= { protocol: 'https:', hostname: 'odea.example.com' };

  const { openInvitation } = await import('../../../web/js/people/people-ui.ts');
  openInvitation(null, null, () => {}, () => {});

  const img = globalThis.document.querySelector('#invitation .wordmark img.mark');
  assert.ok(img, 'expected .wordmark img.mark inside #invitation');
  assert.equal(img.getAttribute('src'), '/static/icons/icon-64.png?v=3');
});
