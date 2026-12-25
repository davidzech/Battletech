// Portrait picker: a modal grid of every pilot portrait, grouped, that scrolls. Shared by the start wizard and the
// named-pilots panel; load it before the script that uses it.
//
//   PortraitPicker.open({ portraits: [{file, group, label}], selected: 'file.png', taken: ['other.png'],
//                         onPick: function (file) {} })
//
// Portraits in `taken` (another living pilot's) are shown dimmed and can't be chosen. Names and labels are inserted
// as text, never HTML.
(function () {
  var dialog = null;
  var el = Dom.el;

  function build() {
    dialog = el('dialog', 'portrait-dialog');
    dialog.setAttribute('aria-labelledby', 'portrait-title');
    var form = el('div');
    var h = el('h2', null, 'Choose a portrait');
    h.id = 'portrait-title';
    var grid = el('div', 'portrait-scroll');
    var actions = el('div', 'form-actions');
    var cancel = el('button', null, 'Cancel');
    cancel.type = 'button';
    cancel.addEventListener('click', function () { dialog.close(); });
    actions.appendChild(cancel);
    form.appendChild(h);
    form.appendChild(grid);
    form.appendChild(actions);
    dialog.appendChild(form);
    dialog.grid = grid;
    // A click on the backdrop (the dialog element itself, outside its content) closes it.
    dialog.addEventListener('click', function (e) { if (e.target === dialog) dialog.close(); });
    document.body.appendChild(dialog);
  }

  function open(opts) {
    if (!dialog) build();
    var taken = {};
    (opts.taken || []).forEach(function (f) { taken[f] = true; });
    var grid = dialog.grid;
    grid.textContent = '';
    var group = null, section = null, selectedBtn = null;
    opts.portraits.forEach(function (p) {
      if (p.group !== group) {
        group = p.group;
        section = el('div', 'portrait-grid');
        grid.appendChild(el('h3', null, group));
        grid.appendChild(section);
      }
      var b = el('button', 'portrait-choice');
      b.type = 'button';
      b.title = p.label + (taken[p.file] ? ' (used by another pilot)' : '');
      b.setAttribute('aria-label', b.title);
      var img = el('img');
      img.src = '/portraits/' + p.file;
      img.alt = '';
      img.loading = 'lazy';
      img.width = 96; img.height = 96;
      b.appendChild(img);
      if (taken[p.file]) { b.disabled = true; b.classList.add('taken'); }
      if (p.file === opts.selected) { b.classList.add('selected'); selectedBtn = b; }
      b.addEventListener('click', function () { dialog.close(); opts.onPick(p.file); });
      section.appendChild(b);
    });
    dialog.showModal();
    if (selectedBtn) selectedBtn.scrollIntoView({ block: 'center' });
    else grid.scrollTop = 0;
  }

  // ---- A start wizard's pilots ([{ name, portrait }], a step each): a pilot is dealt a portrait only when their step is reached, and holds it once they are
  // named (a step can't be passed without a name), so an earlier pilot chooses from every portrait nobody has settled on.

  // Gives a pilot without a portrait a random one none of the pilots has.
  function deal(portraits, pilots, p) {
    if (p.portrait) return;
    var free = portraits.filter(function (q) { return !pilots.some(function (o) { return o.portrait === q.file; }); });
    if (free.length) p.portrait = free[Math.floor(Math.random() * free.length)].file;
  }

  // Opens the picker for one of the pilots. An unnamed pilot whose portrait is picked is dealt another at their step.
  function openFor(portraits, pilots, p, onPick) {
    var others = pilots.filter(function (o) { return o !== p; });
    open({
      portraits: portraits, selected: p.portrait,
      taken: others.filter(function (o) { return o.portrait && o.name.trim(); }).map(function (o) { return o.portrait; }),
      onPick: function (file) {
        others.forEach(function (o) { if (o.portrait === file) o.portrait = ''; });
        p.portrait = file;
        onPick(file);
      }
    });
  }

  window.PortraitPicker = { open: open, openFor: openFor, deal: deal };
})();
