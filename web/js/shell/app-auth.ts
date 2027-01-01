import { $, call, navigate } from '../core/core.ts';
import { appEl, registerLockHandler, setCurrent } from './state.ts';
import { forgetForYou } from '../for-you/for-you.ts';
import { applyLanguageDom, t } from '../i18n/i18n.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { accessLinkErrorKey, codeMatches, isPrefilled, suggestShortLogin } from '../admin/logins-pure.ts';
import { browserMessage, credentialJson, requestOptions } from '../admin/passkeys-pure.ts';
import { accessLinkToken } from '../core/paths-pure.ts';
import { refusalLine } from '../core/refusal-texts-pure.ts';
import { httpsNeededLine, signInNeedsHttps } from './https-sign-in-pure.ts';

const LOGIN_KEY = 'odea.login';

export type AuthDeps = {
  showApp: (user?: unknown, ready?: unknown) => void;
  stopPolling: () => void;
  stopSse: () => void;
  closeMenu: () => void;
};

type ApiErr = {
  status?: number;
  message?: string;
  body?: { error?: string; why?: string; what_to_do?: string; retry_after_s?: number };
};

type LockCtx = {
  lock: HTMLElement;
  lockForm: HTMLElement | null;
  setupForm: HTMLFormElement | null;
  setupMsg: HTMLElement | null;
  setupGo: HTMLButtonElement | null;
  lockMsg: HTMLElement;
  codeEl: HTMLInputElement;
  goEl: HTMLButtonElement;
  loginEl: HTMLInputElement;
  otherEl: HTMLButtonElement;
  passkeyEl: HTMLButtonElement;
  loginRequired: boolean;
  otherAccount: boolean;
  lockTimer: ReturnType<typeof setInterval> | null;
  sending: boolean;
  deps: AuthDeps;
};

function wireShortLoginPrefill(sEmail: HTMLInputElement | null, sLogin: HTMLInputElement | null): void {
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

function loginShown(lk: LockCtx): boolean {
  return lk.loginRequired || lk.otherAccount;
}

function renderLogin(lk: LockCtx): void {
  lk.loginEl.hidden = !loginShown(lk);
  if (loginShown(lk) && !lk.loginEl.value) {
    try { lk.loginEl.value = localStorage.getItem(LOGIN_KEY) || ''; } catch (e) {}
  }
  lk.loginEl.placeholder = tp(lk.otherAccount ? 'lock.login_placeholder' : 'lock.email_placeholder');
  lk.loginEl.setAttribute('aria-label', tp(lk.otherAccount ? 'lock.login_aria' : 'lock.email_aria'));
  lk.otherEl.hidden = lk.loginRequired;
  lk.otherEl.textContent = tp(lk.otherAccount ? 'lock.code_only' : 'lock.other_account');
}

function showLogin(lk: LockCtx, required?: boolean): void {
  lk.loginRequired = !!required;
  renderLogin(lk);
}

function toggleOtherAccount(lk: LockCtx): void {
  lk.otherAccount = !lk.otherAccount;
  renderLogin(lk);
  setLockMsg(lk, '');
  focusLock(lk);
}

function showPasskey(lk: LockCtx, available: unknown): void {
  lk.passkeyEl.hidden = !(available && window.PublicKeyCredential && navigator.credentials);
}

function setLockMsg(lk: LockCtx, text: string | undefined, err?: boolean): void {
  lk.lockMsg.textContent = text || '';
  lk.lockMsg.classList.toggle('err', !!err);
}

function setKeys(lk: LockCtx, disabled: boolean): void {
  lk.codeEl.disabled = disabled;
  lk.loginEl.disabled = disabled;
  lk.otherEl.disabled = disabled;
  lk.goEl.disabled = disabled;
  lk.passkeyEl.disabled = disabled;
}

function focusLock(lk: LockCtx): void {
  if (lk.lock.hidden || lk.codeEl.disabled) return;
  (loginShown(lk) && !lk.loginEl.value ? lk.loginEl : lk.codeEl).focus();
}

function inviteCode(lk: LockCtx): void {
  if (signInNeedsHttps(location.protocol, location.hostname)) setLockMsg(lk, httpsNeededLine(), true);
  else setLockMsg(lk, tp('lock.enter_code'));
}

function countdown(lk: LockCtx, seconds: number): void {
  if (lk.lockTimer) clearInterval(lk.lockTimer);
  let left = seconds;
  const tick = () => {
    if (left <= 0) {
      if (lk.lockTimer) clearInterval(lk.lockTimer);
      lk.lockTimer = null;
      setKeys(lk, false);
      inviteCode(lk);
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

function showLock(lk: LockCtx, message?: string): void {
  lk.deps.stopPolling();
  lk.deps.stopSse();
  setCurrent(null);
  forgetForYou();
  document.title = 'Odea';
  appEl.hidden = true;
  if (lk.lock.hidden) {
    lk.otherAccount = false;
    renderLogin(lk);
  }
  lk.lock.hidden = false;
  lk.codeEl.value = '';
  if (!lk.lockTimer) setKeys(lk, false);
  if (signInNeedsHttps(location.protocol, location.hostname)) setLockMsg(lk, httpsNeededLine(), true);
  else if (message) setLockMsg(lk, message, false);
  focusLock(lk);
}

async function submitCode(lk: LockCtx): Promise<void> {
  if (lk.sending || lk.lockTimer) return;
  const login = loginShown(lk) ? lk.loginEl.value.trim().toLowerCase() : '';
  if (loginShown(lk) && !login) {
    setLockMsg(lk, tp(lk.otherAccount ? 'lock.enter_login' : 'lock.enter_email'), true);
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
      try { localStorage.setItem(LOGIN_KEY, login); } catch (e) {}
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
    const b = (e as ApiErr).body || {};
    if ((e as ApiErr).status === 429) countdown(lk, b.retry_after_s || 60);
    else if (b.error === 'identifier_required') {
      showLogin(lk, true);
      setLockMsg(lk, tp('lock.enter_email_and_code'), true);
      lk.loginEl.focus();
    } else {
      if ((e as ApiErr).status === 401) setLockMsg(lk, `${tp('lock.wrong_code')} ${b.what_to_do || ''}`.trim(), true);
      else setLockMsg(lk, refusalLine(b, (e as ApiErr).message), true);
      lk.codeEl.focus();
    }
  }
}

async function submitPasskey(lk: LockCtx): Promise<void> {
  if (lk.sending || lk.lockTimer) return;
  lk.sending = true;
  setKeys(lk, true);
  setLockMsg(lk, tp('lock.passkey_progress'));
  try {
    const o = await call('POST', '/api/v3/ui/login/passkey/options', {});
    const PKC = window.PublicKeyCredential;
    const publicKey = (typeof PKC.parseRequestOptionsFromJSON === 'function'
      ? PKC.parseRequestOptionsFromJSON(o.options) : requestOptions(o.options)) as PublicKeyCredentialRequestOptions;
    const cred = (await navigator.credentials.get({ publicKey })) as PublicKeyCredential;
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
    const b = (e as ApiErr).body || {};
    if ((e as ApiErr).status === 429) countdown(lk, b.retry_after_s || 60);
    else if ((e as ApiErr).status) setLockMsg(lk, refusalLine(b, (e as ApiErr).message), true);
    else {
      const m = browserMessage(e);
      setLockMsg(lk, m || tp('lock.passkey_retry'), !!m);
    }
  }
}

function showSetup(lk: LockCtx): void {
  lk.deps.stopPolling();
  setCurrent(null);
  document.title = t('setup.page_title');
  appEl.hidden = true;
  lk.lock.hidden = false;
  if (lk.lockForm) lk.lockForm.hidden = true;
  if (lk.setupForm) lk.setupForm.hidden = false;
  applyLanguageDom();
  if (signInNeedsHttps(location.protocol, location.hostname)) setSetupMsg(lk, httpsNeededLine(), true);
  const n = $('#setup-name') as HTMLInputElement | null;
  if (n) n.focus();
}

function setSetupMsg(lk: LockCtx, text: string | undefined, err?: boolean): void {
  if (!lk.setupMsg) return;
  lk.setupMsg.textContent = text || '';
  lk.setupMsg.classList.toggle('err', !!err);
}

function wireSetupForm(lk: LockCtx): void {
  const setupForm = lk.setupForm;
  if (!setupForm) return;
  const sName = $('#setup-name') as HTMLInputElement | null;
  const sEmail = $('#setup-email') as HTMLInputElement | null;
  const sLogin = $('#setup-login') as HTMLInputElement | null;
  const sCode = $('#setup-code') as HTMLInputElement | null;
  const sCode2 = $('#setup-code2') as HTMLInputElement | null;
  wireShortLoginPrefill(sEmail, sLogin);
  setupForm.addEventListener('submit', async (ev) => {
    ev.preventDefault();
    if (lk.sending) return;
    if (signInNeedsHttps(location.protocol, location.hostname)) { setSetupMsg(lk, httpsNeededLine(), true); return; }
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
      const b = (e as ApiErr).body || {};
      setSetupMsg(lk, refusalLine(b, (e as ApiErr).message), true);
    }
  });
}

function setAccessLinkMsg(text: string, err?: boolean): void {
  const line = $('#access-msg') as HTMLElement;
  line.textContent = text;
  line.classList.toggle('err', !!err);
}

function closeAccessLink(lk: LockCtx): void {
  ($('#access-form') as HTMLFormElement).hidden = true;
  if (lk.lockForm) lk.lockForm.hidden = false;
}

function showAccessLink(lk: LockCtx, codes: HTMLInputElement[], keep: (token: string) => void): boolean {
  const token = accessLinkToken(location.hash);
  if (token === null) return false;
  history.replaceState(null, '', location.pathname + location.search);
  keep(token);
  lk.deps.stopPolling();
  lk.deps.stopSse();
  appEl.hidden = true;
  lk.lock.hidden = false;
  if (lk.lockForm) lk.lockForm.hidden = true;
  if (lk.setupForm) lk.setupForm.hidden = true;
  ($('#access-form') as HTMLFormElement).hidden = false;
  for (const input of codes) input.value = '';
  setAccessLinkMsg(tp('access.intro'));
  codes[0].focus();
  return true;
}

async function submitAccessLink(lk: LockCtx, token: string, codes: HTMLInputElement[]): Promise<void> {
  const [first, second] = codes;
  if (lk.sending) return;
  if (!codeMatches(first.value)) { setAccessLinkMsg(tp('setup.err_code_len'), true); first.focus(); return; }
  if (first.value !== second.value) { setAccessLinkMsg(tp('setup.err_code_match'), true); second.focus(); return; }
  const go = $('#access-go') as HTMLButtonElement;
  lk.sending = true;
  go.disabled = true;
  setAccessLinkMsg(tp('access.saving'));
  try {
    const done = await call('POST', '/api/v3/ui/access-link', { token, new_code: first.value });
    for (const input of codes) input.value = '';
    closeAccessLink(lk);
    lk.loginEl.value = String(done.login || '');
    lk.otherAccount = true;
    renderLogin(lk);
    showLock(lk, tp('access.done'));
  } catch (e) {
    const failure = e as ApiErr;
    const seconds = failure.body?.retry_after_s || 60;
    setAccessLinkMsg(tp(accessLinkErrorKey(failure.body?.error), { minutes: Math.ceil(seconds / 60) }), true);
  } finally {
    lk.sending = false;
    go.disabled = false;
  }
}

function wireAccessLink(lk: LockCtx): () => boolean {
  const codes = [$('#access-code') as HTMLInputElement, $('#access-code2') as HTMLInputElement];
  let token = '';
  const open = () => showAccessLink(lk, codes, (found) => { token = found; });
  ($('#access-form') as HTMLFormElement).addEventListener('submit', (ev) => {
    ev.preventDefault();
    void submitAccessLink(lk, token, codes);
  });
  $('#access-back')!.addEventListener('click', () => {
    token = '';
    closeAccessLink(lk);
    showLock(lk, tp('lock.enter_code'));
  });
  window.addEventListener('hashchange', open);
  return open;
}

export function initAuth({ showApp, stopPolling, stopSse, closeMenu }: AuthDeps) {
  const lockFormEl = $('#lock-form') as HTMLFormElement;
  const lk: LockCtx = {
    lock: $('#lock') as HTMLElement,
    lockForm: lockFormEl,
    setupForm: $('#setup-form') as HTMLFormElement | null,
    setupMsg: $('#setup-msg') as HTMLElement | null,
    setupGo: $('#setup-go') as HTMLButtonElement | null,
    lockMsg: $('#lock-msg') as HTMLElement,
    codeEl: $('#lock-code') as HTMLInputElement,
    goEl: $('#lock-go') as HTMLButtonElement,
    loginEl: $('#lock-login') as HTMLInputElement,
    otherEl: $('#lock-other') as HTMLButtonElement,
    passkeyEl: $('#lock-passkey') as HTMLButtonElement,
    loginRequired: false,
    otherAccount: false,
    lockTimer: null,
    sending: false,
    deps: { showApp, stopPolling, stopSse, closeMenu },
  };
  registerLockHandler((message) => showLock(lk, message));

  lk.passkeyEl.addEventListener('click', () => submitPasskey(lk));
  lk.otherEl.addEventListener('click', () => toggleOtherAccount(lk));
  addEventListener('odea:lang', () => renderLogin(lk));
  lockFormEl.addEventListener('submit', (ev) => {
    ev.preventDefault();
    submitCode(lk);
  });

  wireSetupForm(lk);
  const openAccessLink = wireAccessLink(lk);

  lk.codeEl.addEventListener('input', () => {
    const httpsNotice = signInNeedsHttps(location.protocol, location.hostname);
    if (lk.lockMsg.classList.contains('err') && !lk.lockTimer && !httpsNotice) setLockMsg(lk, '');
  });

  $('#lock-btn')!.addEventListener('click', async () => {
    closeMenu();
    try { await call('POST', '/api/v3/ui/logout'); } catch (e) {}
    showLock(lk, tp('lock.locked_msg'));
  });

  return {
    lock: lk.lock,
    showLogin: (required?: boolean) => showLogin(lk, required),
    showPasskey: (available: unknown) => showPasskey(lk, available),
    setLockMsg: (text?: string, err?: boolean) => setLockMsg(lk, text, err),
    countdown: (seconds: number) => countdown(lk, seconds),
    showLock: (message: string) => showLock(lk, message),
    showSetup: () => showSetup(lk),
    inviteCode: () => inviteCode(lk),
    openAccessLink,
  };
}
