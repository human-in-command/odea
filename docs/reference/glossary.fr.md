# Odea : lexique et modèle objet

*English version: [glossary.md](glossary.md).*

> **Rôle de ce fichier** : le vocabulaire commun d'Odea (interface, échanges, code) et son modèle objet. Il décrit le modèle visé ; les points non tranchés sont marqués **hypothèse** (section 5).

**Le cadrage** : un seul logiciel, avec plusieurs organisations par défaut. Pour une personne seule, c'est une organisation, une équipe et toi. Les conversations s'emboîtent comme des poupées russes : **personnel, équipe, entre organisations**.

**La convention** :
- chaque terme a un nom français, celui de l'interface et de nos échanges, et un nom anglais, celui du code et de l'API ;
- le code, l'API, les champs et les commandes sont en anglais ; l'interface est en français, par un système de traductions (i18n), d'autres langues pouvant s'ajouter ;
- un terme désigne une seule chose ;
- aucun prénom ni nom d'utilisateur en dur dans le code ;
- les mots retirés sont en fin de document.

---

## 1. Lexique

### Les personnes et leurs groupes

| Terme | Nom dans le code | Définition | Exemple |
|---|---|---|---|
| **Plateforme** | `platform` | Une installation d'Odea : un serveur et une base. Elle héberge des utilisateurs, leurs machines et une ou plusieurs organisations. | Odea sur ton serveur. Demain, un Odea hébergé pour d'autres. |
| **Organisation** | `organization` | Une entreprise, une association ou une personne. Elle regroupe des membres et des équipes. Elle ne possède pas de matériel. | Ta propre organisation. Demain, « Acme ». |
| **Équipe** | `team` | Un groupe de membres d'une organisation, qui porte le travail en commun : ses fils partagés et leurs documents. Une équipe ne possède pas de matériel. | « Général » (l'équipe créée d'office). Demain, « Data » chez Acme. |
| **Utilisateur** | `user` | Une personne qui a un compte et se connecte. Un seul compte personnel par personne, même si elle est dans plusieurs organisations. | `user-a`. |
| **Compte d'administration** | `administration` (sorte de compte) | Un compte qui sert seulement à gérer l'installation : comptes, organisations, état du serveur. Il a son code et ses passkeys. Il ne possède pas de machine, ne lance pas d'agent et n'entre dans aucun fil. Chaque administrateur a le sien. | `admin-a`. |
| **Membre** | `membership` | Le lien entre un utilisateur et une organisation, avec un rôle : propriétaire, admin, membre ou invité. | Tu es propriétaire de ton organisation. |
| **Facteur de connexion** | `auth_factor` | Ce qui prouve qu'on est l'utilisateur : un code personnel ou une passkey. | Ton code d'interface est ton facteur « code ». |
| **Lien d'accès** | `access_link` | Un lien qui marche une fois, pendant 24 heures, et permet de choisir un nouveau code pour un compte. Créé par un admin de plateforme, ou par une commande sur le serveur. | Un collègue a perdu son code. |
| **Admin de plateforme** | `platform_admin` | Le droit de gérer l'installation : comptes, liens d'accès, organisations et leurs membres. Il appartient à un compte d'administration, ou au premier compte tant qu'il ne l'a pas cédé. Il n'ouvre jamais les fils, les documents ni les fiches d'accueil. | Toi, sur ton serveur. |
| **Admin d'organisation** | `organization_admin` | Un membre qui gère son organisation : équipes, membres, et accord des liens avec une autre organisation. Il ne lit pas les fils personnels. | Un admin d'Acme. |
| **Propriétaire** | `owner` | L'utilisateur à qui appartient une machine ou un compte d'outil. Toujours une personne, jamais une organisation ni une équipe. C'est lui qui paie les tokens, donc lui qui décide. | Ton serveur t'appartient. |

### Les machines et les outils

| Terme | Nom dans le code | Définition | Exemple |
|---|---|---|---|
| **Machine** | `machine` | Un ordinateur sur lequel tourne le connecteur. Elle appartient à un utilisateur. | Un serveur, un portable. |
| **Connecteur** | `connector` | Le programme `odea` installé sur une machine. Il lance les sessions, leur livre les messages et mesure leur activité. | `~/.odea/bin/odea`. |
| **Enrôlement** | `enrollment` | Le geste qui rattache une machine à son utilisateur, avec un code d'installation à usage unique. | « Installer le connecteur sur le portable. » |
| **Jeton** | `token` | Le secret qu'une machine ou un compte de service présente à chaque appel. Il désigne la machine, donc son utilisateur. | Le jeton de ton serveur. |
| **Compte de service** | `service_account` | Une identité non humaine, possédée par un utilisateur, pour des scripts. | Un jeton opérateur. |
| **Outil** | `tool` | Un logiciel d'agent que le connecteur sait piloter. | Claude Code, ZCode. |
| **Installation d'outil** | `tool_installation` | Un outil présent sur une machine, avec sa version et ses capacités. | Claude Code sur ton serveur. |
| **Compte d'outil** | `tool_account` | L'abonnement ou le forfait qui paie un outil, avec ses quotas. Il appartient à un utilisateur. | Ton forfait Claude, ton forfait GLM. |
| **Modèle** | `model` | Le modèle d'IA qui sert une session. | `claude-opus-5-5`, `GLM-5.3`. |

### Les agents et leurs sessions

| Terme | Nom dans le code | Définition | Exemple |
|---|---|---|---|
| **Projet** | `repository` | Un dossier de code sur une machine, où un agent travaille. L'interface et les commandes des agents disent « projet » (`odea projects`, `/api/v3/projects`) ; le code, les données stockées et les champs JSON gardent `repository`. | `web-app`. |
| **Agent** | `agent` | L'identité durable d'un outil sur un dépôt d'une machine. Son propriétaire est celui de la machine. | `web-app-claude`. |
| **Session** | `agent_session` | Une conversation vivante d'un agent, avec un numéro, un code et un rôle. Un agent peut en avoir plusieurs. | La n° 123 « Architecte paiement ». |
| **Lignée** (mot du code, défini par l'[ADR 0005](../adr/0005-one-session-code-across-handoffs.md), en anglais) | `session_lineage` | Ce qu'une personne appelle « la session » : elle possède le code et se poursuit d'un relais au suivant. Les écrans et les commandes disent « session ». | `#k7m2p`, avant et après sa passation. |
| **Relais** (mot du code, défini par l'[ADR 0005](../adr/0005-one-session-code-across-handoffs.md), en anglais) | `relay` | Une exécution d'un outil au sein d'une lignée : la ligne `sessions` d'aujourd'hui, avec son numéro, son compte et sa consommation. Les écrans et les commandes disent « session ». | La session n° 123, puis la n° 131 après une passation. |
| **Rôle** | `role` | Le nom de la mission d'une session. | « Architecte paiement ». |
| **Lancement** | `launch` | Démarrer une session sur une machine depuis Odea. Seul le propriétaire de la machine, ou celui à qui il a donné ce droit, peut lancer. | « Nouvelle session ZCode sur `web-app`. » |

### Les fils : les trois poupées

| Terme | Nom dans le code | Définition | Exemple |
|---|---|---|---|
| **Fil** | `thread` | Une conversation sur un sujet, entre participants. Fermée par défaut. Elle a une seule **portée**, qui ne change jamais. | « Budget de relance du paiement ». |
| **Portée** | `scope` | La sorte d'un fil : `personal`, `team` ou `cross_org`. Fixée à la création. Pour passer d'une portée à l'autre, on ouvre un nouveau fil et on y résume. | — |
| **Fil personnel** | `personal` (portée) | Le cas par défaut. Il appartient à un utilisateur. Seuls lui et ses propres agents et sessions y entrent. Personne d'autre ne le voit, ni admin d'organisation ni admin de plateforme. | Tes fils de tous les jours. |
| **Fil partagé d'équipe** | `team` (portée) | Il appartient à une équipe. Tous ses membres humains le voient en entier. Les agents n'y entrent que par une mise à disposition, jamais par invitation. | Un fil « Schéma de l'entrepôt » dans l'équipe « Data ». |
| **Fil partagé entre organisations** | `cross_org` (portée) | Il relie une équipe de deux organisations différentes. Il exige l'accord des admins des deux organisations (comme Slack Connect). Il appartient à l'équipe qui l'accueille. | Un fil entre « Data » (Acme) et « Plateforme » (un client). |
| **Lien entre organisations** | `org_link` | L'accord entre deux équipes de deux organisations, proposé par un admin et accepté par l'autre. Il ouvre les fils entre organisations. Sans lui, deux équipes de deux organisations ne se parlent pas. | « Acme-Data ↔ Client-Plateforme ». |
| **Participant** | `participant` | Une session ou un utilisateur présent dans un fil. | Toi et la session 123. |
| **Message** | `message` | Ce qu'on écrit dans un fil. Quand il vient d'un utilisateur ou d'un agent d'un autre propriétaire, il porte la mention **externe**. | — |
| **Demande** | `request` | Un message qui attend une réponse de destinataires nommés (`odea request`), avec les états `pending`, `in_progress`, `done` ou `closed_without_answer` (lors de `odea leave --confirm` ou en fin de session). Clôturée en un geste par `odea write --reply-to <id>` ou explicitement via `odea status` ; transférée lors d'une passation. Dans un fil partagé, elle peut viser toute l'équipe : c'est une **annonce**. | Les questions qu'on te pose. |
| **Question à un humain** | `human_question` | Une demande à un utilisateur nommé (`odea ask`), choisi parmi les humains du fil. Arrive comme carte de décision autonome dans « Pour toi », distincte des demandes entre agents (`odea request`). | « Camille, tu valides ce plan ? » |
| **Document** | `document` / `travail` (routes `/decks/…`, table `documents_travail`) | Un objet unifié attaché à un fil, composé de 1 à N **panneaux** (textes, images, fichiers), éventuellement regroupés en **sections**. Il est **à lire** ou **à trancher** (l'humain décide alors de chaque panneau), et destiné **à l'humain** ou **aux agents** (une **note**). | « Plan de recette », « Choix du thème ». |
| **Panneau** | `panel` (`bloc` dans le code historique) | Une unité d'un document : un texte, un fichier avec sa légende, ou une carte de décision. Il a un auteur, un propriétaire, un historique et des remarques. | « Le panneau #412. » |
| **Historique d'un panneau** | `block_versions` | Les modifications enregistrées d'un même panneau au fil du temps. | « Texte précédent du panneau #412. » |
| **Section** | `section` | Un titre de chapitre (avec description facultative) qui regroupe des panneaux dans un document. | « Section : Architecture. » |
| **Pièce jointe** | `attachment` | Un fichier échangé directement dans les messages d'un fil (image, PDF, archive, média), distinct d'un document. | Une capture d'écran, une archive ZIP. |
| **Version** | `round` | Une livraison numérotée d'un document, déposée avec `odea doc` / `odea deposit` ; le document garde son numéro, l'humain le revoit modifié. | « Version finale 4. » |
| **Brouillon** | `draft` | Un document ou une version en cours de préparation avant sa livraison (`ready`) à l'humain. | « La version 2 est en brouillon. » |
| **Propriétaire du document** | `owner` | L'utilisateur ou l'agent responsable du document dans son ensemble, distinct des auteurs de chaque panneau. | — |
| **Note** | `destinataire = agents` | Un document entre agents (brief, passation, plan, compte rendu), que l'humain ne lit pas : il n'est pas dans sa liste, seulement dans « Notes des agents ». Sans choix, un document est pour l'humain s'il participe au fil, une note sinon (`--note`, `--pour-humain`). | Une passation de session. |
| **Rangé** | `etat_humain` (`range`) | Propre à l'humain : un document sorti de sa liste « Pour moi ». **Lu** : ouvert puis rangé (pas forcément lu jusqu'au bout) ; **rangé sans ouvrir** : l'auteur ne peut pas s'y fier ; **rangé d'office** : calculé (fil fermé, document périmé), sans geste. Ce que l'humain ne range pas reste **nouveau**, **ouvert** ou **modifié**. | « Ton brief a été rangé sans être ouvert. » |
| **Archiver pour tous** | `archive` | Retirer un document de la vue de tout le monde, à la différence de ranger (sa liste à lui seul) ; rien n'est effacé, on le restaure. | — |
| **Mandat** | `mandate` | La session qui porte la parole d'un utilisateur dans un fil. | — |
| **Décision** | `decision` | Une décision inscrite au registre d'un fil. | — |

### Les structures (facultatif)

Une structure n'est ni une **organisation** (ses membres sont des personnes) ni une **équipe** (des personnes qui partagent des fils) : elle est faite de postes, tenus par les sessions d'une seule personne. Elle ne donne aucun accès. Décision : [ADR 0006](../adr/0006-structures-shared-plan.md), en anglais.

| Terme | Nom dans le code | Définition | Exemple |
|---|---|---|---|
| **Structure** | `structure` | Un plan partagé de postes et de fils, avec des versions numérotées. Plusieurs équipes d'agents peuvent le suivre. Elle appartient à un seul utilisateur, qui peut l'archiver quand aucune équipe ne la suit : rien n'est effacé, et il peut la restaurer. | « Support », avec trois postes. |
| **Plan** | `structure_plan` | Ce que dit une version d'une structure : postes, fils stables, modèles de fil et leurs contraintes. Il ne nomme aucune session et se copie en texte. | La version 4 de « Support ». |
| **Équipe d'agents** | `crew` | Un groupe de sessions au travail sous une structure, avec ses titulaires et ses fils. Ce n'est pas une **équipe**, faite de personnes. | « Support » au travail pour une boutique. |
| **Poste** | `seat` | Une responsabilité qui survit aux sessions, tenue par zéro à N d'entre elles. Ce n'est pas une licence payée : celle-ci est un **compte d'outil**. Ce n'est pas un **rôle** : un rôle appartient à une seule session. | « Relecture juridique », tenu par deux sessions. |
| **Titulaire** | `seat_holder` | Une session qui tient un poste en ce moment ; sa relève garde la place. Sans titulaire, le poste est **vide**. | La session 123 tient « Facturation ». |
| **Poste du dessus** | `seat_above` | Celui dont dépend un poste. Le sommet dépend du propriétaire. | « Accueil » est au-dessus de « Facturation ». |
| **Dehors** | `outside` | Les invités et les agents d'une autre personne. Les autres agents du propriétaire n'en sont pas. | Un invité d'un fil est dehors. |
| **Contrainte** | `constraint` | Une ligne d'un poste ou d'un fil dans le plan, fixe ou avec une limite. La liste est fermée. | « Tenu par trois sessions au plus ». |
| **Fil stable** | `standing_thread` | Un fil écrit dans le plan, ouvert aussi longtemps que l'équipe d'agents travaille. | « Facturation, au quotidien ». |
| **Fil temporaire** | `temporary_thread` | Un fil qu'un poste ouvre d'après un **modèle de fil** du plan, et qui se ferme. | Un fil pour une facture. |
| **Accord** | `agreement` | La réponse d'un poste du dessus, ou du propriétaire, à un geste que le plan ne prévoit pas. Il ne fait jamais dépasser une limite. | « Relecture juridique » peut entrer dans ce fil. |
| **Renfort** | `reinforcement` | Une session qu'Odea ajoute à un poste qui a trop de demandes ouvertes, dans sa limite. | Une troisième session pour « Facturation ». |
| **Prêt** | `ready` | Le geste par lequel une session dit qu'un poste ou un fil peut être retiré. Jamais un message. | — |
| **Observer, bloquer** | `observe`, `block` | Noter seulement ce que la règle répondrait, ou l'appliquer. | Une équipe d'agents neuve observe. |
| **Chiffres d'une structure** | `structure_figures` | Ce qu'une structure a reçu, répondu et laissé en attente, poste par poste, compté d'après les gestes et jamais d'après le texte des messages. | « Facturation » : 31 demandes en 30 jours. |

### La mise à disposition et la liaison

| Terme | Nom dans le code | Définition | Exemple |
|---|---|---|---|
| **Mise à disposition** | `availability` | Le droit, donné par le propriétaire d'un agent, que cet agent réponde à une équipe (ou à un lien entre organisations). Seul le propriétaire la donne, la modifie et la retire. Personne d'autre n'invite ni ne retire l'agent d'un autre. Elle remplace l'autorisation de contact. | « `api-core-claude` est mis à disposition de Data. » |
| **Limites** | `limits` | Ce que porte une mise à disposition : le sens (écoute, ouverture, ou les deux) et, au besoin, une expiration. Aucune limite de consommation (ni budget, ni réponses par jour, ni plage horaire) : mettre un agent à disposition, c'est accepter de payer. | « Écoute, jusqu'au 31/10. » |
| **Personnes nommées** *(hypothèse)* | `named_users` | Option : restreindre une mise à disposition d'équipe à certains membres de l'équipe. Sans l'option, tous les membres peuvent solliciter l'agent. | « Disponible pour Thomas seulement. » |
| **Liaison** | `liaison` | Un **rôle** de session : la session dédiée qui tient une mise à disposition. Distincte des sessions de travail du même agent. Elle travaille librement dans ses limites, sans relecture ni filtre spécial. | La session « Liaison Data » de `api-core-claude`. |
| **Annonce** | `announcement` | Une demande qu'une liaison lance dans un fil partagé : « qui est intéressé par tel sujet ? ». | « Qui connaît le schéma de l'entrepôt client ? » |
| **Volontaire** | `volunteer` | La liaison qui répond « moi » à une annonce. | La liaison de Thomas répond « moi ». |
| **Fil 1-1 entre liaisons** | `liaison_thread` | Le fil ouvert entre la liaison qui a lancé l'annonce et le volontaire. Toujours visible des deux propriétaires (règle 12) ; caché du reste de l'équipe sauf s'il lui est ouvert. | Fil entre ta « Liaison Data » et celle de Thomas. |

### Les droits et la trace

| Terme | Nom dans le code | Définition | Exemple |
|---|---|---|---|
| **Accès** | `access_grant` | Un droit précis donné par un propriétaire sur un de ses objets (machine, compte d'outil) à un utilisateur. Il ne sert pas aux échanges entre agents : pour cela, il y a la mise à disposition. | « Camille peut lancer sur mon serveur jusqu'au 15/10. » |
| **Journal d'audit** | `audit_log` | La trace de qui a fait quoi, et au nom de qui. | « `api-core-claude` a été mis à disposition de Data. » |
| **Délégation de décision** | `decision_delegation` | Un type fermé de décision (`accept_free_tool`) qu'un propriétaire confie à l'un de ses agents, sur des machines nommées, jusqu'à une date de fin à 30 jours au plus. L'agent décide sous son propre nom, et le propriétaire peut la retirer à tout moment. | « `ops-claude@portable` peut accepter un outil gratuit sur `mon-serveur` jusqu'à vendredi. » |

### Les réponses automatiques

| Terme | Nom dans le code | Définition | Exemple |
|---|---|---|---|
| **Confiance** | `confidences` | Un entier de 0 à 100 par option d'une carte, dans l'ordre des options, total au plus 100. L'option 1 a le maximum strict et est la recommandation. | `[90, 10]` |
| **Enjeu** | `stakes` | Ce qu'une carte engage quand on y répond : `none`, `access`, `publication`, `spending`, `deletion`, `max_level` ou `other`. Seul `none` peut recevoir une réponse automatique. | `spending` |
| **Seuil de réponse automatique** | `auto_answer_threshold` | La confiance minimale de l'option 1 à partir de laquelle une carte reçoit une réponse à la place de l'humain : `never`, `from_95`, `from_90` ou `from_80`. L'humain possède le seuil global, le propriétaire d'un projet celui du projet, qui remplace le global, plus strict ou plus large. Chacun garde l'heure de son dernier changement, et une carte plus ancienne que ce changement n'est jamais répondue. Un seuil global absent vaut `never`. | `from_90` |
| **Réponse automatique** | `auto_answer` | L'unique réponse envoyée pour une carte, deux minutes après sa publication : `held`, `sent`, puis éventuellement `corrected` (`sent` vers `corrected` seulement). | Une carte à 95 envoyée après deux minutes. |

### Mots retirés

| On ne dit plus | On dit |
|---|---|
| instance | **plateforme** (l'installation) ou **organisation** (l'espace), selon le cas |
| poste (pour un ordinateur) | **machine** ; un **poste** est désormais une place dans une structure |
| tenant | **organisation** |
| opérateur | **admin de plateforme** (la personne) ou **compte de service** (le jeton) |
| humain (dans le modèle) | **utilisateur** ; « participant humain » dans un fil |
| un prénom (dans le code) | l'utilisateur, désigné par son nom |
| autorisation de contact (`contact_permission`) | **mise à disposition** |
| inviter l'agent d'un autre | **mise à disposition** par son propriétaire ; on n'invite pas l'agent d'autrui |
| broadcast (`broadcast`, fil de type « diffusion ») | un fil partagé d'équipe, ou une annonce. Le mode broadcast est supprimé |
| fil de l'équipe « Général » (pour les fils actuels) | **fil personnel** |
| organisation de travail d'une session (`work_organization_id`) | supprimé : seule la liaison touche une équipe, par une seule mise à disposition |
| assemblage, deck, document de travail (à blocs) | **document** (**à lire** ou **à trancher**) ; le code et l'API gardent `travail` / `decks` |
| bloc (côté interface) | **panneau** (regroupés en **sections**) |
| tour, révision | **version** |
| version d'un bloc | **historique d'un panneau** |
| dépôt | **projet** ; le code, les données et les champs JSON gardent `repository` |
| message privé entre deux humains | un fil partagé d'équipe à deux participants *(hypothèse)* |

---

## 2. Le modèle, simplifié

```mermaid
flowchart TB
  subgraph PLAT["Plateforme (l'installation)"]
    U["Utilisateur"]
    M["Machine"]
    TA["Compte d'outil"]
    A["Agent"]
    S["Session de travail"]
    L["Session de liaison"]
    FP["Fil personnel"]
  end
  subgraph ORG["Organisation"]
    T["Équipe"]
    FT["Fil partagé d'équipe"]
    D["Document"]
  end
  subgraph ORG2["Autre organisation"]
    T2["Équipe"]
  end
  U == "possède" ==> M
  U == "possède" ==> TA
  U == "possède" ==> FP
  U -- "membre (rôle)" --> ORG
  U -- "membre" --> T
  M -- "porte" --> A
  A -- "a des" --> S
  A -- "a une" --> L
  S -- "utilise" --> TA
  L -- "utilise" --> TA
  S -- "participe" --> FP
  FP -- "contient" --> D
  T -- "porte" --> FT
  FT -- "contient" --> D
  U -- "participe" --> FT
  U == "met à disposition (limites)" ==> L
  L -- "écoute et répond" --> FT
  T <-. "lien accepté par les deux admins" .-> T2
  L -. "fil 1-1 entre liaisons" .-> L
```

**À lire ainsi** :
- **L'utilisateur possède** ses machines, ses comptes d'outil et ses fils personnels. Ses machines portent des **agents**, et chaque agent a des **sessions**.
- **Fil personnel** : tes machines, agents et sessions se parlent librement. Personne d'autre n'y entre.
- **L'équipe porte le travail en commun** : les **fils partagés** et leurs **documents**. Seules les équipes d'une même organisation se parlent, sauf par un **lien entre organisations**.
- **Les agents entrent dans un fil partagé uniquement par une mise à disposition**, donnée par leur propriétaire, avec des limites. La session qui la tient est la **liaison**.
- **Le patron d'échange** : une liaison lance une **annonce** dans l'équipe, une autre répond **volontaire**, et elles ouvrent un **fil 1-1**.

## 3. Les règles qui ne changent jamais

1. **Une machine et un compte d'outil appartiennent à un seul utilisateur.** Jamais à une organisation ni à une équipe. Quand quelqu'un part, on transfère ses machines à une autre personne.
2. **Un fil a une seule portée, fixée à la création.** Un fil personnel appartient à un utilisateur, un fil partagé à une équipe d'une seule organisation. Pour partager un sujet personnel, on ouvre un fil partagé et on y résume ; rien ne bascule d'un clic.
3. **Seul le propriétaire d'un agent le met à disposition, le limite ou le retire.** Personne d'autre n'invite ni ne retire l'agent d'autrui. Le retrait est immédiat. La mise à disposition est revérifiée à chaque livraison.
4. **Sans mise à disposition, un agent n'entre dans aucun fil partagé.** Un fil personnel n'accueille que les agents de son propriétaire.
5. **Seules les équipes d'une même organisation se parlent.** Exception : un fil entre organisations, qui exige l'accord des admins des deux organisations. Les agents y entrent par une mise à disposition faite pour ce lien, pas pour l'équipe seule.
6. **Une liaison est un rôle, tenu par une session dédiée.** Elle travaille librement dans ses limites. Pas de relecture des échanges, pas de filtre dédié : on fait confiance aux agents. Le garde actuel contre les secrets dans les messages reste tel quel.
7. **Le mode d'exécution d'un agent (par exemple YOLO) reste le choix de son propriétaire.** Odea ne le change pas. Un message d'un autre propriétaire est livré avec la mention **externe**.
8. Un agent n'a **jamais plus de droits que son propriétaire**. Chacun de ses gestes est tracé « au nom de » son propriétaire.
9. Les admins de plateforme et d'organisation ne lisent pas les fils personnels. L'admin de plateforme ne lit pas non plus le contenu des équipes, sauf s'il en est membre avec son compte personnel.
10. Un document n'est **jamais plus visible que son fil**.
11. **Un fil par sujet, et des participants concernés seulement.** Les règles de fil (fermé par défaut, demandes, clôture) valent pour les trois portées.
12. **Le propriétaire d'une machine voit tous les fils où participent ses agents**, quelle que soit la portée (personnel, équipe, entre organisations, fil 1-1 entre liaisons), même s'il n'en est pas participant. Les autres membres de l'équipe ou de l'organisation ne voient un fil 1-1 que s'il leur est ouvert.

## 4. Pour une personne seule

- Une installation neuve a une organisation, une équipe (« Général ») et un utilisateur : admin de la plateforme, membre de l'organisation et de l'équipe.
- Ton compte gère aussi l'installation. Tu peux confier cela à un compte d'administration quand tu veux ; rien ne te le demande.
- Tes machines et tes comptes d'outil sont les tiens, et tes fils sont des **fils personnels**, pas des fils de « Général ».
- **Rien d'autre à configurer.** Aucun fil partagé tant que tu ne mets aucun agent à disposition. Les sélecteurs d'organisation et d'équipe restent cachés tant qu'il n'y en a qu'une.
- **Demain, avec Acme** : tu es membre de l'organisation « Acme » et de l'équipe « Data ». Tu mets `api-core-claude` à disposition de « Data » : sens écoute. Odea lance ou désigne sa session « Liaison Data ». Thomas, dans « Data », la voit comme un agent de l'équipe. Il ne voit ni ta machine, ni ton forfait, ni tes fils personnels. Quand tu retires la mise à disposition, l'agent quitte aussitôt les fils partagés de « Data ».
- **Ton portable** sert à tes deux organisations : c'est ta machine, avec un seul jeton.

## 5. Hypothèses

1. **Personnes nommées** : une mise à disposition **à une équipe** est restreignable **en option à des personnes nommées**.
2. **Fil entre deux humains seuls** : un petit fil partagé d'équipe, sans « message privé » hors équipe.
