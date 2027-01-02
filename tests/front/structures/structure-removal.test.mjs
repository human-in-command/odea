import assert from 'node:assert/strict';
import nodeTest from 'node:test';
import { installFakeDom } from '../decks/fake-dom.mjs';
import { currentAppLanguage, setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.ts';
import {
  archiveMode, buildRemoveBody, isWaitingRemoval, REMOVAL_REASON_MAX, removalPreviewModel,
} from '../../../web/js/structures/structure-removal-pure.ts';
import { removalPreviewNode } from '../../../web/js/structures/structure-removal.ts';

const test = (name, body) => nodeTest(name, async () => {
  const previous = currentAppLanguage();
  setAppLanguage('en');
  try {
    await body();
  } finally {
    setAppLanguage(previous);
  }
});

const emptyPreview = (more = {}) => ({
  crew_id: 4,
  crew_name: 'Shop',
  structure_id: 1,
  structure_name: 'Support',
  active_crew_count: 1,
  waiting_removal: false,
  stopping_sessions: [],
  freed_sessions: [],
  closing_threads: [],
  detached_threads: [],
  pending_agreements: 0,
  open_requests: 0,
  scheduled_wakeups: 0,
  offline_machines: [],
  ...more,
});

test('isWaitingRemoval matches only gesture remove', () => {
  assert.equal(isWaitingRemoval(null), false);
  assert.equal(isWaitingRemoval({}), false);
  assert.equal(isWaitingRemoval({ waiting_change: { gesture: 'replace' } }), false);
  assert.equal(isWaitingRemoval({ waiting_change: { gesture: 'remove' } }), true);
});

test('archiveMode distinguishes direct (0), single-crew bridge (1), and blocked (2+)', () => {
  assert.equal(archiveMode([]), 'direct');
  assert.equal(archiveMode([{ id: 1, name: 'Shop' }]), 'with_only_crew');
  assert.equal(archiveMode([{ id: 1, name: 'Shop' }, { id: 2, name: 'Desk' }]), 'blocked');
});

test('buildRemoveBody trims reason, omits blank reason, caps length, and sets apply_now', () => {
  assert.deepEqual(buildRemoveBody('   ', false), { apply_now: false });
  assert.deepEqual(buildRemoveBody('  Mission complete  ', true), { reason: 'Mission complete', apply_now: true });
  const long = 'x'.repeat(REMOVAL_REASON_MAX + 25);
  assert.equal(buildRemoveBody(long, false).reason.length, REMOVAL_REASON_MAX);
});

test('removalPreviewModel formats sessions, threads, counters, offline machines, and always keeps the local-files note', () => {
  const preview = emptyPreview({
    stopping_sessions: [
      {
        session_id: 10,
        seat: 'billing',
        seat_name: 'Billing',
        counts_for: 'lead',
        counts_for_name: 'Lead',
        role: 'Billing agent',
        machine_name: 'workstation',
        state: 'active',
        machine_offline: true,
        open_requests: 2,
      },
      {
        action_id: 11,
        seat: 'intake',
        handle: 'agent@box',
        machine_name: 'box',
        state: 'launching',
      },
    ],
    freed_sessions: [
      {
        session_id: 12,
        seat_name: 'Quality',
        role: 'Manual helper',
        machine_name: 'workstation',
        state: 'asleep',
      },
    ],
    closing_threads: [
      {
        thread_id: 21,
        subject: 'Escalations',
        plan_object: 'thread',
        plan_key: 'escalations',
        has_external_participants: true,
        open_requests: 1,
      },
      {
        thread_id: 22,
        subject: '',
        plan_object: 'template',
        plan_key: 'incident',
      },
    ],
    detached_threads: [
      {
        thread_id: 23,
        subject: 'Existing channel',
        plan_object: 'thread',
        plan_key: 'existing',
      },
    ],
    pending_agreements: 1,
    open_requests: 3,
    scheduled_wakeups: 2,
    offline_machines: ['workstation', 'box'],
  });

  const model = removalPreviewModel(preview);
  assert.equal(model.emptyNote, '');
  assert.equal(model.localFilesNote, tp('structures.removal_local_files_note'));
  assert.deepEqual(model.sections.map((section) => section.kind), ['stopping', 'freed', 'closing', 'detached']);
  assert.equal(model.sections[0].heading, 'Sessions stopped · 2');
  assert.deepEqual(model.sections[0].items[0], {
    title: 'Billing',
    detail: 'helping Lead · Billing agent · active · workstation · machine offline · 2 open requests',
    warn: true,
  });
  assert.deepEqual(model.sections[0].items[1], {
    title: 'intake',
    detail: 'agent@box · launching · box',
    warn: false,
  });
  assert.equal(model.sections[1].heading, 'Sessions released (not stopped) · 1');
  assert.equal(model.sections[1].items[0].detail, 'Manual helper · asleep · workstation');
  assert.equal(model.sections[2].heading, 'Threads closed (remain readable) · 2');
  assert.deepEqual(model.sections[2].items[0], {
    title: 'Escalations',
    detail: 'external participants · 1 open request',
    warn: true,
  });
  assert.deepEqual(model.sections[2].items[1], {
    title: '#22',
    detail: 'temporary',
    warn: false,
  });
  assert.equal(model.sections[3].heading, 'Threads detached (stay open) · 1');
  assert.deepEqual(model.counters, ['1 pending agreement', '3 open requests', '2 scheduled wake-ups stopped']);
  assert.equal(model.offlineNote, 'Offline machines (workstation and box): their sessions will only stop when they reconnect.');

  setAppLanguage('fr');
  const fr = removalPreviewModel(preview);
  assert.equal(fr.sections[0].heading, 'Sessions arrêtées · 2');
  assert.match(fr.sections[0].items[0].detail, /renfort de Lead.*active.*machine hors ligne.*2 demandes ouvertes/);
  assert.match(fr.sections[2].items[0].detail, /participants externes.*1 demande ouverte/);
  assert.equal(fr.localFilesNote, 'Odea ne vérifie pas les fichiers locaux non enregistrés sur disque.');
  assert.match(fr.offlineNote, /Machines hors ligne \(workstation et box\)/);
});

test('empty preview still explains nothing is affected and always includes the local-files notice', () => {
  const model = removalPreviewModel(emptyPreview());
  assert.equal(model.sections.length, 0);
  assert.deepEqual(model.counters, []);
  assert.equal(model.offlineNote, '');
  assert.equal(model.emptyNote, 'No session or thread affected.');
  assert.equal(model.localFilesNote, 'Odea does not check unsaved local files on disk.');
});

test('removalPreviewNode renders sections, counters, offline warning, and local-files note in DOM', () => {
  const restore = installFakeDom(() => ({ body: {} }));
  try {
    const node = removalPreviewNode(emptyPreview({
      stopping_sessions: [{ session_id: 1, seat_name: 'Billing', machine_name: 'workstation', state: 'active' }],
      closing_threads: [{ thread_id: 7, subject: 'Billing thread', plan_object: 'thread', plan_key: 'billing' }],
      scheduled_wakeups: 1,
      offline_machines: ['box'],
    }));
    assert.equal(node.className, 'st-removal-preview');
    assert.equal(node.querySelectorAll('.st-removal-list').length, 2);
    assert.match(node.textContent, /Billing/);
    assert.match(node.textContent, /workstation/);
    assert.match(node.textContent, /Billing thread/);
    assert.match(node.textContent, /1 scheduled wake-up stopped/);
    assert.match(node.textContent, /Offline machine \(box\)/);
    assert.match(node.textContent, /unsaved local files on disk/);
  } finally {
    restore?.();
  }
});
