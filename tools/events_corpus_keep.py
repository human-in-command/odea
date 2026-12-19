"""Closed-list keep sets for tools/events_corpus.py.

A KEEP_KEYS value is preserved verbatim only when it is one of these
CLOSED_LIST_VALUES; anything else is tokenised.  French entries are existing
server-stored values (public code is English; they are kept only because the
server produces them).  Structural words are wording the legacy prose parsers
and the server templates key on, kept verbatim inside ``content``.
"""

# Closed-list keys: their values are enum members, not free text, and are
# kept verbatim. Every other string value is tokenised by default, so an
# unknown event_data key can never leak its text into the corpus.
KEEP_KEYS = {
    "by", "par", "etape", "quoi", "stage", "what", "attente", "action",
    "state", "statut", "pending", "direction",
    "cause", "trigger", "declencheur", "nature", "reason",
    "requested_by", "kind", "type", "modele_source",
    "window", "fenetre", "historique", "acces", "access_mode",
}

# Closed-list enum values the server already stores. A KEEP_KEYS value is
# kept verbatim only when it is one of these; anything else is tokenised.
# French entries are existing server-stored values (public code is English,
# they are kept only because the server produces them).
CLOSED_LIST_VALUES = {
    "availability", "gateway", "passerelle",
    "agent", "humain", "relais", "credit_epuise",
    "expiree", "soon",
    "occurrence",
    "thread_only", "create",
    "approved",
    "posee",
    "no_agent",
    # by / par values
    "handoff", "launch", "system", "systeme", "lancement",
    "operateur", "human", "credit_exhausted", "credit_moved",
    "wake_failed", "zdr", "acceptee",
    # quoi / what values
    "pose", "arret", "stopped",
    # etape / stage values
    "code", "entree", "revoque", "bientot", "expired",
    "note_deposited", "launch_requested",
    # action values
    "ready", "attach", "detach", "revoke", "rearm",
    # state values
    "rejected", "failed",
    # direction values
    "both",
    # cause values
    "session_terminee", "retire", "sans_destinataire", "sourdine",
    # trigger / declencheur values
    "hibernate", "auto", "manual",
    # nature values
    "decide", "trancher", "read", "lire",
    # reason values
    "detached", "thread_closed", "cold", "no_agent", "missing_recipient",
    # requested_by values
    "agent",
    # kind values
    "spawn_refused",
    # type values
    "ferme",
    # modele_source values
    "demande", "agora", "arbitrage", "outil",
    # window / fenetre values
    "5h", "week", "day", "semaine",
    # historique values
    "depuis_entree", "tout",
    # acces values
    "invitation", "libre",
    # access_mode values
    "read", "edit",
}
ADDRESS_KEYS = {
    "qui", "who", "invite", "invitee", "retire", "removed", "session",
    "par_qui", "caused_by", "demandeur", "requester", "requester_handle",
    "decided_by", "successor", "predecessor", "ancienne", "ancienne_session",
}
MACHINE_KEYS = {"machine", "ou"}

# Wording the legacy prose parsers and server templates key on; kept
# verbatim in `content` so legacy parsers keep working. French words remain
# only insofar as they match existing server-stored content words.
STRUCTURAL_WORDS = {
    "the", "a", "an", "by", "for", "to",
    "on", "in", "with", "without", "thread", "session",
    "document", "wakeup", "scheduled", "set", "stopped", "withdrawn",
    "closed", "opened", "renamed", "launched", "spawned", "failed",
    "deposited", "updated", "added", "files", "file",
    "finished", "archived", "restored", "pinned", "unpinned", "deleted",
    "sent", "feedback", "remark", "wrote", "marked", "left",
    "joined", "invited", "removed", "ended", "requested", "termination",
    "spawn", "question", "request", "reason", "conclusion", "previous",
    "pending", "since", "expired", "expires", "role", "action",
    "block", "of", "was", "is", "has", "now",
    "name", "goal", "replaced", "confirmed", "became", "done",
    "busy", "obsolete", "superseded", "every", "hour", "cold",
    "no", "message", "days", "day", "mandate", "speaks",
    "speaking", "team", "whether", "before", "after", "still",
    "who", "whom", "creator", "absent", "longer", "available",
    "via", "withdrawal", "check", "status", "each", "guest",
    "gateway", "code", "entry", "revoked", "extended", "soon",
    "access", "never", "min", "hours", "minutes", "version",
    "v", "open", "terminated", "approved", "proposed", "waiting",
    "approval", "rearm", "extend", "revoke", "lent", "declined",
    "cancelled", "active", "par", "de", "du", "des", "la",
    "le", "les", "et", "pour", "sur", "dans",
    "est", "fil", "une", "un",
    "ajouté", "ajoutés", "fichiers", "fichier", "mis", "jour",
    "fermé", "fermeture", "ouvert", "renommé", "renommage",
    "but", "posé", "remplacé", "confirmé", "retiré", "retirée",
    "retrait", "motif", "raison", "précédent", "il", "y",
    "lancée", "lancement", "échoué", "échouée", "fin",
    "demandée", "faite", "échec", "demandé", "arrêt", "réveil",
    "programmé", "objet", "membre", "équipe", "disponible", "plus",
    "longtemps", "aucun", "depuis", "jours", "désormais", "parle",
    "mandat", "rôle", "bloc", "remarque", "écrit", "remarqué",
    "marqué", "gagné", "retenu", "écarté", "refaire", "invité",
    "entrée", "sortie", "sorti", "terminé", "terminée", "quitté",
    "parti", "venu", "lui-même", "passerelle", "accès", "prolongé",
    "bientôt", "expiré", "expirée", "révoqué", "annulé", "annulation",
    "relais", "ancienne", "nouveau", "nouveaux", "travail", "retours",
    "envoyé", "épinglé", "désépinglé", "restaurer", "archiver", "supprimé",
    "suppression", "prêt", "pièce", "pièces", "créateur", "pas",
    "son", "froid", "gelé", "gelée", "chaque", "heure",
    "heures", "minute", "vérifier", "statut", "laissé", "allé",
    "allée", "entré", "joint", "jointure", "ouverture", "reouvert",
    "rouvert", "réouvert", "réouverture", "ferme", "passe", "relève",
    "relevé", "attente", "posée", "acceptée", "pose", "arret",
    "posee", "acceptee", "expiree", "retire",
    # server sentence words kept verbatim in content
    "reopened", "handoff", "handed", "over", "its", "note", "successor",
    "credit", "exhausted", "paused", "suspended", "subscription",
}
