import { tp } from '../i18n/i18n-pure.ts';
import { formatDateTime, formatHourMinute, instanceDayKey } from '../core/formats-pure.ts';

// Return null when absent or unreadable; never guess a time.
export function answerMoment(iso: unknown, nowMs: number): string | null {
  const ms = typeof iso === 'string' ? Date.parse(iso) : NaN;
  if (!Number.isFinite(ms)) return null;
  const at = new Date(ms);
  return instanceDayKey(at) === instanceDayKey(new Date(nowMs)) ? formatHourMinute(at) : formatDateTime(at);
}

export function sessionAnswerState(answer: {reason?: string} | null | undefined): string | null {
  if (!answer || typeof answer !== 'object') return null;
  switch (String(answer.reason || '')) {
    case 'subscription_suspended':
      return tp('ss.answer_suspended');
    case 'subscription_paused':
      return tp('ss.answer_paused');
    default:
      return null;
  }
}

// Unknown reason never renders as "will not answer" (#895).
export function sessionAnswerLine(answer: {reason?: string, until?: string|null} | null | undefined, nowMs: number = Date.now()): string | null {
  if (!answer || typeof answer !== 'object') return null;
  switch (String(answer.reason || '')) {
    case 'subscription_suspended':
      return tp('core.why_suspended');
    case 'subscription_paused': {
      const until = answerMoment(answer.until, nowMs);
      return until ? tp('core.why_paused', { quand: until }) : tp('core.why_paused_open');
    }
    default:
      return null;
  }
}
