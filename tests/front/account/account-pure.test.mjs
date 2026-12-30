
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../../web/js/account/account-pure.ts', import.meta.url));
const P = await import(chemin);

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`FAIL: ${nom}\n  ${e.message}`); }
}

cas('code change: the form says what is missing, and only a complete one can be sent', () => {
  const cases = [
    ['', '', '', 'no_current'],
    ['old code 1', '', '', 'no_new'],
    ['old code 1', 'short', '', 'length'],
    ['old code 1', 'x'.repeat(161), '', 'length'],
    ['old code 1', '  old code 1  ', '', 'same'],
    ['été 2026', 'e\u0301te\u0301 2026', '', 'same'],
    ['old code 1', 'new code 2', '', 'no_confirm'],
    ['old code 1', 'new code 2', 'new code 3', 'differ'],
    ['old code 1', 'new code 2', 'new code 2', 'ready'],
  ];
  for (const [current, next, confirm, want] of cases) {
    assert.equal(P.codeChangeState(current, next, confirm), want, JSON.stringify([current, next, confirm]));
  }
});

cas('profile: the form says what is missing before anything is sent', () => {
  const initial = { displayName: 'Alice', email: 'alice@odea.example' };
  const form = (over) => ({ displayName: 'Alice', email: 'alice@odea.example', currentCode: '', ...over });
  const cases = [
    [form({}), 'unchanged'],
    [form({ displayName: '   ' }), 'no_name'],
    [form({ displayName: 'n'.repeat(101) }), 'name_length'],
    [form({ displayName: 'n'.repeat(100) }), 'ready'],
    [form({ displayName: 'Carol', currentCode: '' }), 'ready'],
    [form({ email: 'carol@odea' }), 'bad_email'],
    [form({ email: 'carol@@odea.example' }), 'bad_email'],
    [form({ email: 'carol@odea..example' }), 'bad_email'],
    [form({ email: 'carol dana@odea.example' }), 'bad_email'],
    [form({ email: 'carol@odea.example' }), 'no_current'],
    [form({ email: 'carol@odea.example', currentCode: '12345678' }), 'ready'],
    [form({ email: 'ALICE@odea.example' }), 'unchanged'],
  ];
  for (const [value, want] of cases) {
    assert.equal(P.profileChangeState(initial, value), want, JSON.stringify(value));
  }
});

cas('profile: only the changed fields are sent, the code only with a new address', () => {
  const initial = { displayName: 'Alice', email: 'alice@odea.example' };
  assert.deepEqual(P.profileBody(initial, { displayName: ' Carol ', email: 'alice@odea.example', currentCode: 'x' }),
    { display_name: 'Carol' });
  assert.deepEqual(P.profileBody(initial, { displayName: 'Alice', email: 'Carol@Odea.example', currentCode: '12345678' }),
    { email: 'carol@odea.example', current_code: '12345678' });
  assert.deepEqual(P.profileBody(initial, { displayName: 'Carol', email: 'carol@odea.example', currentCode: '12345678' }),
    { display_name: 'Carol', email: 'carol@odea.example', current_code: '12345678' });
  assert.deepEqual(P.profileBody(initial, { displayName: 'Alice', email: 'alice@odea.example', currentCode: '' }), {});
});

cas('browsers: current first, a session from before the record is an unknown browser', () => {
  const lines = P.browserLines([
    { id: 1, browser: '', ip: '', last_used_on: null, current: false },
    { id: 2, browser: 'curl/8.5.0', ip: '203.0.113.7', last_used_on: '2026-12-30', current: true },
  ]);
  assert.deepEqual(lines.map((line) => [line.id, line.name, line.current]),
    [[2, 'curl/8.5.0', true], [1, 'navigateur inconnu', false]]);
  assert.match(lines[0].detail, /^203\.0\.113\.7 · dernière utilisation .*30\/12$/);
  assert.equal(lines[1].detail, 'dernière utilisation inconnue');
});

console.log(`${n - echecs}/${n} cases`);
if (echecs) throw new Error(`${echecs} failure(s)`);
