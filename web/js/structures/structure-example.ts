import type { Level, Participant, PlanThread, Seat, StructureView } from './structure-model-pure.ts';

const seat = (key: string, name: string, brief: string, lowest: Level | undefined, highest: Level, more: Partial<Seat>): Seat => ({
  key, name, brief, levels: lowest ? { lowest, highest } : { highest }, held_by: 1,
  questions_owner: false, answer_within: '2h', sessions_end: 'when_delivered', ...more,
});

const at = (key: string, woken = false): Participant => ({ party: 'seat', seat: key, entry: 'present', woken_by_all: woken });
const owner: Participant = { party: 'owner', entry: 'present', woken_by_all: false };

const standing = (key: string, name: string, participants: Participant[], more: Partial<PlanThread> = {}): PlanThread => ({
  key, name, participants, end: { kind: 'never' }, ...more,
});

export const EXAMPLE: StructureView = {
  status: 'draft',
  holders: { lead: 1, intake: 2, billing: 1, tech: 2, quality: 0, writing: 1 },
  structure: {
    name: 'Customer support',
    purpose: 'Answer customers, fix what breaks and write what helps.',
    plan: {
      seats: [
        seat('lead', 'Support lead', 'You set the priorities and settle the hard cases.', 'expert', 'expert',
          { answer_within: '1h', questions_owner: true, sessions_end: 'when_stopped', sessions_under: 9, opens_threads: { total: 10 } }),
        seat('intake', 'Front desk', 'You answer the customer first and pass the baton.', undefined, 'standard',
          { above: 'lead', held_by: 4, reinforce_at: 5, answer_within: '15m', opens_threads: { total: 20 } }),
        seat('billing', 'Billing', 'You handle invoices and refunds. Above 100 €, ask.', 'standard', 'advanced',
          { above: 'lead', held_by: 2, reinforce_at: 4, answer_within: '4h', questions_owner: true }),
        seat('tech', 'Technical', 'You reproduce the fault, then fix or document it.', 'advanced', 'expert',
          { above: 'lead', held_by: 3, reinforce_at: 3, sessions_under: 3, opens_threads: { total: 5 } }),
        seat('quality', 'Quality', 'You reread answers at random and report the gaps.', 'advanced', 'advanced',
          { above: 'lead', answer_within: '1d', questions_owner: true, sessions_end: 'when_stopped' }),
        seat('writing', 'Help writing', 'You write the help article when a question comes back often.', 'standard', 'standard',
          { above: 'tech', answer_within: '1d' }),
      ],
      threads: [
        standing('report', 'Report', [owner, at('lead', true)], { wakeups: [1], documents: ['priorities'] }),
        standing('queue', 'Hold the queue', [at('lead', true), at('intake')], { wakeups: [1, 2], documents: ['tone', 'delays'] }),
        standing('money', 'Money and disputes', [at('lead', true), at('billing')], { documents: ['refunds'] }),
        standing('faults', 'Fix the faults', [at('lead', true), at('tech')], { wakeups: [1] }),
        standing('judge', 'Judge the quality', [at('lead'), at('quality', true)], { wakeups: [1], documents: ['grid'] }),
        standing('help', 'Write the help', [at('tech'), at('writing', true)], { documents: ['style', 'index'] }),
        standing('blocked', 'Blocked cases', [at('intake'), at('tech', true)], { documents: ['escalation'] }),
        standing('review', 'Review the answers', [at('intake', true), at('quality')]),
        standing('goodwill', 'Goodwill gestures', [at('tech'), at('billing', true)], { documents: ['gestures'] }),
      ],
      templates: [
        standing('incident', 'Ongoing incident', [at('tech', true), at('quality', true), at('writing')],
          { wakeups: [1], documents: ['procedure'], end: { kind: 'after_answer', seats: ['quality'] } }),
      ],
    },
  },
};
