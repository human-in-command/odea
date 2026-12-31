export type TextKind = 'role' | 'subject' | 'message';

interface TextParts { whats: string[]; joint: string; abouts: string[]; messages: string[] }

const FRENCH: TextParts = {
  whats: ['Relecture', 'Tests', 'Conception', 'Suivi', 'Mise au point', 'Rédaction', 'Enquête', 'Migration',
    'Préparation', 'Mesures', 'Nettoyage', 'Vérification', 'Maquette', 'Traduction', 'Veille', 'Livraison'],
  joint: ' : ',
  abouts: ['page d’accueil', 'paiements', 'moteur de recherche', 'calendrier', 'export des factures', 'carte des trajets',
    'formulaire d’inscription', 'catalogue', 'application mobile', 'envoi des courriels', 'tableau de bord', 'sauvegardes',
    'guide de prise en main', 'thème sombre', 'temps de réponse', 'liste des commandes', 'lecteur audio', 'import des photos'],
  messages: ['Les tests passent, je prépare la livraison.', 'J’ai trouvé la cause, je corrige et je reviens ici.',
    'La première version est prête à relire.', 'Deux points restent à trancher avant de continuer.',
    'Je reprends après la relecture.', 'Le temps de chargement a baissé de moitié.', 'C’est corrigé et vérifié.',
    'Je commence par le cas le plus simple.', 'La maquette est à jour dans les deux thèmes.',
    'Il manque un exemple dans le guide, je l’ajoute.'],
};

const ENGLISH: TextParts = {
  whats: ['Review', 'Tests', 'Design', 'Follow-up', 'Fine-tuning', 'Writing', 'Investigation', 'Migration',
    'Groundwork', 'Measurements', 'Cleanup', 'Verification', 'Mockup', 'Translation', 'Research', 'Delivery'],
  joint: ': ',
  abouts: ['home page', 'payments', 'search engine', 'calendar', 'invoice export', 'route map',
    'sign-up form', 'catalogue', 'mobile app', 'outgoing emails', 'dashboard', 'backups',
    'getting started guide', 'dark theme', 'response times', 'order list', 'audio player', 'photo import'],
  messages: ['The tests pass, I am preparing the delivery.', 'I found the cause, I will fix it and report here.',
    'The first version is ready for review.', 'Two points remain to be settled before going on.',
    'I will resume after the review.', 'Loading time went down by half.', 'Fixed and checked.',
    'I am starting with the simplest case.', 'The mockup is up to date in both themes.',
    'The guide lacks an example, I am adding it.'],
};

export function fingerprint(text: string): number {
  let hash = 2166136261;
  for (let at = 0; at < text.length; at++) hash = Math.imul(hash ^ text.charCodeAt(at), 16777619) >>> 0;
  return hash;
}

/** The same real text always gives the same invented one. */
export function inventedText(kind: TextKind, real: string, language: string): string {
  const parts = language === 'fr' ? FRENCH : ENGLISH, mark = fingerprint(real);
  if (kind === 'message') return parts.messages[mark % parts.messages.length];
  const what = parts.whats[mark % parts.whats.length];
  const about = parts.abouts[Math.floor(mark / parts.whats.length) % parts.abouts.length];
  return what + parts.joint + about;
}
