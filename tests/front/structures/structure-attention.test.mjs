import assert from 'node:assert/strict';
import { test } from 'node:test';

const { attentionLines, markedBlocks, sinceText } = await import('../../../web/js/structures/structure-attention-pure.ts');
const { tp } = await import('../../../web/js/i18n/i18n-pure.ts');

const now = new Date('2027-01-03T12:00:00Z');
const found = (kind, next, extra = {}) => ({ kind, next_step: next, since: '2027-01-01T12:00:00Z', crew_id: 4, crew_name: 'Support France', ...extra });
const source = (attention) => ({ structure: 1, name: 'Customer support', seats: [{ key: 'quality', name: 'Quality' }], attention });

test('a line says what, where and since when, with one gesture', () => {
  const [line] = attentionLines([source([found('seat_empty', 'place_session', { seat: 'quality' })])], now, true, false);
  assert.equal(line.title, tp('structures.attention_seat_empty', { seat: 'Quality' }));
  assert.equal(line.where, 'Support France · depuis 2 jours');
  assert.deepEqual(line.act, { label: tp('structures.attention_place'), target: { seat: 'quality', crew: 4 } });
});

test('every structure together names each one, the oldest first', () => {
  const late = found('request_late', 'open_thread', { seat: 'quality', thread_id: 12, since: '2027-01-03T11:10:00Z' });
  const lines = attentionLines([source([late]), source([found('thread_crowded', 'open_thread', { thread_id: 7, count: 6 })])], now, true, true);
  assert.deepEqual(lines.map((line) => line.act.target), [{ thread: 7 }, { thread: 12 }]);
  assert.equal(lines[0].title, 'Chaque message réveille 6 participants');
  const named = found('thread_crowded', 'open_thread', { thread_id: 7, thread_subject: 'Incident', count: 6 });
  assert.equal(attentionLines([source([named])], now, true, false)[0].title, '« Incident » : chaque message réveille 6 participants');
  assert.equal(lines[1].where, 'Customer support · Quality · Support France · depuis 50 min');
});

test('a phone changes no structure, and an unknown kind stays a line', () => {
  const [change] = attentionLines([source([found('gesture_repeated', 'change_structure', { seat: 'quality', count: 3, gesture: 'reply' })])], now, false, false);
  assert.equal(change.act, null);
  const [unknown] = attentionLines([source([found('team_paused', 'resume')])], now, true, false);
  assert.equal(unknown.title, tp('structures.attention_other'));
  assert.equal(unknown.act, null);
});

test('the blocks of the seats named are marked, and time is counted in one unit', () => {
  assert.deepEqual([...markedBlocks([found('seat_empty', 'place_session', { seat: 'quality' }), found('thread_crowded', 'open_thread')])], ['seat:quality']);
  assert.equal(sinceText('2027-01-03T11:59:40Z', now), 'à l’instant');
  assert.equal(sinceText('2027-01-03T09:00:00Z', now), 'depuis 3 h');
});

test('the same gesture stopped by two rules gives two lines that differ', () => {
  const stopped = (constraint) => found('gesture_repeated', 'change_structure', { seat: 'quality', count: 3, gesture: 'reply', constraint });
  const lines = attentionLines([source([stopped('held_by'), stopped('levels')])], now, true, false);
  assert.equal(lines[0].title, '« Répondre » a dépassé 3 fois la règle « nombre d’agents »');
  assert.notEqual(lines[0].title, lines[1].title);
});

test('a waiting handoff names the seat and gives the real cause when levels are unread', () => {
  const noModel = found('handoff_waiting', 'change_structure', { seat: 'quality', wait_cause: 'no_model' });
  const unread = found('handoff_waiting', 'open_thread', { seat: 'quality', thread_id: 9, wait_cause: 'levels_unread' });
  const [first, second] = attentionLines([source([noModel, unread])], now, true, false);
  assert.equal(first.title, tp('structures.attention_handoff_waiting', { seat: 'Quality' }));
  assert.deepEqual(first.act, { label: tp('structures.attention_change'), target: { seat: 'quality', crew: 4 } });
  assert.equal(second.title, tp('structures.attention_handoff_levels_unread', { seat: 'Quality' }));
  assert.deepEqual(second.act, { label: tp('structures.attention_open_thread'), target: { thread: 9 } });
});

test('an auto-paused crew puts Lift the pause first, names who takes requests above, and offers Lower the minimum', () => {
  const paused = found('crew_paused', 'lift_pause', { seat: 'quality' });
  const withAbove = {
    structure: 1,
    name: 'Customer support',
    seats: [{ key: 'lead', name: 'Lead' }, { key: 'quality', name: 'Quality', above: 'lead' }],
    attention: [paused],
  };
  const [line] = attentionLines([withAbove], now, true, false);
  assert.equal(line.title, tp('structures.attention_crew_paused_above', { seat: 'Quality', above: 'Lead' }));
  assert.deepEqual(line.act, { label: tp('structures.attention_lift_pause'), target: { crew: 4, lift_pause: true } });
  assert.deepEqual(line.secondary, { label: tp('structures.attention_lower_minimum'), target: { seat: 'quality', crew: 4 } });

  const [phone] = attentionLines([withAbove], now, false, false);
  assert.deepEqual(phone.act, { label: tp('structures.attention_lift_pause'), target: { crew: 4, lift_pause: true } });
  assert.equal(phone.secondary, undefined);

  const [topLine] = attentionLines([source([paused])], now, true, false);
  assert.equal(topLine.title, tp('structures.attention_crew_paused', { seat: 'Quality' }));
  assert.deepEqual(topLine.act, { label: tp('structures.attention_lift_pause'), target: { crew: 4, lift_pause: true } });
});

test('seat_empty offers Fill alongside Place on desktop and phone, unless the crew is paused', () => {
  const empty = found('seat_empty', 'place_session', { seat: 'quality' });
  for (const editable of [true, false]) {
    const [line] = attentionLines([source([empty])], now, editable, false);
    assert.deepEqual(line.act, { label: tp('structures.attention_place'), target: { seat: 'quality', crew: 4 } });
    assert.deepEqual(line.secondary, { label: tp('structures.fill'), target: { crew: 4, fill_crew: true } });
  }
  const [pausedByCrew] = attentionLines([{ ...source([empty]), pausedCrews: new Set([4]) }], now, true, false);
  assert.equal(pausedByCrew.secondary, undefined);
  const [pausedByAlert] = attentionLines([source([empty, found('crew_paused', 'lift_pause', { seat: 'quality' })])], now, true, false);
  assert.equal(pausedByAlert.secondary, undefined);
});
