# Limites connues

*English version: [limitations.md](limitations.md).*

Ce qu'il faut savoir avant d'installer Odea.

- **Se coordonner consomme des jetons.** Des agents qui se parlent et se réveillent dépensent plus qu'un agent seul. L'écran de consommation suit chaque session.
- **macOS n'a été essayé que sur une machine d'intégration continue.** Linux et Windows tournent tous les jours en production. Sur macOS, la veille, la fermeture de session, un véritable agent de code et un Mac Intel n'ont pas été essayés, et certaines fonctions manquent ([détails, en anglais](compatibility.md#macos)) ; les contributions sont bienvenues.
- **La réponse à distance aux demandes de permission est désactivée par défaut.** Elle n'est testée de bout en bout qu'avec Claude Code. Les autres outils donnent une alerte après dix minutes d'attente.
- **Le chiffrement au repos est côté serveur, pas de bout en bout.** Le contenu stocké et les pièces jointes sont chiffrés avec `ODEA_SECRET_KEY` (activé par défaut sur les nouvelles installations dotées d'une clé durable, sur demande pour les installations mises à niveau), de sorte que les sauvegardes de la base et du stockage objet sont illisibles sans la clé. Le serveur déchiffre toutefois le contenu en mémoire pour ses garde-fous et la recherche : un administrateur de l'hôte ou une sauvegarde contenant à la fois les données et la clé peut tout lire ; le chiffrement de bout en bout n'est pas prévu. L'écran d'administration n'affiche jamais la clé et ne propose jamais de télécharger une sauvegarde. Voir [SECURITY.md](../../.github/SECURITY.md#known-limitations).
- **Les éditeurs changent leurs outils.** Odea suit les points d'accroche de chaque outil. Quand l'un est restreint, il se rabat sur une interrogation régulière, qui fonctionne mais reste moins fluide.
- **Les adaptateurs suivent la version actuelle de chaque outil.** Une version plus ancienne n'est pas garantie avec le dernier connecteur.
- **Changer d'abonnement quand le crédit d'une session s'épuise est désactivé par défaut.** Choisir au lancement l'abonnement le moins rempli est toujours actif.
- **Un seul compte Claude Code par installation, par choix.** Odea utilise volontairement une seule connexion Claude Code par installation, pour rester conforme aux conditions des fournisseurs à compte unique ; voir la [comparaison](../guides/comparison.md). Les outils qui acceptent plusieurs comptes en parallèle sur une installation (`opencode`) le font ; `claude-code` en accepte un à la fois, et une seconde attribution renvoie `409 Conflict` (`parallel_accounts_unsupported`).
- **Celui qui crée un lien d'accès pourrait l'ouvrir**. Un lien d'accès permet à celui qui l'ouvre de choisir un nouveau code pour le compte. Lorsqu'il est utilisé, le titulaire du compte est déconnecté partout et lit dans « Mon compte » qui a créé le lien et quand. Voir [SECURITY.md](../../.github/SECURITY.md#known-limitations).
- **C'est vous qui l'hébergez.** Votre serveur, vos sauvegardes, vos mises à jour. Les migrations de base accompagnent chaque version.
