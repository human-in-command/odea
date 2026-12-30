import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  ADM_TABS, TAB_KEY, readTab, splitOrganizations, tabAfterKey, writeTab,
} from '../../../web/js/admin/admin-console-pure.ts';
import { setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.ts';

function memory() {
  const m = new Map();
  return {
    getItem: (k) => (m.has(k) ? m.get(k) : null),
    setItem: (k, v) => m.set(k, String(v)),
    removeItem: (k) => m.delete(k),
  };
}

const refusing = {
  getItem() { throw new Error('SecurityError'); },
  setItem() { throw new Error('QuotaExceeded'); },
  removeItem() { throw new Error('SecurityError'); },
};

test('five tabs, in a fixed order', () => {
  assert.deepEqual([...ADM_TABS], ['state', 'accounts', 'organizations', 'machines', 'journal']);
});

test('the last tab used is kept; anything else opens State', () => {
  const st = memory();
  assert.equal(readTab(st), 'state');
  assert.equal(writeTab(st, 'machines'), true);
  assert.equal(readTab(st), 'machines');
  st.setItem(TAB_KEY, 'gone');
  assert.equal(readTab(st), 'state');
  assert.equal(readTab(null), 'state');
  assert.equal(readTab(refusing), 'state');
  assert.equal(writeTab(refusing, 'journal'), false);
  assert.equal(writeTab(null, 'journal'), false);
});

test('arrow keys wrap around, Home and End jump, other keys are ignored', () => {
  assert.equal(tabAfterKey('state', 'ArrowRight'), 'accounts');
  assert.equal(tabAfterKey('state', 'ArrowLeft'), 'journal');
  assert.equal(tabAfterKey('journal', 'ArrowRight'), 'state');
  assert.equal(tabAfterKey('machines', 'Home'), 'state');
  assert.equal(tabAfterKey('accounts', 'End'), 'journal');
  assert.equal(tabAfterKey('state', 'Enter'), null);
});

test('organizations listed apart are not listed twice', () => {
  const all = [{ id: 1, name: 'Mine' }, { id: 2, name: 'Theirs' }];
  assert.deepEqual(splitOrganizations(all, [{ id: 2 }]).map((o) => o.id), [1]);
  assert.deepEqual(splitOrganizations(all, null).map((o) => o.id), [1, 2], 'unknown membership hides nothing');
});

test('every tab has a label in both languages', () => {
  for (const lang of ['en', 'fr']) {
    setAppLanguage(lang);
    for (const key of [...ADM_TABS.map((t) => `adm.tab_${t}`), 'adm.tabs_aria']) {
      assert.notEqual(tp(key), key, `${lang} ${key}`);
    }
  }
});
