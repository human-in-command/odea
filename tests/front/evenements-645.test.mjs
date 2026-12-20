// Pure unit tests: the readable sentence of an Odea event, built from `event_data`
// (the display name, never the technical address nor the action number), and the
// merging of sequences that make one same thing — the arrival of a spawned session,
// the end of a session, the opening with its goal, the withdrawn question.
//
// The `event_data` are those of a real database (all 20 kinds).
//
// COMMAND (from the repository root):
//   node tests/front/evenements-645.test.mjs

import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const chemin = fileURLToPath(new URL(
  '../../web/js/events-pure.js', import.meta.url));
let E;
try { E = await import(chemin); } catch (e) { console.error(`ÉCHEC : ${e.message}`); process.exit(1); }

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}
const evt = (event, event_data, extra) => ({ id: 1, kind: 'system', event, event_data,
  content: 'texte du serveur', ...extra });
const phrase = (event, data, extra) => E.eventRendering(evt(event, data, extra)).texte;

// -- the display name --------------------------------------------------------

cas('une adresse technique devient un nom d’affichage', () => {
  assert.equal(E.readableName('demo-ops-claude@host « Expert UX »'), 'Expert UX');
  assert.equal(E.readableName('nomad-control-cursor-agent@nomade#Parti socialiste'), 'Parti socialiste');
  assert.equal(E.readableName('web-portal-claude@host#Conducteur du cycle « Livraison du lot du 08/10 » (Opus)'),
    'Conducteur du cycle « Livraison du lot du 08/10 » (Opus)');
  assert.equal(E.readableName('emma@agora'), 'Emma');
  assert.equal(E.readableName('Emma'), 'Emma');
  assert.equal(E.readableName('forge-demo-cursor-agent@host'), 'forge-demo-cursor-agent');
  assert.equal(E.readableName(''), 'une session');
  assert.equal(E.readableName(null), 'une session');
});

// -- the sentence of each kind (real data from a database) -------------------

cas('ouverture : qui, et comment', () => {
  assert.equal(phrase('opened', { actor: { name: 'Emma' }, par: 'humain' }), 'Emma a ouvert le fil');
  assert.equal(phrase('opened', { actor: { name: 'Emma' }, with: ['emma@agora', 'Expert UX'], par: 'agent' }),
    'Emma a ouvert le fil avec Emma, Expert UX');
  assert.equal(phrase('opened', { actor: { name: 'Emma' }, launch: true, par: 'agent' }),
    'Emma a ouvert le fil pour y lancer une session');
  // "without me" — opened for others, the creator does not join.
  assert.equal(phrase('opened', { actor: { name: 'Emma' }, with: ['Expert UX'], outside: true, par: 'agent' }),
    'Emma a ouvert le fil pour Expert UX');
});

cas('but : posé ou remplacé', () => {
  assert.equal(phrase('goal', { actor: { name: 'Emma' }, goal: 'Il faut qu’on continue d’affiner.', previous: null, par: 'agent' }),
    'Emma a posé le but : « Il faut qu’on continue d’affiner. »');
  assert.equal(phrase('goal', { actor: { name: 'Emma' }, goal: 'Livrer.', previous: 'On va voir…', par: 'agent' }),
    'Emma a remplacé le but : « Livrer. »');
});

cas('lancement : la demande, sans le n° d’action', () => {
  assert.equal(phrase('launch',
    { actor: { name: 'Emma' }, action: 551, machine: 'host', modele: 'claude-opus-5-5', ou: 'dépôt demo-ops', outil: 'claude-code', role: 'Expert UX' }),
    'Emma a demandé une session « Expert UX »');
});

cas('lancement_fait : la session est lancée', () => {
  assert.equal(phrase('launch_done',
    { action: 551, machine: 'host', ou: 'dépôt demo-ops', outil: 'claude-code' }),
    'Une session a été lancée sur host');
});

// in an invitation by code, `qui` is the guest.
cas('passerelle : qui invite qui, pas « une session invité par … »', () => {
  const gw = (step, extra) => ({ cause: 'gateway', actor: { name: 'Emma Moreau' }, gateway: { step, ...extra } });
  assert.equal(phrase('invited', { invitee: 'Morgan', ...gw('code') }), 'Emma Moreau a invité Morgan');
  assert.equal(phrase('joined', { participant: 'Morgan', ...gw('entry') }), 'Morgan a rejoint le fil');
  assert.equal(phrase('removed', { removed: 'Morgan', ...gw('revoked') }), 'Emma Moreau a fermé l’accès de Morgan');
  assert.equal(phrase('removed', { removed: 'Morgan', ...gw('expired') }), 'L’accès de Morgan est arrivé à son terme');
  assert.equal(phrase('invited', { invitee: 'Morgan', ...gw('soon', { in: '1 h' }) }), 'L’accès de Morgan se termine dans 1 h');
});

cas('lancement_echec : une ligne à part, ambre', () => {
  const r = E.eventRendering(evt('launch_failed',
    { reason: 'dossier hors des racines permises de ce poste', action: 255, machine: 'host' }));
  assert.match(r.texte, /^Le lancement a échoué sur host : dossier hors des racines/);
  assert.equal(r.famille, 'echec');
  assert.equal(r.ton, 'warn');
});

cas('invitation : lancée, relais, en attente, expirée, acceptée, simple', () => {
  assert.equal(phrase('invited',
    { cause: 'launch', invitee: 'demo-ops-claude@host « Expert UX »', actor: { name: 'emma@agora' }, historique: true }),
    'Expert UX a rejoint le fil');
  assert.equal(phrase('invited',
    { cause: 'handoff', handoff: { predecessor: 'web-portal-claude@host « Conducteur du cycle »', successor: 'web-portal-claude@host#volak', auto: true } }),
    'Conducteur du cycle repart dans une session neuve');
  assert.equal(phrase('invited',
    { invitee: 'cursor-ws-cursor-agent@demo « Scribe »', actor: { name: 'Emma' }, pending: 'pending', expire_le: '10/13 09:00' }),
    'Scribe invité par Emma — en attente');
  assert.equal(phrase('invited',
    { invitee: 'cursor-ws-cursor-agent@demo « Scribe »', actor: { name: 'Emma' }, pending: 'accepted', depuis: '10/12 09:00' }),
    'Scribe invité par Emma');
  assert.equal(phrase('invited',
    { invitee: 'cursor-ws-cursor-agent@demo « Scribe »', actor: { name: 'Emma' }, pending: 'expired', expire_le: '10/13 09:00' }),
    'Invitation de Scribe par Emma expirée');
  assert.equal(phrase('invited', { invitee: 'cursor-ws-cursor-agent@demo « Scribe »', actor: { name: 'Emma' } }),
    'Scribe invité par Emma');
});

cas('jointure : un humain qui entre', () => {
  assert.equal(phrase('joined', { participant: 'emma@host', par: 'humain' }), 'Emma est venu de lui-même');
});

cas('retrait : toutes les portes, au nom d’affichage', () => {
  assert.equal(phrase('removed', { removed: 'demo-ops-claude@host#Expert Odea', left_self: true }),
    'Expert Odea a quitté le fil');
  assert.equal(phrase('removed', { removed: 'nomad-control-cursor-agent@nomade#Parti socialiste', cause: 'system', auto: true }),
    'Parti socialiste a quitté le fil : session terminée');
  assert.equal(phrase('removed', { removed: 'cursor-ws-cursor-agent@demo « Scribe »', actor: { name: 'Emma' }, par: 'agent' }),
    'Scribe retiré du fil par Emma');
  assert.equal(phrase('removed', { removed: 'cursor-ws-cursor-agent@gui « Scribe »', cause: 'departure', organisation: 'gui' }),
    'Scribe a quitté le fil : départ de l’organisation');
  assert.equal(phrase('removed', { removed: 'cursor-ws-cursor-agent@gui « Scribe »', cause: 'team', team: 'gui' }),
    'Scribe a quitté le fil : retrait de l’équipe');
  assert.equal(phrase('removed', { removed: 'cursor-ws-cursor-agent@gui « Scribe »', cause: 'availability', team: 'gui' }),
    'Scribe n’est plus à disposition de gui');
  assert.equal(phrase('removed', { removed: 'cursor-ws-cursor-agent@gui « Scribe »', exited: true, creator: 'Emma' }),
    'Scribe est sorti du fil');
});

cas('depart volontaire : la raison, sans l’adresse', () => {
  const d = evt('left', { who: 'demo-ops-claude@host#Expert Odea', who_detail: { code: 'bitis', color_slot: 0, handle: 'demo-ops-claude@host', name: 'demo-ops-claude@host#Expert Odea', repo: 'demo-ops', role: 'Expert Odea' }, reason: '633 publié et confirmé ; à toi de fermer le fil', auto: false, par: 'agent' });
  assert.equal(E.eventRendering(d).texte,
    'Expert Odea a quitté le fil — raison : 633 publié et confirmé ; à toi de fermer le fil');
  // An automatic departure stays with the server text (as before).
  const auto = evt('left', { who: 'x#y', who_detail: { name: 'x#y' }, reason: 'relais', auto: true });
  assert.equal(E.eventRendering(auto).famille, 'neutre');
});

cas('fin_demandee / fin_faite / fin_echec : la session par son nom', () => {
  assert.equal(phrase('end_requested', { actor: { name: 'demo-ops-claude@host' }, action: 543, session: 'demo-ops-cursor-agent@host « Lot 638 »' }),
    'Fin demandée par demo-ops-claude pour Lot 638');
  assert.equal(phrase('end_done', { action: 540, session: 'nomad-control-cursor-agent@nomade « Parti socialiste »' }),
    'Parti socialiste terminée');
  const r = E.eventRendering(evt('end_failed', { reason: 'aucune session de ce nom', action: 108, session: 'demo-ops-claude@host « SML Ops »' }));
  assert.equal(r.texte, 'La fin de SML Ops a échoué : aucune session de ce nom');
  assert.equal(r.ton, 'warn');
});

cas('fermeture : conclusion ; fermeture au froid : ambre', () => {
  assert.equal(phrase('closed', { actor: { name: 'Emma' }, conclusion: 'Travail terminé.', par: 'operateur' }),
    'Emma a fermé le fil — conclusion : « Travail terminé. »');
  const froid = E.eventRendering(evt('closed_cold', { days_text: '3.2', fil: 88 }));
  assert.equal(froid.texte, 'Fil fermé automatiquement : aucun message depuis 3.2 j');
  assert.equal(froid.ton, 'warn');
});

cas('reouverture : motif ; renommage : du fil ou d’une session', () => {
  assert.equal(phrase('reopened', { actor: { name: 'web-portal-cursor-agent@host' }, reason: 'Le compte rendu n’était pas encore dans le fil.', par: 'agent' }),
    'web-portal-cursor-agent a rouvert le fil : Le compte rendu n’était pas encore dans le fil.');
  assert.equal(phrase('renamed', { actor: { name: 'web-portal-claude@host' }, old: 'Conducteur T-1176 (Opus)', par: 'agent', role: 'Conducteur du cycle (Opus)', session: 'web-portal-claude@host#kocat' }),
    'kocat renommée en « Conducteur du cycle (Opus) » par web-portal-claude');
  assert.equal(phrase('renamed', { actor: { name: 'Emma' }, old: 'Documents de travail', new: 'Synchronisation', par: 'operateur' }),
    'Emma a renommé le fil : « Documents de travail » → « Synchronisation »');
});

cas('document : assemblage, dépôt, fichiers, archivage, suppression — violet', () => {
  const r = E.eventRendering(evt('document',
    { actor: { name: 'demo-ops-claude@host' }, title: 'Commenter au fil du texte : la maquette (634)', deck: true, document_id: 145, nature: 'trancher' }));
  assert.equal(r.texte,
    'demo-ops-claude a ouvert l’assemblage « Commenter au fil du texte : la maquette (634) »');
  assert.equal(r.famille, 'document');
  assert.equal(r.ton, 'accent');
  assert.equal(phrase('document', { actor: { name: 'Emma' }, title: 'Notes' }),
    'Emma a déposé le document « Notes »');
  assert.equal(phrase('document', { actor: { name: 'demo-ops-claude@host' }, title: 'Commenter au fil du texte', files: 4, document_id: 145, blocks: [1, 2] }),
    'demo-ops-claude a ajouté 4 fichiers à « Commenter au fil du texte »');
  assert.equal(phrase('document', { actor: { name: 'Emma' }, title: 'Notes', document_id: 6, archive_action: 'archive' }),
    'Emma a archivé « Notes »');
  assert.equal(phrase('document', { actor: { name: 'Emma' }, title: 'Notes', document_id: 6, archive_action: 'restore' }),
    'Emma a restauré « Notes »');
  assert.equal(phrase('document', { actor: { name: 'Emma' }, title: 'Notes', deleted: true }),
    'Emma a supprimé le document « Notes »');
});

// -- the name that opens the sentence, in bold -------------------------

cas('le nom qui ouvre la phrase porte `qui` (gras de la pastille)', () => {
  assert.equal(E.eventRendering(evt('opened', { actor: { name: 'Emma' }, par: 'humain' })).qui, 'Emma');
  assert.equal(E.eventRendering(evt('document',
    { actor: { name: 'demo-ops-claude@host « Expert UX »' }, title: 'Maquettes', deck: true, document_id: 145 })).qui, 'Expert UX');
  // Sentences that do not open on a name carry none.
  assert.equal(E.eventRendering(evt('launch_done', { machine: 'host' })).qui, null);
  assert.equal(E.eventRendering(evt('closed_cold', { days_text: '3.2', fil: 88 })).qui, null);
  assert.equal(E.eventRendering(evt('wake', { what: 'occurrence', number: 1, text: 'x' })).qui, null);
  // The sentence stays whole: the bold part is taken from it by prefix.
  const r = E.eventRendering(evt('joined', { participant: 'emma@agora', par: 'agent' }));
  assert.equal(r.qui, 'Emma');
  assert.equal(r.texte.startsWith(r.qui), true);
});

// -- the human's feedback on a block of a review deck --------------

cas('bloc_statut : qui, le bloc par son extrait, la décision en étiquette', () => {
  const r = E.eventRendering(evt('block_status',
    { actor: { name: 'Emma' }, excerpt: 'V1 · tableau à taille normale', label: 'Retenue', title: 'Ce qui reste à trancher', block_id: 254, document_id: 146, status: 'kept' }));
  assert.equal(r.texte, 'Emma a retenu « V1 · tableau à taille normale »');
  assert.equal(r.qui, 'Emma');
  assert.equal(r.libelle, 'Retenue');
  assert.equal(r.famille, 'document');
  assert.equal(r.ton, 'accent');
  assert.equal(E.eventRendering(evt('block_status',
    { actor: { name: 'Emma' }, excerpt: 'V2', label: 'Écartée', title: 'Ce qui reste à trancher', block_id: 255, document_id: 146, status: 'discarded' })).texte,
    'Emma a écarté « V2 »');
  assert.equal(E.eventRendering(evt('block_status',
    { actor: { name: 'Emma' }, excerpt: 'V3', label: 'À revoir', title: 'Ce qui reste à trancher', block_id: 256, document_id: 146, status: 'to_redo' })).texte,
    'Emma a mis « V3 » à refaire');
  // The feminine variants: the keys come from the label set ("Retenue").
  assert.equal(E.eventRendering(evt('block_status',
    { actor: { name: 'Emma' }, excerpt: 'V1', label: 'Retenue', title: 'Ce qui reste à trancher', block_id: 259, document_id: 146, status: 'kept' })).texte,
    'Emma a retenu « V1 »');
  assert.equal(E.eventRendering(evt('block_status',
    { actor: { name: 'Emma' }, excerpt: 'V2', label: 'Écartée', title: 'Ce qui reste à trancher', block_id: 260, document_id: 146, status: 'discarded' })).texte,
    'Emma a écarté « V2 »');
  // A choice set by the review deck: the sober phrasing, the label beside it.
  const choix = E.eventRendering(evt('block_status',
    { actor: { name: 'Emma' }, excerpt: 'Le tri', label: 'Je ne sais pas', title: 'Ce qui reste à trancher', block_id: 257, document_id: 146, status: 'je_ne_sais_pas' }));
  assert.equal(choix.texte, 'Emma a tranché « Le tri »');
  assert.equal(choix.libelle, 'Je ne sais pas');
});

cas('bloc_remarque : la remarque de l’humain, le texte reste au bloc', () => {
  const r = E.eventRendering(evt('block_remark',
    { actor: { name: 'Emma' }, excerpt: 'V1 · tableau à taille normale', title: 'Ce qui reste à trancher', block_id: 254, document_id: 146 }));
  assert.equal(r.texte, 'Emma a écrit une remarque sur « V1 · tableau à taille normale »');
  assert.equal(r.qui, 'Emma');
  assert.equal(r.libelle, null);
  assert.equal(E.isBlockLine({ kind: 'system', event: 'block_status' }), true);
  assert.equal(E.isBlockLine({ kind: 'system', event: 'block_remark' }), true);
  assert.equal(E.isBlockLine({ kind: 'system', event: 'document' }), false);
  assert.equal(E.isBlockLine({ kind: 'message', event: 'block_status' }), false);
});

// -- the human's remark on a whole document -------------

cas('document_remarque : qui, le document par son titre, violet', () => {
  const r = E.eventRendering(evt('document_remark',
    { actor: { name: 'Emma' }, title: 'Notes de recette', document_id: 12 }));
  assert.equal(r.texte, 'Emma a écrit une remarque sur « Notes de recette »');
  assert.equal(r.qui, 'Emma');
  assert.equal(r.libelle, null);
  assert.equal(r.document, 12);
  assert.equal(r.famille, 'document');
  assert.equal(r.ton, 'accent');
  // The session role wins (nomLisible), as for the other pills.
  assert.equal(E.eventRendering(evt('document_remark',
    { actor: { name: 'demo-ops-claude@host « Scribe »' }, title: 'Notes', document_id: 12 })).qui, 'Scribe');
});

cas('estLigneRemarqueDocument reconnait sa seule sorte (le « voir » du fil)', () => {
  assert.equal(E.isDocumentRemarkLine({ kind: 'system', event: 'document_remark' }), true);
  assert.equal(E.isDocumentRemarkLine({ kind: 'system', event: 'block_remark' }), false);
  assert.equal(E.isDocumentRemarkLine({ kind: 'system', event: 'document' }), false);
  assert.equal(E.isDocumentRemarkLine({ kind: 'message', event: 'document_remark' }), false);
  assert.equal(E.isDocumentRemarkLine(null), false);
});

cas('une remarque de document ne fusionne pas avec ses voisines', () => {
  const a = evt('document_remark', { actor: { name: 'Emma' }, title: 'Notes', document_id: 12 }, { id: 13100 });
  const b = evt('document_remark', { actor: { name: 'Emma' }, title: 'Autre', document_id: 13 }, { id: 13101 });
  const g = E.mergeEvents([a, b]);
  assert.equal(g.length, 2);
  assert.equal(g[0].rendu.texte, 'Emma a écrit une remarque sur « Notes »');
  assert.equal(g[1].rendu.texte, 'Emma a écrit une remarque sur « Autre »');
});

cas('reveil : pose, occurrence, arrêt — sans l’emoji', () => {
  assert.equal(phrase('wake', { actor: { name: 'web-portal-claude@host' }, what: 'set', number: 2, text: 'Effacer la sauvegarde locale.', cadence: 'une fois, le 09/11 09:00' }),
    'Réveil 2 posé par web-portal-claude : Effacer la sauvegarde locale. — une fois, le 09/11 09:00');
  assert.equal(phrase('wake', { actor: { name: 'web-portal-claude@host' }, what: 'occurrence', number: 1, text: 'Contrôles prod de lundi.', livre_a: 1, prochain: null, retard: null }),
    'Réveil 1 : Contrôles prod de lundi.');
  assert.equal(phrase('wake', { what: 'stop', number: 3, reason: 'terminé avant l’échéance' }),
    'Réveil 3 arrêté : terminé avant l’échéance');
});

cas('demande_retiree / question_close / mandat', () => {
  assert.equal(phrase('request_withdrawn', { actor: { name: 'demo-ops-claude@host' }, reason: 'remplacée par l assemblage #146', request_id: 12537 }),
    'Question retirée par demo-ops-claude — remplacée par l assemblage #146');
  assert.equal(phrase('question_closed', { actor: { name: 'Emma' }, request_id: 12504 }), 'Emma a fermé la question');
  assert.equal(phrase('mandate', { actor: { name: 'forge-demo-cursor-agent@host' }, avant: null, human_a_parle: '10/10 01:48 (heure de Paris)', ligne: 'Tu as tout à fait raison.', par: 'agent' }),
    'forge-demo-cursor-agent porte la parole de l’humain dans ce fil');
});

cas('une sorte inconnue, une ligne sans event, une étape : le texte du serveur', () => {
  assert.deepEqual(E.eventRendering(evt('chose_neuve', { a: 1 })),
    { famille: 'neutre', ton: null, qui: null, texte: 'texte du serveur' });
  assert.equal(E.eventRendering({ id: 2, kind: 'system', event: null, content: 'But posé par Emma.' }).texte,
    'But posé par Emma.');
  assert.equal(E.eventRendering(evt('etape_ajout', { qui: 'Emma', texte: 'x', en_cours: false })).famille,
    'neutre');
});

cas('un message normal, une demande : pas une ligne d’evenement', () => {
  assert.equal(E.eventRendering({ id: 3, kind: 'message', content: 'Bonjour' }), null);
  assert.equal(E.eventRendering(null), null);
});

// -- merged sequences ------------------------------------------------------

const LANCEMENT = evt('launch', { actor: { name: 'Emma' }, action: 551, machine: 'host', ou: 'dépôt demo-ops', outil: 'claude-code', role: 'Expert UX' }, { id: 12513 });
const LANCEMENT_FAIT = evt('launch_done', { action: 551, machine: 'host',
  ou: 'dépôt demo-ops', outil: 'claude-code' }, { id: 12514 });
const ENTREE = evt('invited', { cause: 'launch', invitee: 'demo-ops-claude@host « Expert UX »', actor: { name: 'emma@agora' }, historique: true }, { id: 12515 });

cas('lancement + lancée + entrée : « X a rejoint le fil — lancée par Y »', () => {
  const g = E.mergeEvents([LANCEMENT, LANCEMENT_FAIT, ENTREE]);
  assert.equal(g.length, 1);
  assert.equal(g[0].rendu.texte, 'Expert UX a rejoint le fil — lancée par Emma');
  assert.equal(g[0].m.id, 12513);
  assert.deepEqual(g[0].membres.map((m) => m.id), [12513, 12514, 12515]);
  assert.equal(g[0].rendu.famille, 'arrivee');
});

cas('lancement + entrée sans la lancée : la fusion tient encore', () => {
  const g = E.mergeEvents([LANCEMENT, ENTREE]);
  assert.equal(g.length, 1);
  assert.equal(g[0].rendu.texte, 'Expert UX a rejoint le fil — lancée par Emma');
});

cas('l’entrée seule dit qui rejoint, sans le lancement', () => {
  const g = E.mergeEvents([ENTREE]);
  assert.equal(g.length, 1);
  assert.equal(g[0].rendu.texte, 'Expert UX a rejoint le fil');
});

cas('fin demandée + faite + retrait : « X terminée par Y et sortie du fil »', () => {
  const finDemandee = evt('end_requested', { actor: { name: 'demo-ops-claude@host' }, action: 543, session: 'demo-ops-cursor-agent@host « Lot 638 »' }, { id: 12344 });
  const finFaite = evt('end_done', { action: 543,
    session: 'demo-ops-cursor-agent@host « Lot 638 »' }, { id: 12345 });
  const retrait = evt('removed', { removed: 'demo-ops-cursor-agent@host#Lot 638', cause: 'system', auto: true }, { id: 12346 });
  const g = E.mergeEvents([finDemandee, finFaite, retrait]);
  assert.equal(g.length, 1);
  assert.equal(g[0].rendu.texte, 'Lot 638 terminée par demo-ops-claude et sortie du fil');
  // Without the withdrawal, the end stays two readable lines.
  const g2 = E.mergeEvents([finDemandee, finFaite]);
  assert.equal(g2.length, 1);
  assert.equal(g2[0].rendu.texte, 'Lot 638 terminée par demo-ops-claude');
  // A withdrawal by the system alone keeps its door sentence.
  const g3 = E.mergeEvents([retrait]);
  assert.equal(g3[0].rendu.texte, 'Lot 638 a quitté le fil : session terminée');
});

cas('ouverture + but : une seule pastille', () => {
  const g = E.mergeEvents([evt('opened', { actor: { name: 'Emma' }, par: 'humain' }, { id: 12511 }),
    evt('goal', { actor: { name: 'Emma' }, goal: 'Il faut qu’on continue d’affiner.', previous: null, par: 'agent' }, { id: 12512 })]);
  assert.equal(g.length, 1);
  assert.equal(g[0].rendu.texte, 'Emma a ouvert le fil — but : « Il faut qu’on continue d’affiner. »');
});

cas('question retirée : la carte et sa ligne font UNE carte réduite (644, option B)', () => {
  const question = { id: 12537, kind: 'request', summary: 'Quota GLM à 92 % avec 3 lots restants',
    content: 'Le problème : …', created_at: '2026-10-12T08:00:00Z' };
  const retiree = evt('request_withdrawn', { actor: { name: 'demo-ops-claude@host' }, reason: 'remplacée par l assemblage #146', request_id: 12537 }, { id: 12538 });
  const g = E.mergeEvents([question, retiree]);
  assert.equal(g.length, 1);
  assert.equal(g[0].rendu.texte, 'Question retirée par demo-ops-claude — remplacée par l assemblage #146');
  assert.equal(g[0].rendu.titre, 'Quota GLM à 92 % avec 3 lots restants');
  // The card stays in place, reduced: the rendering carries it (pill removed).
  assert.equal(g[0].rendu.demande.id, 12537);
  assert.equal(g[0].rendu.quiRetire, 'demo-ops-claude');
  assert.equal(g[0].rendu.raison, 'remplacée par l assemblage #146');
  assert.equal(g[0].m.id, 12537);
});

cas('la ligne de retrait seule : une pastille, sans la carte', () => {
  const g = E.mergeEvents([evt('request_withdrawn',
    { actor: { name: 'Emma' }, reason: 'périmée', request_id: 9999 }, { id: 12538 })]);
  assert.equal(g[0].rendu.texte, 'Question retirée par Emma — périmée');
  assert.equal(g[0].rendu.titre, null);
  assert.equal(g[0].rendu.demande, null);
});

cas('le retrait lu d’une page entière : la carte lit sa ligne où qu’elle soit (644)', () => {
  // Messages are written between the question and its withdrawal: the two are no
  // longer adjacent — the simple merge no longer groups them.
  const question = { id: 12575, kind: 'request', summary: 'Pour toi : 3 versions de maquette',
    content: 'Le problème : …', created_at: '2026-10-12T08:00:00Z',
    removed_at: '2026-10-12T10:10:00Z', removal_reason: 'remplacée' };
  const emma = { id: 12576, kind: 'message', content: 'Ok, pourquoi…',
    created_at: '2026-10-12T09:09:00Z' };
  const ouverture = evt('document', { actor: { name: 'demo-ops-claude@host' }, title: 'Pour toi : questions longues', deck: true, document_id: 146 }, { id: 12577 });
  const retiree = evt('request_withdrawn', { actor: { name: 'emma@agora' }, reason: 'remplacée', request_id: 12575 },
    { id: 12582 });
  const groupes = E.mergeEvents([question, emma, ouverture, retiree]);
  assert.equal(groupes.length, 4);
  const { valeurs, absorbees } = E.pageWithdrawals(groupes);
  assert.deepEqual(valeurs.get(12575), { qui: 'Emma', raison: 'remplacée' });
  assert.deepEqual([...absorbees], [12582]); // the line is no longer rendered
  // A page without the card: the line keeps its pill.
  const sansCarte = E.pageWithdrawals(E.mergeEvents([retiree]));
  assert.equal(sansCarte.absorbees.size, 0);
  assert.equal(sansCarte.valeurs.get(12575).qui, 'Emma');
  // A request that was not withdrawn absorbs nothing.
  const ouverte = E.pageWithdrawals(E.mergeEvents([
    { id: 2, kind: 'request', content: 'encore ouverte', created_at: 'x' },
    evt('request_withdrawn', { actor: { name: 'x' }, request_id: 3 }, { id: 4 })]));
  assert.equal(ouverte.absorbees.size, 0);
});

cas('la question en mémoire reçoit le retrait de sa ligne', () => {
  // The open thread keeps the question from before the withdrawal; the line arriving
  // on the heartbeat must mark it withdrawn, as the server would render it — it is
  // retire_a that makes the reduced card render (messages.js retireeDe).
  const question = { id: 12537, kind: 'request', summary: 'Quota GLM à 92 %',
    content: 'Le problème : …', created_at: '2026-10-12T08:00:00Z' };
  const retiree = evt('request_withdrawn', { actor: { name: 'demo-ops-claude@host' }, reason: 'remplacée', request_id: 12537 }, { id: 12538, created_at: '2026-10-12T10:10:00Z' });
  const marque = E.withdrawnQuestion(question, retiree);
  assert.equal(marque.removed_at, '2026-10-12T10:10:00Z');
  assert.equal(marque.removal_reason, 'remplacée');
  assert.equal(question.retire_a, undefined); // the received question is not touched
  // the card + line group still forms: the rendered card reads who and the reason
  const g = E.mergeEvents([marque, retiree])[0];
  assert.equal(g.rendu.demande.id, 12537);
  assert.equal(g.rendu.quiRetire, 'demo-ops-claude');
  assert.equal(g.rendu.raison, 'remplacée');
  // without a reason in the line, the withdrawal stays complete
  const sobre = E.withdrawnQuestion(question, evt('request_withdrawn',
    { actor: { name: 'emma@agora' }, request_id: 12537 }, { id: 12539, created_at: '2026-10-12T11:00:00Z' }));
  assert.equal(sobre.removed_at, '2026-10-12T11:00:00Z');
  assert.equal(sobre.removal_reason, null);
});

cas('une annonce retirée se dit comme une question', () => {
  const question = { id: 12560, kind: 'request', content: 'Chargement des maquettes',
    request: { announcement: { state: 'open' } }, created_at: '2026-10-12T09:00:00Z' };
  const retiree = evt('request_withdrawn', { actor: { name: 'emma@agora' }, reason: 'doublon', request_id: 12560 },
    { id: 12561 });
  const g = E.mergeEvents([question, retiree]);
  assert.equal(g.length, 1);
  assert.equal(g[0].rendu.texte, 'Annonce retirée par Emma — doublon');
  assert.equal(g[0].rendu.annonce, true);
});

cas('un message entre deux événements ferme la fusion', () => {
  const g = E.mergeEvents([LANCEMENT, { id: 20, kind: 'message', content: 'coucou' }, ENTREE]);
  assert.equal(g.length, 3);
  assert.equal(g[0].rendu.texte, 'Emma a demandé une session « Expert UX »');
  assert.equal(g[1].rendu, null);
  assert.equal(g[2].rendu.texte, 'Expert UX a rejoint le fil');
});

cas('deux lancements d’affilée : deux groupes ; l’échec reste à part', () => {
  const B = evt('launch', { actor: { name: 'Emma' }, action: 552, machine: 'host', role: 'Scribe' }, { id: 12516 });
  const g = E.mergeEvents([LANCEMENT, B]);
  assert.equal(g.length, 2);
  // spawn + spawned, then the failure: the arrival pill, plus the amber one.
  const echec = evt('launch_failed', { reason: 'sortie vide', action: 552, machine: 'host' }, { id: 12517 });
  const g2 = E.mergeEvents([LANCEMENT, LANCEMENT_FAIT, echec]);
  assert.equal(g2.length, 2);
  assert.equal(g2[0].rendu.famille, 'arrivee');
  assert.equal(g2[1].rendu.famille, 'echec');
  assert.equal(g2[1].rendu.ton, 'warn');
});

cas('la fusion d’une page mêle événements et messages normaux', () => {
  const page = [LANCEMENT, LANCEMENT_FAIT, ENTREE, { id: 21, kind: 'message', content: 'Pris en compte.' },
    evt('goal', { actor: { name: 'Emma' }, goal: 'Affiner.', previous: null, par: 'agent' }, { id: 12516 })];
  const g = E.mergeEvents(page);
  assert.equal(g.length, 3);
  assert.equal(g[0].rendu.texte, 'Expert UX a rejoint le fil — lancée par Emma');
  assert.equal(g[1].rendu, null);
  assert.equal(g[1].membres.length, 1);
  assert.equal(g[2].rendu.texte, 'Emma a posé le but : « Affiner. »');
});

// -- a new version of a document ------------------------------

cas('une mise à jour de document dit la version, comme le serveur', () => {
  const d = { actor: { name: 'nexus@host' }, title: 'Plan', document_id: 12, version: 3,
    updates: 1, last_at: '2026-10-30T10:00:00Z' };
  assert.equal(phrase('document', d), 'Nexus a mis à jour « Plan » (v3)');
  // the deposit of a document does not change
  assert.equal(phrase('document', { actor: { name: 'nexus@host' }, title: 'Plan' }),
    'Nexus a déposé le document « Plan »');
});

console.log(`${n - echecs}/${n} cas passent`);
if (echecs) process.exit(1);
