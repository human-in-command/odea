/*
 * Odea v2 — app-auth.js:
 * Lock screen, code and passkey sign-in, rate-limit countdown, first-run setup wizard,
 * and logout button wiring.
 *
 * Native ES module, no build tool; leaf module initialized by app.js. The functions share one
 * lock context (`LockCtx`): the lock screen's elements, its state and the app's callbacks.
 */

import { $, call, navigate } from '../core/core.js';
import { appEl, registerLockHandler, setCurrent } from './state.js';
import { forgetForYou } from '../for-you/for-you.js';
import { applyLanguageDom, t } from '../i18n/i18n.js';
import { tp } from '../i18n/i18n-pure.js';
import { codeMatches, isPrefilled, suggestShortLogin } from '../admin/logins-pure.js';
import { browserMessage, credentialJson, requestOptions } from '../admin/passkeys-pure.js';

const LOGIN_KEY = 'odea.login';

/**
 * What the lock screen asks of the app.
 * @typedef {object} AuthDeps
 * @property {(user?: unknown, ready?: unknown) => void} showApp shows the app once signed in
 * @property {() => void} stopPolling
 * @property {() => void} stopSse
 * @property {() => void} closeMenu
 */

/**
 * The lock screen, its setup wizard and their state, shared by the functions of this module.
 * @typedef {object} LockCtx
 * @property {HTMLElement} lock the lock screen
 * @property {HTMLElement | null} lockForm the sign-in form
 * @property {HTMLFormElement | null} setupForm the first-run setup form
 * @property {HTMLElement | null} setupMsg the setup message line
 * @property {HTMLButtonElement | null} setupGo the setup submit button
 * @property {HTMLElement} lockMsg the lock message line
 * @property {HTMLInputElement} codeEl the personal code field
 * @property {HTMLButtonElement} goEl the sign-in button
 * @property {HTMLInputElement} loginEl the login field, shown when the server asks for it
 * @property {HTMLButtonElement} passkeyEl the passkey button
 * @property {boolean} loginRequired the server asked for the login
 * @property {number | null} lockTimer the rate-limit countdown
 * @property {boolean} sending a request is in flight
 * @property {AuthDeps} deps
 */

/**
 * Prefills the short identifier from the e-mail on blur and selects the prefilled text on focus.
 * @param {HTMLInputElement | null} sEmail
 * @param {HTMLInputElement | null} sLogin
 */
function wireShortLoginPrefill(sEmail, sLogin) {
  if (!sEmail || !sLogin) return;
  sEmail.addEventListener('blur', () => {
    if (!sLogin.value.trim()) {
      const suggested = suggestShortLogin(sEmail.value);
      if (suggested) sLogin.value = suggested;
    }
  });
  sLogin.addEventListener('focus', () => {
    if (isPrefilled(sLogin.value, sEmail.value)) requestAnimationFrame(() => sLogin.select());
  });
}

/**
 * @param {LockCtx} lk
 * @param {boolean} [required]
 */
function showLogin(lk, required) {
  lk.loginRequired = !!required;
  lk.loginEl.hidden = !lk.loginRequired;
  if (lk.loginRequired && !lk.loginEl.value) {
    try { lk.loginEl.value = localStorage.getItem(LOGIN_KEY) || ''; } catch (e) { /* storage refused */ }
  }
}

/**
 * @param {LockCtx} lk
 * @param {unknown} available
 */
function showPasskey(lk, available) {
  lk.passkeyEl.hidden = !(available && window.PublicKeyCredential && navigator.credentials);
}

/**
 * @param {LockCtx} lk
 * @param {string | undefined} text
 * @param {boolean} [err]
 */
function setLockMsg(lk, text, err) {
  lk.lockMsg.textContent = text || '';
  lk.lockMsg.classList.toggle('err', !!err);
}

/**
 * @param {LockCtx} lk
 * @param {boolean} disabled
 */
function setKeys(lk, disabled) {
  lk.codeEl.disabled = disabled;
  lk.loginEl.disabled = disabled;
  lk.goEl.disabled = disabled;
  lk.passkeyEl.disabled = disabled;
}

/** @param {LockCtx} lk */
function focusLock(lk) {
  if (lk.lock.hidden || lk.codeEl.disabled) return;
  (lk.loginRequired && !lk.loginEl.value ? lk.loginEl : lk.codeEl).focus();
}

/**
 * The rate-limit countdown: the keys are off until it ends, then the lock asks again.
 * @param {LockCtx} lk
 * @param {number} seconds
 */
function countdown(lk, seconds) {
  if (lk.lockTimer) clearInterval(lk.lockTimer);
  let left = seconds;
  const tick = () => {
    if (left <= 0) {
      if (lk.lockTimer) clearInterval(lk.lockTimer);
      lk.lockTimer = null;
      setKeys(lk, false);
      setLockMsg(lk, tp('lock.enter_code'));
      focusLock(lk);
      return;
    }
    const m = Math.floor(left / 60), s = left % 60;
    setLockMsg(lk, tp('lock.try_again', { temps: `${m}:${String(s).padStart(2, '0')}` }), true);
    left -= 1;
  };
  setKeys(lk, true);
  tick();
  lk.lockTimer = setInterval(tick, 1000);
}

/**
 * Locks the app: stops its live work, hides it and shows the lock screen.
 * @param {LockCtx} lk
 * @param {string} [message]
 */
function showLock(lk, message) {
  lk.deps.stopPolling();
  lk.deps.stopSse();
  setCurrent(null);
  forgetForYou();
  document.title = 'Odea';
  appEl.hidden = true;
  lk.lock.hidden = false;
  lk.codeEl.value = '';
  if (!lk.lockTimer) setKeys(lk, false);
  if (message) setLockMsg(lk, message, false);
  focusLock(lk);
}

/**
 * Signs in with the personal code (and the login, when the server asks for it).
 * @param {LockCtx} lk
 */
async function submitCode(lk) {
  if (lk.sending || lk.lockTimer) return;
  const login = lk.loginRequired ? lk.loginEl.value.trim().toLowerCase() : '';
  if (lk.loginRequired && !login) {
    setLockMsg(lk, tp('lock.enter_email'), true);
    lk.loginEl.focus();
    return;
  }
  const tried = lk.codeEl.value;
  if (!tried.trim()) {
    setLockMsg(lk, tp('lock.enter_code'), true);
    lk.codeEl.focus();
    return;
  }
  lk.sending = true;
  setKeys(lk, true);
  setLockMsg(lk, tp('lock.checking'));
  try {
    await call('POST', '/api/v3/ui/login', login ? { code: tried, login } : { code: tried });
    lk.codeEl.value = '';
    if (login) {
      try { localStorage.setItem(LOGIN_KEY, login); } catch (e) { /* storage refused */ }
    }
    lk.sending = false;
    setKeys(lk, false);
    setLockMsg(lk, '');
    navigate('/', true);
    lk.deps.showApp();
  } catch (e) {
    lk.sending = false;
    lk.codeEl.value = '';
    setKeys(lk, false);
    const b = e.body || {};
    if (e.status === 429) countdown(lk, b.retry_after_s || 60);
    else if (b.error === 'identifier_required') {
      showLogin(lk, true);
      setLockMsg(lk, tp('lock.enter_email_and_code'), true);
      lk.loginEl.focus();
    } else {
      if (e.status === 401) setLockMsg(lk, `${tp('lock.wrong_code')} ${b.what_to_do || ''}`.trim(), true);
      else setLockMsg(lk, b.why ? `${b.why} ${b.what_to_do || ''}` : e.message, true);
      lk.codeEl.focus();
    }
  }
}

/**
 * Signs in with a passkey: the browser's ceremony between the two server calls.
 * @param {LockCtx} lk
 */
async function submitPasskey(lk) {
  if (lk.sending || lk.lockTimer) return;
  lk.sending = true;
  setKeys(lk, true);
  setLockMsg(lk, tp('lock.passkey_progress'));
  try {
    const o = await call('POST', '/api/v3/ui/login/passkey/options', {});
    const PKC = window.PublicKeyCredential;
    const publicKey = /** @type {PublicKeyCredentialRequestOptions} */ (typeof PKC.parseRequestOptionsFromJSON === 'function'
      ? PKC.parseRequestOptionsFromJSON(o.options) : requestOptions(o.options));
    const cred = /** @type {PublicKeyCredential} */ (await navigator.credentials.get({ publicKey }));
    const json = typeof cred.toJSON === 'function' ? cred.toJSON() : credentialJson(cred);
    await call('POST', '/api/v3/ui/login/passkey/verify', { ceremony: o.ceremony, credential: json });
    lk.sending = false;
    setKeys(lk, false);
    setLockMsg(lk, '');
    navigate('/', true);
    lk.deps.showApp();
  } catch (e) {
    lk.sending = false;
    setKeys(lk, false);
    const b = e.body || {};
    if (e.status === 429) countdown(lk, b.retry_after_s || 60);
    else if (e.status) setLockMsg(lk, b.why ? `${b.why} ${b.what_to_do || ''}`.trim() : e.message, true);
    else {
      const m = browserMessage(e);
      setLockMsg(lk, m || tp('lock.passkey_retry'), !!m);
    }
  }
}

/**
 * Shows the first-run setup wizard in place of the sign-in form.
 * @param {LockCtx} lk
 */
function showSetup(lk) {
  lk.deps.stopPolling();
  setCurrent(null);
  document.title = t('setup.page_title');
  appEl.hidden = true;
  lk.lock.hidden = false;
  if (lk.lockForm) lk.lockForm.hidden = true;
  if (lk.setupForm) lk.setupForm.hidden = false;
  applyLanguageDom();
  const n = /** @type {HTMLInputElement | null} */ ($('#setup-name'));
  if (n) n.focus();
}

/**
 * @param {LockCtx} lk
 * @param {string} text
 * @param {boolean} [err]
 */
function setSetupMsg(lk, text, err) {
  if (!lk.setupMsg) return;
  lk.setupMsg.textContent = text || '';
  lk.setupMsg.classList.toggle('err', !!err);
}

/**
 * Wires the first-run setup form: checks the fields, then creates the administrator.
 * @param {LockCtx} lk
 */
function wireSetupForm(lk) {
  const setupForm = lk.setupForm;
  if (!setupForm) return;
  const sName = /** @type {HTMLInputElement | null} */ ($('#setup-name'));
  const sOrg = /** @type {HTMLInputElement | null} */ ($('#setup-org'));
  const sEmail = /** @type {HTMLInputElement | null} */ ($('#setup-email'));
  const sLogin = /** @type {HTMLInputElement | null} */ ($('#setup-login'));
  const sCode = /** @type {HTMLInputElement | null} */ ($('#setup-code'));
  const sCode2 = /** @type {HTMLInputElement | null} */ ($('#setup-code2'));
  wireShortLoginPrefill(sEmail, sLogin);
  setupForm.addEventListener('submit', async (ev) => {
    ev.preventDefault();
    if (lk.sending) return;
    const email = (sEmail?.value || '').trim();
    const login = (sLogin?.value || '').trim().toLowerCase();
    const code = sCode?.value || '';
    const code2 = sCode2?.value || '';
    if (!email || !email.includes('@')) { setSetupMsg(lk, t('setup.err_email'), true); sEmail?.focus(); return; }
    if (!login || login.length < 2) { setSetupMsg(lk, t('setup.err_login'), true); sLogin?.focus(); return; }
    if (!codeMatches(code)) { setSetupMsg(lk, t('setup.err_code_len'), true); sCode?.focus(); return; }
    if (code !== code2) { setSetupMsg(lk, t('setup.err_code_match'), true); sCode2?.focus(); return; }
    lk.sending = true;
    if (lk.setupGo) lk.setupGo.disabled = true;
    setSetupMsg(lk, t('setup.init_progress'), false);
    try {
      const res = await call('POST', '/api/v3/ui/setup', {
        login,
        email,
        display_name: (sName?.value || '').trim() || null,
        organization_name: (sOrg?.value || '').trim() || null,
        personal_code: code,
      });
      if (sCode) sCode.value = '';
      if (sCode2) sCode2.value = '';
      setupForm.hidden = true;
      if (lk.lockForm) lk.lockForm.hidden = false;
      lk.sending = false;
      if (lk.setupGo) lk.setupGo.disabled = false;
      navigate('/', true);
      lk.deps.showApp(res.user);
    } catch (e) {
      lk.sending = false;
      if (lk.setupGo) lk.setupGo.disabled = false;
      const b = e.body || {};
      setSetupMsg(lk, b.why ? `${b.why} ${b.what_to_do || ''}`.trim() : e.message, true);
    }
  });
}

/**
 * Wires the lock screen, passkey flow, first-run setup wizard, and logout button.
 * @param {AuthDeps} deps
 */
export function initAuth({ showApp, stopPolling, stopSse, closeMenu }) {
  const lockFormEl = /** @type {HTMLFormElement} */ ($('#lock-form'));
  /** @type {LockCtx} */
  const lk = {
    lock: /** @type {HTMLElement} */ ($('#lock')),
    lockForm: lockFormEl,
    setupForm: /** @type {HTMLFormElement | null} */ ($('#setup-form')),
    setupMsg: /** @type {HTMLElement | null} */ ($('#setup-msg')),
    setupGo: /** @type {HTMLButtonElement | null} */ ($('#setup-go')),
    lockMsg: /** @type {HTMLElement} */ ($('#lock-msg')),
    codeEl: /** @type {HTMLInputElement} */ ($('#lock-code')),
    goEl: /** @type {HTMLButtonElement} */ ($('#lock-go')),
    loginEl: /** @type {HTMLInputElement} */ ($('#lock-login')),
    passkeyEl: /** @type {HTMLButtonElement} */ ($('#lock-passkey')),
    loginRequired: false,
    lockTimer: null,
    sending: false,
    deps: { showApp, stopPolling, stopSse, closeMenu },
  };
  registerLockHandler((message) => showLock(lk, message));

  lk.passkeyEl.addEventListener('click', () => submitPasskey(lk));
  lockFormEl.addEventListener('submit', (ev) => {
    ev.preventDefault();
    submitCode(lk);
  });

  wireSetupForm(lk);

  lk.codeEl.addEventListener('input', () => {
    if (lk.lockMsg.classList.contains('err') && !lk.lockTimer) setLockMsg(lk, '');
  });

  $('#lock-btn').addEventListener('click', async () => {
    closeMenu();
    try { await call('POST', '/api/v3/ui/logout'); } catch (e) { /* locks anyway */ }
    showLock(lk, tp('lock.locked_msg'));
  });

  return {
    lock: lk.lock,
    showLogin: (/** @type {boolean | undefined} */ required) => showLogin(lk, required),
    showPasskey: (/** @type {unknown} */ available) => showPasskey(lk, available),
    setLockMsg: (/** @type {string | undefined} */ text, /** @type {boolean} */ err) => setLockMsg(lk, text, err),
    countdown: (/** @type {number} */ seconds) => countdown(lk, seconds),
    showLock: (/** @type {string} */ message) => showLock(lk, message),
    showSetup: () => showSetup(lk),
  };
}
