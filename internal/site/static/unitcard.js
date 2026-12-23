// A unit's hover card, the same everywhere: a scenario's unit links (unitlinks.js) and the overview's unit icons (forcesummary.js). The server sends the
// card's data (catalog.CardFor in internal/catalog/card.go); this builds it. Names are inserted as text, never HTML.
//
//   UnitCard.build(card, extra) -> HTMLElement
//     card:  the unit's catalog card (name, model, icon, role, class, ..., weapons), with gunnery/piloting/skillBV when skills were written beside it
//     extra: optional { status: HTMLElement placed under the name (e.g. the condition pills), pilot: the pilot's name, crew: { gunnery, piloting } }
//
//   UnitCard.unknown(name) -> the card of a unit the catalog doesn't know
//   UnitCard.forUnit(view) -> the card of a hangar unit (a unit view from the server, with `card`), its condition pills under the name
(function () {
  var el = Dom.el;
  var commas = Dom.commas;

  // MekBay's weapon types, with its colours and icons (static/weapon-*.svg, see weapon-icons-NOTICE.txt).
  var WEAPON_TYPES = [
    { key: 'ballistic', label: 'Ballistic', color: '#9482B4' },
    { key: 'energy', label: 'Energy', color: '#6082F6' },
    { key: 'missile', label: 'Missile', color: '#86C86E' },
  ];

  // The crew's skills, as the unit rows show them (mechrow.js): a yellow chip with a person, "4/5".
  var CREW = '<svg viewBox="3 3 18 18" aria-hidden="true"><circle cx="12" cy="7.5" r="4.5"/><path d="M3 21a9 7 0 0 1 18 0z"/></svg>';
  function crewChip(crew) {
    var c = el('span', 'mr-chip crew tip-crew');
    c.appendChild(el('span', null, crew.gunnery + '/' + crew.piloting));
    var ico = el('span', 'mr-ico');
    ico.innerHTML = CREW; // a constant, never data
    c.appendChild(ico);
    c.title = 'Crew: Gunnery ' + crew.gunnery + ', Piloting ' + crew.piloting;
    return c;
  }

  function head(name, model, icon, bv, crew) {
    var h = el('div', 'tip-head');
    if (icon) {
      var img = document.createElement('img');
      img.src = icon; img.alt = ''; img.width = 42; img.height = 36;
      h.appendChild(img);
    }
    var names = el('div');
    names.appendChild(el('b', null, name));
    if (model) names.appendChild(el('span', 'tip-model', model));
    h.appendChild(names);
    // Top right: the crew's Gunnery/Piloting as the row's chip, when known, then the unit's BV ("BV: 2,663", at the crew's skills when they aren't the
    // standard 4/5, the chip beside it saying which).
    var right = el('span', 'tip-right');
    if (crew) right.appendChild(crewChip(crew));
    if (bv) right.appendChild(el('span', 'tip-bv', bv));
    if (right.firstChild) h.appendChild(right);
    return h;
  }

  // The weapon type bar: how many ballistic, energy and missile weapons the mech mounts, each an icon on its colour and a count (dimmed at zero).
  function weaponBar(w) {
    var bar = el('div', 'weapon-types');
    WEAPON_TYPES.forEach(function (t) {
      var n = w[t.key] || 0;
      var chip = el('span', 'weapon-type' + (n ? '' : ' none'));
      chip.style.setProperty('--wt', t.color);
      chip.title = n + ' ' + t.label.toLowerCase() + (n === 1 ? ' weapon' : ' weapons');
      chip.setAttribute('aria-label', chip.title);
      var ico = el('span', 'weapon-type-icon');
      var img = document.createElement('img');
      img.src = '/static/weapon-' + t.key + '.svg'; img.alt = '';
      ico.appendChild(img);
      chip.appendChild(ico);
      chip.appendChild(el('span', 'weapon-type-count', String(n)));
      bar.appendChild(chip);
    });
    return bar;
  }

  function build(u, extra) {
    extra = extra || {};
    var box = el('div', 'unit-card');
    var skilled = (u.gunnery || u.piloting) && !(u.gunnery === 4 && u.piloting === 5);
    var crew = extra.crew || ((u.gunnery || u.piloting) ? { gunnery: u.gunnery, piloting: u.piloting } : null);
    box.appendChild(head(u.name, u.model, u.icon, skilled && u.skillBV ? 'BV: ' + commas(u.skillBV) : 'BV: ' + commas(u.bv), crew));
    if (extra.status) box.appendChild(extra.status);
    // Two columns: what the unit is on the left, how it is built on the right (a unit without construction figures, neither a mech nor a combat vehicle, has only the first).
    var cols = el('div', 'unit-card-cols');
    function column() { var c = el('div', 'unit-card-col'); var dl = el('dl', 'tip-facts'); c.appendChild(dl); cols.appendChild(c); return dl; }
    function fact(dl, k, v) { dl.appendChild(el('dt', null, k)); dl.appendChild(el('dd', null, v)); }
    var about = column();
    if (u.role) fact(about, 'Role', u.role);
    fact(about, 'Class', [u.class, u.omni ? 'OmniMech' : ''].filter(Boolean).join(' · '));
    fact(about, 'Tonnage', String(u.tons));
    if (u.tech) fact(about, 'Tech', u.tech);
    if (u.engine) fact(about, 'Engine', u.engine);
    if (u.armorType) fact(about, 'Armor type', u.armorType);
    if (u.structureType) fact(about, 'Structure type', u.structureType);
    // The heading carries the BV (at the pilot's skills when they were given); the base BV stays in the list, which also keeps the two columns level.
    fact(about, 'Base BV', commas(u.bv));
    if (extra.pilot) fact(about, 'Pilot', extra.pilot);
    if (u.armor || u.structure) {
      var build = column();
      fact(build, 'Armor', String(u.armor));
      fact(build, 'Structure', String(u.structure));
      if (u.heat) fact(build, 'Heat', String(u.heat));
      if (u.dissipation) fact(build, 'Dissipation', String(u.dissipation));
      if (u.vehicle) fact(build, u.jump ? 'Cruise/Flank/Jump' : 'Cruise/Flank', u.walk + ' / ' + u.run + (u.jump ? ' / ' + u.jump : ''));
      else fact(build, 'Walk/Run/Jump', u.walk + ' / ' + u.run + ' / ' + (u.jump || 0));
      if (u.firepower) fact(build, 'Firepower', String(u.firepower));
      // How far its weapons reach: the longest of them, and where most of its damage reaches (each weapon's range weighted by its damage, MekBay's
      // "weighted" range), always, so the two columns have the same number of rows; e.g. a Mongrel Prime's ER large laser reaches 25 hexes but most of its damage only 15.
      if (u.maxRange) {
        fact(build, 'Max range', u.maxRange + ' hexes');
        fact(build, 'Effective range', (u.range || u.maxRange) + ' hexes');
      }
      if (u.weapons) build.parentNode.appendChild(weaponBar(u.weapons));
    }
    box.appendChild(cols);
    return box;
  }

  function unknown(name) {
    var box = el('div', 'unit-card');
    box.appendChild(head(name, '', ''));
    var dl = el('dl', 'tip-facts');
    dl.appendChild(el('dt', null, 'Catalog'));
    dl.appendChild(el('dd', null, 'Unknown unit, so its BV is unknown'));
    box.appendChild(dl);
    return box;
  }

  // ---- A hangar unit's card (a unit view from the server, which carries its catalog card as `card`): the unit's state under its name as the same
  // pills the Hangar rows use (the worst condition, and a separate Ammo expended pill; needs mechrow.js), and its pilot if it has one.
  function status(u) {
    var cond = !u.unknown && u.condition && typeof MechRow !== 'undefined' ? MechRow.CONDITIONS[u.condition] : null;
    if (!cond && !u.ammoExpended) {
      if (u.condition === 'truly') return el('span', 'tag bad', 'Truly destroyed');
      if (u.destroyed) return el('span', 'tag bad', 'Destroyed');
      if (u.damaged) return el('span', 'tag', 'Damaged');
      return null;
    }
    var pills = el('div', 'tip-pills');
    if (cond) pills.appendChild(el('span', 'mr-chip ' + cond.cls, cond.label));
    if (u.ammoExpended) pills.appendChild(el('span', 'mr-chip ammo', 'Ammo expended'));
    return pills;
  }
  // An Aces unit's card: its Alpha Strike card as printed (catalog.ASCardFor), but the Critical Hits box, the same on every card. The PV and the role head it
  // as the PV and the role head a unit row.
  function buildAS(c, extra) {
    extra = extra || {};
    var box = el('div', 'unit-card as-card');
    box.appendChild(head(c.name, c.model, c.icon, 'PV: ' + commas(c.pv)));
    if (extra.status) box.appendChild(extra.status);
    function fact(k, v) { var f = el('span', 'as-fact'); f.appendChild(el('span', 'as-k', k)); f.appendChild(el('b', null, v)); return f; }
    var stats = el('div', 'as-row as-stats');
    stats.appendChild(fact('TP', c.tp));
    stats.appendChild(fact('SZ', String(c.sz)));
    stats.appendChild(fact('TMM', String(c.tmm)));
    stats.appendChild(fact('MV', c.mv));
    var line2 = el('div', 'as-row as-stats');
    if (c.role) line2.appendChild(fact('Role', c.role));
    line2.appendChild(fact('Skill', String(extra.skill != null ? extra.skill : 4)));
    box.appendChild(stats);
    box.appendChild(line2);
    // Damage at short, medium and long range (and extreme, for a card that uses it), with each range's to-hit modifier.
    var dmg = el('div', 'as-row as-damage');
    dmg.appendChild(el('span', 'as-side', 'Damage'));
    [['S', '+0'], ['M', '+2'], ['L', '+4'], ['E', '+6']].forEach(function (r, i) {
      if (i === 3 && !c.usesE) return;
      var cell = el('span', 'as-range');
      cell.appendChild(el('span', 'as-k', r[0] + ' (' + r[1] + ')'));
      cell.appendChild(el('b', null, (c.dmg && c.dmg[i]) || '0'));
      dmg.appendChild(cell);
    });
    box.appendChild(dmg);
    var heat = el('div', 'as-row as-heat');
    heat.appendChild(fact('OV', String(c.ov)));
    var scale = el('span', 'as-scale');
    scale.appendChild(el('span', 'as-k', 'Heat scale'));
    ['1', '2', '3', 'S'].forEach(function (h) { scale.appendChild(el('span', 'as-heat-box', h)); });
    heat.appendChild(scale);
    box.appendChild(heat);
    // Armor and structure as the card's pips.
    var track = el('div', 'as-row as-track');
    [['A', c.armor, 'armor'], ['S', c.structure, 'structure']].forEach(function (t) {
      var line = el('div', 'as-pips ' + t[2]);
      line.appendChild(el('span', 'as-k', t[0] + ':'));
      var pips = el('span', 'as-pip-row');
      pips.setAttribute('aria-label', t[1] + ' ' + t[2]);
      for (var i = 0; i < t[1]; i++) pips.appendChild(el('span', 'as-pip'));
      line.appendChild(pips);
      line.appendChild(el('span', 'as-count', String(t[1])));
      track.appendChild(line);
    });
    box.appendChild(track);
    var special = el('div', 'as-row as-special');
    special.appendChild(el('span', 'as-k', 'Special:'));
    // Each special a chip, as a unit row's PV and SZ are.
    var chips = el('span', 'as-special-chips');
    if (c.specials && c.specials.length) c.specials.forEach(function (sp) { chips.appendChild(el('span', 'mr-chip', sp)); });
    else chips.appendChild(el('span', 'muted', '\u2014'));
    special.appendChild(chips);
    box.appendChild(special);
    return box;
  }

  function forUnit(u) {
    if (u.asCard) return buildAS(u.asCard, { status: status(u) });
    if (u.unknown || !u.card) return unknown(u.name);
    var crew = (u.gunnery || u.piloting) ? { gunnery: u.gunnery, piloting: u.piloting } : null;
    return build(u.card, { status: status(u), pilot: u.pilot, crew: crew });
  }

  window.UnitCard = { build: build, buildAS: buildAS, unknown: unknown, forUnit: forUnit };
})();
