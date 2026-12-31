import { $ } from '../core/core.ts';
import { ptDone } from '../for-you/for-you-shared.ts';
import { holdsRedraw } from './question-hold-pure.ts';
import type { HeldMessage } from './question-hold-pure.ts';

export const QUESTION_LEFT = 'odea:question-left';

export function typedIn(zone: Element): boolean {
  const field = $('.pt-text', zone) as HTMLTextAreaElement | null;
  return Boolean(field && field.value.trim());
}

export function redrawHeld(card: Element, message: HeldMessage): boolean {
  const zone = card.querySelector?.('.pt-q-thread') as HTMLElement | null;
  if (!zone) return false;
  return holdsRedraw({
    typed: typedIn(zone),
    focused: zone.contains(document.activeElement),
    veiled: zone.classList.contains('pt-resolved'),
  }, message, ptDone.has(Number(zone.dataset.rid)));
}

export function announceQuestionLeft(rid: number) {
  window.dispatchEvent?.(new CustomEvent(QUESTION_LEFT, { detail: { rid } }));
}
