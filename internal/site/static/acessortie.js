// A coded Aces campaign's sortie page (acesbooksortie.html): its Start sortie button opens the Start sortie dialog (mekbay.js), on this sortie.
(function () {
  var launch = document.getElementById('sortie-launch');
  var open = document.getElementById('deploy-open');
  if (launch && open) launch.addEventListener('click', function () { open.click(); });
  // The opposing force the book sets, by deployment (and the units a keyword adds), each group's units under their AI deck ("Deck: Striker"): unit rows
  // (MechRow) with their Skill, the commander marked with MekBay's chevron after the name and "Commander" under the row, a named pilot, and its Alpha Strike
  // card on hover.
  // MekBay's group commander icon (unit-block.component.html; GPL-3.0-or-later, see NOTICE.md).
  var CHEVRON = '<svg class="aces-commander-icon" viewBox="0 0 21.04 25.94" aria-hidden="true" focusable="false"><g transform="translate(-.02)"><g transform="matrix(.265 0 0 .265 -21.1 0)" fill="currentColor">' +
    '<path d="m79.7 70 39.3-70 40 70.1h-27l-13-22.1-13 22.1z"/><path d="m81.4 97.9 11.3-21.6h52.3l12 21.6z"/></g></g></svg>';
  document.querySelectorAll('#sortie-opfor .aces-opfor').forEach(function (box) {
    if (typeof MechRow === 'undefined') return;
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
      var list = Dom.el('ul', 'mech-list aces-opfor-list');
      byDeck[d].forEach(function (u) {
        var li = Dom.el('li', 'aces-opfor-unit');
        var row = MechRow.build(u);
        if (typeof UnitCard !== 'undefined') MechRow.attachCard(row, function () { return UnitCard.forUnit(u); });
        var name = row.querySelector('.mr-name');
        if (u.commander && name) {
          var mark = Dom.el('span', 'aces-commander-mark');
          mark.innerHTML = CHEVRON; // a constant above, never data
          mark.title = 'Commander';
          name.appendChild(mark);
        }
        li.appendChild(row);
        if (u.commander || u.pilot) {
          var meta = Dom.el('span', 'aces-opfor-meta');
          if (u.commander) meta.appendChild(Dom.el('span', 'aces-opfor-commander', 'Commander'));
          if (u.commander && u.pilot) meta.appendChild(document.createTextNode(' \u00b7 '));
          if (u.pilot) meta.appendChild(document.createTextNode(u.pilot));
          li.appendChild(meta);
        }
        list.appendChild(li);
      });
      box.appendChild(list);
    });
  });
})();
