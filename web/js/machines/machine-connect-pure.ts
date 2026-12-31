export type MachineRow = {
  kind?: string;
  machine?: string;
  mine?: boolean;
  retired_at?: string;
  merged_into?: string;
  system?: { os?: string; wsl?: boolean };
  id?: string | number;
  retired?: boolean;
  pending_project_commands?: number;
  access_cut?: boolean;
  sessions?: Array<{ declaration?: { tool?: string | null; version?: string | null } | null; agent_type?: string | null; state?: string | null }> | null;
  connector?: { alive?: boolean } | null;
};

export type WindowsFile = {
  name: string;
  content: string;
};

export type BrowserNav = {
  userAgent?: string;
  maxTouchPoints?: number;
};

import { isMine, machineHealth } from './machines-view-pure.ts';

export function canReconnect(p: MachineRow): boolean {
  return isMine(p) && (p.kind || 'machine') === 'machine' && machineHealth(p) !== 'live';
}

export function canReturn(m: MachineRow | null | undefined): boolean {
  return !!m && m.mine === true && (m.kind || 'machine') === 'machine' && !!m.retired_at && !m.merged_into;
}

export function reconnectSystem(p: MachineRow | null | undefined): string | null {
  const sys = (p && p.system) || {};
  if (sys.os === 'windows') return 'windows';
  if (sys.os === 'darwin') return 'macos';
  if (sys.os === 'linux') return sys.wsl ? 'wsl' : 'linux';
  return null;
}

const BATCH_SAFE = /^[\x20-\x7e]+$/;

/**
 * Wrapped in a batch file because double-clicking a .ps1 opens an editor; window stays open on failure only.
 */
export function windowsFile(machine: string, line: string): WindowsFile | null {
  const name = String(machine || '');
  const l = String(line || '');
  if (!/^[a-z0-9][a-z0-9-]*$/i.test(name)) return null;
  if (!BATCH_SAFE.test(l) || /["%]/.test(l)) return null;
  return {
    name: `odea-${name}.cmd`,
    content: ['@echo off', 'title Odea',
      `powershell -NoProfile -ExecutionPolicy Bypass -Command "${l}"`,
      'if errorlevel 1 pause', ''].join('\r\n'),
  };
}

export function browserSystem(nav: BrowserNav | null | undefined): string | null {
  const ua = String((nav && nav.userAgent) || '');
  if (/Android|iPhone|iPad|Mobile/i.test(ua)) return 'phone';
  // An iPad says it is a Mac; a Mac has no touch screen.
  if (/Macintosh/i.test(ua)) return Number(nav && nav.maxTouchPoints) > 1 ? 'phone' : 'macos';
  if (/Windows/i.test(ua)) return 'windows';
  return /Linux|X11/i.test(ua) ? 'linux' : null;
}

const answers = (p: MachineRow): boolean => isMine(p) && (p.kind || 'machine') === 'machine' && machineHealth(p) === 'live';

export function answering(machines: MachineRow[] | null | undefined): string[] {
  return (machines || []).filter(answers).map((p) => p.machine || '');
}

export function newcomer(machines: MachineRow[] | null | undefined, before: string[]): MachineRow | null {
  return (machines || []).find((p) => answers(p) && !before.includes(p.machine || '')) || null;
}
