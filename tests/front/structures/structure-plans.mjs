const seat = (key, entry = 'present') => ({ party: 'seat', seat: key, entry });
const standing = (key, ...participants) => ({ key, participants, end: { kind: 'never' } });

export const SUPPORT = {
  seats: [
    { key: 'lead' }, { key: 'intake', above: 'lead' }, { key: 'billing', above: 'lead' },
    { key: 'tech', above: 'lead' }, { key: 'quality', above: 'lead' }, { key: 'docs', above: 'tech' },
  ],
  threads: [
    standing('report', { party: 'owner', entry: 'present' }, seat('lead')),
    standing('queue', seat('lead'), seat('intake')),
    standing('money', seat('lead'), seat('billing')),
    standing('outages', seat('lead'), seat('tech')),
    standing('judge', seat('lead'), seat('quality')),
    standing('help', seat('tech'), seat('docs')),
    standing('blocked', seat('intake'), seat('tech')),
    standing('gestures', seat('tech'), seat('billing', 'may_enter')),
  ],
  templates: [{ key: 'incident', participants: [seat('tech'), seat('quality'), seat('docs')], end: { kind: 'after_answer' } }],
};

export function crowded(seats, threads) {
  const keys = Array.from({ length: seats }, (_, index) => `s${index}`);
  return {
    seats: keys.map((key, index) => (index ? { key, above: keys[Math.floor((index - 1) / 6)] } : { key })),
    threads: Array.from({ length: threads }, (_, index) => standing(`t${index}`, seat(keys[0]), seat(keys[1 + (index % 2)]))),
  };
}
