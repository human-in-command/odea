export type CauseCheck = {
  ok: boolean;
  texte: string;
  longueur: number;
  reste: number;
};

export const CAUSE_MAX = 200;

export function validCause(raw: string|null|undefined): CauseCheck {
  const text = String(raw || '').trim();
  const length = text.length;
  return { ok: length > 0 && length <= CAUSE_MAX, texte: text, longueur: length, reste: CAUSE_MAX - length };
}

export function reasonCounter(raw: string|null|undefined): string {
  return `${validCause(raw).longueur} / ${CAUSE_MAX}`;
}
