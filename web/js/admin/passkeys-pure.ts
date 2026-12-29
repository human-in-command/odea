// Fallback for browsers lacking PublicKeyCredential.parseCreationOptionsFromJSON / toJSON.

import { tp } from '../i18n/i18n-pure.ts';
import { errorInfo } from '../core/core-pure.ts';

export type PasskeyOptionsJson = {
  challenge: string;
  user: {id: string};
  excludeCredentials?: Array<{id: string}>;
  allowCredentials?: Array<{id: string}>;
};
export type PasskeyCreationOptions = {
  challenge: ArrayBuffer;
  user: {id: ArrayBuffer};
  excludeCredentials: Array<{id: ArrayBuffer}>;
};
export type PasskeyRequestOptions = {
  challenge: ArrayBuffer;
  allowCredentials?: Array<{id: string|ArrayBuffer}>;
};
export type PasskeyResponseData = {
  clientDataJSON: ArrayBuffer;
  attestationObject?: ArrayBuffer;
  getTransports?: () => string[];
  authenticatorData?: ArrayBuffer;
  signature?: ArrayBuffer;
  userHandle?: ArrayBuffer;
};
export type PasskeyResponseJson = {
  clientDataJSON: string;
  attestationObject?: string;
  transports?: string[];
  authenticatorData?: string;
  signature?: string;
  userHandle?: string;
};
export type PasskeyCredential = {
  id: string;
  rawId: ArrayBuffer;
  type: string;
  response: PasskeyResponseData;
  getClientExtensionResults?: () => object;
  authenticatorAttachment?: string|null;
};
export type PasskeyCredentialJson = {
  id: string;
  rawId: string;
  type: string;
  response: PasskeyResponseJson;
  clientExtensionResults: object;
  authenticatorAttachment: string|null;
};
export type PasskeyFactor = {
  id?: number;
  kind: string;
  created_at: string;
  last_used_at?: string|null;
  label?: string;
  synced?: boolean;
  synchronisee?: boolean;
};
export type PasskeyFactorLine = {
  title: string;
  detail: string;
};

export function deB64url(text: string|null|undefined): ArrayBuffer {
  const s = String(text || '').replace(/-/g, '+').replace(/_/g, '/');
  const bin = atob(s + '='.repeat((4 - (s.length % 4)) % 4));
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i += 1) out[i] = bin.charCodeAt(i);
  return out.buffer;
}

export function enB64url(buf: ArrayBuffer|ArrayBufferView): string {
  const bytes = buf instanceof ArrayBuffer ? new Uint8Array(buf)
    : new Uint8Array(buf.buffer, buf.byteOffset, buf.byteLength);
  let bin = '';
  for (const o of bytes) bin += String.fromCharCode(o);
  return btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

const withIds = (list: Array<{id: string}>|null|undefined): Array<{id: ArrayBuffer}> => (list || []).map((c) => ({ ...c, id: deB64url(c.id) }));

export function creationOptions(json: PasskeyOptionsJson): PasskeyCreationOptions {
  return { ...json, challenge: deB64url(json.challenge),
    user: { ...json.user, id: deB64url(json.user.id) },
    excludeCredentials: withIds(json.excludeCredentials) };
}

export function requestOptions(json: PasskeyOptionsJson): PasskeyRequestOptions {
  const out: PasskeyRequestOptions = { ...json, challenge: deB64url(json.challenge) };
  if (json.allowCredentials) out.allowCredentials = withIds(json.allowCredentials);
  return out;
}

export function credentialJson(cred: PasskeyCredential): PasskeyCredentialJson {
  const r = cred.response;
  const response: PasskeyResponseJson = { clientDataJSON: enB64url(r.clientDataJSON) };
  if (r.attestationObject) {
    response.attestationObject = enB64url(r.attestationObject);
    if (typeof r.getTransports === 'function') response.transports = r.getTransports();
  }
  if (r.authenticatorData) response.authenticatorData = enB64url(r.authenticatorData);
  if (r.signature) response.signature = enB64url(r.signature);
  if (r.userHandle) response.userHandle = enB64url(r.userHandle);
  return { id: cred.id, rawId: enB64url(cred.rawId), type: cred.type, response,
    clientExtensionResults: typeof cred.getClientExtensionResults === 'function'
      ? cred.getClientExtensionResults() : {},
    authenticatorAttachment: cred.authenticatorAttachment || null };
}

// Return null on user cancellation (NotAllowedError/AbortError) so no error banner shows.
export function browserMessage(e: unknown): string|null {
  const { name, message } = errorInfo(e);
  if (name === 'NotAllowedError' || name === 'AbortError') return null;
  if (name === 'InvalidStateError') return tp('pk.device_has_one');
  if (name === 'SecurityError') return tp('pk.https_only');
  if (name === 'NotSupportedError') return tp('pk.browser_unsupported');
  return message || tp('pk.failed');
}

export function factorLine(f: PasskeyFactor, when: (iso: string) => string): PasskeyFactorLine {
  if (f.kind === 'code') {
    return { title: tp('pk.personal_code'), detail: tp('pk.set_on', { quand: when(f.created_at) }) };
  }
  const usageValue = f.last_used_at ? tp('pk.last_used', { quand: when(f.last_used_at) }) : tp('pk.never_used');
  return { title: f.label || 'Passkey',
    detail: [tp('pk.added_on', { quand: when(f.created_at) }), usageValue, (f.synced || f.synchronisee) ? tp('pk.synced') : null]
      .filter(Boolean).join(' · ') };
}
