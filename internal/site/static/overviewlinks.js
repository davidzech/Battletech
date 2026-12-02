// A force's overview (Classic campaign.html, Aces acesoverview.html): clicking a pilot in the force, or one of its unit icons, opens the Manage page at that
// pilot or unit (data-manage-url + #pilot-<id> / #unit-<id>, which managefocus.js scrolls to). One listener on the overview, so it also covers the icons
// drawn after the page loads (forcesummary.js). Enter or Space on a focused pilot or icon does the same.
(function () {
  var root = document.getElementById('force-overview');
  if (!root || !root.dataset.manageUrl) return;
  root.classList.add('links-to-manage');
  function targetOf(node) {
    var pilot = node.closest && node.closest('[data-pilot-id]');
    if (pilot && root.contains(pilot)) return '#pilot-' + pilot.dataset.pilotId;
    var unit = node.closest && node.closest('img[data-unit-id]');
    if (unit && root.contains(unit)) return '#unit-' + unit.dataset.unitId;
    return '';
  }
  function go(hash) { window.location.href = root.dataset.manageUrl + hash; }
  root.addEventListener('click', function (e) {
    if (e.target.closest && e.target.closest('a, button')) return; // the overview's own links and buttons keep their job
    var hash = targetOf(e.target);
    if (hash) go(hash);
  });
  root.addEventListener('keydown', function (e) {
    if (e.key !== 'Enter' && e.key !== ' ') return;
    var hash = targetOf(e.target);
    if (hash) { e.preventDefault(); go(hash); }
  });
})();
