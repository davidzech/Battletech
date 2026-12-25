// A pool of BattleTech-sounding first names (Clan warriors and Inner Sphere MechWarriors), used as the name boxes' placeholder. The portraits are gendered,
// so the placeholder follows the portrait's group: Male and Female portraits draw from their own names, anything else (Generic, Special) from all of them.
// A campaign can replace any of these lists with its own (its Names.md, sent as this script tag's data-names), so the suggestions fit its faction and era.
var PilotNames = (function () {
  var own = {};
  try { own = JSON.parse((document.currentScript && document.currentScript.getAttribute('data-names')) || '{}') || {}; } catch (e) { own = {}; }
  function list(key, baseline) { return own[key] && own[key].length ? own[key] : baseline; }
  var MALE = ['Alrek', 'Vandal', 'Aidan', 'Brendt', 'Ravill', 'Phelan', 'Elias', 'Ulric', 'Kael', 'Tormund', 'Conal', 'Severin', 'Jorge', 'Radick', 'Evander', 'Casimir', 'Lucan', 'Garrick', 'Roderick', 'Dmitri', 'Ardan', 'Sven', 'Corwin', 'Lysander', 'Hector', 'Maddox'];
  var FEMALE = ['Katarina', 'Marthe', 'Joanna', 'Diana', 'Natasha', 'Dagmar', 'Ilsa', 'Yvonne', 'Mira', 'Brianna', 'Thea', 'Anastasia', 'Selene', 'Vesna', 'Tyra', 'Malvina', 'Ysolde', 'Petra', 'Renna'];
  var NEUTRAL = ['Sorrel', 'Oriel', 'Hollis', 'Kerensky', 'Bishop'];
  MALE = list('male', MALE); FEMALE = list('female', FEMALE); NEUTRAL = list('neutral', NEUTRAL);
  function pick(list) { return list[Math.floor(Math.random() * list.length)]; }
  // group is a portrait's group ("Male", "Female", "Generic", "Special"); anything else draws from every name.
  function random(group) {
    var pool = group === 'Male' ? MALE.concat(NEUTRAL) : group === 'Female' ? FEMALE.concat(NEUTRAL) : MALE.concat(FEMALE, NEUTRAL);
    return pick(pool);
  }
  // The group of the portrait with this file name, from the page's portrait list.
  function groupOf(list, file) {
    for (var i = 0; i < list.length; i++) if (list[i].file === file) return list[i].group;
    return '';
  }
  // A pool of force names for the force-name box's placeholder and its random name button: a few famous mercenary commands, the rest made up to suit the ilClan era (the 3150s). Keep them apart from
  // the companies a random OpFor goes by (opfor_names in campaigns/HotSpots/Names.md), so a command never meets its own name, and within the box's 40 characters.
  var FORCES = [
    "Wolf's Dragoons", 'Kell Hounds', 'Gray Death Legion', 'Northwind Highlanders', 'Eridani Light Horse', "Snord's Irregulars", 'Black Widow Company',
    'Lone Star Lancers', 'Outworlds Rangers', 'Crimson Talons', 'Iron Hand Company', 'Sable Wardens', 'Pyre Guard', 'Stormcrow Cadre', 'After the Wall',
    'Aldebaran Lancers', 'Alkalurops Rifles', 'Antares Free Company', 'Ardent Lancers', 'Arc-Royal Orphans', 'Ashes of the Republic', 'Ashfall Company',
    'Autumn Star Cavalry', 'Banner of Terra', "Barlow's Breakers", 'Bastion Contract Group', 'Batchall Breakers', 'Black Kite Company',
    'Blackout Lancers', 'Blackout Orphans', "Bondsman's Pride", 'Broken Crown Lancers', 'Broken Phalanx', 'Broken Talons', 'Burnt Sky Rangers',
    "Cassidy's Claymores", "Castellan's Own", 'Chaos March Irregulars', 'Children of Gray Monday', 'Cinder Foxes', 'Cold Harbor Company',
    'Cold Reactor Company', 'Copperhead Cavalry', 'Crowfoot Scouts', 'Dark Age Survivors', 'Dark Beacon Company', 'Dead Relay Company',
    "Delacroix's Dragoons", "Devlin's Faithful", 'Dieron Exiles', 'Donegal Outcasts', "Donovan's Drifters", 'Dropzone Dogs', 'Dust Devil Cavalry',
    'Ember Knights', 'Exiles of Skye', "Falcon's Bane", 'Fallen Paladins', 'Farpoint Rangers', 'Fenris Free Company', 'Forlorn Hope', 'Fortress Breakers',
    "Fortune's Orphans", 'Freebirth Company', 'Freeborn Lancers', 'Frostbite Company', 'Fusion Hearts', 'Galatea Free Lancers', 'Galatean Irregulars',
    'Gallowglass Guard', 'Garnet Cavaliers', 'Gauss and Glory', "Gideon's Trumpets", 'Graywatch Company', 'Hammerfall Company', 'Harrow Company',
    "Hawthorne's Heavies", 'Hegira Company', 'Heirs of the Star League', 'Highwater Guard', 'Hinterland Hussars', 'Hinterland Rangers',
    'Hinterlands Free Company', "Holloway's Hussars", 'Hollow Star Company', 'Iron Orchids', 'Ironwomb Orphans', 'Isorla Company', 'Ivory Rooks',
    'Jade Shards', 'Jericho Lancers', "Kerensky's Bastards", 'Kingfisher Company', 'Knights of the Fallen Sphere', "Kowalski's Crusaders",
    'Last Light Company', 'Last Paladins', 'Last Signal Company', "Lockhart's Lancers", 'Long Night Company', 'Longshadow Company', 'Lostech Lancers',
    'Lyran Outcasts', "MacAllister's Marauders", 'Malthus Reavers', 'March of Ghosts', "Marik's Prodigals", "Moreno's Matadors", 'Myomer and Steel',
    'Nadir Point Company', "Nakamura's Naginatas", 'New Avalon Exiles', 'Nightjar Company', 'Obsidian Spears', "Okafor's Outcasts", 'Old Republic Guard',
    'Onyx Chargers', 'Orphans of Tamar', 'Orphans of the Sphere', 'Outreach Remembered', 'Pale Horse Cavalry', 'Paragon Lancers', 'Periphery Drifters',
    "Petrov's Pikemen", 'Prefecture Ten Irregulars', 'Quicksilver Lancers', 'Ragged Banner Company', 'Rampart Group', 'Ravenna Rifles',
    'Red Ledger Company', 'Remagen Rifles', 'Remnant Lancers', 'Republic Remnant', 'Riptide Raiders', 'Ristar Company', 'Ronin of the Reach',
    'Ruins of Hesperus', 'Saffron Lancers', 'Saltire Company', "Sandoval's Sentinels", 'Scattered Stars', 'Second Exodus Company', 'Shattered Lance',
    'Shattered Sphere Company', 'Sidewinder Cavalry', 'Silent Beacon Company', 'Silent Relay Rangers', "Sinclair's Strays", 'Skye Irregulars',
    "Solahma's Pride", 'Solaris Prodigals', 'Southpaw Company', "Sphere's End Company", 'Starfall Lancers', 'Steel Meridian', 'Storm Petrels',
    'Sundown Riders', "Tallis's Tigers", 'Tamar Free Rifles', 'Tarnished Halos', 'Tempest Hussars', 'Terran Exiles', 'Thornwood Rangers',
    'Three Moons Company', 'Tikonov Volunteers', 'Triad Security Group', "Trueborn's Folly", 'Twilight Cavaliers', 'Unblooded Company',
    'Valkyrie Contract Group', 'Vanguard Free Lancers', "Varga's Vultures", 'Vega Prodigals', 'Verdigris Company', 'Wandering Keshik', "Warden's Oath",
    'Wayfarer Guard', "Widow's Walk Company", 'Winterbourne Guard', 'Wolf Empire Exiles', "Yamada's Yojimbo", 'Zenith Point Lancers', 'Zero Hour Company'
  ];
  FORCES = list('forces', FORCES);
  function randomForce() { return pick(FORCES); }
  return { random: random, groupOf: groupOf, randomForce: randomForce };
})();
