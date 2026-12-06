// A force's units as a list of unit rows (MechRow), as an Aces sortie lists its opposing force and a Classic scenario its OpFors, allies and provided mechs:
// each row with its crew's skills and its unit card on hover, the commander marked with MekBay's chevron after the name, and under the row "Commander",
// the pilot and a note (where it deploys), whichever it has. Load mechrow.js and unitcard.js first.
//   ForceList.build(units)   a <ul> of the units ({...unit view, commander, pilot, note})
//   ForceList.fill(root)     replaces every .listed-units box under root (a Classic scenario's lists, from its data-units) with its rows
(function () {
  // MekBay's group commander icon (unit-block.component.html; GPL-3.0-or-later, see NOTICE.md).
  var CHEVRON = '<svg class="commander-icon" viewBox="0 0 21.04 25.94" aria-hidden="true" focusable="false"><g transform="translate(-.02)"><g transform="matrix(.265 0 0 .265 -21.1 0)" fill="currentColor">' +
    '<path d="m79.7 70 39.3-70 40 70.1h-27l-13-22.1-13 22.1z"/><path d="m81.4 97.9 11.3-21.6h52.3l12 21.6z"/></g></g></svg>';

  function build(units) {
    var list = Dom.el('ul', 'mech-list force-list');
    units.forEach(function (u) {
      var li = Dom.el('li', 'force-unit');
      var row = MechRow.build(u);
      if (typeof UnitCard !== 'undefined') MechRow.attachCard(row, function () { return UnitCard.forUnit(u); });
      var name = row.querySelector('.mr-name');
      if (u.commander && name) {
        var mark = Dom.el('span', 'commander-mark');
        mark.innerHTML = CHEVRON; // a constant above, never data
        mark.title = 'Commander';
        name.appendChild(mark);
      }
      li.appendChild(row);
      var parts = [];
      if (u.commander) parts.push(Dom.el('span', 'force-commander', 'Commander'));
      if (u.pilot) parts.push(document.createTextNode(u.pilot));
      if (u.note) parts.push(Dom.el('span', 'force-note', u.note));
      if (parts.length) {
        var meta = Dom.el('span', 'force-meta');
        parts.forEach(function (p, i) {
          if (i) meta.appendChild(document.createTextNode(' · '));
          meta.appendChild(p);
        });
        li.appendChild(meta);
      }
      list.appendChild(li);
    });
    return list;
  }

  function fill(root) {
    if (typeof MechRow === 'undefined') return;
    (root || document).querySelectorAll('.listed-units[data-units]').forEach(function (box) {
      var units;
      try { units = JSON.parse(box.dataset.units); } catch (e) { return; }
      box.replaceChildren(build(units));
    });
  }

  window.ForceList = { build: build, fill: fill };
  fill(document);
})();
