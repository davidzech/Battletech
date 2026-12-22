// Campaign page. An unstarted campaign opens the start wizard: a step naming the force, a Hot Spots command's region (where it starts), faction and Scale (its starting BV, warchest and most mechs
// are the campaign's Scale 1 figures times it), one asking how many players (when the campaign allows a range), one step per starting named pilot (a name and an
// allocator for that pilot's starting SP), then the hangar: built from mechs picked with the unit search (unitsearch.js, the default) or copied from a MekBay
// hangar link (a shortcut for a force already built there), with a step count and progress bar at the bottom. The server checks every field again; this keeps
// the player from a doomed request and previews the pilots' levels.
//
// The wizard's state is kept in the page's fragment (#start=...), so a reload brings the player back to where they were: the step, the force's name, the
// player count, each pilot's name, portrait, SP allocation and Edge abilities, the hangar's mode with the mechs picked (their MekBay unit IDs, looked up again
// with GET /api/units) or the link pasted, and the unit search's query and faction box. The fragment is replaced, not added to the history, and goes when the
// wizard closes or the campaign starts. This script loads on every campaign page, so a started campaign (no wizard) drops a fragment left over.
(function () {
  var FRAGMENT = '#start=';
  function clearState() {
    if (location.hash.indexOf(FRAGMENT) === 0 && window.history && history.replaceState) history.replaceState(history.state, '', location.pathname + location.search);
  }
  var box = document.getElementById('campaign-run');
  if (!box || !document.getElementById('start-wizard')) { clearState(); return; }

  var UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
  var HANGAR_HELP = 'Paste a MekBay hangar link, like https://mekbay.com/?instance=…';

  // Mirrors the server's reading of a hangar link (parseHangar in setup.go): any MekBay link will do, and only the
  // hangar's instance ID matters. A list of forces ("<mine>,enemy:<theirs>") gives its friendly force.
  function friendlyInstance(list) {
    var entries = (list || '').split(',');
    for (var i = 0; i < entries.length; i++) {
      var entry = entries[i].trim().toLowerCase();
      if (entry.indexOf('enemy:') === 0) continue;
      return UUID.test(entry) ? entry : '';
    }
    return '';
  }

  function mekbayUrl(raw) {
    var u;
    try { u = new URL(raw.trim()); } catch (e) { return null; }
    var host = u.hostname.toLowerCase();
    if (u.protocol !== 'https:' || u.username || u.password || u.port || (host !== 'mekbay.com' && host !== 'www.mekbay.com')) return null;
    return u;
  }

  // The link reduced to just the hangar, https://mekbay.com/?instance=<id>, or '' if it isn't a hangar link.
  function canonicalHangar(raw) {
    var u = mekbayUrl(raw);
    var id = u ? friendlyInstance(u.searchParams.get('instance')) : '';
    return id ? 'https://mekbay.com/?instance=' + id : '';
  }

  function hangarProblem(raw) {
    if (canonicalHangar(raw)) return '';
    var u = mekbayUrl(raw);
    if (!u) return HANGAR_HELP;
    if (u.searchParams.get('operation') && !u.searchParams.get('instance')) return 'That is an operation link. Paste the link to your hangar instead (it has ?instance=\u2026).';
    return 'That MekBay link has no valid instance id (?instance=\u2026).';
  }

  // A pasted link often carries more than the hangar (the selected unit, an operation, enemy forces...). As soon as it is
  // recognised as a hangar link the box is rewritten to just the hangar, so what is shown is what is used.
  function trimField(input) {
    var plain = canonicalHangar(input.value);
    if (plain && plain !== input.value.trim()) input.value = plain;
    return input.value;
  }

  var el = Dom.el;

  function post(body) {
    return fetch('/api/campaign/start', {
      method: 'POST',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
      body: body,
      credentials: 'same-origin'
    });
  }

  // ---- An unstarted campaign: the start wizard.
  var wiz = document.getElementById('start-wizard');
  var wizOpen = document.getElementById('wizard-open');
  if (!wiz || !wizOpen || typeof wiz.showModal !== 'function') return;

  var ladders = JSON.parse(wiz.dataset.ladders);
  var budget = parseInt(wiz.dataset.sp, 10) || 0;
  var STEP = 10; // the sliders and the number boxes' arrows both move this many SP at a time
  var pilotCount = parseInt(wiz.dataset.pilots, 10) || 0;
  // When the campaign allows a range of players, the first step asks how many will play (the Deploy wizard's picker); that is only the default count each Deploy
  // starts with. Then a step per pilot, then the hangar link.
  var maxPlayers = Math.min(4, Math.max(1, parseInt(wiz.dataset.maxPlayers, 10) || 1));
  var minPlayers = Math.min(maxPlayers, Math.max(1, parseInt(wiz.dataset.minPlayers, 10) || 1));
  var asksPlayers = minPlayers < maxPlayers;
  // A Hot Spots command starts as the book's standard command or, when the campaign offers one (data-veteran), as a Veteran Command: a higher Scale, more units,
  // money and Reputation, and more named pilots who share their SP (each taking a share within its bounds; the last takes what is left).
  var veteran = JSON.parse(wiz.dataset.veteran || 'null');
  var asksCommand = !!veteran;
  var command = asksCommand ? '' : 'standard'; // 'standard', 'veteran', or '' until chosen
  var basePilots = pilotCount, baseBudget = budget;
  // ...and may play with the optional handicap rule (data-handicap-option), a box on that step.
  var handicapOption = wiz.dataset.handicapOption === '1';
  var handicap = false;
  // 'Mech Commander is the default (the starting BV the page gives is its); data-bsp-option lets a command opt into Battlefield Support Points instead,
  // converted to BV: 500 BV a Scale less to start.
  var bspOption = wiz.dataset.bspOption === '1';
  var bsp = false;
  // A Hot Spots command may play with the miniatures it owns: a link to its shared MekBay tag (the server checks it when the command starts).
  var collection = '';
  // ...or as an existing command, imported (data-hot-spots: the hot spots it may have done, [{id, name, region, system}]): any units and any number of named
  // pilots with any SP, some of it unallocated if need be, from the Scale, Reputation, warchest and month it stands at.
  var hotSpots = JSON.parse(wiz.dataset.hotSpots || 'null');
  var MAX_IMPORTED_PILOTS = 20;
  function importing() { return command === 'import'; }
  // Where it stands, as its boxes' text, and the ids of the hot spots done.
  var standing = { scale: wiz.dataset.scale, reputation: wiz.dataset.reputation, warchest: wiz.dataset.warchest, month: wiz.dataset.month, pilots: String(pilotCount) };
  var doneSpots = [];
  if (hotSpots) asksCommand = true;
  var maxPilots = Math.max(basePilots, veteran ? veteran.namedPilots : 0, hotSpots ? MAX_IMPORTED_PILOTS : 0);
  // ...and in one of the campaign's regions (data-regions), asked for when there are several.
  var regions = JSON.parse(wiz.dataset.regions || 'null') || [];
  // ...and, on that step, starts at one of the region's hiring halls (data-start-systems: [{system, name, region, note}]; the star map's name is what is
  // sent), and may play with the optional Tracking Jumps rule (paying for each jump to a contract).
  var startSystems = JSON.parse(wiz.dataset.startSystems || 'null') || [];
  var jumps = false, system = '';
  var asksRegion = regions.length > 1 || startSystems.length > 0;
  var region = regions.length === 1 ? regions[0] : '';
  // ...and of a faction (data-factions: [{name, era, regions, icon}], rows with their emblems of those of the region it starts in, the book's backgrounds,
  // or with its box ticked of both books) whose units its purchases offer, or Custom (every unit of the campaign's era, data-era).
  var factions = JSON.parse(wiz.dataset.factions || 'null') || [];
  var asksFaction = factions.length > 0;
  var faction = ''; // the faction's name, 'Custom', or '' until chosen
  var regionStep = asksRegion ? 1 : -1;
  var factionStep = asksFaction ? 1 + (asksRegion ? 1 : 0) : -1;
  var commandStep = asksCommand ? 1 + (asksRegion ? 1 : 0) + (asksFaction ? 1 : 0) : -1;
  var playersStep = asksPlayers ? 1 + (asksRegion ? 1 : 0) + (asksFaction ? 1 : 0) + (asksCommand ? 1 : 0) : -1;
  // Steps before the pilots: the force's name, then the region, the faction, the kind of command and the player count when they are asked.
  // An import adds two: where the command stands and the hot spots it has done.
  var baseLead = 1 + (asksRegion ? 1 : 0) + (asksFaction ? 1 : 0) + (asksCommand ? 1 : 0) + (asksPlayers ? 1 : 0);
  var lead = baseLead, standingStep = -1, doneStep = -1; // applyCommand's
  // The unit search's filter: the chosen faction in its era, Custom the era alone, or the campaign's own.
  function searchFilter() {
    if (!asksFaction) return { faction: wiz.dataset.faction, era: wiz.dataset.era };
    for (var i = 0; i < factions.length; i++) if (factions[i].name === faction) return { faction: factions[i].name, era: factions[i].era };
    return { faction: '', era: wiz.dataset.era };
  }
  var forceName = '';
  var players = minPlayers;
  var total = lead + pilotCount + 1;

  var title = document.getElementById('wiz-title');
  var body = document.getElementById('wiz-body');
  var error = document.getElementById('wiz-error');
  var hint = document.getElementById('wiz-hint');
  var back = document.getElementById('wiz-back');
  var next = document.getElementById('wiz-next');
  var count = document.getElementById('wiz-count');
  var progress = document.getElementById('wiz-progress');
  var bar = document.getElementById('wiz-bar');

  var portraits = JSON.parse(wiz.dataset.portraits || '[]');
  // The Edge ability catalog and its card are shared with the Manage page's picker (abilitycard.js).
  var abilityCatalog = JSON.parse(wiz.dataset.abilities || '[]');
  if (window.AbilityCard) AbilityCard.setCatalog(abilityCatalog);
  // How many Edge abilities a pilot's allocation entitles them to choose: their Edge abilities level.
  function abilitySlots(p) {
    for (var i = 0; i < ladders.length; i++) if (ladders[i].key === 'edge_abilities') return reach(ladders[i], p.sp.edge_abilities).level;
    return 0;
  }
  var pilots = [];
  for (var i = 0; i < maxPilots; i++) {
    var sp = {};
    ladders.forEach(function (l) { sp[l.key] = 0; });
    pilots.push({ name: '', sp: sp, portrait: '', abilities: [], share: 0, spare: 0 });
  }
  // The pilots this command starts with: the first pilotCount of them.
  function startingPilots() { return pilots.slice(0, pilotCount); }
  // A pilot's starting SP: the campaign's, or a Veteran's share (the last pilot's what the others leave of the pool).
  function budgetOf(idx) {
    if (command !== 'veteran') return baseBudget;
    if (idx < pilotCount - 1) return pilots[idx].share;
    var rest = veteran.pilotSP;
    for (var i = 0; i < pilotCount - 1; i++) rest -= pilots[i].share;
    return rest;
  }
  // A Veteran's pilots' shares before the last must leave the later pilots enough, and not too much, of the pool.
  function shareProblem(idx) {
    if (command !== 'veteran') return '';
    var b = budgetOf(idx), min = veteran.pilotSPMin, max = veteran.pilotSPMax;
    if (idx === pilotCount - 1) return b >= min && b <= max ? '' : 'The other pilots leave this one ' + number(b) + ' SP; each needs ' + number(min) + ' to ' + number(max) + '. Go back and change their shares.';
    if (!(b >= min && b <= max) || b % STEP) return 'Give this pilot ' + number(min) + ' to ' + number(max) + ' SP, in steps of ' + STEP + '.';
    var rest = veteran.pilotSP, left = pilotCount - 1 - idx;
    for (var i = 0; i <= idx; i++) rest -= pilots[i].share;
    if (rest < min * left || rest > max * left) return 'That leaves ' + number(rest) + ' SP for the other ' + (left === 1 ? 'pilot' : left + ' pilots') + ', who need ' + number(min * left) + ' to ' + number(max * left) + '.';
    return '';
  }
  // Every pilot starts with a random portrait nobody else has been given.
  pilots.forEach(function (p) {
    var free = portraits.filter(function (q) { return !pilots.some(function (o) { return o.portrait === q.file; }); });
    if (free.length) p.portrait = free[Math.floor(Math.random() * free.length)].file;
  });
  var hangar = '';
  // The last step makes the hangar one of two ways: built from mechs picked here ('build', the default) or copied from a MekBay link ('link', a shortcut for a
  // force already built there). picks are the mechs picked, one entry per mech (a design can be picked more than once).
  var hangarMode = 'build';
  var picks = [];
  var baseBV = parseInt(wiz.dataset.maxBv, 10) || 0;
  var baseMaxMechs = parseInt(wiz.dataset.maxMechs, 10) || 0;
  var baseWarchest = parseInt(wiz.dataset.warchest, 10) || 0;
  var minMechs = parseInt(wiz.dataset.minMechs, 10) || 0;
  var baseMinMechs = minMechs;
  var maxBV = baseBV, maxMechs = baseMaxMechs;
  // The starting BV of a kind of command, less 500 a Scale with Battlefield Support Points.
  function startBV(vet) {
    var scale = vet ? veteran.scale : parseInt(wiz.dataset.scale, 10) || 1;
    return (vet ? veteran.bv : baseBV) - (bsp ? 500 * scale : 0);
  }
  // The starting limits, pilots and steps of the kind of command chosen (a campaign without kinds keeps its own).
  function applyCommand() {
    var vet = command === 'veteran', imp = importing();
    maxBV = imp ? 0 : startBV(vet);
    maxMechs = imp ? 0 : vet ? veteran.maxUnits : baseMaxMechs;
    minMechs = imp ? 0 : vet ? 1 : baseMinMechs;
    pilotCount = imp ? importedPilots() : vet ? veteran.namedPilots : basePilots;
    standingStep = imp ? baseLead : -1;
    doneStep = imp ? baseLead + 1 : -1;
    lead = baseLead + (imp ? 2 : 0);
    total = lead + pilotCount + 1;
    if (vet) for (var i = 0; i < pilotCount - 1; i++) if (!pilots[i].share) pilots[i].share = Math.floor(veteran.pilotSP / pilotCount / STEP) * STEP;
    // A pilot whose allocation no longer fits their SP starts over.
    if (!imp) for (var j = 0; j < pilotCount; j++) if (spentOf(pilots[j]) > budgetOf(j)) { ladders.forEach(function (l) { pilots[j].sp[l.key] = 0; }); pilots[j].abilities = []; }
    vetCheck = { key: '', result: null };
    // Pilots added may have a portrait picked for another since: each keeps its own unless one before it has it.
    startingPilots().forEach(function (p, i) {
      if (!pilots.slice(0, i).some(function (o) { return o.portrait === p.portrait; })) return;
      var free = portraits.filter(function (q) { return !startingPilots().some(function (o) { return o.portrait === q.file; }); });
      if (free.length) p.portrait = free[Math.floor(Math.random() * free.length)].file;
    });
  }
  // A whole number in a box's text, or NaN.
  function whole(text) { return /^\s*-?\d+\s*$/.test(text) ? Number(text) : NaN; }
  function importedPilots() {
    var n = whole(standing.pilots);
    return n >= 0 ? Math.min(MAX_IMPORTED_PILOTS, n) : 0;
  }
  var unitSearch = null, picksBox = null, pickSummary = null;
  var search = { query: '', all: false }; // the unit search's query and faction box, kept across its redraws (Back and forward, a reload)
  var step = 0;
  var busy = false;
  var started = false; // the campaign has started and the page is reloading: nothing goes back into the URL
  var restoring = false; // while the picks from the URL are being looked up, the URL is left as it is

  // The ladder maths, the sliders and the stat boxes are shared with the Manage SP dialog (allocator.js).
  function reach(l, spent) { return SPAllocator.reach(l, spent); }
  function spentOf(p) { return SPAllocator.spentOf(p, ladders); }
  function allocatorRow(p, l, refresh, budget) {
    return SPAllocator.row(p, l, { ladders: ladders, budget: budget, step: STEP, free: importing(), refresh: refresh, onEdit: function () { error.textContent = ''; } });
  }
  function statBox(l) { return SPAllocator.statBox(l); }

  // The first step: this campaign's force gets its own name, to suit the campaign (it can be changed later on the Manage page).
  function renderForceStep() {
    title.textContent = 'Name your force';
    body.textContent = '';
    body.appendChild(el('p', 'muted', 'Every campaign has its own force, named to suit it: a mercenary company, a Clan Star, a house regiment. You can rename it later on the Manage page.'));
    var label = el('label', null, 'Force name');
    label.setAttribute('for', 'wiz-force');
    var input = document.createElement('input');
    input.type = 'text'; input.id = 'wiz-force'; input.className = 'wide'; input.maxLength = 40; input.autocomplete = 'off'; input.spellcheck = false;
    input.setAttribute('data-tab-fill', ''); // Tab in the empty box takes the suggested name (dom.js)
    input.placeholder = window.PilotNames ? PilotNames.randomForce() : 'Wolf’s Dragoons';
    input.value = forceName;
    input.addEventListener('input', function () { forceName = input.value; error.textContent = ''; updateNext(); });
    body.appendChild(label);
    body.appendChild(input);
    input.focus();
  }

  function renderPlayersStep() {
    title.textContent = 'How many players?';
    body.textContent = '';
    body.appendChild(el('p', 'muted', 'This campaign can be played by ' + minPlayers + ' to ' + maxPlayers + ' players sharing one force. The number you choose is what every Deploy starts with; you can still change it for a single deploy.'));
    var pick = el('div', 'deploy-players-pick');
    var show = Dom.players(pick, minPlayers, maxPlayers, function (n) { players = n; show(players); saveState(); });
    show(players);
    body.appendChild(pick);
  }

  // A Hot Spots command's region: where it starts (it can move later by paying for the jumps).
  function renderRegionStep() {
    title.textContent = 'Where do you start?';
    body.textContent = '';
    body.appendChild(el('p', 'muted', 'Choose the region your command starts in and takes its first contract. You can move to another later by paying for the jumps.'));
    optionRows('wiz-region', 'Starting region', regions.map(function (name) { return { name: name, sub: 'Hot Spots: ' + name }; }), region, function (name) {
      region = name;
      if (system && !regionSystems().some(function (s) { return s.system === system; })) system = '';
      renderRegionStep(); updateNext(); saveState();
    });
    if (!startSystems.length) return;
    if (region) {
      body.appendChild(el('p', 'muted wiz-system-head', 'The hiring hall your command starts at:'));
      optionRows('wiz-system', 'Starting system', regionSystems().map(function (s) {
        return { name: s.system, label: s.name || s.system, sub: (s.note || '') + (s.name && s.name !== s.system ? (s.note ? ' \u00b7 ' : '') + s.system + ' on the star map' : '') };
      }), system, function (name) { system = name; updateNext(); saveState(); });
    }
    var box = el('label', 'check themed-check wiz-jumps');
    var tick = document.createElement('input');
    tick.type = 'checkbox'; tick.className = 'themed-box'; tick.id = 'wiz-jumps'; tick.checked = jumps;
    tick.addEventListener('change', function () { jumps = tick.checked; saveState(); });
    box.appendChild(tick);
    box.appendChild(el('span', null, 'Track jumps (optional rule): pay for each jump on the star map to a contract, instead of the flat transport.'));
    body.appendChild(box);
  }
  function regionSystems() { return startSystems.filter(function (s) { return s.region === region; }); }

  // optionRows puts a choice of one as rows (an emblem when given, a name and a line under it) in a list that scrolls on its own (Dom.scrollCue), so a
  // long list keeps the dialog's height; onPick gets the name picked.
  function optionRows(id, label, rows, picked, onPick) {
    var list = el('div', 'wiz-option-list');
    list.id = id;
    list.setAttribute('role', 'radiogroup');
    list.setAttribute('aria-label', label);
    var cue = Dom.scrollCue(list, '.option-row');
    rows.forEach(function (o) {
      var on = picked === o.name;
      var row = el('button', 'option-row' + (on ? ' active' : ''));
      row.type = 'button';
      row.setAttribute('role', 'radio');
      row.setAttribute('aria-checked', on ? 'true' : 'false');
      row.dataset.option = o.name;
      if (o.icon) {
        var img = document.createElement('img');
        img.src = o.icon; img.alt = ''; img.width = 40; img.height = 40;
        row.appendChild(img);
      }
      var text = el('span', 'option-text');
      text.appendChild(el('b', null, o.label || o.name));
      if (o.sub) text.appendChild(el('span', 'option-sub', o.sub));
      row.appendChild(text);
      row.addEventListener('click', function () {
        list.querySelectorAll('.option-row').forEach(function (r) {
          var hit = r === row;
          r.classList.toggle('active', hit);
          r.setAttribute('aria-checked', hit ? 'true' : 'false');
        });
        onPick(o.name);
      });
      list.appendChild(row);
    });
    body.appendChild(cue.wrap);
    body.appendChild(cue.more);
    requestAnimationFrame(function () {
      var on = list.querySelector('.option-row.active');
      if (on) on.scrollIntoView({ block: 'nearest' });
      cue.update();
    });
  }

  var anyRegion = false; // the faction step's box: every background of both books, not only the starting region's
  function regionFactions() {
    if (anyRegion) return factions;
    return factions.filter(function (f) { return !f.regions || !f.regions.length || f.regions.indexOf(region) >= 0; });
  }
  function factionOffered() {
    return faction === 'Custom' || regionFactions().some(function (f) { return f.name === faction; });
  }
  function renderFactionStep() {
    if (faction && !factionOffered()) faction = ''; // the region changed
    title.textContent = 'Choose your faction';
    body.textContent = '';
    body.appendChild(el('p', 'muted', 'Your command\u2019s background decides the units you buy by default: those your faction fields. Choose Custom to buy from every unit of the ' +
      wiz.dataset.era + ' era. The search can always show every unit.'));
    var rows = regionFactions().map(function (f) {
      return { name: f.name, icon: f.icon, sub: f.era + ' era units' };
    }).concat([{ name: 'Custom', icon: wiz.dataset.customIcon, sub: 'Every unit of the ' + wiz.dataset.era + ' era' }]);
    optionRows('wiz-faction', 'Faction', rows, faction, function (name) {
      faction = name;
      search = { query: search.query, all: false };
      updateNext(); saveState();
    });
    var box = el('label', 'check themed-check wiz-any-region');
    var tick = document.createElement('input');
    tick.type = 'checkbox'; tick.className = 'themed-box'; tick.id = 'wiz-any-region'; tick.checked = anyRegion;
    tick.addEventListener('change', function () { anyRegion = tick.checked; renderFactionStep(); updateNext(); saveState(); });
    box.appendChild(tick);
    box.appendChild(el('span', null, 'Show the backgrounds of both books, not only the ' + region + '\u2019s'));
    body.appendChild(box);
  }

  // A Hot Spots command's kind: the book's standard start, or a Veteran Command, each row saying what it starts with.
  function renderCommandStep() {
    title.textContent = 'What kind of command?';
    body.textContent = '';
    body.appendChild(el('p', 'muted', 'A new mercenary command starts small and grows contract by contract. A Veteran Command is the book\u2019s optional start for going straight to the bigger contracts, such as Mallory\u2019s World.'));
    var sc = parseInt(wiz.dataset.scale, 10) || 1, rep = parseInt(wiz.dataset.reputation, 10) || 0;
    var kinds = [
      { name: 'standard', label: 'New command', sub: 'Scale ' + sc + ' \u00b7 up to ' + number(startBV(false)) + ' BV of ' + baseMinMechs + '\u2013' + baseMaxMechs + ' \u2019Mechs \u00b7 ' + number(baseWarchest) + ' SP \u00b7 Reputation ' + rep + ' \u00b7 ' + basePilots + ' named pilots with ' + baseBudget + ' SP each' }
    ];
    if (veteran) kinds.push(
      { name: 'veteran', label: 'Veteran Command', sub: 'Scale ' + veteran.scale + ' \u00b7 up to ' + number(startBV(true)) + ' BV of at most ' + veteran.maxUnits + ' units, ' + veteran.openUnits + ' of them from outside your faction\u2019s and no more than ' + veteran.mostOfADesign + ' of a design \u00b7 ' + number(veteran.warchest) + ' SP \u00b7 Reputation ' + veteran.reputation + ' \u00b7 ' + veteran.namedPilots + ' named pilots sharing ' + number(veteran.pilotSP) + ' SP, ' + number(veteran.pilotSPMin) + ' to ' + number(veteran.pilotSPMax) + ' each' }
    );
    if (hotSpots) kinds.push(
      { name: 'import', label: 'Existing force', sub: 'Import a command you already play: any number of units, named pilots with any SP, its Scale, Reputation and warchest, and the hot spots it has done' }
    );
    optionRows('wiz-command', 'Kind of command', kinds, command, function (name) {
      if (command === name) return;
      command = name; applyCommand();
      check = { link: '', state: 'idle', message: '', result: null }; // a linked hangar is checked again, for the new command
      render(); // the step count follows the pilots this kind of command has
    });
    if (bspOption) {
      var bbox = el('label', 'check themed-check wiz-bsp');
      var btick = document.createElement('input');
      btick.type = 'checkbox'; btick.className = 'themed-box'; btick.id = 'wiz-bsp'; btick.checked = bsp;
      btick.addEventListener('change', function () { bsp = btick.checked; applyCommand(); check = { link: '', state: 'idle', message: '', result: null }; render(); });
      bbox.appendChild(btick);
      bbox.appendChild(el('span', null, 'Play with Battlefield Support Points instead of \u2019Mech Commander: 500 BV a Scale less to start, and in each track 3,000 BV a Scale plus the free 32 BSP a Scale as 640 BV (3,640 a Scale, against \u2019Mech Commander\u2019s 3,500).'));
      body.appendChild(bbox);
    }
    if (handicapOption) {
      var box = el('label', 'check themed-check wiz-handicap');
      var tick = document.createElement('input');
      tick.type = 'checkbox'; tick.className = 'themed-box'; tick.id = 'wiz-handicap'; tick.checked = handicap;
      tick.addEventListener('change', function () { handicap = tick.checked; saveState(); });
      box.appendChild(tick);
      box.appendChild(el('span', null, 'Play with the handicap rule: your pilots\u2019 skills and Edge add up to a handicap, and in a track the side whose pilots\u2019 average is lower gets 20 BV for each point of the difference.'));
      body.appendChild(box);
    }
    if (asksCommand) {
      var cbox = el('div', 'wiz-collection');
      var clabel = el('label', null, 'Your miniatures (optional)');
      clabel.setAttribute('for', 'wiz-collection');
      cbox.appendChild(clabel);
      var cin = document.createElement('input');
      cin.type = 'url'; cin.className = 'wide'; cin.id = 'wiz-collection'; cin.value = collection; cin.autocomplete = 'off'; cin.spellcheck = false;
      cin.placeholder = 'https://mekbay.com/?pt=\u2026';
      cin.addEventListener('input', function () { collection = cin.value.trim(); saveState(); });
      cbox.appendChild(cin);
      cbox.appendChild(el('span', 'muted', 'In MekBay, tag the units and chassis you own, filter by that tag and copy the page\u2019s link. Every unit the book\u2019s tables roll that isn\u2019t in your collection is replaced by one that is: of the same kind and weight class, from your faction if you have one, of a similar BV. You can change it later in Manage; it applies from the next month.'));
      body.appendChild(cbox);
    }
  }

  // An imported command: where it stands now, and how many named pilots it has (a step each follows).
  function renderStandingStep() {
    title.textContent = 'Where does your command stand?';
    body.textContent = '';
    body.appendChild(el('p', 'muted', 'Copy these from your command\u2019s record. The month is the one it is in now, already paid for. Import it between contracts: one in force can\u2019t be brought along.'));
    var grid = el('div', 'wiz-standing');
    function box(key, label, attrs) {
      var l = el('label', null, label);
      var input = document.createElement('input');
      input.type = 'number'; input.step = 1; input.inputMode = 'numeric';
      Object.keys(attrs).forEach(function (a) { input[a] = attrs[a]; });
      input.id = 'wiz-standing-' + key;
      input.value = standing[key];
      input.addEventListener('input', function () {
        standing[key] = input.value; error.textContent = '';
        if (key === 'pilots') { applyCommand(); showCount(); }
        updateNext();
      });
      l.appendChild(input);
      grid.appendChild(l);
      return input;
    }
    var first = box('scale', 'Scale', { min: 1, max: maxScale() });
    box('reputation', 'Reputation', { min: -20, max: 100, inputMode: 'text' });
    box('warchest', 'Warchest (SP)', { min: 0, max: 100000000 });
    box('month', 'Month', { type: 'month', inputMode: '', placeholder: 'YYYY-MM' });
    box('pilots', 'Named pilots', { min: 0, max: MAX_IMPORTED_PILOTS });
    body.appendChild(grid);
    first.focus();
  }
  function maxScale() { return parseInt(wiz.dataset.maxScale, 10) || 1; }
  function standingProblem() {
    var n = whole(standing.scale);
    if (!(n >= 1 && n <= maxScale())) return 'The Scale is a whole number from 1 to ' + maxScale() + '.';
    n = whole(standing.reputation);
    if (!(n >= -20 && n <= 100)) return 'The Reputation is a whole number from \u221220 to 100.';
    n = whole(standing.warchest);
    if (!(n >= 0 && n <= 100000000)) return 'The warchest is a whole number of SP, 0 or more.';
    if (!/^\d{4}-(0[1-9]|1[0-2])$/.test(standing.month)) return 'Choose the month the command is in (YYYY-MM).';
    n = whole(standing.pilots);
    if (!(n >= 0 && n <= MAX_IMPORTED_PILOTS)) return 'A command may bring from 0 to ' + MAX_IMPORTED_PILOTS + ' named pilots.';
    return '';
  }

  // The hot spots an imported command has done, ticked by region (its own first): their contracts are not offered to it again.
  function renderDoneStep() {
    title.textContent = 'Which hot spots are done?';
    body.textContent = '';
    body.appendChild(el('p', 'muted', 'Tick every hot spot your command has already taken a contract at: it won\u2019t be offered again. The ones that can be played again and again (Act of Piracy and the Game Worlds) aren\u2019t listed.'));
    var order = regions.slice().sort(function (a, b) { return (b === region) - (a === region); });
    order.forEach(function (name) {
      var spots = hotSpots.filter(function (h) { return h.region === name; });
      if (!spots.length) return;
      var set = el('fieldset', 'wiz-done');
      set.appendChild(el('legend', null, name));
      spots.forEach(function (h) {
        var row = el('label', 'check themed-check');
        var tick = document.createElement('input');
        tick.type = 'checkbox'; tick.className = 'themed-box'; tick.value = h.id; tick.checked = doneSpots.indexOf(h.id) >= 0;
        tick.addEventListener('change', function () {
          doneSpots = doneSpots.filter(function (id) { return id !== h.id; });
          if (tick.checked) doneSpots.push(h.id);
          updateNext();
        });
        row.appendChild(tick);
        row.appendChild(el('span', null, h.name));
        set.appendChild(row);
      });
      body.appendChild(set);
    });
  }

  function renderPilot(idx) {
    var p = pilots[idx];
    var budget = budgetOf(idx);
    title.textContent = 'Named pilot ' + (idx + 1) + ' of ' + pilotCount;
    body.textContent = '';
    if (importing()) body.appendChild(el('p', 'muted', 'Copy this pilot from your record: the SP in each of the four columns, and any they have earned but not allocated yet.'));
    else body.appendChild(el('p', 'muted', 'Only named pilots improve their skills, use Edge and earn abilities. Name this pilot, then allocate their ' + (command === 'veteran' ? '' : budget + ' ') + 'starting SP across the four columns. Every point has to go somewhere.'));
    // A Veteran's pilots share their SP: each but the last takes a share, the last what is left.
    if (command === 'veteran') {
      var shareRow = el('div', 'wiz-share');
      if (idx < pilotCount - 1) {
        var shareLabel = el('label', null, 'Starting SP');
        shareLabel.setAttribute('for', 'wiz-share');
        var shareInput = document.createElement('input');
        shareInput.type = 'number'; shareInput.id = 'wiz-share'; shareInput.min = veteran.pilotSPMin; shareInput.max = veteran.pilotSPMax; shareInput.step = STEP; shareInput.inputMode = 'numeric';
        shareInput.value = p.share;
        shareInput.addEventListener('change', function () {
          p.share = Math.max(0, Math.floor(Number(shareInput.value) || 0));
          applyCommand(); // an allocation over the new share starts over
          render();
          var again = document.getElementById('wiz-share');
          if (again) again.focus();
        });
        shareRow.appendChild(shareLabel);
        shareRow.appendChild(shareInput);
        shareRow.appendChild(el('span', 'muted', number(veteran.pilotSPMin) + ' to ' + number(veteran.pilotSPMax) + ' SP of the ' + number(veteran.pilotSP) + ' your pilots share'));
      } else {
        shareRow.appendChild(el('p', 'muted', 'This pilot takes the ' + number(budget) + ' SP the others leave of the ' + number(veteran.pilotSP) + '.'));
      }
      body.appendChild(shareRow);
    }

    // The name, with the pilot's four numbers beside it.
    var top = el('div', 'pilot-top');
    var idBlock = el('div', 'pilot-id');
    var nameBlock = el('div', 'pilot-name');
    // The portrait: click it to pick another from the grid.
    var portraitBtn = el('button', 'portrait-btn');
    portraitBtn.type = 'button';
    portraitBtn.title = 'Choose a portrait';
    portraitBtn.setAttribute('aria-label', 'Choose a portrait');
    var portraitImg = document.createElement('img');
    portraitImg.alt = ''; portraitImg.width = 96; portraitImg.height = 96;
    portraitImg.src = '/portraits/' + p.portrait;
    portraitBtn.appendChild(portraitImg);
    portraitBtn.appendChild(el('span', 'portrait-edit', 'Change'));
    portraitBtn.addEventListener('click', function () {
      if (typeof PortraitPicker === 'undefined') return;
      PortraitPicker.open({
        portraits: portraits, selected: p.portrait,
        taken: startingPilots().filter(function (o) { return o !== p; }).map(function (o) { return o.portrait; }),
        onPick: function (file) {
          p.portrait = file; portraitImg.src = '/portraits/' + file;
          saveState();
          // The placeholder name follows the portrait's gender (only while the player hasn't typed a name of their own).
          if (window.PilotNames && !nameInput.value) nameInput.placeholder = PilotNames.random(PilotNames.groupOf(portraits, file));
        }
      });
    });

    var nameLabel = el('label', null, 'Name');
    nameLabel.setAttribute('for', 'wiz-name');
    var nameInput = document.createElement('input');
    nameInput.type = 'text'; nameInput.id = 'wiz-name'; nameInput.maxLength = 30; nameInput.autocomplete = 'off';
    nameInput.setAttribute('data-tab-fill', '');
    nameInput.placeholder = window.PilotNames ? PilotNames.random(PilotNames.groupOf(portraits, p.portrait)) : 'Alrek'; nameInput.spellcheck = false; nameInput.value = p.name;
    nameInput.addEventListener('input', function () { p.name = nameInput.value; error.textContent = ''; updateNext(); });
    nameBlock.appendChild(nameLabel);
    nameBlock.appendChild(nameInput);
    // Under the name, the rank the pilot starts at (the campaign's first rank: Refusal War's starting pilots are Cadets), as the pilot card's plate shows it.
    if (wiz.dataset.firstRank) {
      var rank = el('span', 'rank-label wiz-rank', wiz.dataset.firstRank);
      rank.title = 'Starting pilots join at this rank';
      nameBlock.appendChild(rank);
    }
    var boxes = el('div', 'stat-boxes');
    var stats = ladders.map(statBox);
    stats.forEach(function (b) { boxes.appendChild(b); });
    idBlock.appendChild(portraitBtn);
    idBlock.appendChild(nameBlock);
    top.appendChild(idBlock);
    top.appendChild(boxes);
    body.appendChild(top);

    var remaining = el('p', 'alloc-remaining');
    var rows = ladders.map(function (l) { return allocatorRow(p, l, refresh, budget); });
    // Edge abilities: one combo box per ability the allocation pays for, which have to be chosen before moving on. Moving SP out of the
    // Edge abilities column until the level drops removes the choices that no longer fit, the last ones first.
    var abilityBox = el('div', 'wiz-abilities');
    var shownSlots = -1;
    function renderAbilities() {
      var n = abilitySlots(p);
      if (p.abilities.length > n) p.abilities.length = n;
      while (p.abilities.length < n) p.abilities.push('');
      if (n === shownSlots) return;
      shownSlots = n;
      abilityBox.textContent = '';
      if (!n) return;
      abilityBox.appendChild(el('h3', 'alloc-head', n === 1 ? 'Choose an Edge ability' : 'Choose ' + n + ' Edge abilities'));
      abilityBox.appendChild(el('p', 'muted', 'Your Edge abilities level lets this pilot start with ' + (n === 1 ? 'an Edge ability' : n + ' Edge abilities') + '. The choice is permanent. Lowering the Edge abilities SP above removes the choices that no longer fit.'));
      var selects = [];
      function sync() {
        selects.forEach(function (s, i) {
          [].forEach.call(s.options, function (o) { o.disabled = o.value !== '' && p.abilities.some(function (c, j) { return j !== i && c === o.value; }); });
          AbilityCard.fill(s.parentNode.querySelector('.skill-card'), AbilityCard.byId(s.value));
        });
        updateNext();
      }
      for (var k = 0; k < n; k++) (function (k) {
        var slot = el('div', 'skill-slot');
        var label = el('label', null, 'Edge ability ' + (n > 1 ? (k + 1) : ''));
        var select = AbilityCard.select('wiz-ability-' + k, abilityCatalog);
        label.setAttribute('for', select.id);
        select.value = p.abilities[k] || '';
        select.addEventListener('change', function () { p.abilities[k] = select.value; error.textContent = ''; sync(); });
        slot.appendChild(label);
        slot.appendChild(select);
        slot.appendChild(el('div', 'skill-card empty'));
        abilityBox.appendChild(slot);
        selects.push(select);
      })(k);
      sync();
    }
    function refresh() {
      var left = budget - spentOf(p);
      if (importing()) remaining.textContent = number(spentOf(p) + p.spare) + ' SP in all, ' + number(spentOf(p)) + ' of it allocated';
      else remaining.textContent = left + ' of ' + budget + ' SP left to allocate';
      remaining.classList.toggle('done', importing() || left === 0);
      rows.forEach(function (r) { r.show(); });
      stats.forEach(function (b, i) { b.show(p.sp[ladders[i].key]); });
      renderAbilities();
      updateNext();
    }
    body.appendChild(el('h3', 'alloc-head', 'Allocate SP'));
    body.appendChild(remaining);
    rows.forEach(function (r) { body.appendChild(r); });
    if (importing()) {
      var spareRow = el('div', 'wiz-share');
      var spareLabel = el('label', null, 'Unallocated SP');
      spareLabel.setAttribute('for', 'wiz-spare');
      var spare = document.createElement('input');
      spare.type = 'number'; spare.id = 'wiz-spare'; spare.min = 0; spare.max = MAX_SPARE; spare.step = STEP; spare.inputMode = 'numeric'; spare.value = p.spare;
      spare.addEventListener('input', function () { p.spare = Math.min(MAX_SPARE, posInt(spare.value)); error.textContent = ''; refresh(); });
      spare.addEventListener('change', function () { spare.value = p.spare; });
      spareRow.appendChild(spareLabel);
      spareRow.appendChild(spare);
      body.appendChild(spareRow);
    }
    body.appendChild(abilityBox);
    refresh();
    nameInput.focus();
  }

  // What the server made of the pasted hangar: idle, checking, error (with a message) or done (with the result).
  var check = { link: '', state: 'idle', message: '', result: null };
  var checkTimer = null;
  var checkSeq = 0;
  var statusBox = null;

  var number = Dom.commas;
  var MAX_SPARE = 10000; // the server's most SP in one amount (maxSPAward)
  // The campaign and how the command starts, as the hangar check and the start take them.
  function commandQuery() {
    var q = 'campaign=' + encodeURIComponent(wiz.dataset.campaign);
    if (asksCommand) q += '&command=' + command;
    if (bsp) q += '&bsp=1';
    if (region) q += '&region=' + encodeURIComponent(region);
    if (faction) q += '&faction=' + encodeURIComponent(faction);
    return q;
  }

  // Reads the hangar behind the link and checks it against the campaign's starting conditions. A reply for a link
  // the player has since changed is ignored.
  function runCheck(link) {
    var seq = ++checkSeq;
    fetch('/api/campaign/hangar-check?' + commandQuery() + '&hangar=' + encodeURIComponent(link), {
      credentials: 'same-origin',
      cache: 'no-store'
    }).then(function (res) {
      if (check.link !== link || seq !== checkSeq) return;
      if (!res.ok) {
        return res.text().then(function (t) {
          if (check.link !== link || seq !== checkSeq) return;
          failed(link, t.trim() || 'Could not read your hangar.');
        });
      }
      return res.json().then(function (data) {
        if (check.link !== link || seq !== checkSeq) return;
        // Identical data (the usual case) needs no repaint: only the "Updating" note goes away.
        var same = check.state === 'done' && JSON.stringify(check.result) === JSON.stringify(data);
        check = { link: link, state: 'done', message: '', result: data };
        if (same) { syncNotes(); syncRefresh(); } else { renderCheck(); }
        updateNext();
      });
    }, function () {
      if (check.link !== link || seq !== checkSeq) return;
      failed(link, 'Could not reach the server.');
    });
  }

  // A read failed. If it was a refresh, the result already on screen stays (it is still the latest data we have) and a
  // note says the refresh didn't work; otherwise the error replaces the checking state.
  function failed(link, message) {
    if (check.state === 'done' && check.refreshing) {
      check.refreshing = false;
      check.refreshError = message;
      syncNotes(); syncRefresh();
    } else {
      check = { link: link, state: 'error', message: message, result: null };
      renderCheck();
    }
    updateNext();
  }

  // Called whenever the link changes: once it has the right shape, read the hangar (after a short pause, so typing
  // doesn't send a request per key).
  function scheduleCheck(delay) {
    var link = hangar.trim();
    if (hangarProblem(link)) { clearTimeout(checkTimer); check = { link: '', state: 'idle', message: '', result: null }; renderCheck(); return; }
    // The same link as before (a keystroke that trims back to it, say): whatever is pending or already read stands.
    // Clearing the pending timer here would cancel its read for good.
    if (check.link === link && check.state !== 'idle') { renderCheck(); return; }
    clearTimeout(checkTimer);
    check = { link: link, state: 'checking', message: '', result: null };
    renderCheck();
    checkTimer = setTimeout(function () { runCheck(link); }, delay);
  }

  // Reads the current link again at once. The player edits their hangar in MekBay and comes back, and the link
  // hasn't changed, so nothing else would make the wizard look again.
  function forceCheck() {
    clearTimeout(checkTimer);
    var link = hangar.trim();
    if (hangarProblem(link)) return;
    if (check.link === link && check.state === 'done') {
      // The same hangar again: keep what is shown, and swap it for the new data once it is here.
      check.refreshing = true;
      check.refreshError = '';
      syncNotes();
      syncRefresh();
    } else {
      check = { link: link, state: 'checking', message: '', result: null };
      renderCheck();
    }
    updateNext();
    runCheck(link);
  }

  // The refresh icon inside the link box: enabled once the link has the right shape, spinning while it is read.
  var refreshBtn = null;
  function syncRefresh() {
    if (!refreshBtn) return;
    var reading = check.state === 'checking' || !!check.refreshing;
    refreshBtn.disabled = reading || hangarProblem(hangar.trim()) !== '';
    refreshBtn.classList.toggle('spinning', reading);
  }

  // The small notes on a finished result: "Updating" while it is read again, and why a refresh failed. They are added
  // and removed in place, so the rest of the result is never repainted.
  function syncNotes() {
    if (!statusBox) return;
    var summary = statusBox.querySelector('.hc-summary');
    if (!summary) return;
    var updating = summary.querySelector('.hc-updating');
    if (check.refreshing && !updating) {
      updating = el('span', 'hc-updating');
      updating.setAttribute('role', 'status');
      updating.appendChild(el('span', 'spinner'));
      updating.appendChild(el('span', null, 'Updating\u2026'));
      summary.appendChild(updating);
    } else if (!check.refreshing && updating) {
      updating.remove();
    }
    var note = statusBox.querySelector('.hc-refresh-error');
    if (check.refreshError) {
      if (!note) {
        note = el('p', 'hc-problem hc-refresh-error');
        summary.parentNode.insertBefore(note, summary.nextSibling);
      }
      note.textContent = 'Couldn\u2019t refresh: ' + check.refreshError;
    } else if (note) {
      note.remove();
    }
  }

  function renderCheck() {
    syncRefresh();
    if (!statusBox) return;
    statusBox.textContent = '';
    if (check.state === 'checking') {
      var loading = el('p', 'hc-loading');
      loading.setAttribute('role', 'status');
      loading.appendChild(el('span', 'spinner'));
      loading.appendChild(el('span', null, 'Reading your hangar\u2026'));
      statusBox.appendChild(loading);
    } else if (check.state === 'error') {
      statusBox.appendChild(el('p', 'hc-problem', check.message));
    } else if (check.state === 'done') {
      var r = check.result;
      var summary = el('p', 'hc-summary');
      var mechs = el('span', r.minMechs && r.mechs < r.minMechs ? 'bad' : null);
      var n = importing() ? r.units.length : r.mechs; // an import counts its vehicles and battle armor too
      mechs.appendChild(el('b', null, String(n)));
      mechs.appendChild(document.createTextNode((importing() ? ' unit' : ' mech') + (n === 1 ? '' : 's')));
      summary.appendChild(mechs);
      var bv = el('span', r.maxBV && r.bv > r.maxBV ? 'bad' : null);
      bv.appendChild(el('b', null, number(r.bv)));
      bv.appendChild(document.createTextNode(r.maxBV ? ' of ' + number(r.maxBV) + ' BV' : ' BV'));
      summary.appendChild(bv);
      statusBox.appendChild(summary);
      r.problems.forEach(function (t) { statusBox.appendChild(el('p', 'hc-problem', t)); });
      if (r.units.length) {
        var list = el('ul', 'hc-units');
        r.units.forEach(function (u) {
          var li = el('li');
          li.appendChild(MechRow.build({
            name: u.name, model: u.model, role: u.role, icon: u.icon, tons: u.tons, bv: u.bv,
            gunnery: u.gunnery, piloting: u.piloting, unknown: u.unknown, notMech: !u.mech && !u.unknown
          }));
          list.appendChild(li);
        });
        statusBox.appendChild(list);
      }
      syncNotes();
    }
  }

  function renderHangar() {
    title.textContent = hangarMode === 'build' ? 'Build your force' : 'Link your hangar';
    body.textContent = '';
    if (pilotCount) {
      body.appendChild(el('p', 'muted', 'Your named pilots:'));
      var list = el('div', 'deploy-pilots-list wiz-pilot-cards');
      startingPilots().forEach(function (p) {
        // The levels this pilot's starting SP reaches, in the compact card the Deploy popup uses (pilotcard.js).
        var lv = {};
        ladders.forEach(function (l) { lv[l.key] = reach(l, p.sp[l.key]).level; });
        var card = { name: p.name.trim(), portraitUrl: p.portrait ? '/portraits/' + p.portrait : '', gunnery: lv.gunnery, piloting: lv.piloting, edgeTokens: lv.edge_tokens, abilities: lv.edge_abilities };
        list.appendChild(window.PilotCard ? PilotCard.chip(card, wiz.dataset.firstRank || 'Named pilot') : el('p', null, card.name));
      });
      body.appendChild(list);
    }
    // The two ways to make the hangar, as a segmented switch.
    var modes = el('div', 'wiz-modes');
    modes.setAttribute('role', 'group');
    modes.setAttribute('aria-label', 'How to make your hangar');
    [['build', 'Pick your mechs'], ['link', 'Use a MekBay link']].forEach(function (m) {
      var b = el('button', 'wiz-mode' + (hangarMode === m[0] ? ' active' : ''), m[1]);
      b.type = 'button';
      b.setAttribute('aria-pressed', hangarMode === m[0] ? 'true' : 'false');
      b.addEventListener('click', function () { if (hangarMode !== m[0]) { hangarMode = m[0]; render(); } });
      modes.appendChild(b);
    });
    body.appendChild(modes);
    if (hangarMode === 'build') { renderBuild(); return; }
    statusBox = null;
    body.appendChild(el('p', 'muted', importing() ?
      'Paste the link to your force in MekBay, the one holding all of your units. The site copies it, every unit fully repaired with an unnamed 4/5 crew.' :
      'Paste the link to this campaign\u2019s MekBay hangar, the force holding all of your mechs. We read it to check it meets the starting conditions.'));
    var label = el('label', null, 'MekBay hangar link');
    label.setAttribute('for', 'wiz-hangar');
    var input = document.createElement('input');
    input.id = 'wiz-hangar'; input.className = 'wide'; input.type = 'url'; input.spellcheck = false;
    input.placeholder = 'https://mekbay.com/?instance=\u2026'; input.value = hangar;
    input.addEventListener('input', function () {
      hangar = trimField(input); error.textContent = '';
      scheduleCheck(350);
      syncRefresh();
      updateNext();
    });
    // The link box, with a refresh icon embedded on its right: the player fixes the hangar in MekBay without
    // changing the link, so this reads it again.
    var field = el('div', 'link-field');
    refreshBtn = el('button', 'refresh');
    refreshBtn.type = 'button';
    refreshBtn.title = 'Check the hangar again';
    refreshBtn.setAttribute('aria-label', 'Check the hangar again');
    refreshBtn.innerHTML = Dom.REFRESH_ICON; // a constant, never data
    refreshBtn.addEventListener('click', forceCheck);
    field.appendChild(input);
    field.appendChild(refreshBtn);
    body.appendChild(label);
    body.appendChild(field);
    statusBox = el('div', 'hangar-check');
    statusBox.setAttribute('aria-live', 'polite');
    body.appendChild(statusBox);
    scheduleCheck(0); // a link entered earlier (then Back and forward) is checked again straight away
    input.focus();
  }

  // ---- Build your force: the mechs of the starting hangar, picked from the unit list (unitsearch.js). A result is added each time it is clicked; each picked
  // mech has a remove button. The summary follows the campaign's starting conditions, which the server checks again when the campaign starts.
  function pickCount(id) { return picks.filter(function (u) { return u.unit === id; }).length; }
  function picksBV() { return picks.reduce(function (n, u) { return n + (Number(u.bv) || 0); }, 0); }
  // Under 'Mech Commander a Hot Spots command may start with combat vehicles and battle armor too (the Tanker and Battle Armor options): each fills a place
  // as a 'Mech does, two battle armor units sharing one; the limits count places.
  // An imported command has units of any of those kinds, as many as it likes.
  function mixed() { return importing() || bspOption && !bsp; }
  function places() {
    if (importing() || !mixed()) return picks.length;
    var halves = picks.reduce(function (n, u) { return n + (u.kind === 'battle armor' ? 1 : 2); }, 0);
    return Math.ceil(halves / 2);
  }
  function buildProblem() {
    var n = places(), what = mixed() ? 'units' : 'mechs';
    if (!picks.length) return 'Pick the ' + what + ' of your starting force.';
    if (minMechs && n < minMechs) return 'You need at least ' + minMechs + ' ' + what + ' (you have ' + n + ').';
    if (maxMechs && n > maxMechs) return mixed() ? 'Your force may fill at most ' + maxMechs + ' places (it fills ' + n + '): a \u2019Mech or combat vehicle takes one, two battle armor units share one.' : 'You may start with at most ' + maxMechs + ' mechs (you have ' + n + ').';
    if (maxBV && picksBV() > maxBV) return 'Your force totals ' + number(picksBV()) + ' BV, over the ' + number(maxBV) + ' BV starting limit.';
    if (command === 'veteran') {
      // What only the server knows (which units are outside the faction's): its check of these picks.
      if (vetCheck.key !== picksKey() || !vetCheck.result) return 'Checking your force\u2026';
      if (!vetCheck.result.ok) return vetCheck.result.problems[0];
    }
    return '';
  }
  // A Veteran Command's picks, checked by the server (GET /api/campaign/hangar-check with the units) a moment after they change.
  var vetCheck = { key: '', result: null }, vetTimer = null, vetSeq = 0;
  function picksKey() { return picks.map(function (u) { return u.unit; }).join('|'); }
  function checkPicks() {
    if (command !== 'veteran' || !picks.length) return;
    var key = picksKey();
    if (vetCheck.key === key) return;
    vetCheck = { key: key, result: null };
    clearTimeout(vetTimer);
    var seq = ++vetSeq;
    vetTimer = setTimeout(function () {
      fetch('/api/campaign/hangar-check?' + commandQuery() + '&' + picks.map(function (u) { return 'unit=' + encodeURIComponent(u.unit); }).join('&'), { credentials: 'same-origin', cache: 'no-store' })
        .then(function (res) { return res.ok ? res.json() : res.text().then(function (t) { return { ok: false, problems: [t.trim() || 'Could not check your force.'], units: [] }; }); })
        .then(function (data) {
          if (seq !== vetSeq || vetCheck.key !== key) return;
          vetCheck = { key: key, result: data };
          renderPicks(); updateNext();
        }, function () {
          if (seq !== vetSeq) return;
          vetCheck = { key: key, result: { ok: false, problems: ['Could not reach the server.'], units: [] } };
          updateNext();
        });
    }, 250);
  }
  function renderPicks() {
    if (!picksBox) return;
    picksBox.textContent = '';
    pickSummary.textContent = '';
    var n = places();
    var mechs = el('span', (minMechs && n < minMechs) || (maxMechs && n > maxMechs) ? 'bad' : null);
    mechs.appendChild(el('b', null, String(n)));
    var range = minMechs && maxMechs ? ' (' + minMechs + ' to ' + maxMechs + ')' : minMechs ? ' (at least ' + minMechs + ')' : maxMechs ? ' (at most ' + maxMechs + ')' : '';
    mechs.appendChild(document.createTextNode((importing() ? (n === 1 ? ' unit' : ' units') : mixed() ? (n === 1 ? ' place' : ' places') : n === 1 ? ' mech' : ' mechs') + range));
    pickSummary.appendChild(mechs);
    var bv = el('span', maxBV && picksBV() > maxBV ? 'bad' : null);
    bv.appendChild(el('b', null, number(picksBV())));
    bv.appendChild(document.createTextNode(maxBV ? ' of ' + number(maxBV) + ' BV' : ' BV'));
    pickSummary.appendChild(bv);
    var checked = command === 'veteran' && vetCheck.key === picksKey() && vetCheck.result;
    if (checked && vetCheck.result.maxOpen !== undefined) {
      var open = el('span', vetCheck.result.openUnits > vetCheck.result.maxOpen ? 'bad' : null);
      open.appendChild(el('b', null, String(vetCheck.result.openUnits || 0)));
      open.appendChild(document.createTextNode(' of ' + vetCheck.result.maxOpen + ' from outside your faction\u2019s'));
      pickSummary.appendChild(open);
    }
    if (checked) vetCheck.result.problems.forEach(function (t) { picksBox.appendChild(el('p', 'hc-problem', t)); });
    checkPicks();
    if (!picks.length) picksBox.appendChild(el('p', 'muted purchase-empty', importing() ? 'No units yet. Search above and click a unit to add it to your force.' : 'No mechs yet. Search above and click a mech to add it to your force.'));
    picks.forEach(function (u, i) {
      var row = MechRow.withoutPilot(u);
      row.picked = true;
      if (checked && vetCheck.result.units[i] && vetCheck.result.units[i].open) row.badge = 'Outside faction';
      row.actions = [{ icon: '\u00d7', label: 'Remove', title: 'Remove from your force', onClick: function () { picks.splice(i, 1); renderPicks(); unitSearch.repaint(); updateNext(); } }];
      picksBox.appendChild(MechRow.build(row));
    });
  }
  function renderBuild() {
    var limits = [];
    if (command === 'veteran') limits.push('at most ' + maxMechs + ' units, ' + veteran.openUnits + ' of them from outside your faction\u2019s and no more than ' + veteran.mostOfADesign + ' of a design');
    else if (minMechs && maxMechs && mixed()) limits.push(minMechs + ' to ' + maxMechs + ' \u2019Mechs, combat vehicles in a \u2019Mech\u2019s place or two battle armor units in one');
    else if (minMechs && maxMechs) limits.push(minMechs + ' to ' + maxMechs + ' mechs');
    else if (minMechs) limits.push('at least ' + minMechs + ' mechs');
    else if (maxMechs) limits.push('at most ' + maxMechs + ' mechs');
    if (maxBV) limits.push('up to ' + number(maxBV) + ' BV in all');
    body.appendChild(el('p', 'muted', 'Pick the ' + (mixed() ? 'units' : 'mechs') + (importing() ? ' your force has, any number of them' : ' of your starting force') + (limits.length ? ': ' + limits.join(', ') : '') + '. Click a ' + (mixed() ? 'unit' : 'mech') + ' to add it, and again to add another of it; right-click it to take one off. Each starts fully repaired, with an unnamed 4/5 ' + (mixed() ? 'crew' : 'pilot') + '.'));
    unitSearch = UnitSearch.create({
      campaign: wiz.dataset.campaign, faction: searchFilter().faction, era: searchFilter().era, idPrefix: 'wiz-units', units: mixed(),
      onChange: function () { search = unitSearch.state(); saveState(); },
      decorate: function (row, u) {
        var n = pickCount(u.unit); if (n) { row.picked = true; row.badge = n === 1 ? 'In force' : n + ' in force'; }
        // Greyed when adding it would take the force over the starting BV.
        if (maxBV && picksBV() + (Number(u.bv) || 0) > maxBV) row.tooDear = 'Adding it would take your force to ' + number(picksBV() + (Number(u.bv) || 0)) + ' BV, over the ' + number(maxBV) + ' BV starting limit.';
      },
      onPick: function (u) { picks.push(u); renderPicks(); unitSearch.repaint(); updateNext(); },
      // A right-click takes one of that mech back off (the last one picked), down to none.
      onUnpick: function (u) {
        for (var i = picks.length - 1; i >= 0; i--) if (picks[i].unit === u.unit) { picks.splice(i, 1); break; }
        renderPicks(); unitSearch.repaint(); updateNext();
      }
    });
    body.appendChild(unitSearch.element);
    if (search.query || search.all) unitSearch.set(search.query, search.all); // the search as it was left (Back and forward, or a reload)
    body.appendChild(el('p', 'purchase-staged-head', 'Your force'));
    pickSummary = el('p', 'hc-summary');
    body.appendChild(pickSummary);
    picksBox = el('div', 'mech-list purchase-staged');
    body.appendChild(picksBox);
    renderPicks();
    unitSearch.focus();
  }

  function render() {
    error.textContent = '';
    if (step === 0) renderForceStep(); else if (step === regionStep) renderRegionStep(); else if (step === factionStep) renderFactionStep(); else if (step === commandStep) renderCommandStep(); else if (step === playersStep) renderPlayersStep(); else if (step === standingStep) renderStandingStep(); else if (step === doneStep) renderDoneStep(); else if (step - lead < pilotCount) renderPilot(step - lead); else renderHangar();
    showCount();
    back.hidden = step === 0;
    next.textContent = step === total - 1 ? 'Start campaign' : 'Next';
    updateNext();
  }

  function showCount() {
    count.textContent = 'Step ' + (step + 1) + ' of ' + total;
    bar.style.width = ((step + 1) / total * 100) + '%';
    progress.setAttribute('aria-valuemax', total);
    progress.setAttribute('aria-valuenow', step + 1);
  }

  // Next stays disabled until everything this step needs has been decided, and the line beside it says what is
  // still missing, so a dimmed button is never a mystery.
  function updateNext() {
    var missing = problem();
    next.disabled = busy || missing !== '';
    // Once the hangar has been read, the status box right above already spells out what is wrong, so the hint stays
    // quiet there (the reason is still the button's tooltip).
    var spelledOut = step >= lead + pilotCount && (hangarMode === 'build' ? picks.length > 0 : check.link === hangar.trim() && (check.state === 'done' || check.state === 'error'));
    hint.textContent = busy || spelledOut ? '' : missing;
    if (missing) next.title = missing; else next.removeAttribute('title');
    saveState(); // every change to the wizard's state ends here, so the URL follows it
  }

  // The problem with the current step, or ''.
  function problem() { return problemAt(step); }
  function problemAt(step) {
    if (step === 0) return forceName.trim() ? '' : 'Name your force.';
    if (step === regionStep) return !region ? 'Choose where your command starts.' : startSystems.length && !system ? 'Choose the hiring hall your command starts at.' : '';
    if (step === factionStep) return faction && factionOffered() ? '' : 'Choose your faction, or Custom.';
    if (step === commandStep) return command ? '' : 'Choose the kind of command.';
    if (step === playersStep || step === doneStep) return '';
    if (step === standingStep) return standingProblem();
    if (step >= lead + pilotCount && hangarMode === 'build') return buildProblem();
    if (step >= lead + pilotCount) {
      var bad = hangarProblem(hangar);
      if (bad) return bad;
      if (check.link !== hangar.trim() || check.state === 'checking' || check.state === 'idle') return 'Checking your hangar\u2026';
      if (check.state === 'error') return check.message;
      if (!check.result.ok) return check.result.problems[0];
      return '';
    }
    var p = pilots[step - lead], name = p.name.trim();
    if (!name) return 'Name your pilot.';
    var clash = startingPilots().some(function (o, j) { return j !== step - lead && o.name.trim().toLowerCase() === name.toLowerCase(); });
    if (clash) return 'Two of your pilots can’t share a name.';
    var share = shareProblem(step - lead);
    if (share) return share;
    var budget = budgetOf(step - lead), left = budget - spentOf(p);
    if (!importing() && left !== 0) return 'Allocate all ' + budget + ' SP before moving on (' + left + ' left).';
    var open = p.abilities.filter(function (a) { return !a; }).length;
    if (open) return 'Choose ' + (open === 1 ? 'your pilot’s Edge ability' : 'all ' + p.abilities.length + ' Edge abilities') + ' before moving on.';
    return '';
  }

  function submit() {
    var parts = ['campaign=' + encodeURIComponent(wiz.dataset.campaign), 'force_name=' + encodeURIComponent(forceName.trim()), 'players=' + players];
    if (asksCommand) parts.push('command=' + command);
    if (importing()) {
      ['scale', 'reputation', 'warchest', 'month', 'pilots'].forEach(function (k) { parts.push(k + '=' + encodeURIComponent(standing[k].trim())); });
      doneSpots.forEach(function (id) { parts.push('done=' + encodeURIComponent(id)); });
    }
    if (handicap) parts.push('handicap=1');
    if (bsp) parts.push('bsp=1');
    if (collection) parts.push('collection=' + encodeURIComponent(collection));
    if (region) parts.push('region=' + encodeURIComponent(region));
    if (system) parts.push('system=' + encodeURIComponent(system));
    if (jumps) parts.push('jumps=1');
    if (faction) parts.push('faction=' + encodeURIComponent(faction));
    if (hangarMode === 'build') picks.forEach(function (u) { parts.push('unit=' + encodeURIComponent(u.unit)); });
    else parts.push('hangar=' + encodeURIComponent(canonicalHangar(hangar) || hangar.trim()));
    startingPilots().forEach(function (p, idx) {
      parts.push('pilot' + idx + '_name=' + encodeURIComponent(p.name.trim()));
      if (p.portrait) parts.push('pilot' + idx + '_portrait=' + encodeURIComponent(p.portrait));
      ladders.forEach(function (l) { parts.push('pilot' + idx + '_' + l.key + '=' + p.sp[l.key]); });
      if (importing() && p.spare) parts.push('pilot' + idx + '_unallocated=' + p.spare);
      p.abilities.forEach(function (a) { parts.push('pilot' + idx + '_ability=' + encodeURIComponent(a)); });
    });
    busy = true;
    updateNext();
    post(parts.join('&')).then(function (res) {
      // The new force's page (the response's Location); cleared first: the close event comes after the navigation starts.
      if (res.ok) { started = true; clearState(); location.href = res.headers.get('Location') || location.href; return; }
      busy = false;
      updateNext();
      return res.text().then(function (t) { error.textContent = t.trim() || 'Could not start the campaign.'; });
    }, function () { busy = false; updateNext(); error.textContent = 'Could not reach the server.'; });
  }

  document.getElementById('wiz-form').addEventListener('submit', function (e) {
    e.preventDefault();
    var bad = problem();
    if (bad) { error.textContent = bad; return; }
    if (step < total - 1) { step++; render(); } else { submit(); }
  });
  back.addEventListener('click', function () { if (step > 0) { step--; render(); } });
  document.getElementById('wiz-cancel').addEventListener('click', function () { wiz.close(); });
  wizOpen.addEventListener('click', function () { step = 0; wiz.showModal(); render(); });
  wiz.addEventListener('close', function () { restoring = false; clearState(); });
  function comingBack() {
    var failing = check.state === 'error' || (check.state === 'done' && !check.result.ok && !check.refreshing);
    if (wiz.hasAttribute('open') && step >= lead + pilotCount && hangarMode === 'link' && failing) forceCheck();
  }
  window.addEventListener('focus', comingBack);
  document.addEventListener('visibilitychange', function () { if (!document.hidden) comingBack(); });

  // ---- The wizard in the URL (#start=...)
  // { v: 1, s: step, f: force name, n: players, c: a Hot Spots command's kind ('standard', 'veteran' or 'import'), st: an import's standing
  // [Scale, Reputation, warchest, month, named pilots] and ds: the hot spots it has done, hc: 1 when it plays with the handicap rule, r: its region, tj: 1 when it tracks jumps, sy: the system it starts at, fa: its faction, ar: 1 when it offers both books' backgrounds, p: [{ n: name, i: portrait, a: [SP per ladder, in the ladders' order], e: [Edge abilities], h: a Veteran's pilot's share, x: an imported pilot's unallocated SP }], m: 'b' (build) or
  // 'l' (link), u: [[unit ID, how many], ...] (the picks in order, runs of one ID counted), l: the link, q: the search's query, all: 1 when the faction box is
  // unticked }.
  function encode(o) { return btoa(unescape(encodeURIComponent(JSON.stringify(o)))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, ''); }
  function decode(t) {
    try {
      var b = t.replace(/-/g, '+').replace(/_/g, '/');
      var d = JSON.parse(decodeURIComponent(escape(atob(b + '==='.slice((b.length + 3) % 4)))));
      return d && typeof d === 'object' && d.v === 1 ? d : null;
    } catch (e) {
      return null;
    }
  }
  function snapshot() {
    var o = { v: 1, s: step, f: forceName, n: players };
    if (asksCommand && command) o.c = command;
    if (importing()) {
      o.st = [standing.scale, standing.reputation, standing.warchest, standing.month, standing.pilots];
      if (doneSpots.length) o.ds = doneSpots;
    }
    if (handicap) o.hc = 1;
    if (bsp) o.bs = 1;
    if (collection) o.co = collection;
    if (asksRegion && region) o.r = region;
    if (jumps) o.tj = 1;
    if (system) o.sy = system;
    if (asksFaction && faction) o.fa = faction;
    if (anyRegion) o.ar = 1;
    o.p = pilots.slice(0, Math.max(pilotCount, basePilots, veteran ? veteran.namedPilots : 0)).map(function (p) {
      var o = { n: p.name, i: p.portrait, a: ladders.map(function (l) { return p.sp[l.key]; }), e: p.abilities };
      if (p.share) o.h = p.share;
      if (p.spare) o.x = p.spare;
      return o;
    });
    o.m = hangarMode === 'build' ? 'b' : 'l';
    if (picks.length) {
      o.u = [];
      picks.forEach(function (u) {
        var last = o.u[o.u.length - 1];
        if (last && last[0] === u.unit) last[1]++; else o.u.push([u.unit, 1]);
      });
    }
    if (hangar) o.l = hangar;
    if (search.query) o.q = search.query;
    if (search.all) o.all = 1;
    return o;
  }
  // The URL follows the open wizard; only closing it (or starting the campaign) takes it out, so a render while the wizard is closed leaves the fragment alone.
  function saveState() {
    if (restoring || started || !wiz.open || !window.history || !history.replaceState) return;
    var hash = FRAGMENT + encode(snapshot());
    if (location.hash !== hash) history.replaceState(history.state, '', location.pathname + location.search + hash);
  }

  function str(v, max) { return typeof v === 'string' ? v.slice(0, max) : ''; }
  function posInt(v) { var n = Number(v); return isFinite(n) && n > 0 ? Math.floor(n) : 0; }
  // Puts the wizard's state from the URL back, keeping only what still holds: names cut to their boxes' lengths, portraits that exist and no other pilot has,
  // allocations within the budget (each column taken as the allocator would), Edge abilities that exist, once each, as many as the allocation earns, and the
  // player count within the campaign's range. The step is capped at the first one still missing something, as its Next button would have been.
  function restore(d) {
    forceName = str(d.f, 40);
    players = Math.max(minPlayers, Math.min(maxPlayers, parseInt(d.n, 10) || minPlayers));
    if (asksCommand) command = d.c === 'standard' || (d.c === 'veteran' && veteran) || (d.c === 'import' && hotSpots) ? d.c : '';
    if (importing()) {
      var st = Array.isArray(d.st) ? d.st : [];
      ['scale', 'reputation', 'warchest', 'month', 'pilots'].forEach(function (k, i) { if (typeof st[i] === 'string') standing[k] = str(st[i], 12); });
      doneSpots = hotSpots.map(function (h) { return h.id; }).filter(function (id) { return Array.isArray(d.ds) && d.ds.indexOf(id) >= 0; });
    }
    handicap = handicapOption && !!d.hc;
    bsp = bspOption && !!d.bs;
    collection = asksCommand && typeof d.co === 'string' ? d.co : '';
    if (asksRegion) region = regions.indexOf(d.r) >= 0 ? d.r : '';
    jumps = startSystems.length > 0 && !!d.tj;
    system = regionSystems().some(function (s) { return s.system === d.sy; }) ? d.sy : '';
    anyRegion = !!d.ar;
    if (asksFaction) faction = d.fa === 'Custom' || factions.some(function (f) { return f.name === d.fa; }) ? d.fa : '';
    var saved = Array.isArray(d.p) ? d.p : [];
    var exists = {}, claimed = {};
    portraits.forEach(function (q) { exists[q.file] = true; });
    pilots.forEach(function (p, i) {
      var s = saved[i] && typeof saved[i] === 'object' ? saved[i] : {};
      p.name = str(s.n, 30);
      var file = str(s.i, 200);
      if (exists[file] && !claimed[file]) { p.portrait = file; claimed[file] = true; } else { p.portrait = ''; }
      p.share = posInt(s.h);
      p.spare = Math.min(MAX_SPARE, posInt(s.x));
    });
    applyCommand(); // the command's pilots and their shares, before their allocations are taken within them
    pilots.forEach(function (p, i) {
      var s = saved[i] && typeof saved[i] === 'object' ? saved[i] : {};
      var a = Array.isArray(s.a) ? s.a : [], budget = i < pilotCount ? budgetOf(i) : baseBudget;
      ladders.forEach(function (l) { p.sp[l.key] = 0; });
      ladders.forEach(function (l, j) { p.sp[l.key] = Math.min(posInt(a[j]), importing() ? l.rows[l.rows.length - 1].sp : Math.max(0, budget - spentOf(p))); });
      var slots = abilitySlots(p), seen = {};
      p.abilities = (Array.isArray(s.e) ? s.e : []).filter(function (id) {
        if (typeof id !== 'string' || !abilityCatalog.some(function (c) { return c.id === id; }) || seen[id]) return false;
        seen[id] = true;
        return true;
      }).slice(0, slots);
      while (p.abilities.length < slots) p.abilities.push('');
    });
    // A pilot left without a portrait (none saved, or one gone or taken) gets a random one nobody has.
    pilots.forEach(function (p) {
      if (p.portrait) return;
      var free = portraits.filter(function (q) { return !claimed[q.file]; });
      if (free.length) { p.portrait = free[Math.floor(Math.random() * free.length)].file; claimed[p.portrait] = true; }
    });
    hangarMode = d.m === 'l' ? 'link' : 'build';
    hangar = str(d.l, 500);
    search = { query: str(d.q, 100), all: !!d.all };
    var want = Math.min(parseInt(d.s, 10) || 0, total - 1);
    step = 0;
    while (step < want && !problemAt(step)) step++;
  }

  // The picks from the URL: each ID looked up once (twenty at a time, GET /api/units' limit), then put back in their order with their counts. A unit no
  // longer known is left out, and no more than the server's 40 mechs (an import's 200 units) are taken.
  var LOOKUP = 20;
  function restorePicks(runs) {
    var MAX_PICKS = importing() ? 200 : 40;
    var wanted = [], ids = [], seen = {}, n = 0;
    (Array.isArray(runs) ? runs : []).forEach(function (r) {
      if (!Array.isArray(r) || typeof r[0] !== 'string' || !r[0] || n >= MAX_PICKS) return;
      var c = Math.min(posInt(r[1]) || 1, MAX_PICKS - n);
      n += c;
      wanted.push([r[0], c]);
      if (!seen[r[0]]) { seen[r[0]] = true; ids.push(r[0]); }
    });
    if (!ids.length) return Promise.resolve();
    var batches = [];
    for (var i = 0; i < ids.length; i += LOOKUP) batches.push(ids.slice(i, i + LOOKUP));
    return Promise.all(batches.map(function (b) {
      return fetch('/api/units?ids=' + encodeURIComponent(b.join(',')), { credentials: 'same-origin' }).then(function (res) { return res.ok ? res.json() : { units: [] }; });
    })).then(function (replies) {
      var known = {};
      replies.forEach(function (data) { (data.units || []).forEach(function (u) { known[u.unit] = u; }); });
      picks = [];
      wanted.forEach(function (w) { if (known[w[0]]) for (var k = 0; k < w[1]; k++) picks.push(known[w[0]]); });
    });
  }

  // A reload (or a bookmark) with the wizard in the URL opens it where the player was. A picker or popover open then, and the scroll, are not kept.
  (function () {
    if (location.hash.indexOf(FRAGMENT) !== 0) return;
    var saved = decode(location.hash.slice(FRAGMENT.length));
    if (!saved || wizOpen.disabled) { clearState(); return; }
    restore(saved);
    restoring = true;
    wiz.showModal();
    render();
    var done = function () {
      if (!restoring) return; // closed while the picks were looked up
      restoring = false;
      if (step >= lead + pilotCount && hangarMode === 'build') { renderPicks(); unitSearch.repaint(); }
      updateNext();
    };
    restorePicks(saved.u).then(done, done);
  })();
})();
