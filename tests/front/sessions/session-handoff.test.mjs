
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const dossier = '../../../web/js/';
let P; let C; let I;
try {
  P = await import(fileURLToPath(new URL(dossier + 'sessions/handoff-pure.ts', import.meta.url)));
  C = await import(fileURLToPath(new URL(dossier + 'core/change-pure.js', import.meta.url)));
  I = await import(fileURLToPath(new URL(dossier + 'i18n/i18n-pure.js', import.meta.url)));
} catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const lancee = { mode: 'process', via: 'launch' };
const session = (x) => ({ id: 10, ended_at: null, origin: { agora: false }, end: { mode: 'none', code: 'pas_lancee' },
  machine: 'host', tool: 'claude-code', handoff: null, takeover_of: null, ...x });
const relais = (x) => ({ id: 5, state: 'handoff_note', has_note: false, successor: null, previous: { id: 10, name: 'a#devops' },
  end_mode: null, reason: null, echeance: '2026-10-09T12:15:00Z', ...x });

cas('action is offered on an open session without handoff', () => {
  const it = P.handoffItem(session({}));
  assert.equal(it.label, 'Passer le relais…');
  assert.equal(it.desactive, false);
  assert.match(it.aide, /passation/);
});

cas('no action on an ended session', () => {
  assert.equal(P.handoffItem(session({ ended_at: '2026-10-09T10:00:00Z' })), null);
});

cas('one handoff at a time: action is disabled during handoff', () => {
  for (const etat of ['handoff_note', 'launch']) {
    const it = P.handoffItem(session({ handoff: relais({ etat }) }));
    assert.equal(it.desactive, true, etat);
    assert.equal(it.label, 'Relais en cours');
  }
});

cas('an already handed-off (marked) session cannot be handed off again while successor is open', () => {
  const it = P.handoffItem(session({ handoff: relais({ state: 'done', end_mode: 'marked',
    successor: { id: 11, name: 'a#devops' } }) }));
  assert.equal(it.desactive, true);
  assert.equal(it.label, 'Relayée');
});

cas('a done handoff whose successor has ended allows a new handoff', () => {
  const it = P.handoffItem(session({ handoff: relais({ state: 'done', end_mode: 'marked',
    successor: { id: 11, name: 'a#devops', ended_at: '2026-10-09T12:05:00Z' } }) }));
  assert.equal(it.desactive, false);
  assert.equal(it.label, 'Passer le relais…');
});

cas('after abandonment, a new handoff can be started', () => {
  const it = P.handoffItem(session({ handoff: relais({ state: 'abandoned', reason: 'pas de passation' }) }));
  assert.equal(it.desactive, false);
  assert.equal(it.label, 'Passer le relais…');
});

cas('row tag follows state', () => {
  assert.equal(P.handoffTag(null), null);
  assert.equal(P.handoffTag(relais({})).texte, 'passation demandée');
  assert.equal(P.handoffTag(relais({ state: 'launch', has_note: true })).texte, 'relève lancée');
  const f = P.handoffTag(relais({ state: 'done', end_mode: 'marked', successor: { id: 11, name: 'a#kabu' } }));
  assert.equal(f.texte, 'relayée par a#kabu');
  const a = P.handoffTag(relais({ state: 'abandoned', reason: 'la relève ne s’est pas déclarée' }));
  assert.equal(a.texte, 'relais abandonné');
  assert.match(a.titre, /pas déclarée/);
});

cas('a takeover states whom it took over from', () => {
  assert.equal(P.successorOf(session({ takeover_of: { id: 9, name: 'a#devops' } })), 'relève de a#devops');
  assert.equal(P.successorOf(session({})), null);
});

cas('effect states what happens to the old one: ended if Odea launched it', () => {
  const e = P.handoffEffect(session({ origin: { agora: true }, end: lancee }));
  assert.match(e, /terminée/);
  assert.match(e, /host/);
  assert.match(e, /Claude Code|claude-code/);
});

cas('effect states what happens to the old one: marked "relayée" otherwise', () => {
  for (const fin of [{ mode: 'process', via: 'cle' }, { mode: 'none', code: 'pas_lancee' }]) {
    const e = P.handoffEffect(session({ fin }));
    assert.match(e, /relayée/);
    assert.match(e, /ferme-la/);
  }
});

cas('"Read handoff" action only appears when a handoff note is deposited', () => {
  assert.equal(P.handoffNoteItem(session({})), null);
  assert.equal(P.handoffNoteItem(session({ handoff: relais({}) })), null);
  assert.equal(P.handoffNoteItem(session({ handoff: relais({ state: 'launch', has_note: true }) })).label,
    'Lire la passation');
});

cas('summary of resumed threads in "Read handoff"', () => {
  assert.equal(P.handoffNoteThreadsText(null), null);
  assert.equal(P.handoffNoteThreadsText([]), null);
  assert.equal(P.handoffNoteThreadsText([{ id: 259, subject: 'Assistant' }, { id: 2482, subject: 'Veille' }]),
    'Fils repris (2) : #259 « Assistant », #2482 « Veille »');
});

cas('handoff offers on the same machine and UI payload', () => {
  const offres = [
    { machine: 'host', tool: 'claude-code', repositories: ['assistant'], browse: true },
    { machine: 'host', tool: 'gemini', repositories: ['assistant'], browse: true },
    { machine: 'host', tool: 'cursor-agent', repositories: ['autre'], browse: false },
    { machine: 'demo', tool: 'gemini', repositories: ['assistant'], browse: true },
  ];
  const s = session({ machine: 'host', tool: 'claude-code', repo: 'assistant', has_folder: false });
  assert.deepEqual(P.sessionHandoffOffers(offres, s).map((o) => o.tool), ['claude-code', 'gemini']);
  assert.deepEqual(P.handoffBodyUI({ outilInitial: 'claude-code', outil: 'claude-code', modele: '', effort: '' }), {});
  assert.deepEqual(P.handoffBodyUI({ outilInitial: 'claude-code', outil: 'gemini', modele: 'gemini-4-carbon-high', effort: '' }),
    { tool: 'gemini', model: 'gemini-4-carbon-high' });
  assert.deepEqual(P.handoffBodyUI({ outilInitial: 'claude-code', outil: 'claude-code', modele: '__outil__', effort: 'high' }),
    { model: '', reasoning: 'high' });
  const eff = P.handoffEffect(s, { outilNom: 'Gemini', modele: 'gemini-4-carbon-high', effort: '' });
  assert.match(eff, /Gemini, modèle gemini-4-carbon-high/);
});

cas('sessionHandoffOffers matches {name, path} repositories and capabilities.browse from /api/v3/ui/launch', () => {
  const offers = [
    {
      machine: 'host-a',
      tool: 'claude-code',
      repositories: [{ name: 'agora', path: '/srv/perso/agora' }],
      capabilities: { browse: false },
    },
    {
      machine: 'host-a',
      tool: 'gemini',
      repositories: [{ name: 'agora', path: '/srv/perso/agora' }],
      capabilities: {},
    },
    {
      machine: 'host-a',
      tool: 'codex',
      repositories: [{ name: 'other', path: '/srv/other' }],
      capabilities: { browse: true },
    },
    {
      machine: 'host-a',
      tool: 'cursor-agent',
      repositories: [{ name: 'other', path: '/srv/other' }],
      capabilities: { browse: false },
    },
    {
      machine: 'host-b',
      tool: 'gemini',
      repositories: [{ name: 'agora', path: '/srv/perso/agora' }],
      capabilities: { browse: true },
    },
  ];

  const byName = session({ machine: 'host-a', tool: 'claude-code', repo: 'agora', has_folder: false });
  assert.deepEqual(P.sessionHandoffOffers(offers, byName).map((o) => o.tool), ['claude-code', 'gemini']);

  const byRepoAndFolder = session({ machine: 'host-a', tool: 'claude-code', repo: 'perso/agora', has_folder: true });
  assert.deepEqual(P.sessionHandoffOffers(offers, byRepoAndFolder).map((o) => o.tool), ['claude-code', 'gemini', 'codex']);

  // Nested repo slug (real GET /api/v3/ui/sessions shape: has_folder=true, no cwd):
  // matches /srv/perso/agora and C:\Work\perso\agora, rejects /srv/pro/agora and /srv/my-perso/agora.
  const nestedOffers = [
    { machine: 'host-a', tool: 'claude-code', repositories: [{ name: 'agora', path: '/srv/perso/agora' }], capabilities: {} },
    { machine: 'host-a', tool: 'gemini', repositories: [{ name: 'agora', path: 'C:\\Work\\perso\\agora' }], capabilities: {} },
    { machine: 'host-a', tool: 'codex', repositories: [{ name: 'agora', path: '/srv/pro/agora' }], capabilities: {} },
    { machine: 'host-a', tool: 'cursor-agent', repositories: [{ name: 'agora', path: '/srv/my-perso/agora' }], capabilities: {} },
  ];
  const nestedSession = session({ machine: 'host-a', tool: 'claude-code', repo: 'perso/agora', has_folder: true });
  assert.deepEqual(P.sessionHandoffOffers(nestedOffers, nestedSession).map((o) => o.tool), ['claude-code', 'gemini']);

  const folderOnly = session({ machine: 'host-a', tool: 'claude-code', repo: 'aucun', has_folder: true });
  assert.deepEqual(P.sessionHandoffOffers(offers, folderOnly).map((o) => o.tool), ['codex']);

  const winOffers = [
    { machine: 'win-box', tool: 'claude-code', repositories: [{ name: 'app', path: 'C:\\Work\\App' }], capabilities: {} },
    { machine: 'win-box', tool: 'gemini', repositories: [{ name: 'other', path: 'C:\\Work\\Other' }], capabilities: {} },
  ];
  const winSession = session({ machine: 'win-box', tool: 'claude-code', repo: 'work/app', has_folder: true });
  assert.deepEqual(P.sessionHandoffOffers(winOffers, winSession).map((o) => o.tool), ['claude-code']);

  // No repo and no folder: nothing qualifies, even if a stray cwd property is present (absent from GET /api/v3/ui/sessions).
  const bare = session({ machine: 'host-a', tool: 'claude-code', repo: 'aucun', has_folder: false });
  assert.deepEqual(P.sessionHandoffOffers(offers, bare), []);
  const strayCwd = session({ machine: 'host-a', tool: 'claude-code', repo: null, cwd: '/srv/perso/agora/.worktrees/fix' });
  assert.deepEqual(P.sessionHandoffOffers(offers, strayCwd), []);
});

cas('handoffEffect reads s.tool when no choice is given', () => {
  const e = P.handoffEffect(session({ machine: 'host-a', tool: 'Claude Code', end: lancee }));
  assert.match(e, /Claude Code/);
  assert.match(e, /host-a/);
  const missing = P.handoffEffect(session({ machine: 'host-a', tool: '', end: lancee }));
  assert.match(missing, /\?/);
});

cas('isCreditPausedSession and handoffEffect explain immediate no-note relay in FR and EN', () => {
  assert.equal(P.isCreditPausedSession(null), false);
  assert.equal(P.isCreditPausedSession(session({ state: 'listening' })), false);
  assert.equal(P.isCreditPausedSession(session({ state: 'will_not_answer', answer: { reason: 'no_progress' } })), false);
  assert.equal(P.isCreditPausedSession(session({ state: 'will_not_answer', answer: { reason: 'subscription_paused' } })), true);
  assert.equal(P.isCreditPausedSession(session({ state: 'will_not_answer', answer: { reason: 'subscription_suspended' } })), true);
  assert.equal(P.isCreditPausedSession(session({ state: 'unreachable', delivery_blocked: 'turn' })), true);

  const prev = I.currentAppLanguage();
  const paused = session({
    machine: 'host-a',
    tool: 'Claude Code',
    end: lancee,
    state: 'will_not_answer',
    answer: { reason: 'subscription_paused' },
  });
  try {
    I.setAppLanguage('fr');
    const fr = P.handoffEffect(paused);
    assert.match(fr, /pause crédit/);
    assert.match(fr, /immédiatement sans passation/);
    assert.ok(!fr.includes('Sans passation dans le délai'), fr);

    I.setAppLanguage('en');
    const en = P.handoffEffect(paused);
    assert.match(en, /paused on credit/);
    assert.match(en, /immediately without a handoff note/);
    assert.ok(!en.includes('Without a handoff note in time'), en);
  } finally {
    I.setAppLanguage(prev);
  }
});

cas('abandonment formatting strips trailing periods in FR and EN (no double period)', () => {
  const prev = I.currentAppLanguage();
  const sample = relais({
    state: 'abandoned',
    reason: 'Automatic handoff: context reached 85%.',
  });
  try {
    I.setAppLanguage('fr');
    const tipFr = P.handoffTag(sample).titre;
    assert.equal(tipFr, 'Relais abandonné : Automatic handoff: context reached 85%. Elle reste en place.');
    assert.ok(!tipFr.includes('..'), tipFr);

    I.setAppLanguage('en');
    const tipEn = P.handoffTag(sample).titre;
    assert.equal(tipEn, 'Handoff abandoned: Automatic handoff: context reached 85%. It stays in place.');
    assert.ok(!tipEn.includes('..'), tipEn);
  } finally {
    I.setAppLanguage(prev);
  }
});

cas('old session tag states a silent takeover', () => {
  const f = P.handoffTag(relais({ state: 'done', successor: { id: 11, name: 'a#kabu' },
    feedback: { state: 'silent' } }));
  assert.equal(f.texte, 'relayée par a#kabu · relève muette');
});

cas('isHandingOverSession and showsHandingOverBadge cover handoff_note, launch, and handing_over', () => {
  assert.equal(P.isHandingOverSession({ handoff: { state: 'handoff_note' } }), true);
  assert.equal(P.isHandingOverSession({ handoff: { state: 'launch' } }), true);
  assert.equal(P.isHandingOverSession({ handing_over: true }), true);
  assert.equal(P.isHandingOverSession({ handoff: { state: 'hibernated' } }), false);
  assert.equal(P.isHandingOverSession({ ended_at: '2026-12-26T00:00:00Z', handoff: { state: 'handoff_note' } }), false);
  assert.equal(P.showsHandingOverBadge({ state: 'will_not_answer', handoff: { state: 'handoff_note' } }), false);
  assert.equal(P.showsHandingOverBadge({ state: 'listening', handoff: { state: 'launch' } }), true);
});

cas('action refreshes Sessions and "For you"', () => {
  for (const ch of ['/api/v3/ui/sessions/10/handoffs', '/api/v3/ui/handoffs/5/seen']) {
    const p = C.actionScope('POST', ch);
    assert.ok(p, ch);
    assert.equal(p.sessions, true, ch);
    assert.equal(p.pourtoi, true, ch);
  }
});

console.log(`${n - echecs}/${n} cas`);
if (echecs) process.exit(1);
