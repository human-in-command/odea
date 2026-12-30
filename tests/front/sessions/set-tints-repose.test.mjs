import { test } from 'node:test';
import assert from 'node:assert/strict';

test('Sessions repaints its shades after another screen posted its registers', async () => {
  const el = () => new Proxy({}, { get: (t, k) => (k in t ? t[k] : (k === 'style' || k === 'classList' || k === 'dataset' ? new Proxy({}, { get: () => () => {} }) : () => el())), set: (t, k, v) => { t[k] = v; return true; } });
  const keys = ['window', 'matchMedia', 'addEventListener', 'document', 'navigator', 'localStorage'];
  const prev = Object.fromEntries(keys.map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]));
  globalThis.window ??= globalThis;
  globalThis.matchMedia ??= () => ({ matches: false, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {} });
  globalThis.window.matchMedia ??= globalThis.matchMedia;
  globalThis.addEventListener ??= () => {};
  globalThis.document ??= el();
  if (!Object.getOwnPropertyDescriptor(globalThis, 'navigator')) Object.defineProperty(globalThis, 'navigator', { value: { userAgent: 'node', language: 'fr' }, writable: true, configurable: true });
  globalThis.localStorage ??= { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  try {
    const { clearTints, sessionStyle } = await import('../../../web/js/core/core-ident.ts');
    const { setSessionPalette, setTints } = await import('../../../web/js/sessions/sessions-shared.ts');
    setSessionPalette(new Map([['lien', 1]]), new Map());
    setTints(null, { aaa: 3 });
    const first = sessionStyle('aaa', 'lien');
    clearTints({ slots: { lien: 5 }, colors: {}, takeovers: {}, shades: {} });
    assert.notEqual(sessionStyle('aaa', 'lien'), first);
    setTints(null, { aaa: 3 });
    assert.equal(sessionStyle('aaa', 'lien'), first);
  } finally {
    for (const k of keys) {
      if (prev[k]) Object.defineProperty(globalThis, k, prev[k]);
      else delete globalThis[k];
    }
  }
});
