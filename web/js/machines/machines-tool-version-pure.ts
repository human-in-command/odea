// Informs and never blocks a launch (#1723).
export const COMPAT = Object.freeze({
  SUPPORTED: 'supported',
  UNTESTED_NEWER: 'untested_newer',
  UNSUPPORTED_OLDER: 'unsupported_older',
  UNKNOWN: 'unknown',
});

export type ToolVersionNote = {
  kind: 'newer' | 'older';
  labelKey: string;
  tipKey: string;
  tipArgs: Record<string, string>;
};

export function toolVersionNote(t: { status?: string | null; version?: string | null; min?: string | null; max?: string | null }): ToolVersionNote | null {
  const status = t.status || '';
  if (!t.version) return null;
  const min = (t.min || '').trim();
  const max = (t.max || '').trim();
  if (status === COMPAT.UNTESTED_NEWER) {
    return min && max
      ? { kind: 'newer', labelKey: 'machines.tool_newer', tipKey: 'machines.tool_newer_tip', tipArgs: { min, max } }
      : { kind: 'newer', labelKey: 'machines.tool_newer', tipKey: 'machines.tool_newer_tip_open', tipArgs: {} };
  }
  if (status === COMPAT.UNSUPPORTED_OLDER) {
    return min
      ? { kind: 'older', labelKey: 'machines.tool_older', tipKey: 'machines.tool_older_tip', tipArgs: { min } }
      : { kind: 'older', labelKey: 'machines.tool_older', tipKey: 'machines.tool_older_tip_open', tipArgs: {} };
  }
  return null;
}

export type PermissionDeclaration = { permission?: string | null, permission_effect?: string | null };

const PERMISSION_KEYS: Record<string, string> = {
  ignored: 'machines.permission_ignored',
  writes_limited: 'machines.permission_writes_limited',
  refused: 'machines.permission_refused',
};

export function toolPermissionNote(declared: PermissionDeclaration | null | undefined): { key: string, value: string } | null {
  const key = PERMISSION_KEYS[declared?.permission_effect || ''];
  return key && declared?.permission ? { key, value: declared.permission } : null;
}
