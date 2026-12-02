// A coded Aces campaign's overview (acesoverview.html): hovering one of the force's unit icons shows its unit card (unitcard.js: an Aces unit's Alpha Strike
// card), as the Classic overview's force summary does (forcesummary.js). The units come as data-units, each icon naming its own by data-unit. Its pilots' cards are
// roster.js's. mechrow.js and unitcard.js load first.
(function () {
  var box = document.getElementById('force-units');
  if (!box || typeof MechRow === 'undefined' || typeof UnitCard === 'undefined') return;
  var units = [];
  try { units = JSON.parse(box.dataset.units || '[]') || []; } catch (e) { units = []; }
  box.querySelectorAll('img[data-unit]').forEach(function (img) {
    var u = units[parseInt(img.dataset.unit, 10)];
    if (u) MechRow.attachTip(img, { build: function () { return UnitCard.forUnit(u); } });
  });
})();
