import { ICONS, TOOLS } from '../core/tools.ts';

export function toolOf(agentKind: string): string {
  const f = Object.hasOwn(TOOLS, agentKind) ? TOOLS[agentKind] : null;
  return (f && f.icon) || 'autre';
}

export function accountOf(agentKind: string, model?: string|null): string {
  if (/^glm/i.test(String(model || ''))) return 'glm';
  const f = Object.hasOwn(TOOLS, agentKind) ? TOOLS[agentKind] : null;
  return (f && f.account) || ICONS[toolOf(agentKind)].account;
}

export function machineOf(handle: string|null|undefined): string {
  const s = String(handle || '');
  const i = s.lastIndexOf('@');
  return i >= 0 && i < s.length - 1 ? s.slice(i + 1) : '';
}
