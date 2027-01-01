import { tp } from '../i18n/i18n-pure.ts';

export function isLoopbackHost(hostname: string): boolean {
  const host = hostname.replace(/^\[(.*)\]$/, '$1');
  return host === 'localhost' || host === '::1' || /^127\.\d+\.\d+\.\d+$/.test(host);
}

export function signInNeedsHttps(protocol: string, hostname: string): boolean {
  return protocol === 'http:' && !isLoopbackHost(hostname);
}

// A new account needs a sign-in that can last: over plain http off this machine it is refused.
export function creatingNeedsHttps(createsAccount: boolean, protocol: string, hostname: string): boolean {
  return createsAccount && signInNeedsHttps(protocol, hostname);
}

export function httpsNeededLine(): string {
  return `${tp('refusal.setup_requires_https')} ${tp('refusal.setup_requires_https.todo')}`;
}
