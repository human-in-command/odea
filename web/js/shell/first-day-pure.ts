export function noMachine(d: { machines?: unknown[] | null } | null | undefined): boolean {
  if (!d || !Array.isArray(d.machines)) return false;
  return d.machines.length === 0;
}
