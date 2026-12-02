// A force's Manage page (Classic manage.html, Aces acesforce.html), opened from the overview at one pilot or unit (#pilot-<id>, #unit-<id>, overviewlinks.js):
// once that pilot's card (data-pilot) or unit's row (data-unit-id) is drawn, which a page script may do after load, it is scrolled into view and flashed.
(function () {
  var m = /^#(pilot|unit)-(.+)$/.exec(window.location.hash);
  if (!m) return;
  var id = decodeURIComponent(m[2]);
  var selector = m[1] === 'pilot' ? '[data-pilot]' : '[data-unit-id]';
  var key = m[1] === 'pilot' ? 'pilot' : 'unitId';
  var tries = 0;
  function find() {
    var nodes = document.querySelectorAll(selector);
    for (var i = 0; i < nodes.length; i++) if (nodes[i].dataset[key] === id) return nodes[i];
    return null;
  }
  function look() {
    var node = find();
    if (!node) {
      if (++tries < 120) window.requestAnimationFrame(look); // about two seconds for the page's scripts to draw it
      return;
    }
    node.scrollIntoView({ block: 'center', behavior: 'smooth' });
    node.classList.add('focus-flash');
    window.setTimeout(function () { node.classList.remove('focus-flash'); }, 2200);
  }
  look();
})();
