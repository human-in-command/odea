import { describe, it } from 'node:test';
import assert from 'node:assert/strict';

import {
  forYouParts,
  unapprovedRepositoryView,
  unapprovedRepositoriesTitle,
  unapprovedRepositoriesHero,
} from '../../../web/js/for-you/for-you-pure.ts';

describe('For You unapproved repository approval cards', () => {
  it('tracks unapproved_repositories in forYouParts().top so additions and removals trigger redraw', () => {
    const empty = forYouParts({ unapproved_repositories: [] }, new Set());
    const withOne = forYouParts({
      unapproved_repositories: [
        { machine: 'workstation-1', key: '/srv/work/alpha', path: '/srv/work/alpha', name: 'alpha', tools: ['claude-code'] },
      ],
    }, new Set());
    assert.notEqual(empty.top, withOne.top);
    assert.equal(empty.threads, withOne.threads);
  });

  it('formats EN and FR view labels, titles, path fallback, and toasts', () => {
    const repo = {
      machine: 'workstation-1',
      key: '/srv/work/alpha',
      path: '/srv/work/alpha',
      name: '',
      tools: ['claude-code', 'gemini'],
      requested_at: '2026-12-08T10:02:00Z',
    };

    const en = unapprovedRepositoryView(repo, 'en');
    assert.equal(en.name, 'alpha');
    assert.equal(en.title, 'Approve repository alpha on workstation-1?');
    assert.equal(en.eyebrow, 'Repository approval');
    assert.equal(en.approveLabel, 'Approve');
    assert.equal(en.ignoreLabel, 'Ignore');
    assert.equal(en.approvedToast, 'Approved repository alpha on workstation-1.');
    assert.equal(en.ignoredToast, 'Ignored repository alpha on workstation-1.');
    assert.deepEqual(en.tools, ['claude-code', 'gemini']);
    assert.equal(en.requestedAt, '2026-12-08T10:02:00Z');

    const fr = unapprovedRepositoryView(repo, 'fr');
    assert.equal(fr.title, 'Approuver le dépôt alpha sur workstation-1 ?');
    assert.equal(fr.eyebrow, 'Approbation de dépôt');
    assert.equal(fr.approveLabel, 'Approuver');
    assert.equal(fr.ignoreLabel, 'Ignorer');
    assert.equal(fr.approvedToast, 'Dépôt alpha approuvé sur workstation-1.');
    assert.equal(fr.ignoredToast, 'Dépôt alpha ignoré sur workstation-1.');
  });

  it('formats EN and FR hero titles and subtitles', () => {
    assert.equal(unapprovedRepositoriesTitle(1, 'en'), '1 repository to approve');
    assert.equal(unapprovedRepositoriesTitle(3, 'en'), '3 repositories to approve');
    assert.equal(unapprovedRepositoriesTitle(1, 'fr'), '1 dépôt à approuver');
    assert.equal(unapprovedRepositoriesTitle(3, 'fr'), '3 dépôts à approuver');
    assert.match(unapprovedRepositoriesHero('en'), /Approve or ignore/i);
    assert.match(unapprovedRepositoriesHero('fr'), /Approuve ou ignore/i);
  });
});
