export type NameKind = 'project' | 'who' | 'family' | 'machine' | 'team' | 'label' | 'agent' | 'code';

const list = (text: string): string[] => text.trim().split(/\s+/);

const PROJECTS = list(`
  abacus acorn agate almanac amber anchor anvil apricot aquifer arbor archive armada aster atrium aurora
  badger ballast bamboo basalt beacon birch bobbin boreal bramble breeze brook burrow cactus calico canopy canyon
  caravel cascade cedar chestnut cinder citrus clover cobalt compass copper coral cosmos crater cumulus cypress
  dahlia damson delta dolmen driftwood dune eclipse ember emerald estuary falcon fennel fern fjord flint foxglove
  galleon garnet geyser ginger glacier gorse granite grove hamlet harbor hazel heather heron hickory horizon
  indigo iris island ivory jasmine jasper juniper kelp kestrel kiln lagoon lantern larch laurel lavender lichen lilac
  lodestar lotus magnet magnolia maple marble marlin meadow meridian mistral monsoon mosaic moss nebula nectar nimbus
  nutmeg oasis obsidian olive onyx opal orchard osprey otter papyrus parsley pebble pelican peony pepper pigment pine
  plateau plume pollen poplar prairie prism pumice quarry quartz quill raven redwood reef ridge river rosemary russet
  saffron sage sandbar sapphire savanna sequoia shale sienna silo slate solstice sorrel spruce starling summit sundial
  tamarin teal tempest thicket thistle tidal timber topaz trellis tundra umber vale velvet verbena violet walnut
  willow windmill wren yarrow yucca zenith zephyr`);

const PEOPLE = list(`
  adele agnes alban alice amir anouk arthur astrid basile beatrice bilal boris bruno camille carla cecile charlie
  chloe clara colin dalia damien daphne diane dimitri edgar elena elias elise esther fabien fanny farah felix flora
  gaspard gemma georges gilda hakim hanna hector helene hugo ida igor ines irene ismael jade jamal jonas judith
  karim katia kenza lars leila leon lina livia lola lucas magda malik manon marta matteo mila myriam nadia
  naomi nestor nils nina noe nora octave olga omar oscar pablo paloma paula perrine quentin rachid rania remi
  robin rosa sacha salma samir selma serge simon sofia solene talia tarek theo tina ulysse valentin vera victor
  wanda willem xenia yann yasmin zelie zoe`);

const FAMILIES = list(`
  adler ambroise arnaud auclair barbier baron berger bertin blanchet bonnet bouvier brunel carlier castel chapelle
  collet cordier daumier delorme deschamps duval escoffier fabre faure ferrand fontaine garnier gauthier girard
  granger hamelin hubert imbert jacquet jourdan klein lacombe lambert langlois leclerc lemoine levasseur marchand
  mercier morel navarro noiret olivier pasquier perrin picard poirier prevost quesnel renard rivet rousseau sabatier
  savary serrano simonet tessier thibault tournier vasseur verdier vidal weber winter yvon zeller`);

const MACHINES = list(`
  altair antares arcturus bellatrix betelgeuse canopus capella castor deneb electra fomalhaut gemma hadar izar
  kochab maia mimosa mintaka mirach mizar naos pollux procyon regulus rigel sabik sirius spica tarazed thuban vega
  wezen zaurak`);

const TEAMS = list(`
  ateliers balise boussole cadence chantier charpente comptoir escale fabrique galerie horizon jardin kiosque
  laboratoire lanterne marche mosaique observatoire passerelle phare pivot quai refuge studio terrasse tisserand
  tremplin verger voilier zodiaque`);

const LABELS = list(`
  alpin azur boreal cerise corail ecume estival fuchsia grenat hivernal jade lagon miel nacre ocre pastel quartz
  rubis saphir solaire turquoise vermeil zeste`);

const AGENTS = list(`
  argus atlas ceres delphi echo gaia helios hermes iliad janus juno kronos lyra minerva nemo odin orion pallas
  phoebe pixel puck quasar rhea saturn selene talos titan urania vesta vulcan`);

const CODE_SIGNS = '23456789abcdefghijkmnpqrstuvwxyz';
const CODE_LENGTH = 5;
const LETTERS = 26, SUFFIX_LENGTH = 3;

export const WORDS: Record<Exclude<NameKind, 'code'>, readonly string[]> = {
  project: PROJECTS, who: PEOPLE, family: FAMILIES, machine: MACHINES, team: TEAMS, label: LABELS,
  agent: AGENTS,
};

/** Places between two words, one suffix each: a newcomer always finds room. */
const ROOM = LETTERS ** SUFFIX_LENGTH;

/** From the roundest place, a bare word, to the finest one, three letters added to a word. */
export const ROUNDINGS: Record<'word' | 'code', readonly number[]> = {
  word: [ROOM, ROOM / LETTERS, LETTERS, 1], code: [1],
};

export function placesOf(kind: NameKind): number {
  return kind === 'code' ? CODE_SIGNS.length ** CODE_LENGTH : WORDS[kind].length * ROOM;
}

function digits(value: number, signs: string, length: number): string {
  let out = '', rest = value;
  for (let turn = 0; turn < length; turn++) {
    out = signs[rest % signs.length] + out;
    rest = Math.floor(rest / signs.length);
  }
  return out;
}

/** The invented name of a place: two places in order give two names in the same order. */
export function nameAt(kind: NameKind, place: number): string {
  if (kind === 'code') return digits(place, CODE_SIGNS, CODE_LENGTH);
  const word = WORDS[kind][Math.floor(place / ROOM)] || '';
  const added = digits(place % ROOM, 'abcdefghijklmnopqrstuvwxyz', SUFFIX_LENGTH).replace(/a+$/, '');
  return word + added;
}
