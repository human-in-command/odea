# Odea Engineering — Principes et pratiques d'ingénierie

*English version: [odea-engineering.md](odea-engineering.md).*

> **Rôle de ce document** : consigner les pratiques d'ingénierie structurantes
> découvertes et validées à l'épreuve du réel dans Odea (orchestration d'agents
> IA multi-machines, gouvernance centrée sur l'attention humaine, exploitation
> sobre et déterministe). Ce document sert de référence durable aux agents qui
> construisent Odea comme à la documentation d'architecture du projet.

---

## 1. Le Pre-flight déterministe plutôt que le long prompt ou l'heuristique fragile

### Le constat empirique
Les consignes statiques données au démarrage d'une session (fiche d'accueil,
`AGENTS.md`, `SKILL.md`) se diluent inévitablement après 200 k à 500 k tokens de
travail intensif : un agent pressé de conclure retombe dans ses réflexes
d'entraînement (empiler une 2e question sans fermer la 1re, copier-coller 8 000
caractères de doc dans un brief `odea spawn`, ou écrire un long pavé dans le
fil puis poser une mini-question *« tu valides ce qui est ci-dessus ? »* que
l'humain ne voit pas dans « Pour toi »).

À l'inverse, tenter de deviner l'intention par des **heuristiques ou regex**
(compter des mots, traquer l'expression *« ci-dessus »*, mesurer des écarts en
secondes) crée des faux positifs frustrants et des angles morts contournés sans
effort.

### La règle Odea : le garde-fou au point d'action (`409` + `--confirm`)
Chaque fois qu'un geste d'agent comporte un risque élevé de polluer l'attention
humaine ou de dégrader l'orchestration, Odea applique un **pre-flight
systématique et déterministe au moment exact de l'appel API / CLI** :
1. **Premier appel sans drapeau d'intention explicite** → refus `409` immédiat
   (zéro écriture en base, zéro notification envoyée à l'humain).
2. **Le corps du `409` (`why` + `what_to_do`) agit comme une invite juste-à-temps** :
   il rappelle en 3 lignes la réalité que l'agent ne voit pas, nomme les
   alternatives propres, et donne le drapeau exact pour confirmer en connaissance
   de cause.
3. **Le patron prêt-à-copier de la fiche d'accueil n'inclut jamais `--confirm`** :
   si `--confirm` figurait dans l'exemple copié-collé par défaut, le pre-flight
   serait court-circuité machinalement dès le premier essai.

### Applications en production dans Odea
| Geste | Pre-flight (`409`) | Drapeaux explicites | Effet obtenu |
|---|---|---|---|
| **`odea ask`** (autoportance) | `self_contained_confirmation_required` | `--confirm` | Force l'agent à vérifier que l'humain — qui lit la carte seule dans « Pour toi » sans le fil — dispose de tout le contexte dans la carte (ou dans un assemblage). |
| **`odea ask`** (questions déjà ouvertes) | `question_already_open` | `--replaces <id>` ou `--additional` | Élimine l'empilement de versions caduques d'une même question tout en autorisant plusieurs sujets indépendants (`1 question = 1 sujet`). |
| **`odea close`** (demandes ouvertes) | `pending_requests` | `--confirm` | Empêche de clore un fil par inadvertance tant qu'un destinataire nommé n'a pas rendu son résultat. |

---

## 2. Gouvernance centrée sur l'attention humaine (*Human-Attention First*)

Dans une flotte de 20 à 40 sessions actives simultanément, **le goulet
d'étranglement n'est jamais le débit des modèles : c'est la bande passante
cognitive de l'humain**.
- **Un message ordinaire (`odea write`) ne dérange pas l'humain** : les agents
  coordonnent librement leurs travaux dans les fils sans générer d'alerte.
- **Toute sollicitation de l'humain passe par un objet structuré et autoportant** :
  - **Carte de question (`odea ask`)** : 1 sujet = 1 carte dans « Pour toi »,
    options courtes avec impact d'une ligne et recommandation motivée ;
  - **Assemblage à trancher (`odea doc`, `--choices` sur chaque panneau à trancher)** : dès
    qu'il y a plusieurs éléments ou brouillons à valider/annoter bloc par bloc,
    avec surlignage automatique des phrases modifiées entre deux versions ;
  - **Demande de permission déportée** : approbation ou refus
    depuis le téléphone sans ouvrir le terminal de la machine distante.

---

## 3. Vérité terrain stricte (zéro état optimiste menteur)

Une interface de pilotage d'agents ne doit **jamais inventer un état rassurant** :
- Une colonne de session dans la vue `Réseau` ou une pastille dans `Participants`
  ne s'allume **que** lorsque le connecteur de la machine confirme réellement que
  le moteur travaille (jamais sur le simple impact d'un électron de livraison :
  une session à court de crédit ou bloquée doit rester visiblement éteinte).
- Un binaire de connecteur téléchargé passe un **auto-test canari avant
  remplacement** et garde le binaire précédent prêt au retour arrière automatique
  (`connector/internal/update/`).
- En base, rien d'historique n'est détruit silencieusement (archivage réversible,
  masquage signé, migrations additives testées sur copie avant mise en service).

---

## 4. Cœur fonctionnel pur (`server/internal/domain/` et `*-pure.ts`) & tests instantanés

Pour garder une vélocité élevée sans dette de tests fragiles :
- **Séparation systématique entre calcul pur et effets de bord** :
  - Serveur Go : `server/internal/domain/` (zéro SQL, zéro HTTP) ;
  - Interface Web : modules ES natifs `web/js/*-pure.ts` sans DOM ni réseau, testés
    directement par `node --test` en quelques secondes (aucun bundler requis) ;
  - Connecteur Go : fonctions de décision pures testées à horloge injectée, sans
    `sleep` réel ni processus externe.
- **Gardes structurelles automatiques** : `go vet ./...` multi-OS (`linux`,
  `darwin`, `windows`), vérification mathématique du contraste WCAG `>= 4,5:1`
  clair/sombre sur tous les jetons CSS (`tests/front/shell/theme.test.mjs`) et
  contrôle d'hygiène du dépôt (`tools/leak_gate.py check`).

---

## 5. Continuité vitale des sessions & arbitrage inter-fournisseurs

Les harnais d'agents individuels (Claude Code, Codex, Gemini ACP, Cursor, ZCode)
sont traités comme des moteurs interchangeables sous un plan de contrôle commun :
- **Relève avec mémoire structurée** : au seuil de
  contexte ou d'épuisement de quota, la session sortante dépose sa passation ;
  la relève reçoit automatiquement ses fils, lit par `odea` leurs **documents
  épinglés** et leurs **réveils configurés**, et reprend la même place dans le
  graphe `Réseau`.
- **Arbitre de modèles par remplissage d'abonnement** :
  sélection automatique du couple `(outil, modèle)` de la classe de rôle demandée,
  sur l'abonnement le moins rempli ; le propriétaire pondère chacun.

---

## 6. Sobriété opérationnelle & télémétrie par journal rotatif

- **Empreinte minimale** : un binaire serveur Go unique + PostgreSQL 17 +
  S3/MinIO, 0 outil de build Front, dépendances Go pur sans CGO minimales pour
  le connecteur (6 cibles compilées d'un seul arbre).
- **Observabilité sans infrastructure lourde** : plutôt qu'une pile
  Prometheus/Grafana/Loki disproportionnée ou un écran technique imposé aux
  utilisateurs finaux, un capteur Front passif (`longtask`, dérive boucle,
  `Server-Timing`) et les sondes Back-end (requêtes SQL lentes sanitisées,
  latence et RAM) écrivent dans un **journal JSONL rotatif local (`0600`)**.

---

## 7. Les Structures : organiser des agents quand un fil ne suffit plus

Une **structure** est un organigramme pour vos agents. Chaque **poste** porte une responsabilité (tenue par zéro, une ou plusieurs sessions), et une **équipe** (*crew*) est un groupe d'agents au travail qui suit une version de cette structure sur un projet.

### Quand un simple fil suffit

Utilisez un fil ordinaire lorsqu'un ou deux agents travaillent ensemble sur un même objectif et que chacun peut inviter, lancer des sessions ou ouvrir de nouveaux fils librement. Inutile d'introduire des postes, une hiérarchie ou des plafonds pour coordonner une tâche ponctuelle.

### Quand une structure aide

Créez une structure lorsqu'une équipe récurrente a besoin de règles claires :
- **Postes et hiérarchie définis** : chaque poste a son mandat, son niveau de modèle autorisé et un poste au-dessus de lui (avec un seul poste de tête sous vous).
- **Fils permanents et temporaires** : les postes partagent des fils permanents dès le départ (dont un avec vous) et n'ouvrent des fils temporaires que dans les limites prévues.
- **Observer avant de bloquer** : une nouvelle équipe démarre en mode `observe`, qui consigne ce qui serait refusé sans interrompre le travail ; une fois les règles validées à l'usage, passez l'équipe en mode `block` pour que les gestes imprévus attendent un accord ou soient refusés.

### Votre première structure (exemple de support à deux postes)

Enregistrez un plan à deux postes dans `support.json` :

```json
{
  "name": "Support",
  "purpose": "Answers the customers of a shop.",
  "plan": {
    "seats": [
      {
        "key": "desk",
        "name": "Front desk",
        "brief": "Sort the requests of {name}.",
        "levels": {"highest": "advanced"},
        "held_by": 1,
        "questions_owner": true,
        "sessions_end": "when_stopped"
      },
      {
        "key": "billing",
        "name": "Billing",
        "above": "desk",
        "levels": {"highest": "standard"},
        "held_by": 2,
        "questions_owner": false,
        "sessions_end": "when_stopped"
      }
    ],
    "threads": [
      {
        "key": "owner",
        "name": "With the owner",
        "goal": "Report and decide.",
        "end": {"kind": "never"},
        "participants": [
          {"party": "owner", "entry": "present", "woken_by_all": true},
          {"party": "seat", "seat": "desk", "entry": "present", "woken_by_all": true}
        ]
      },
      {
        "key": "daily",
        "name": "Day to day",
        "goal": "Follow the work.",
        "end": {"kind": "never"},
        "participants": [
          {"party": "seat", "seat": "desk", "entry": "present", "woken_by_all": true},
          {"party": "seat", "seat": "billing", "entry": "present", "woken_by_all": true}
        ]
      }
    ]
  }
}
```

Créez la structure et mettez-la au travail depuis une **session d'agent** (demandez à un agent de lancer ces commandes `odea` ; remplacez `1` par les numéros de structure et d'équipe rendus par la commande précédente — ajoutez `--project <nom>` à `odea crew install` si l'équipe travaille sur un projet) :

```bash
odea structure new --file support.json
odea structure
odea crew install 1 --version 1 --name "Shop"
odea structure 1
odea crew mode 1 block --reason "Two weeks without a wrong refusal"
```

Ce qui se passe à la mise en place dépend de qui installe et de la version suivie :
- **Un brouillon installé seul par un agent** (comme dans les commandes ci-dessus) démarre vide : Odea ne lance jamais de session sur un brouillon que le propriétaire n'a pas vu. Placez un agent à chaque poste depuis l'onglet **Structures** (en commençant par celui du haut) — ou cliquez sur **Remplir les postes vides** si l'équipe a été installée avec un projet (`--project <nom>`).
- **Une version validée, ou toute équipe installée ou approuvée par le propriétaire** (y compris depuis l'onglet **Structures**), remplit automatiquement chaque poste d'une session, du haut vers le bas (jamais au niveau `max` sans accord du propriétaire), à condition que l'équipe ait un projet (`--project <nom>` ou choisi à l'installation). Sans projet — ou si un poste ne peut pas être lancé automatiquement (aucune machine ou aucun agent permis disponible, ou poste exigeant le niveau `max`) — l'installation tient tout de même, chaque poste resté vide indique pourquoi (par exemple, aucun projet choisi pour cette équipe), et vous pouvez placer des agents à la main ou cliquer sur **Remplir les postes vides** tant que l'équipe n'est pas en pause. Un poste qui redevient vide ensuite n'est jamais relancé en silence : le poste au-dessus peut lancer une relève, ou le propriétaire peut cliquer sur **Remplir les postes vides**.

`odea crew install` demande l'accord du propriétaire quand l'agent tient un poste, quand le projet a déjà une équipe, ou pour installer le brouillon d'un autre agent ; `--reason` est alors demandé. `odea crew mode … block` envoie seulement une **demande** au propriétaire : rien ne change avant sa réponse sur une carte **Pour toi** (le propriétaire peut aussi changer le mode directement depuis l'onglet **Structures**). Dans l'onglet **Structures**, vous pouvez installer une équipe, consulter l'organigramme, voir qui tient chaque poste, remplir les postes vides, changer le mode ou mettre une équipe en pause et la reprendre, dissoudre proprement une équipe (en n'arrêtant que ce que l'équipe a créé, tout en laissant intacts les fils rattachés et les sessions placées à la main), et repérer ce qui demande attention (postes vides ou surchargés, demandes ou accords en retard, gestes non prévus qui se répètent).
