/*
 * Odea — front-typecheck-config.test.mjs: guards the zero-bundler JSDoc typecheck itself.
 * The type contracts live in tests/front/types/, never in web/; the checked modules opt in
 * with `// @ts-check` so the rest of the plain ES modules stay untyped until migrated.
 */

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync, readdirSync, statSync } from 'node:fs';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = fileURLToPath(new URL('../../', import.meta.url));
const TSCONFIG = join(ROOT, 'tests', 'front', 'tsconfig.check.json');
const WEB = join(ROOT, 'web');

test('tsconfig.check.json is valid JSON with a no-emit, JS-checking setup', () => {
  const config = JSON.parse(readFileSync(TSCONFIG, 'utf8'));
  assert.equal(config.compilerOptions.noEmit, true);
  assert.equal(config.compilerOptions.allowJs, true);
  assert.equal(config.compilerOptions.checkJs, false);
  assert.ok(Array.isArray(config.files) && config.files.length > 0);
});

test('every file listed in tsconfig.check.json exists on disk', () => {
  const config = JSON.parse(readFileSync(TSCONFIG, 'utf8'));
  for (const file of config.files) {
    assert.ok(existsSync(join(dirname(TSCONFIG), file)), `${file} listed in tsconfig.check.json is missing`);
  }
});

test('the progressive ratchet covers at least the sixty-six migrated pure modules', () => {
  const config = JSON.parse(readFileSync(TSCONFIG, 'utf8'));
  const expected = [
    'web/js/core/filter-bar-pure.js',
    'web/js/plans/quota-forecast-pure.js',
    'web/js/plans/plan-metering-core-pure.js',
    'web/js/sessions/sessions-usage-pure.js',
    'web/js/usage/usage-explore-pure.js',
    'web/js/usage/usage-explore-chart-pure.js',
    'web/js/sessions/warm-hibernate-pure.js',
    'web/js/admin/admin-conduct-pure.js',
    'web/js/admin/admin-commands-pure.js',
    'web/js/machines/machines-list-pure.js',
    'web/js/machines/machines-pending-pure.js',
    'web/js/machines/tool-capabilities-pure.js',
    'web/js/machines/tool-sheet-pure.js',
    'web/js/usage/usage-top-pure.js',
    'web/js/plans/account-quota-pure.js',
    'web/js/sessions/auto-handoff-pure.js',
    'web/js/events/handoff-events-pure.js',
    'web/js/sessions/handoff-pure.js',
    'web/js/plans/levels-panel-pure.js',
    'web/js/participants/model-pure.js',
    'web/js/sessions/session-actions-pure.js',
    'web/js/sessions/sessions-gauges-pure.js',
    'web/js/subscriptions/subscriptions-view-pure.js',
    'web/js/wakeups/wakeups-display-pure.js',
    'web/js/threads/access-pure.js',
    'web/js/participants/agent-address-pure.js',
    'web/js/participants/agent-name-pure.js',
    'web/js/core/anchor-pure.js',
    'web/js/core/change-pure.js',
    'web/js/participants/departure-pure.js',
    'web/js/documents/documents-screen-pure.js',
    'web/js/threads/download-pure.js',
    'web/js/shell/first-day-pure.js',
    'web/js/core/formats-pure.js',
    'web/js/threads/gateway-pure.js',
    'web/js/threads/goal-pure.js',
    'web/js/participants/guest-presence-pure.js',
    'web/js/participants/human-presence-pure.js',
    'web/js/admin/logins-pure.js',
    'web/js/machines/machine-connect-pure.js',
    'web/js/messages/mounting-pure.js',
    'web/js/threads/neighborhood-pure.js',
    'web/js/shell/startup-pure.js',
    'web/js/core/reconnect-pure.js',
    'web/js/core/paths-pure.js',
    'web/js/network/network-waves-pure.js',
    'web/js/network/network-cockpit-pure.js',
    'web/js/threads/question-bubble-pure.js',
    'web/js/network/network-filter-pure.js',
    'web/js/admin/passkeys-pure.js',
    'web/js/composer/quote-pure.js',
    'web/js/composer/shortcuts-pure.js',
    'web/js/threads/one-to-one-thread-pure.js',
    'web/js/people/people-pure.js',
    'web/js/messages/secret-pure.js',
    'web/js/core/poll-pure.js',
    'web/js/core/sse-pure.js',
    'web/js/threads/thread-sections-pure.js',
    'web/js/threads/permission-pure.js',
    'web/js/shell/theme-pure.js',
    'web/js/machines/machines-board-pure.js',
    'web/js/messages/summary-flip-pure.js',
    'web/js/messages/reactions-pure.js',
    'web/js/machines/machines-view-pure.js',
    'web/js/composer/markdown-pure.js',
    'web/js/admin/admin-console-pure.js',
  ];
  const filesFromRoot = config.files.map((f) => relative(ROOT, resolve(dirname(TSCONFIG), f)).replace(/\\/g, '/'));
  const jsFilesFromRoot = filesFromRoot.filter((p) => p.startsWith('web/js/') && p.endsWith('.js'));
  const basenames = new Set(jsFilesFromRoot.map((p) => p.split('/').pop()));
  for (const file of expected) {
    const name = file.split('/').pop();
    assert.ok(filesFromRoot.includes(file) || basenames.has(name), `${file} must stay in tsconfig.check.json files`);
  }
  assert.ok(config.files.filter((f) => f.endsWith('.js')).length >= expected.length,
    'the ratchet only grows: list every module ever migrated');
});

test('every JS file listed in tsconfig.check.json opts in with // @ts-check', () => {
  const config = JSON.parse(readFileSync(TSCONFIG, 'utf8'));
  for (const file of config.files.filter((f) => f.endsWith('.js'))) {
    const head = readFileSync(join(dirname(TSCONFIG), file), 'utf8').split('\n').slice(0, 25).join('\n');
    assert.ok(head.includes('// @ts-check'), `${file} must carry // @ts-check near its top`);
  }
});

test('web/ holds no package.json, node_modules, nor .d.ts files', () => {
  const walk = (dir) => readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? walk(path) : [path];
  });
  const files = walk(WEB);
  for (const path of files) {
    assert.ok(!path.endsWith('/package.json') && !path.endsWith('package.json'), `no package.json in web/: ${path}`);
    assert.ok(!path.includes(`${join(WEB, 'node_modules')}/`), `no node_modules in web/: ${path}`);
    assert.ok(!path.endsWith('.d.ts'), `no .d.ts in web/: ${path}`);
  }
});
