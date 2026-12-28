import { THRESHOLDS } from '../for-you/auto-answers-pure.js';

export const PROJECT_CHOICES = Object.freeze(['same', ...THRESHOLDS]);

export function projectChoice(threshold: unknown): string {
  return typeof threshold === 'string' && THRESHOLDS.includes(threshold) ? threshold : 'same';
}

export function projectRequest(choice: string): { threshold: string | null } | null {
  if (choice === 'same') return { threshold: null };
  if (THRESHOLDS.includes(choice)) return { threshold: choice };
  return null;
}
