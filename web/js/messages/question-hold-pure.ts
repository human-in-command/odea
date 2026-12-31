export type HeldZone = { typed: boolean, focused: boolean, veiled: boolean };
export type HeldMessage = {
  deleted?: boolean | null,
  removed_at?: string | null,
  answered_at?: string | null,
  request?: unknown,
};

export function holdsRedraw(zone: HeldZone | null, message: HeldMessage, done: boolean): boolean {
  if (!zone || done || message.deleted) return false;
  const request = message.request as { open?: number | null } | null | undefined;
  const settled = zone.veiled || Boolean(message.removed_at || message.answered_at) || request?.open === 0;
  return settled ? zone.typed : zone.focused;
}
