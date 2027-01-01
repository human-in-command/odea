import test from 'node:test';
import assert from 'node:assert/strict';
import { creatingNeedsHttps, isLoopbackHost, signInNeedsHttps } from '../../../web/js/shell/https-sign-in-pure.ts';

test('plain http on a domain: sign-in needs HTTPS', () => {
  assert.equal(signInNeedsHttps('http:', 'odea.example.com'), true);
});
test('plain http on a LAN address: sign-in needs HTTPS', () => {
  assert.equal(signInNeedsHttps('http:', '203.0.113.10'), true);
});
test('https on a domain: no notice', () => {
  assert.equal(signInNeedsHttps('https:', 'odea.example.com'), false);
});
test('http on localhost keeps working: no notice', () => {
  assert.equal(signInNeedsHttps('http:', 'localhost'), false);
});
test('http on the IPv4 loopback keeps working: no notice', () => {
  assert.equal(signInNeedsHttps('http:', '127.0.0.1'), false);
});
test('http on the IPv6 loopback keeps working: no notice', () => {
  assert.equal(signInNeedsHttps('http:', '[::1]'), false);
});
test('loopback detection: 127.x.y.z is loopback, a public address is not', () => {
  assert.equal(isLoopbackHost('127.10.0.3'), true);
  assert.equal(isLoopbackHost('128.0.0.1'), false);
});
test('creating an account over plain http on a domain: refused', () => {
  assert.equal(creatingNeedsHttps(true, 'http:', 'odea.example.com'), true);
});
test('joining with the signed-in account over plain http: allowed', () => {
  assert.equal(creatingNeedsHttps(false, 'http:', 'odea.example.com'), false);
});
test('creating an account on localhost over http: allowed', () => {
  assert.equal(creatingNeedsHttps(true, 'http:', 'localhost'), false);
});
test('creating an account over https: allowed', () => {
  assert.equal(creatingNeedsHttps(true, 'https:', 'odea.example.com'), false);
});
