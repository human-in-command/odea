// @ts-check
// The approval offered after a refused launch: read from the error body as the server sends it
// (#2176). Each `details` below is copied from the server's golden bytes.
import assert from 'node:assert/strict';
import { afterEach, test } from 'node:test';
import { setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.ts';
import { approvalBody, approvalRequested } from '../../../web/js/machines/machines-repos-pure.ts';
import { launchRefusalText } from '../../../web/js/participants/spawn-refusal-pure.ts';

const refusal = (/** @type {string} */ error, /** @type {string} */ details) =>
  ({ status: 409, body: { error, why: 'raw', what_to_do: 'raw', ...(details ? { details: JSON.parse(details) } : {}) } });

const repository = '{"key":"/home/dev/app","machine":"host","machine_id":10,"path":"/home/dev/app","repository":"app","tool":"claude-code"}';

afterEach(() => setAppLanguage('fr'));

test('a project to approve gives the button its machine, folder and request', () => {
  const approval = approvalRequested(refusal('repository_needs_approval', repository));
  assert.deepEqual(approval, { machine_id: 10, machine: 'host', tool: 'claude-code', repository: 'app',
    key: '/home/dev/app', path: '/home/dev/app' });
  assert.deepEqual(approvalBody(/** @type {NonNullable<typeof approval>} */ (approval)),
    { machine_id: 10, kind: 'repository', key: '/home/dev/app', state: 'confirmed' });
});

test('no button without details, key or machine: the refusal still reads', () => {
  setAppLanguage('en');
  for (const details of ['', '{"machine":"host","machine_id":10,"path":"/home/dev/app"}',
    '{"key":"/home/dev/app","machine":"host","path":"/home/dev/app"}',
    '{"key":"","machine":"","machine_id":0,"path":"","repository":"","tool":""}']) {
    const err = refusal('repository_needs_approval', details);
    assert.equal(approvalRequested(err), null, details);
    assert.match(String(launchRefusalText(err, {})), /not yet approved/);
  }
});

test('a consent refusal never offers the approval, whatever its details hold', () => {
  const details = '{"key":"/home/dev/app","machine":"host","machine_id":10,"reason_code":"tool_consent_required","tool":"claude-code"}';
  assert.equal(approvalRequested(refusal('tool_consent_required', details)), null);
  assert.equal(approvalRequested(refusal('repository_not_approved', repository)), null);
});

for (const [language, title, button] of /** @type {const} */ ([
  ['fr', 'Approuver ce projet ?', 'Approuver et relancer'],
  ['en', 'Approve this project?', 'Approve and launch again'],
])) {
  test(`the title and the button say "approve" (${language})`, () => {
    setAppLanguage(language);
    assert.equal(tp('cp.approve_ask'), title);
    assert.equal(tp('cp.approve_launch'), button);
  });
}
