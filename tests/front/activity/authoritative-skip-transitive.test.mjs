import test from 'node:test';
import assert from 'node:assert/strict';

import { currentAppLanguage, setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { installFakeDom } from '../network/network-test-helpers.mjs';

test('activity skips recomputeTransitive once server working_threads is authoritative', async () => {
  let payload = {
    now: '2026-12-26T10:00:00Z',
    machines: [
      {
        machine: 'host-a',
        sessions: [
          {
            id: 40,
            code: 'wrk40',
            role: 'Worker',
            agent: 'agent-worker',
            tool: 'worker-tool',
            repo: 'odea',
            work_state: 'working',
            activity: { state: 'working', detail: 'tour', age_s: 5, stale: false },
          },
        ],
      },
    ],
  };

  const prevLang = currentAppLanguage();
  const dom = installFakeDom({
    fetchHandler: async () => ({
      ok: true,
      status: 200,
      headers: new Headers(),
      json: async () => payload,
      text: async () => JSON.stringify(payload),
    }),
  });

  try {
    const activity = await import('../../../web/js/activity/activity.ts?authoritative-skip=1');

    let stateReads = 0;
    const makeTrackedThreads = () => {
      const list = [];
      for (let i = 1; i <= 50; i++) {
        list.push({
          id: i,
          parent_thread_id: i > 1 ? i - 1 : null,
          get state() {
            stateReads += 1;
            return 'open';
          },
          participants: i === 50
            ? [{ agent_type: 'agent', session_id: 40, handle: 'agent-worker@host-a' }]
            : [],
        });
      }
      return list;
    };

    const threads = makeTrackedThreads();
    await activity.readActivity();
    stateReads = 0;
    activity.setKnownThreads(threads);
    assert.ok(stateReads > 0, 'legacy response without working_threads must run transitive fallback');
    assert.equal(activity.threadHasWorking([], 1), true);

    payload = {
      ...payload,
      working_threads: {
        '10': {
          has_working_agent: true,
          direct: true,
          via: null,
          working_agents: ['Worker'],
          has_background_job: false,
          background_job_agents: [],
        },
        '20': {
          has_working_agent: false,
          direct: false,
          via: null,
          working_agents: [],
          has_background_job: true,
          background_job_agents: ['BgTask'],
        },
      },
    };

    stateReads = 0;
    await activity.readActivity();
    assert.equal(stateReads, 0, 'readActivity with authoritative working_threads must skip recomputeTransitive');

    activity.setKnownThreads(threads);
    assert.equal(stateReads, 0, 'setKnownThreads after authoritative working_threads must skip recomputeTransitive');

    await activity.readActivity();
    assert.equal(stateReads, 0, 'subsequent markThread cycles must keep skipping recomputeTransitive');

    assert.equal(activity.threadHasWorking([], 10), true);
    assert.equal(activity.threadHasWorking([], 1), false);
    assert.deepEqual(activity.threadWorkingState(10), {
      direct: true,
      via: null,
      working_agents: ['Worker'],
    });
    assert.equal(activity.threadHasBackgroundJob([], 20), true);
    assert.deepEqual(activity.threadBackgroundJobState(20), {
      background_job_agents: ['BgTask'],
    });
  } finally {
    setAppLanguage(prevLang);
    dom.restore();
  }
});
