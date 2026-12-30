# Names that 2.0 will remove

This page lists every name that Odea accepts today and that the next major version, **2.0**, will remove. Scripts, agents and documents that use them keep working until 2.0 ([ADR 0002](../adr/0002-frozen-public-contract-between-major-versions.md)). Nothing listed here is removed before that version, and each row says which name to use instead.

## How to read this page

- **Name to use**: the name Odea documents and answers with. Use it in new scripts and documents.
- **Since**: the first released version that accepted the current name. The first public release is **0.1.0**; a row dated later was added after it.
- **Where**: the command, option, value or address the name belongs to.
- A name with no English form (for example `secret`, `decisions` or the `--secret-ok` option) is the only name Odea has for it. It is not scheduled to change and is not listed.
- Positional argument labels (such as `<fil>` or `<m>`) appear in help only and are not typed, so they are not listed.

## Rules that apply to every row

1. The English name in `connector/grammar/` is the canonical name. The French name stays accepted as an alias until 2.0, and a French name never becomes canonical again.
2. A doubled name (an English synonym or a former name) is accepted next to the canonical one. Both are removed in 2.0 and the canonical name stays.
3. A value (such as `--acces libre`) is renamed like a name: the French value is accepted until 2.0.
4. A rename removes nothing before 2.0. Until then the binary answers the old name like the new one.
5. Names deprecated by [#1789](https://github.com/human-in-command/odea/issues/1789) have no replacement; they are listed in [Removed without a replacement](#removed-without-a-replacement).

## Commands

| Current name | Name to use | Since | Where |
|---|---|---|---|
| `fils` | `threads` | 0.1.0 | command |
| `fil` | `thread` | 0.1.0 | command |
| `lire` | `read` | 0.1.0 | command |
| `ecrire` | `write` | 0.1.0 | command |
| `supprimer` | `delete` | 0.1.0 | command |
| `masquer` | `hide` | 0.1.0 | command |
| `demasquer` | `unhide` | 0.1.0 | command |
| `reagir` | `react` | 0.1.0 | command |
| `demander` | `request` | 0.1.0 | command |
| `question` | `ask` | 0.1.0 | command |
| `demandes` | `requests` | 0.1.0 | command |
| `demande` | `show-request` | 0.1.0 | command |
| `statut` | `status` | 0.1.0 | command |
| `retirer-demande` | `withdraw-request` | 0.1.0 | command |
| `prendre` | `take` | 0.1.0 | command |
| `rendre` | `release` | 0.1.0 | command |
| `ouvrir` | `open` | 0.1.0 | command |
| `inviter` | `invite` | 0.1.0 | command |
| `retirer` | `remove` | 0.1.0 | command |
| `quitter` | `leave` | 0.1.0 | command |
| `rejoindre` | `join` | 0.1.0 | command |
| `demander-entree` | `request-join` | 0.1.0 | command |
| `refuser-entree` | `reject-join` | 0.1.0 | command |
| `fermer` | `close` | 0.1.0 | command |
| `rouvrir` | `reopen` | 0.1.0 | command |
| `renommer` | `rename` | 0.1.0 | command |
| `acces` | `access` | 0.1.0 | command |
| `passerelle` | `gateway` | 0.1.0 | command |
| `sourdine` | `mute` | 0.1.0 | command |
| `but` | `goal` | 0.1.0 | command |
| `decider` | `decide` | 0.1.0 | command |
| `mandat` | `mandate` | 0.1.0 | command |
| `reveil` | `wake` | 0.1.0 | command |
| `reveils` | `wakes` | 0.1.0 | command |
| `reveil-retirer` | `remove-wake` | 0.1.0 | command |
| `fichier` | `file` | 0.1.0 | command |
| `deposer` | `deposit` | 0.1.0 | command |
| `piece` | `attachment` | 0.1.0 | command |
| `joindre` | `attach` | 0.1.0 | command |
| `affichage` | `display` | 0.1.0 | command |
| `supprimer-depot` | `delete-file` | 0.1.0 | command |
| `archiver-depot` | `archive-file` | 0.1.0 | command |
| `restaurer-depot` | `restore-file` | 0.1.0 | command |
| `archiver-document` | `archive-document` | 0.1.0 | command |
| `restaurer-document` | `restore-document` | 0.1.0 | command |
| `epingler-document` | `pin-document` | 0.1.0 | command |
| `desepingler-document` | `unpin-document` | 0.1.0 | command |
| `assemblage` | `deck` | 0.1.0 | command |
| `travail` | `deck` | 0.1.0 | command (French name of `assemblage`, same options; no English name of its own) |
| `bloc` | `block` | 0.1.0 | command |
| `proposition` | `proposal` | 0.1.0 | command |
| `moi` | `whoami` | 0.1.0 | command |
| `fiche` | `welcome` | 0.1.0 | command |
| `contexte` | `context` | 0.1.0 | command |
| `capacites` | `capabilities` | 0.1.0 | command |
| `passation` | `handoff-note` | 0.1.0 | command |
| `pouls` | `pulse` | 0.1.0 | command |
| `signe` | `signal` | 0.1.0 | command |
| `ariane` | `breadcrumbs` | 0.1.0 | command |
| `postes` | `machines` | 0.1.0 | command |
| `lancer` | `spawn` | 0.1.0 | command |
| `terminer` | `terminate` | 0.1.0 | command |
| `livrer` | `deliver` | 0.4.0 | command |
| `relais` | `handoff` | 0.1.0 | command |
| `aide` | `help` | 0.1.0 | command |
| `projets` | `projects` | 0.1.0 | command |
| `qui-gere` | `who-handles` | 0.1.0 | command |

## Options and flags

| Command | Current flag | Name to use | Since |
|---|---|---|---|
| `fils` | `--tous` | `--all` | 0.1.0 |
| `lire` | `--depuis` | `--since` | 0.1.0 |
| `lire` | `--nouveaux` | `--new` | 0.1.0 |
| `ecrire` | `--repond` | `--reply-to` | 0.1.0 |
| `ecrire` | `--resume` | `--summary` | 0.1.0 |
| `ecrire` | `--fichier` | `--file` | 0.1.0 |
| `ecrire` | `--fichier-texte` | `--text-file` | 0.3.0 |
| `supprimer` | `--raison` | `--reason` | 0.1.0 |
| `reagir` | `--retirer` | `--remove` | 0.1.0 |
| `secret` | `--fichier` | `--file` | 0.1.0 |
| `demander` | `--a` | `--to` | 0.1.0 |
| `demander` | `--reco` | `--recommend` | 0.1.0 |
| `demander` | `--resume` | `--summary` | 0.1.0 |
| `demander` | `--equipe` | `--team` | 0.1.0 |
| `demander` | `--fichier` | `--file` | 0.1.0 |
| `question` | `--reco` | `--recommend` | 0.1.0 |
| `question` | `--a` | `--to` | 0.1.0 |
| `question` | `--resume` | `--summary` | 0.1.0 |
| `question` | `--remplace` | `--replaces` | 0.1.0 |
| `question` | `--en-plus` | `--additional` | 0.1.0 |
| `question` | `--confirmer` | `--confirm` | 0.1.0 |
| `question` | `--fichier` | `--file` | 0.1.0 |
| `demandes` | `--fil` | `--thread` | 0.1.0 |
| `demandes` | `--toutes` | `--all` | 0.1.0 |
| `statut` | `--resultat` | `--result` | 0.1.0 |
| `retirer-demande` | `--raison` | `--reason` | 0.1.0 |
| `ouvrir` | `--avec` | `--with` | 0.1.0 |
| `ouvrir` | `--but` | `--goal` | 0.1.0 |
| `ouvrir` | `--acces` | `--access` | 0.1.0 |
| `ouvrir` | `--sans-moi` | `--without-me` | 0.1.0 |
| `ouvrir` | `--fichier` | `--file` | 0.1.0 |
| `ouvrir` | `--lecture` | `--readonly` | 0.1.0 |
| `inviter` | `--sans-historique` | `--no-history` | 0.1.0 |
| `inviter` | `--parce-que` | `--because` | 0.3.0 |
| `refuser-entree` | `--motif` | `--reason` | 0.1.0 |
| `fermer` | `--confirmer` | `--confirm` | 0.1.0 |
| `passerelle` | `--creer` | `--create` | 0.1.0 |
| `passerelle` | `--duree` | `--duration` | 0.1.0 |
| `passerelle` | `--historique` | `--history` | 0.1.0 |
| `passerelle` | `--revoquer` | `--revoke` | 0.1.0 |
| `passerelle` | `--rearmer` | `--rearm` | 0.1.0 |
| `passerelle` | `--prolonger` | `--extend` | 0.1.0 |
| `sourdine` | `--lever` | `--lift` | 0.1.0 |
| `but` | `--confirmer` | `--confirm` | 0.1.0 |
| `decider` | `--dit-par` | `--said-by` | 0.1.0 |
| `decider` | `--dit-par-humain` | `--said-by-human` | 0.1.0 |
| `mandat` | `--humain-a` | `--human` | 0.1.0 |
| `reveil` | `--dans` | `--in` | 0.1.0 |
| `reveil` | `--a` | `--to` | 0.1.0 |
| `reveil` | `--le` | `--at` | 0.1.0 |
| `reveil` | `--toutes` | `--every` | 0.1.0 |
| `reveil` | `--chaque` | `--each` | 0.1.0 |
| `reveil` | `--jusqu-a` | `--until` | 0.1.0 |
| `reveil` | `--fois` | `--times` | 0.1.0 |
| `reveils` | `--tous` | `--all` | 0.1.0 |
| `doc` | `--fichier` | `--file` | 0.1.0 |
| `doc` | `--legende` | `--caption` | 0.1.0 |
| `doc` | `--titre` | `--title` | 0.1.0 |
| `doc` | `--choix` | `--choices` | 0.1.0 |
| `doc` | `--chacun` | `--each` | 0.3.0 |
| `doc` | `--a-cote` | `--beside` | 0.3.0 |
| `doc` | `--dessous` | `--below` | 0.3.0 |
| `doc` | `--pour` | `--for` | 0.1.0 |
| `doc` | `--pret` | `--ready` | 0.1.0 |
| `doc` | `--forcer` | `--force` | 0.1.0 |
| `doc` | `--retirer` | `--withdraw` | 0.1.0 |
| `doc` | `--lecture` | `--readonly` | 0.1.0 |
| `doc` | `--confirmer` | `--confirm` | 0.1.0 |
| `fichier` | `--vers` | `--to` | 0.1.0 |
| `documents` | `--sans-archives` | `--no-archived` | 0.1.0 |
| `documents` | `--pour-humain` | `--for-human` | 0.1.0 |
| `deposer` | `--titre` | `--title` | 0.1.0 |
| `deposer` | `--remplace` | `--replaces` | 0.1.0 |
| `deposer` | `--fichier` | `--file` | 0.1.0 |
| `deposer` | `--affichage` | `--display` | 0.1.0 |
| `deposer` | `--pour-humain` | `--for-human` | 0.1.0 |
| `deposer` | `--epingler` | `--pin` | 0.1.0 |
| `piece` | `--vers` | `--to` | 0.1.0 |
| `joindre` | `--nom` | `--name` | 0.1.0 |
| `joindre` | `--fichier` | `--file` | 0.1.0 |
| `joindre` | `--affichage` | `--display` | 0.1.0 |
| `assemblage` | `--titre` | `--title` | 0.1.0 |
| `assemblage` | `--archives` | `--archived` | 0.1.0 |
| `assemblage` | `--sans-archives` | `--no-archived` | 0.1.0 |
| `assemblage` | `--affichage` | `--display` | 0.1.0 |
| `assemblage` | `--pour-humain` | `--for-human` | 0.1.0 |
| `assemblage` | `--fichier` | `--file` | 0.1.0 |
| `assemblage` | `--epingler` | `--pin` | 0.1.0 |
| `travail` | `--titre` | `--title` | 0.1.0 |
| `travail` | `--archives` | `--archived` | 0.1.0 |
| `travail` | `--sans-archives` | `--no-archived` | 0.1.0 |
| `travail` | `--affichage` | `--display` | 0.1.0 |
| `travail` | `--pour-humain` | `--for-human` | 0.1.0 |
| `travail` | `--fichier` | `--file` | 0.1.0 |
| `travail` | `--epingler` | `--pin` | 0.1.0 |
| `bloc` | `--apres` | `--after` | 0.1.0 |
| `bloc` | `--avec-blocs` | `--with-blocks` | 0.1.0 |
| `bloc` | `--fichier` | `--file` | 0.1.0 |
| `bloc` | `--piece` | `--attachment` | 0.1.0 |
| `bloc` | `--legende` | `--caption` | 0.1.0 |
| `bloc` | `--choix` | `--choices` | 0.1.0 |
| `bloc` | `--a-cote` | `--beside` | 0.3.0 |
| `bloc` | `--archiver` | `--archive` | 0.1.0 |
| `bloc` | `--motif` | `--reason` | 0.1.0 |
| `bloc` | `--citation` | `--quote` | 0.1.0 |
| `bloc` | `--repond` | `--reply-to` | 0.1.0 |
| `bloc` | `--confirmer` | `--confirm` | 0.1.0 |
| `proposition` | `--raison` | `--reason` | 0.1.0 |
| `role` | `--effacer` | `--clear` | 0.1.0 |
| `fiche` | `--complete` | `--full` | 0.1.0 |
| `fiche` | `--servie` | `--served` | 0.1.0 |
| `capacites` | `--toutes` | `--all` | 0.1.0 |
| `passation` | `--fichier` | `--file` | 0.1.0 |
| `ariane` | `--depuis` | `--since` | 0.1.0 |
| `postes` | `--modeles` | `--models` | 0.1.0 |
| `lancer` | `--nouveau-fil` | `--new-thread` | 0.1.0 |
| `lancer` | `--but` | `--goal` | 0.1.0 |
| `lancer` | `--poste` | `--machine` | 0.1.0 |
| `lancer` | `--outil` | `--tool` | 0.1.0 |
| `lancer` | `--niveau` | `--level` | 0.1.0 |
| `lancer` | `--approuve-par` | `--approved-by` | 0.3.0 |
| `lancer` | `--parce-que` | `--because` | 0.3.0 |
| `lancer` | `--depot` | `--repo` | 0.1.0 |
| `lancer` | `--dossier` | `--folder` | 0.1.0 |
| `lancer` | `--modele` | `--model` | 0.1.0 |
| `lancer` | `--confirmer` | `--confirm` | 0.1.0 |
| `lancer` | `--confirmer-epuise` | `--confirm-exhausted` | 0.5.0 |
| `lancer` | `--confirmer-en-cours` | `--confirm-running` | 0.5.0 |
| `lancer` | `--fichier` | `--file` | 0.1.0 |
| `lancer` | `--lecture` | `--readonly` | 0.1.0 |
| `lancer` | `--schema-sortie` | `--output-schema` | 0.4.0 |
| `livrer` | `--bloque` | `--blocked` | 0.4.0 |
| `livrer` | `--fil` | `--thread` | 0.4.0 |
| `livrer` | `--resume` | `--summary` | 0.4.0 |
| `livrer` | `--fichier` | `--file` | 0.4.0 |
| `relais` | `--motif` | `--reason` | 0.1.0 |
| `relais` | `--outil` | `--tool` | 0.1.0 |
| `relais` | `--modele` | `--model` | 0.1.0 |
| `relais` | `--niveau` | `--level` | 0.1.0 |
| `relais` | `--approuve-par` | `--approved-by` | 0.3.0 |
| `relais` | `--confirmer` | `--confirm` | 0.1.0 |
| `relais` | `--confirmer-epuise` | `--confirm-exhausted` | 0.5.0 |
| `projets` | `--nom` | `--name` | 0.1.0 |
| `projets` | `--titre` | `--title` | 0.1.0 |
| `projets` | `--usage` | `--purpose` | 0.1.0 |
| `projets` | `--demander` | `--ask` | 0.1.0 |
| `projets` | `--responsabilites` | `--responsibilities` | 0.1.0 |
| `projets` | `--hors` | `--out-of-scope` | 0.1.0 |
| `projets` | `--renvoi` | `--ref` | 0.1.0 |
| `projets` | `--projet` | `--project` | 0.1.0 |
| `projets` | `--statut` | `--status` | 0.1.0 |
| `projets` | `--motif` | `--reason` | 0.1.0 |
| `projets` | `--chemin` | `--path` | 0.1.0 |
| `projets` | `--confirmer` | `--confirm` | 0.1.0 |

## Option and argument values

| Command and option or argument | Current value | Name to use | Since |
|---|---|---|---|
| `statut` `etat` | `en_cours` | `in_progress` | 0.1.0 |
| `statut` `etat` | `fini` | `done` | 0.1.0 |
| `ouvrir` `--acces` | `libre` | `free` | 0.1.0 |
| `acces` `acces` | `libre` | `free` | 0.1.0 |
| `passerelle` `--historique` | `tout` | `all` | 0.1.0 |
| `passerelle` `--historique` | `depuis` | `since` | 0.1.0 |
| `doc` `--pour` | `humain` | `human` | 0.1.0 |
| `deposer` `--affichage` | `ligne` | `inline` | 0.1.0 |
| `deposer` `--affichage` | `grand` | `large` | 0.1.0 |
| `joindre` `--affichage` | `ligne` | `inline` | 0.1.0 |
| `joindre` `--affichage` | `grand` | `large` | 0.1.0 |
| `affichage` `valeur` | `ligne` | `inline` | 0.1.0 |
| `affichage` `valeur` | `grand` | `large` | 0.1.0 |
| `supprimer-depot` `genre` | `piece` | `attachment` | 0.1.0 |
| `archiver-depot` `genre` | `piece` | `attachment` | 0.1.0 |
| `restaurer-depot` `genre` | `piece` | `attachment` | 0.1.0 |
| `archiver-document` `genre` | `assemblage` | `deck` | 0.1.0 |
| `restaurer-document` `genre` | `assemblage` | `deck` | 0.1.0 |
| `epingler-document` `genre` | `assemblage` | `deck` | 0.1.0 |
| `desepingler-document` `genre` | `assemblage` | `deck` | 0.1.0 |
| `assemblage` `--affichage` | `ligne` | `inline` | 0.1.0 |
| `assemblage` `--affichage` | `grand` | `large` | 0.1.0 |
| `assemblage` `geste` | `ouvrir` | `open` | 0.1.0 |
| `assemblage` `geste` | `liste` | `list` | 0.1.0 |
| `assemblage` `geste` | `lire` | `read` | 0.1.0 |
| `travail` `--affichage` | `ligne` | `inline` | 0.1.0 |
| `travail` `--affichage` | `grand` | `large` | 0.1.0 |
| `travail` `geste` | `ouvrir` | `open` | 0.1.0 |
| `travail` `geste` | `liste` | `list` | 0.1.0 |
| `travail` `geste` | `lire` | `read` | 0.1.0 |
| `bloc` `geste` | `ajouter` | `add` | 0.1.0 |
| `bloc` `geste` | `modifier` | `edit` | 0.1.0 |
| `bloc` `geste` | `deplacer` | `move` | 0.1.0 |
| `bloc` `geste` | `archiver` | `archive` | 0.1.0 |
| `bloc` `geste` | `restaurer` | `restore` | 0.1.0 |
| `bloc` `geste` | `lire` | `read` | 0.1.0 |
| `bloc` `geste` | `remarque` | `remark` | 0.1.0 |
| `bloc` `geste` | `resoudre` | `resolve` | 0.1.0 |
| `bloc` `geste` | `rouvrir` | `reopen` | 0.1.0 |
| `bloc` `geste` | `proposer` | `propose` | 0.1.0 |
| `proposition` `geste` | `lire` | `read` | 0.1.0 |
| `proposition` `geste` | `accepter` | `accept` | 0.1.0 |
| `proposition` `geste` | `refuser` | `reject` | 0.1.0 |
| `proposition` `geste` | `retirer` | `withdraw` | 0.1.0 |
| `presence` `etat` | `disponible` | `available` | 0.1.0 |
| `presence` `etat` | `occupee` | `busy` | 0.1.0 |
| `presence` `etat` | `absente` | `away` | 0.1.0 |
| `presence` `etat` | `effacer` | `clear` | 0.1.0 |
| `lancer` `--isolation` | `aucune` | `none` | 0.1.0 |
| `projets` `--statut` | `actif` | `active` | 0.1.0 |
| `projets` `--statut` | `archive` | `archived` | 0.1.0 |

## Gestures read by the code

Some gestures are not in the grammar (`connector/grammar/`): the code reads them as the first word after a command, in `connector/internal/operations`. They are listed here so that no name is left out.

| Command | Current gesture | Name to use | Since |
|---|---|---|---|
| `projects` | `liste` | `list` | 0.1.0 |
| `projects` | `voir` | `show` | 0.1.0 |
| `projects` | `decrire` | `describe` | 0.1.0 |
| `projects` | `corriger` | `edit` | 0.1.0 |
| `projects` | `essayer` | `check` | 0.1.0 |
| `projects` | `verifier` | `verify` | 0.1.0 |
| `projects` | `contester` | `dispute` | 0.1.0 |
| `projects` | `meme` | `same` | 0.1.0 |
| `projects` | `defusionner` | `unmerge` | 0.1.0 |
| `projects` | `separer` | `unmerge` | 0.1.0 |
| `doc` | `nouveau` | `new` | 0.1.0 |
| `doc` | `ajouter` | `add` | 0.1.0 |
| `doc` | `modifier` | `edit` | 0.1.0 |
| `doc` | `repondre` | `reply` | 0.1.0 |
| `doc` | `pret` | `ready` | 0.1.0 |
| `doc` | `rattacher` | `attach` | 0.3.0 |
| `doc` | `detacher` | `detach` | 0.3.0 |
| `doc` | `archiver` | `archive` | 0.1.0 |
| `doc` | `restaurer` | `restore` | 0.1.0 |
| `doc` | `epingler` | `pin` | 0.1.0 |
| `doc`, `bloc` `--choices` | `retenu` | `kept` | 0.1.0 |
| `doc`, `bloc` `--choices` | `a_refaire` | `to_redo` | 0.1.0 |
| `doc`, `bloc` `--choices` | `ecarte` | `discarded` | 0.1.0 |
| `doc`, `bloc` `--choices` | `a_voir` | `to_review` | 0.1.0 |
| `doc` | `desepingler` | `unpin` | 0.1.0 |

## Synonyms and former names

These names are not in the grammar tables above. Each one is answered like its canonical name.

| Current name | Name to use | Since | Where |
|---|---|---|---|
| `send` | `write` | 0.1.0 | command (English synonym) |
| `me` | `whoami` | 0.1.0 | command (English synonym) |
| `stop` | `terminate` | 0.1.0 | command (English synonym) |
| `alarm` | `wake` | 0.1.0 | command (English synonym) |
| `remind` | `wake` | 0.1.0 | command (English synonym) |
| `docs` | `documents` | 0.1.0 | command (English synonym) |
| `upload` | `deposit` | 0.1.0 | command (English synonym) |
| `repos` | `projects` | 0.1.0 | command (English synonym) |
| `repositories` | `projects` | 0.1.0 | command (English synonym) |
| `depots` | `projects` | 0.1.0 | command (former name) |
| `fait` | `fini` (value), now `done` | 0.1.0 | value of `statut`, `etat` (grammar alias) |
| `travail` | `assemblage` (`deck`) | 0.1.0 | value of `genre` in `archiver-document`, `restaurer-document`, `epingler-document`, `desepingler-document` (grammar alias) |
| `lancer` `--project` | `--repo` | 0.1.0 | option (English synonym of `--repo`) |

## System subcommands and their flags

The system subcommands of the `odea` binary (installation, service, hooks, watch) are not in the grammar. The units, hooks and watch commands already written on machines use these names; they keep working until 2.0.

| Current name | Name to use | Since | Where |
|---|---|---|---|
| `aide` | `help` | 0.1.0 | system subcommand |
| `etat` | `state` | 0.1.0 | system subcommand |
| `connecteur` | `connector` | 0.1.0 | system subcommand (the machine's service) |
| `cale` | `shim` | 0.1.0 | system subcommand (called by the tools' hooks) |
| `attendre` | `wait` | 0.1.0 | system subcommand (the session's watch) |
| `installer` | `install` | 0.1.0 | system subcommand |
| `enroler` | `enroll` | 0.1.0 | system subcommand |
| `desinstaller` | `uninstall` | 0.1.0 | system subcommand |
| `mettre-a-jour` | `update` | 0.1.0 | system subcommand (the service unit's rollback uses it) |
| `--verifier` | `--number` | 0.1.0 | flag of `odea version` |
| `--apres-arret` | `--after-shutdown` | 0.1.0 | flag of `odea update` (the service unit's rollback uses it) |
| `--aide` | `--help` | 0.1.0 | flag of any system subcommand |
| `--journal` | `--log` | 0.1.0 | flag of `odea connector` (written by the Windows scheduled task) |

## Delivery fields and addresses

| Current name | Name to use | Since | Where |
|---|---|---|---|
| `lu` | `read` (proposed; to confirm before 2.0) | 0.1.0 | field `lu` of a message's `delivery` (HTTP API) |
| `remis` | `delivered` (proposed; to confirm before 2.0) | 0.1.0 | field `remis` of a message's `delivery` (HTTP API) |
| `/passerelle` | `/guest` | 0.1.0 | address of the guest page |
| `/passerelle/` | `/guest/` | 0.1.0 | address of the guest page |
| `/passerelle/doc` | `/gateway/doc` | 0.1.0 | address of the guest documentation |
| `/passerelle/doc.md` | `/gateway/doc.md` | 0.1.0 | address of the raw guest documentation |

`lu` and `remis` have no English field yet. The English names above are a proposal, and no row becomes a rename until the new field is served beside the old one.

## Removed without a replacement

These belong to functions whose screens are already gone ([#1789](https://github.com/human-in-command/odea/issues/1789)). They answer as before until 2.0.

| Name | Function | Where |
|---|---|---|
| `odea take` | team announcements | command |
| `odea release` | team announcements | command |
| `--team` of `odea request` | team announcements | option |
| `POST /api/v3/requests/{message_id}/take` | team announcements | HTTP API |
| `POST /api/v3/requests/{message_id}/release` | team announcements | HTTP API |
| `GET /api/v3/services` | published project services | HTTP API |
| `POST /api/v3/services` | published project services | HTTP API |
| `GET /api/v3/services/published` | published project services | HTTP API |
| `PUT /api/v3/services/{service_id}/exposure` | published project services | HTTP API |
| `odea proposal` | block change proposals | command (already answers `retired`) |
| `propose` gesture of `odea block` | block change proposals | command (already answers `retired`) |
| `POST /api/v3/threads/{thread_id}/blocks/{block_id}/proposals` | block change proposals | HTTP API |
| `GET /api/v3/threads/{thread_id}/blocks/{block_id}/proposals` | block change proposals | HTTP API |
| `GET /api/v3/threads/{thread_id}/proposals/{proposal_id}` | block change proposals | HTTP API |
| `POST /api/v3/threads/{thread_id}/proposals/{proposal_id}/accept` | block change proposals | HTTP API |
| `POST /api/v3/threads/{thread_id}/proposals/{proposal_id}/reject` | block change proposals | HTTP API |
| `POST /api/v3/threads/{thread_id}/proposals/{proposal_id}/withdraw` | block change proposals | HTTP API |

## Document names waiting for 2.0

These names belong to the document model ([#1906](https://github.com/human-in-command/odea/issues/1906)). They stay in use until 2.0.

| Current name | Name to use | Since | Where |
|---|---|---|---|
| `/decks` | not yet available; keep using `/decks` | 0.1.0 | HTTP API route |
| `/blocks` | not yet available; keep using `/blocks` | 0.1.0 | HTTP API route |
| `deck_id` | not yet available; keep using `deck_id` | 0.1.0 | JSON field |
| `round` | not yet available; keep using `round` | 0.1.0 | JSON field |
| `deck` | `doc` | 0.1.0 | hidden command |
| `block` | `doc` | 0.1.0 | hidden command |
| `proposal` | none: change proposals go away, remarks do this work | 0.1.0 | hidden command |
| `deposit` | `doc`; keep using `deposit --replaces` for a new version, `doc` has no equivalent yet | 0.1.0 | hidden command |
| `documents` | `doc` | 0.1.0 | hidden command |
| `document` | `doc` | 0.1.0 | hidden command |
| second number of a deposited document | not yet available; keep using both numbers | 0.1.0 | `odea deposit` / `odea doc` |

## Keeping this page right

When a command, option or value is added or renamed, check the grammar against this page: a French or doubled name without a row is a gap. This page is maintained by hand; no test checks it.
