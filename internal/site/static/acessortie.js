// A coded Aces campaign's sortie page (acesbooksortie.html): its Start sortie button opens the Start sortie dialog (mekbay.js), on this sortie.
(function () {
  var launch = document.getElementById('sortie-launch');
  var open = document.getElementById('deploy-open');
  if (launch && open) launch.addEventListener('click', function () { open.click(); });
  // The opposing force the book sets, by deployment (and the units a keyword adds), each group's units under their AI deck ("Deck: Striker"): unit rows
  // (forcelist.js) with their Skill, the commander marked, a named pilot, and its Alpha Strike card on hover.
  document.querySelectorAll('#sortie-opfor .aces-opfor').forEach(function (box) {
    if (typeof ForceList === 'undefined') return;
    var units = [];
    try { units = JSON.parse(box.dataset.units || '[]'); } catch (e) { units = []; }
    var decks = [], byDeck = {};
    units.forEach(function (u) {
      var d = u.deck || '';
      if (!byDeck[d]) { byDeck[d] = []; decks.push(d); }
      byDeck[d].push(u);
    });
    decks.forEach(function (d) {
      if (d) box.appendChild(Dom.el('h4', 'aces-opfor-deck', 'Deck: ' + d));
      box.appendChild(ForceList.build(byDeck[d]));
    });
  });
})();
