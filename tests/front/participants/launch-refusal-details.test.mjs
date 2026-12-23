// @ts-check
// The translated refusal of a launch reads the error body as the server sends it: the facts
// under `details` (#2176). Each `details` below is copied from the server's golden bytes.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';
import { launchRefusalText } from '../../../web/js/participants/spawn-refusal-pure.js';

const refusal = (/** @type {string} */ error, /** @type {string} */ details) =>
  ({ status: 409, body: { error, why: 'raw', what_to_do: 'raw', ...(details ? { details: JSON.parse(details) } : {}) } });

const exhausted = '{"account_id":7,"label":"Anthropic Pro","provider":"anthropic","resets_at":"2026-01-01T14:00:00Z","tool":"claude-code","window":"week"}';
const repository = '{"key":"/home/dev/app","machine":"host","machine_id":10,"path":"/home/dev/app","repository":"app","tool":"claude-code"}';
const toConfirm = '{"machine":"host","reason_code":"tool_to_confirm","tool":"claude-code"}';

for (const [language, noCredit, reset, approve] of /** @type {const} */ ([
  ['fr', /plus de crédit/, /Remise à/, /approuve-le dans la vue Machines/],
  ['en', /no credit left/, /It resets at/, /approve it in the Machines view/],
])) {
  test(`an exhausted account keeps its label and reset time (${language})`, () => {
    setAppLanguage(language);
    const text = launchRefusalText(refusal('account_exhausted', exhausted), { tool: 'asked-tool', provider: 'asked' });
    assert.match(String(text), /Anthropic Pro/);
    assert.match(String(text), /claude-code/);
    assert.match(String(text), noCredit);
    assert.match(String(text), reset);
  });

  test(`details win over what was sent, for every key of a fact (${language})`, () => {
    setAppLanguage(language);
    const unlabelled = launchRefusalText(refusal('account_exhausted', '{"provider":"anthropic","tool":"claude-code"}'), { label: 'Asked' });
    assert.match(String(unlabelled), /anthropic/);
    assert.doesNotMatch(String(unlabelled), /Asked/);
    assert.doesNotMatch(String(unlabelled), reset);
    const repo = launchRefusalText(refusal('repository_needs_approval', repository), { machine: 'asked', path: '/asked', tool: 'asked' });
    assert.match(String(repo), /\/home\/dev\/app/);
    assert.match(String(repo), /host/);
    assert.match(String(repo), approve);
    assert.doesNotMatch(String(repo), /asked/);
    // With the approval button next to it, the sentence no longer sends to the Machines view.
    const here = launchRefusalText(refusal('repository_needs_approval', repository), {}, true);
    assert.match(String(here), /\/home\/dev\/app/);
    assert.match(String(here), /host/);
    assert.doesNotMatch(String(here), approve);
    assert.doesNotMatch(String(here), /Machines/);
    const tool = launchRefusalText(refusal('tool_to_confirm', toConfirm), {});
    assert.match(String(tool), /claude-code/);
    assert.match(String(tool), /host/);
  });

  test(`without details the sentence falls back to what was sent (${language})`, () => {
    setAppLanguage(language);
    const text = launchRefusalText(refusal('repository_needs_approval', ''), { machine: 'asked-host', folder: '/asked' });
    assert.match(String(text), /asked-host/);
    assert.match(String(text), /\/asked/);
  });
}
