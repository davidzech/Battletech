// A search over MekBay's unit list (GET /api/units/search), shared by the Manage page's Purchase dialog and the start wizard's "Build your force". It builds its
// own search box, the campaign's faction/era checkbox (when the campaign names both) and the result list of mech rows (mechrow.js, which must load first). A
// result row is clicked (or Enter or Space on it) to pick it; what picking means is the caller's: the Purchase cart toggles it, the wizard adds another of it.
//
//   var search = UnitSearch.create({
//     campaign: 'refusalwar',
//     faction: 'Clan Wolf', era: 'Clan Invasion',   // optional: the era, and the faction, to offer the "only what this faction fields" box (ticked;
//                                                   // an era alone: every unit of the era); a Hot Spots command's faction is sent as faction=
//     placeholder: 'Search units, e.g. Timber Wolf',
//     idPrefix: 'purchase',                           // optional: ids for its parts (purchase-search, -clear, -available, -results)
//     units: true,                                    // optional: mechs, combat vehicles and battle armor (a 'Mech Commander's start)
//     ground: true,                                   // optional: every ground unit (vehicles, battle armor...) with PV, for an Aces force, not mechs only
//     book: 'snowblind',                              // optional, with ground: only that Aces book's purchase list, all of it while nothing is typed
//     decorate: function (row, unit) { ... },        // optional: mark a result (row.picked, row.badge) from the caller's state
//     onPick: function (unit) { ... },               // a result was clicked
//     onUnpick: function (unit) { ... },             // optional: a result was right-clicked (take one back)
//     onChange: function () { ... }                   // optional: the player changed the query or the faction box
//   });
//   container.appendChild(search.element);
//   search.repaint();   // after the caller's state changes, so the badges follow
//   search.focus();
//   search.state();                     // { query, all }: what is typed, and whether the faction box is unticked (every unit)
//   search.set(query, all);             // puts a query and the box back (a page reloaded with them in its URL) and searches at once
//
// A unit is { unit: <MekBay unit ID, e.g. BMMadCat_H>, name, model, icon, role, class, tons, bv, mekbayUrl }. Replies to older text are ignored, and typing
// waits a moment before searching. Names go in as text, never HTML.
(function () {
  var el = Dom.el;
  var ICON = '<svg class="search-icon" viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>';
  var ids = 0;

  function create(opts) {
    var n = ++ids;
    var element = el('div', 'unit-search');
    var field = el('div', 'search-field');
    field.innerHTML = ICON;
    var input = document.createElement('input');
    input.type = 'search';
    // No autofill, remembered entries, autocorrect or capitals: Safari and password managers ignore autocomplete="off" alone, so the box also has a name of
    // its own and the managers' opt-outs (1Password, LastPass, Dashlane and others).
    input.name = 'unit-search';
    input.autocomplete = 'off';
    input.setAttribute('autocorrect', 'off');
    input.setAttribute('autocapitalize', 'off');
    input.spellcheck = false;
    input.setAttribute('data-1p-ignore', '');
    input.setAttribute('data-lpignore', 'true');
    input.setAttribute('data-form-type', 'other');
    input.placeholder = opts.placeholder || 'Search units, e.g. Timber Wolf';
    input.setAttribute('aria-label', 'Search units');
    var prefix = opts.idPrefix || 'unit-search-' + n;
    input.id = prefix + '-search';
    var results = el('div', 'purchase-results');
    results.id = prefix + '-results';
    results.setAttribute('aria-live', 'polite');
    input.setAttribute('aria-describedby', results.id);
    var clear = el('button', 'search-clear', '×');
    clear.type = 'button'; clear.hidden = true; clear.id = prefix + '-clear';
    clear.setAttribute('aria-label', 'Clear search');
    field.appendChild(input);
    field.appendChild(clear);
    element.appendChild(field);
    var available = null;
    if (opts.era) {
      var label = el('label', 'themed-check');
      available = document.createElement('input');
      available.type = 'checkbox'; available.checked = true; available.id = prefix + '-available';
      label.appendChild(available);
      label.appendChild(el('span', null, opts.faction ? 'Only units ' + opts.faction + ' fields in the ' + opts.era + ' era' : 'Only units fielded in the ' + opts.era + ' era'));
      element.appendChild(label);
    }
    element.appendChild(results);

    var last = null, lastQuery = '', seq = 0, timer = null;
    var painted = null; // the reply the list on screen shows, so a repaint after a pick updates its rows in place
    var cue = null;     // the results list's scroll cue (Dom.scrollCue)

    function rowFor(u) {
      var row = MechRow.withoutPilot(u); // skills belong to assigning pilots, not to a unit being picked
      if (u.mekbayUrl) row.externalUrl = u.mekbayUrl;
      if (opts.decorate) opts.decorate(row, u);
      row.onPick = function () { opts.onPick(u); };
      var built = MechRow.build(row);
      if (opts.onUnpick) built.addEventListener('contextmenu', function (e) { e.preventDefault(); opts.onUnpick(u); });
      return built;
    }

    function paint() {
      if (!last) return;
      var units = last.units || [];
      var list = results.querySelector('.purchase-found');
      // The same results as on screen (a pick changed a badge): each row is swapped where it stands, so the list never leaves the page. Rebuilding it would
      // collapse the dialog for a moment, which moves its scroll position and makes the rows jump under the pointer.
      if (list && painted === last && list.children.length === units.length) {
        // The focus is on a row's pick button (or its link): it goes back to the same row's pick button.
        var active = document.activeElement;
        var focused = Array.prototype.findIndex.call(list.children, function (r) { return r.contains(active); });
        units.forEach(function (u, i) { list.replaceChild(rowFor(u), list.children[i]); });
        if (focused >= 0) (list.children[focused].querySelector('.mr-pick') || list.children[focused]).focus({ preventScroll: true });
        if (cue) cue.update();
        return;
      }
      var keep = list ? list.scrollTop : 0;
      painted = last;
      results.textContent = '';
      if (!units.length) {
        var none = 'No mechs match “' + lastQuery + '”.';
        if (last.filter && last.filter.active) none += ' Untick the box above to search every unit.';
        results.appendChild(el('p', 'muted', none));
        return;
      }
      list = el('div', 'mech-list purchase-found');
      units.forEach(function (u) { list.appendChild(rowFor(u)); });
      // The Deploy wizard's scroll cue: a shadow along an edge with units past it, and "▾ N more" while some are hidden below.
      cue = Dom.scrollCue(list);
      results.appendChild(cue.wrap);
      results.appendChild(cue.more);
      list.scrollTop = keep;
      cue.update();
      if (last.limited) results.appendChild(el('p', 'muted', 'Showing the first ' + units.length + ' of ' + last.total + ' matches. Type more to narrow them down.'));
    }

    function run() {
      var q = input.value.trim();
      var mine = ++seq;
      // Nothing typed: nothing to show (the placeholder says what to do), except a book's purchase list, short enough to show whole.
      if (!q && !opts.book) { last = null; results.textContent = ''; return; }
      var url = '/api/units/search?campaign=' + encodeURIComponent(opts.campaign || '') + '&q=' + encodeURIComponent(q) + (available && !available.checked ? '&all=1' : '') + (opts.faction ? '&faction=' + encodeURIComponent(opts.faction) : '') +
        (opts.ground ? '&ground=1' : '') + (opts.units ? '&units=1' : '') + (opts.book ? '&book=' + encodeURIComponent(opts.book) : '');
      fetch(url, { credentials: 'same-origin' }).then(function (res) {
        if (!res.ok) throw new Error('search failed');
        return res.json();
      }).then(function (data) {
        if (mine !== seq) return; // a reply for text that has since changed
        last = data; lastQuery = q; paint();
      }, function () {
        if (mine !== seq) return;
        last = null;
        results.textContent = '';
        results.appendChild(el('p', 'form-error', 'Could not search the unit list. Try again.'));
      });
    }
    function queue() { clearTimeout(timer); timer = setTimeout(run, 250); }
    function changed() { if (opts.onChange) opts.onChange(); }
    input.addEventListener('input', function () { clear.hidden = !input.value; queue(); changed(); });
    // Enter searches at once; it never submits the form around the search.
    input.addEventListener('keydown', function (e) { if (e.key === 'Enter') { e.preventDefault(); clearTimeout(timer); run(); } });
    clear.addEventListener('click', function () { input.value = ''; clear.hidden = true; clearTimeout(timer); run(); input.focus(); changed(); });
    if (available) available.addEventListener('change', function () { run(); changed(); });
    if (opts.book) run(); // the list, at once

    function state() { return { query: input.value, all: !!(available && !available.checked) }; }
    function set(query, all) {
      input.value = query || '';
      clear.hidden = !input.value;
      if (available) available.checked = !all;
      clearTimeout(timer);
      run();
    }

    return { element: element, repaint: paint, focus: function () { input.focus(); }, input: input, state: state, set: set };
  }

  window.UnitSearch = { create: create };
})();
