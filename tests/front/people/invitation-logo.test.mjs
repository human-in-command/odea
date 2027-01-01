import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const TEST_DIR = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(TEST_DIR, '..', '..', '..');

test('invitation screen and icon generator use the current logo without constellation.svg', () => {
  const peopleUi = readFileSync(path.join(REPO_ROOT, 'web', 'js', 'people', 'people-ui.ts'), 'utf8');
  assert.ok(peopleUi.includes('/static/icons/icon-64.png?v=3'), 'people-ui.ts must use icon-64.png?v=3');
  assert.ok(!peopleUi.includes('constellation.svg'), 'people-ui.ts must not reference constellation.svg');

  const generateIcons = readFileSync(path.join(REPO_ROOT, 'web', 'pwa', 'generate-icons.js'), 'utf8');
  assert.ok(generateIcons.includes('icon-512.png'), 'generate-icons.js must read icon-512.png');
  assert.ok(!generateIcons.includes('constellation.svg'), 'generate-icons.js must not reference constellation.svg');

  assert.equal(
    existsSync(path.join(REPO_ROOT, 'web', 'pwa', 'icons', 'constellation.svg')),
    false,
    'web/pwa/icons/constellation.svg must be removed',
  );
});
