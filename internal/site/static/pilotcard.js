// The pilot hover card, shared by the overviews (hovering a pilot in the force) and the Deploy popup (hovering a pilot in the tray or a slot): the Manage page's
// pilot card in full, without its buttons (Classic's four stat boxes, an Aces pilot's three), with the Edge abilities they have chosen, MVPs and status. It is an
// interactive card, so the pointer can move onto it, and an ability chip inside it shows that ability's card (abilitycard.js). mechrow.js (which owns the
// floating card) and abilitycard.js must load first. Text is inserted as text, never HTML.
//
//   PilotCard.build(p)         the card's content
//   PilotCard.attach(node, p)  shows it after half a second of hovering node (or at once on keyboard focus)
//   PilotCard.chip(p, sub)     the compact card (portrait, name, a line under it, and the GUN/PIL/EDGE/ABIL strip) the Deploy popup's tray and slots and
//                              the start wizard use; p needs only name, portraitUrl and the levels gunnery, piloting, edgeTokens, abilities (or, with
//                              p.stats as [[key, short label, name], ...], those levels instead: an Aces pilot's skill, edgeTokens, abilities)
//   PilotCard.top(p, sub), PilotCard.strip(p), PilotCard.summary(p)  its parts, and the four levels as a sentence (for an aria-label)
//
// p is { name, rank, portraitUrl, earned, columns: [{ label, level, sp, hasNext, nextAt, nextLvl, percent }], learned: [{ id, name }] }, as Page.PilotsJSON sends it.
(function () {
  var el = Dom.el;

  // One of the Manage page's stat boxes (Dom.statBox, the same as the SP allocator's): the level, the next level, SP progress and its bar.
  function statBox(c) {
    var box = Dom.statBox(c.label);
    box.show(c.level, c.hasNext ? { level: c.nextLvl, text: c.sp + '/' + c.nextAt + ' SP', percent: c.percent || 0 } : null, c.percent || 0);
    return box;
  }

  // The card is the Manage page's pilot card (manage.html, aces.js), drawn with its classes so it looks the same, without its buttons: the portrait over the
  // rank (or an Aces pilot's type), the name and SP earned, a stat box per column, the Abilities row, then MVP and Status.
  function build(p) {
    var card = el('div', 'pilot-card aligned pilot-tip-card');
    var side = el('div', 'pilot-side');
    var face = el('span', 'portrait-btn');
    var img = document.createElement('img');
    img.src = p.portraitUrl; img.alt = ''; img.width = 96; img.height = 96;
    face.appendChild(img);
    if (p.wounded) Dom.portraitFate(face, 'wounded');
    side.appendChild(face);
    var rank = p.rank || p.typeName;
    if (rank) side.appendChild(el('span', 'rank-label', rank));
    card.appendChild(side);
    var main = el('div', 'pilot-main');
    var head = el('div', 'pilot-head');
    head.appendChild(el('h3', null, p.name));
    var sp = el('span', 'pilot-stat', 'SP earned ');
    sp.appendChild(el('b', null, Dom.commas(p.earned || 0)));
    head.appendChild(sp);
    main.appendChild(head);
    var cols = p.columns || [];
    var boxes = el('div', 'stat-boxes');
    boxes.style.gridTemplateColumns = 'repeat(' + cols.length + ', 5.6rem)';
    cols.forEach(function (c) { boxes.appendChild(statBox(c)); });
    main.appendChild(boxes);
    var skills = el('div', 'edge-skills edge-row');
    skills.appendChild(el('span', 'edge-skills-label', 'Abilities'));
    if ((p.learned || []).length) {
      p.learned.forEach(function (a) {
        var chip = el('span', 'skill-chip', a.name);
        chip.tabIndex = 0;
        if (typeof AbilityCard !== 'undefined') AbilityCard.attach(chip, a.id); // hovering one shows the ability card, on top of this card
        skills.appendChild(chip);
      });
    } else {
      skills.appendChild(el('span', 'edge-none', 'None'));
    }
    main.appendChild(skills);
    var badges = el('div', 'pilot-badges');
    var mvp = el('div', 'pilot-mvp pilot-badge');
    mvp.appendChild(el('span', 'pilot-mvp-label', 'MVP'));
    mvp.appendChild(el('span', 'pilot-mvp-value', String(p.mvps || 0)));
    badges.appendChild(mvp);
    var status = el('div', 'pilot-badge pilot-status' + (p.wounded ? ' wounded' : ''));
    status.appendChild(el('span', 'pilot-mvp-label', 'Status'));
    status.appendChild(el('span', 'pilot-status-value', p.wounded ? 'Wounded' : 'Healthy'));
    badges.appendChild(status);
    main.appendChild(badges);
    card.appendChild(main);
    return card;
  }

  function attach(node, p) {
    if (typeof MechRow !== 'undefined' && typeof MechRow.attachTip === 'function') {
      MechRow.attachTip(node, { focusable: false, delay: 500, interactive: true, build: function () { return build(p); } });
    }
  }

  // ---- The compact card: a pilot's four levels in a strip of mini stat boxes (a tiny label over a bold number), under the portrait, name and a line of text.
  // A pilot's own stats (p.stats, the same [key, short label, name] rows) replace these: an Alpha Strike pilot has one Skill instead of Gunnery and Piloting.
  var STATS = [['gunnery', 'GUN', 'Gunnery'], ['piloting', 'PIL', 'Piloting'], ['edgeTokens', 'EDGE', 'Edge tokens'], ['abilities', 'ABIL', 'Edge abilities']];
  function statsOf(p) { return p.stats || STATS; }
  function summary(p) { return statsOf(p).map(function (s) { return s[2] + ' ' + (p[s[0]] || 0); }).join(', '); }
  function strip(p) {
    var box = el('span', 'deploy-stats' + (statsOf(p).length === 3 ? ' three' : ''));
    statsOf(p).forEach(function (s) {
      var cell = el('span', 'deploy-stat');
      cell.appendChild(el('span', 'deploy-stat-label', s[1]));
      cell.appendChild(el('span', 'deploy-stat-value', String(p[s[0]] || 0)));
      box.appendChild(cell);
    });
    return box;
  }
  function top(p, sub) {
    var t = el('span', 'deploy-pilot-top');
    var img = document.createElement('img');
    img.className = 'deploy-portrait';
    img.src = p.portraitUrl; img.alt = ''; img.width = 32; img.height = 32;
    t.appendChild(img);
    var text = el('span', 'deploy-pilot-text');
    text.appendChild(el('b', null, p.name));
    text.appendChild(el('small', null, sub));
    t.appendChild(text);
    return t;
  }
  // The compact card on its own (not a drag source, not a button): a filled slot's look.
  function chip(p, sub) {
    var box = el('div', 'deploy-slot static filled');
    box.appendChild(top(p, sub));
    box.appendChild(strip(p));
    box.setAttribute('aria-label', p.name + ', ' + summary(p));
    return box;
  }

  window.PilotCard = { build: build, attach: attach, chip: chip, top: top, strip: strip, summary: summary };
})();
