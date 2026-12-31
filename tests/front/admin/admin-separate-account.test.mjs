import assert from 'node:assert/strict';
import { test } from 'node:test';

import { installDom } from '../for-you/for-you-fake-dom.mjs';

test('the separate account form opens even when asked before the accounts list is drawn', async () => {
  const { dom, restore } = installDom();
  try {
    const { administrationAccountZone, openAdministrationForm } =
      await import('../../../web/js/admin/admin-console-new-account.ts');
    const page = dom.makeEl('div');
    openAdministrationForm(page);
    const zone = page.appendChild(administrationAccountZone(() => {}));
    await Promise.resolve();
    assert.ok(zone.querySelector('form'));
    assert.equal(administrationAccountZone(() => {}).querySelector('form'), null);
  } finally {
    restore();
  }
});
