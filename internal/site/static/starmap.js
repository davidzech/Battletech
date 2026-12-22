// The star map (/starmap/): BattleTech's star systems in one of the Sarna Unified Cartography Kit's eras, on a canvas.
//
// Everything is worked out here from starmap.json (internal/starmap), with no further requests:
// - Territories: a Voronoi diagram of the era's systems (Delaunator's triangulation; each cell is the space nearer its system than any other), padded with
//   unowned filler points wherever no held system (abandoned ones don't count) is within TERRITORY light years, so a faction's space reaches about half that far past its outer systems and
//   gaps between its systems stay open. Each faction's cells are merged by tracing the Voronoi edges between its systems and others' into closed loops, which
//   are filled and stroked in the faction's colour; an independent world and a disputed one (striped in both colours) keep a cell of their own. Built once
//   per era and kept. A system the kit has no later record of keeps its last known owner (internal/starmap), drawn fainter with a dashed border.
// - Jumps: a route is the fewest jumps of at most JUMP light years between the era's systems, and the shortest of those (Dijkstra).
// The canvas is redrawn only when something changes (one frame at most per animation frame).
//
// Inline (data-inline, a Hot Spots command's page): no search, year or route panel; it opens centred on the command's system (data-here), marked with a glow,
// rings and a tag of the force's name (data-force), a jump's reach around it; a click selects a system in place with a small card (its owner and region,
// Sarna, the full map at it: no route, since where a command goes is up to its contracts), and the wheel zooms only with Ctrl (or a trackpad's pinch), so
// the page still scrolls under it (a trackpad's two-finger drag scrolls the page there; on the full map it pans). With data-to (the Sign contract dialog's map, mounted by StarMap.mount on a root whose parts are marked data-sm) it shows
// the jump route from the command's system to that one instead, framed to fit, and takes no clicks; mount's routeTo moves its destination.
(function () {
  'use strict';
  // Every map on a page is mounted on its root: the page's own (#starmap) at once, and others (the Sign contract dialog's) by StarMap.mount.
  window.StarMap = { mount: mount };
  var pageMap = document.getElementById('starmap');
  if (pageMap) mount(pageMap);

  function mount(root) {
    if (!root || !window.Delaunator) return null;
    // A part of this map: by data-sm inside its root, or for the page's own map its id (starmap-<name>, some outside the root).
    function part(name) { return root.querySelector('[data-sm="' + name + '"]') || (root.id === 'starmap' ? document.getElementById('starmap-' + name) : null); }
    var routeDest = root.dataset.to || ''; // inline, a map of the jump route from the command's system to this one (the Sign contract dialog's): no clicks
    var inline = root.dataset.inline === '1';
    var INLINE_SCALE = 1.7; // pixels per light year inline: a few jumps around in view, only the capitals named
    var el = Dom.el;

    var JUMP = 30; // light years: a JumpShip's jump
    var TERRITORY = 26; // light years from the nearest system at which space is nobody's
    var MIN_SCALE = 0.12, MAX_SCALE = 60; // pixels per light year
    var EMBLEM_MAX = 110, EMBLEM_GONE = 340; // px on screen: the most an emblem is drawn at, and the size its territory would give it once it is gone
    var BG = '#0b0c0e';

    var canvas = part('canvas');
    var ctx = canvas.getContext('2d');
    var loading = part('loading');
    var eraSelect = part('era');
    var systemBox = part('system');
    var routeResult = part('route-result');
    var fromInput = part('from');
    var toInput = part('to');

    var D; // the data
    var N = 0, X, Y, factionIndex = {}, colors = [], dotColors = [];
    var eraIndex = {}, era = 0, model = null, models = {};
    var view = { cx: 0, cy: 0, scale: 1 }, W = 0, H = 0, dpr = 1;
    var selected = -1, hover = -1, route = null, routeFrom = -1, routeTo = -1;
    var here = -1; // inline: the system the command is at
    var widths = new Map(); // label widths, by font and text

    fetch(root.dataset.src).then(function (r) {
      if (!r.ok) throw new Error(r.status);
      return r.json();
    }).then(init).catch(function () { loading.textContent = 'The map could not be loaded.'; });

    function init(data) {
      D = data;
      N = D.systems.length;
      X = new Float64Array(N); Y = new Float64Array(N);
      D.systems.forEach(function (s, i) { X[i] = s.x; Y[i] = s.y; });
      D.factions.forEach(function (f, i) {
        factionIndex[f.id] = i;
        colors[i] = f.color;
        dotColors[i] = mix(f.color, 0.35);
      });
      D.eras.forEach(function (e, i) { eraIndex[e.key] = i; });
      buildSearchIndex();
      var q = new URLSearchParams(inline ? '' : location.search);
      era = eraIndex[q.get('era') || root.dataset.era];
      if (era === undefined) era = D.eras.length - 1;
      if (eraSelect) eraSelect.value = D.eras[era].key;
      model = modelFor(era);
      resize();
      new ResizeObserver(function () { resize(); }).observe(root);
      if (inline) {
        here = byName(root.dataset.here);
        if (routeDest) routeToSystem(routeDest, false); else home(false);
      } else {
        fit(false);
        var sys = byName(q.get('sys')), from = byName(q.get('from')), to = byName(q.get('to'));
        if (from >= 0) setEnd('from', from, true);
        if (to >= 0) setEnd('to', to, true);
        if (sys >= 0) select(sys, true);
      }
      bindInput();
      loading.hidden = true;
      root.dataset.ready = '1';
    }

    // ---- Colours ----
    function rgb(hex) { var n = parseInt(hex.slice(1), 16); return [n >> 16 & 255, n >> 8 & 255, n & 255]; }
    function mix(hex, white) { // the colour lightened towards white, for a star's dot on the dark map
      var c = rgb(hex).map(function (v) { return Math.round(v + (255 - v) * white); });
      return 'rgb(' + c.join(',') + ')';
    }

    // ---- Owners ----
    // A system's owner in an era: [faction, region] ('' when the map leaves it out).
    function ownerAt(i, e) {
      var o = D.systems[i].o, at = o[0];
      for (var k = 1; k < o.length && o[k][0] <= e; k++) at = o[k];
      return at;
    }

    // ---- An era's model: who holds what, the territories and the labels ----
    function modelFor(e) {
      if (models[e]) return models[e];
      var t0 = performance.now();
      var fac = new Int16Array(N).fill(-1), fac2 = new Int16Array(N).fill(-1), region = new Array(N), rank = new Uint8Array(N), kind = new Uint8Array(N), charted = new Array(N);
      var visible = [];
      var I = factionIndex.I, A = factionIndex.A;
      for (var i = 0; i < N; i++) {
        var o = ownerAt(i, e), ids = o[1] ? o[1].split('/') : [];
        if (!ids.length || factionIndex[ids[0]] === undefined) continue;
        fac[i] = factionIndex[ids[0]];
        if (ids.length > 1) { fac2[i] = factionIndex[ids[1]]; kind[i] = KIND.disputed; } else if (fac[i] === I) kind[i] = KIND.independent; else if (fac[i] === A) kind[i] = KIND.abandoned; else kind[i] = KIND.faction;
        region[i] = o[2];
        charted[i] = o[3] || ''; // the era its owner was last charted in, when the kit has no later record
        rank[i] = /National Capital/.test(o[2]) ? 3 : /District Capital/.test(o[2]) ? 2 : /Region Capital/.test(o[2]) ? 1 : 0;
        visible.push(i);
      }
      var m = { era: e, fac: fac, fac2: fac2, region: region, rank: rank, kind: kind, charted: charted, visible: visible, grid: hashGrid(visible, 20) };
      territories(m);
      factionLabels(m);
      // Stars are drawn in batches of one colour, and labels placed by rank (capitals first), then west to east so placement is steady.
      m.byColor = visible.slice().sort(function (a, b) { return fac[a] - fac[b]; });
      m.byRank = visible.slice().sort(function (a, b) { return rank[b] - rank[a] || X[a] - X[b]; });
      m.ms = Math.round(performance.now() - t0);
      root.dataset.buildMs = m.ms; // how long the era took to build (shown nowhere; for checking speed)
      models[e] = m;
      return m;
    }
    var KIND = { faction: 1, independent: 2, disputed: 3, abandoned: 4 };

    // A grid of points by cells of size c light years, for nearest-system and in-range searches.
    function hashGrid(points, c) {
      var cells = new Map();
      points.forEach(function (i) {
        var k = key(Math.floor(X[i] / c), Math.floor(Y[i] / c));
        var a = cells.get(k);
        if (a) a.push(i); else cells.set(k, [i]);
      });
      return { c: c, cells: cells };
    }
    function key(cx, cy) { return (cx + 4096) * 8192 + (cy + 4096); }
    // Calls f(i) for each point within r light years of (x, y) (the cells around it; f checks the distance).
    function near(g, x, y, r, f) {
      var c = g.c, x0 = Math.floor((x - r) / c), x1 = Math.floor((x + r) / c), y0 = Math.floor((y - r) / c), y1 = Math.floor((y + r) / c);
      for (var cx = x0; cx <= x1; cx++) for (var cy = y0; cy <= y1; cy++) {
        var a = g.cells.get(key(cx, cy));
        if (a) for (var k = 0; k < a.length; k++) f(a[k]);
      }
    }

    // The territories: the Voronoi cells of each group of systems (a faction's, or one independent or disputed world's) merged into loops of Voronoi edges.
    function territories(m) {
      // Only held systems shape the territories: an abandoned one is a dot within whatever space surrounds it.
      var vis = m.visible.filter(function (i) { return m.kind[i] !== KIND.abandoned; }), held = hashGrid(vis, 20);
      var groupKey = {}, groups = [];
      var group = []; // per point: the group's index, or -1 for a filler
      vis.forEach(function (i) {
        // A faction's last-charted systems are a territory of their own (drawn fainter, dashed), apart from what it is known to hold.
        var k = m.kind[i], g = k === KIND.faction ? (m.charted[i] ? 'c' : 'f') + m.fac[i] : 's' + i;
        if (groupKey[g] === undefined) { groupKey[g] = groups.length; groups.push({ sys: i, faction: m.fac[i], other: m.fac2[i], kind: k, charted: !!m.charted[i], path: new Path2D() }); }
        group.push(groupKey[g]);
      });
      // Filler points: a jittered grid of every 10 light years around the systems, kept where no system is within TERRITORY; then a frame around everything,
      // so every system's cell is closed.
      var pts = [];
      vis.forEach(function (i) { pts.push(X[i], Y[i]); });
      var G = 10, band = TERRITORY + 2 * G, seen = new Set(), minX = 1e9, minY = 1e9, maxX = -1e9, maxY = -1e9;
      vis.forEach(function (i) {
        minX = Math.min(minX, X[i]); maxX = Math.max(maxX, X[i]); minY = Math.min(minY, Y[i]); maxY = Math.max(maxY, Y[i]);
        var gx0 = Math.floor((X[i] - band) / G), gx1 = Math.ceil((X[i] + band) / G), gy0 = Math.floor((Y[i] - band) / G), gy1 = Math.ceil((Y[i] + band) / G);
        for (var gx = gx0; gx <= gx1; gx++) for (var gy = gy0; gy <= gy1; gy++) {
          var k = key(gx, gy);
          if (seen.has(k)) continue;
          seen.add(k);
          var j = jitter(gx, gy), x = gx * G + j[0], y = gy * G + j[1], close = false;
          near(held, x, y, TERRITORY, function (s) { if (!close && (X[s] - x) * (X[s] - x) + (Y[s] - y) * (Y[s] - y) < TERRITORY * TERRITORY) close = true; });
          if (!close) { pts.push(x, y); group.push(-1); }
        }
      });
      var pad = band + 60;
      for (var fx = minX - pad; fx <= maxX + pad; fx += 50) { pts.push(fx, minY - pad, fx + 25, maxY + pad); group.push(-1, -1); }
      for (var fy = minY - pad; fy <= maxY + pad; fy += 50) { pts.push(minX - pad, fy + 25, maxX + pad, fy); group.push(-1, -1); }

      var d = new Delaunator(pts), tri = d.triangles, half = d.halfedges, nt = tri.length / 3;
      var cc = new Float64Array(nt * 2); // each triangle's circumcentre: the Voronoi diagram's vertices
      for (var t = 0; t < nt; t++) {
        var a = tri[3 * t] * 2, b = tri[3 * t + 1] * 2, c = tri[3 * t + 2] * 2;
        var ax = pts[a], ay = pts[a + 1], bx = pts[b] - ax, by = pts[b + 1] - ay, cx = pts[c] - ax, cy = pts[c + 1] - ay;
        var dd = 2 * (bx * cy - by * cx), bl = bx * bx + by * by, cl = cx * cx + cy * cy;
        cc[2 * t] = ax + (cy * bl - by * cl) / dd;
        cc[2 * t + 1] = ay + (bx * cl - cx * bl) / dd;
      }
      function next(e) { return e % 3 === 2 ? e - 2 : e + 1; }
      // A boundary half-edge runs from a point of a group to one outside it; the Voronoi edge it crosses is part of the group's outline. Its successor along
      // the outline is in the triangle it leads into (each triangle holds at most one in and one out per group).
      var done = new Uint8Array(tri.length);
      for (var e = 0; e < tri.length; e++) {
        var g = group[tri[e]];
        if (g < 0 || done[e] || group[tri[next(e)]] === g || half[e] < 0) continue;
        var path = groups[g].path, cur = e, steps = 0;
        path.moveTo(cc[2 * Math.floor(e / 3)], cc[2 * Math.floor(e / 3) + 1]);
        do {
          done[cur] = 1;
          var h = half[cur];
          if (h < 0) break;
          var tt = Math.floor(h / 3);
          path.lineTo(cc[2 * tt], cc[2 * tt + 1]);
          var f = next(h); // from the group's point on
          cur = group[tri[next(f)]] === g ? next(f) : f;
        } while (cur !== e && ++steps < 100000);
        path.closePath();
      }
      // One path per faction (its own systems' loops), and the independent and disputed worlds each on their own.
      var layers = [], byFaction = {};
      groups.forEach(function (gr) {
        if (gr.kind === KIND.faction) {
          layers.push({ faction: gr.faction, path: gr.path, charted: gr.charted });
          byFaction[gr.faction] = true;
        } else layers.push({ faction: gr.faction, other: gr.other, path: gr.path, single: true });
      });
      m.layers = layers;
      m.points = pts.length / 2;
    }
    function jitter(gx, gy) { // a steady pseudo-random offset of up to ±3 light years for a grid point, so fillers aren't in lines
      var h = Math.sin(gx * 127.1 + gy * 311.7) * 43758.5453;
      var h2 = Math.sin(gx * 269.5 + gy * 183.3) * 43758.5453;
      return [(h - Math.floor(h) - 0.5) * 6, (h2 - Math.floor(h2) - 0.5) * 6];
    }

    // Faction names for the zoomed-out map: at the faction's system nearest the middle of its systems, sized by how many it holds.
    function factionLabels(m) {
      var sums = {};
      m.visible.forEach(function (i) {
        if (m.kind[i] !== KIND.faction) return;
        var s = sums[m.fac[i]] || (sums[m.fac[i]] = { n: 0, x: 0, y: 0, list: [] });
        s.n++; s.x += X[i]; s.y += Y[i]; s.list.push(i);
      });
      m.factionLabels = [];
      Object.keys(sums).forEach(function (f) {
        var s = sums[f];
        if (s.n < 4) return;
        var mx = s.x / s.n, my = s.y / s.n, best = s.list[0], bd = Infinity;
        s.list.forEach(function (i) { var dd = (X[i] - mx) * (X[i] - mx) + (Y[i] - my) * (Y[i] - my); if (dd < bd) { bd = dd; best = i; } });
        m.factionLabels.push({ x: X[best], y: Y[best], name: D.factions[f].name, n: s.n, faction: +f });
      });
      // Each emblem is clipped to its faction's territory: the systems it is known to hold, else those it was last charted holding.
      var known = {}, last = {};
      m.layers.forEach(function (l) { if (!l.single) (l.charted ? last : known)[l.faction] = l.path; });
      m.factionLabels.forEach(function (f) { f.path = known[f.faction] || last[f.faction] || null; });
      m.factionLabels.sort(function (a, b) { return b.n - a.n; });
    }

    // ---- Drawing ----
    var queued = false;
    function redraw() { if (!queued) { queued = true; requestAnimationFrame(draw); } }
    // The inline map's dimmed edges, painted once per size into a small image three times the map's size, centred on the command's system: a radial
    // gradient over the whole canvas at the device's resolution on every frame is slow in Safari, a small image stretched over it is not.
    var fog = null;
    function fogImage() {
      if (fog && fog.w === W && fog.h === H) return fog.c;
      var k = 0.25, c = document.createElement('canvas');
      c.width = Math.max(1, Math.round(3 * W * k)); c.height = Math.max(1, Math.round(3 * H * k));
      var g = c.getContext('2d'), cx = c.width / 2, cy = c.height / 2;
      var grad = g.createRadialGradient(cx, cy, Math.min(W, H) * 0.22 * k, cx, cy, Math.max(W, H) * 0.7 * k);
      grad.addColorStop(0, 'rgba(11,12,14,0)');
      grad.addColorStop(1, 'rgba(11,12,14,0.62)');
      g.fillStyle = grad;
      g.fillRect(0, 0, c.width, c.height);
      fog = { w: W, h: H, c: c };
      return c;
    }
    function resize() {
      var r = root.getBoundingClientRect();
      W = Math.max(1, Math.round(r.width)); H = Math.max(1, Math.round(r.height));
      dpr = window.devicePixelRatio || 1;
      canvas.width = Math.round(W * dpr); canvas.height = Math.round(H * dpr);
      canvas.style.width = W + 'px'; canvas.style.height = H + 'px';
      redraw();
    }
    // starfield makes the background's two layers of stars: tiles of tiny dim dots (a few slightly warm or blue, fewer brighter), drawn at the device's
    // pixel ratio and repeated. A fixed seed keeps the sky the same on every visit. Stars stay dimmer and smaller than any system.
    var sky = null;
    function starfield() {
      var seed = 0x5eed;
      function rnd() { seed = (seed + 0x6D2B79F5) | 0; var t = Math.imul(seed ^ (seed >>> 15), 1 | seed); t ^= t + Math.imul(t ^ (t >>> 7), 61 | t); return ((t ^ (t >>> 14)) >>> 0) / 4294967296; }
      var tints = ['255,255,255', '255,255,255', '255,240,220', '215,228,255'];
      function layer(size, count, maxAlpha, maxR, drift) {
        var c = document.createElement('canvas');
        c.width = c.height = Math.round(size * dpr);
        var g = c.getContext('2d');
        g.scale(dpr, dpr);
        for (var i = 0; i < count; i++) {
          var x = rnd() * size, y = rnd() * size, b = rnd(), r = 0.5 + Math.pow(b, 3) * maxR;
          g.fillStyle = 'rgba(' + tints[Math.floor(rnd() * tints.length)] + ',' + (0.1 + Math.pow(b, 2) * maxAlpha).toFixed(3) + ')';
          g.beginPath(); g.arc(x, y, r, 0, 2 * Math.PI); g.fill();
        }
        return { size: size, drift: drift, pattern: ctx.createPattern(c, 'repeat') };
      }
      return { dpr: dpr, layers: [layer(512, 700, 0.22, 0.3, 0.02), layer(700, 160, 0.35, 0.6, 0.05)] };
    }
    function sx(x) { return (x - view.cx) * view.scale + W / 2; }
    function sy(y) { return (view.cy - y) * view.scale + H / 2; }
    // emblem is a faction's emblem once loaded (data-emblems names them by kit ID), loaded the first time it is wanted; null meanwhile and for a faction
    // with none.
    var emblems = {}, emblemURLs = JSON.parse(root.dataset.emblems || '{}');
    function emblem(f) {
      var id = D.factions[f].id;
      if (!(id in emblems)) {
        emblems[id] = null;
        if (emblemURLs[id]) {
          var img = new Image();
          img.onload = function () { emblems[id] = img; redraw(); };
          img.src = emblemURLs[id];
        }
      }
      return emblems[id];
    }
    var patterns = {};
    function stripes(a, b) { // diagonal stripes of two factions' colours, for a disputed world
      var k = a + '/' + b;
      if (patterns[k]) return patterns[k];
      var c = document.createElement('canvas');
      c.width = c.height = 12;
      var g = c.getContext('2d');
      g.fillStyle = colors[a]; g.fillRect(0, 0, 12, 12);
      g.strokeStyle = colors[b]; g.lineWidth = 4;
      g.beginPath(); g.moveTo(-3, 15); g.lineTo(15, -3); g.moveTo(-9, 9); g.lineTo(9, -9); g.moveTo(3, 21); g.lineTo(21, 3); g.stroke();
      return (patterns[k] = ctx.createPattern(c, 'repeat'));
    }

    function draw() {
      queued = false;
      if (!model) return;
      var s = view.scale, m = model;
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.fillStyle = BG;
      ctx.fillRect(0, 0, W, H);
      // The starfield: far behind the map, so it drifts a little as the map pans and keeps its size as it zooms.
      if (!sky || sky.dpr !== dpr) sky = starfield();
      sky.layers.forEach(function (l) {
        var t = l.size, ox = -((view.cx * s * l.drift) % t), oy = (view.cy * s * l.drift) % t;
        l.pattern.setTransform(new DOMMatrix([1 / dpr, 0, 0, 1 / dpr, ox, oy]));
        ctx.fillStyle = l.pattern;
        ctx.fillRect(0, 0, W, H);
      });
      // Territories, in light years (y up).
      ctx.setTransform(dpr * s, 0, 0, -dpr * s, dpr * (W / 2 - view.cx * s), dpr * (H / 2 + view.cy * s));
      ctx.lineJoin = 'round';
      var unscale = new DOMMatrix([1 / s, 0, 0, -1 / s, 0, 0]);
      m.layers.forEach(function (l) {
        if (l.other >= 0) {
          var p = stripes(l.faction, l.other);
          p.setTransform(unscale);
          ctx.globalAlpha = 0.45; ctx.fillStyle = p;
        } else { ctx.globalAlpha = l.charted ? 0.14 : l.single ? 0.2 : 0.36; ctx.fillStyle = colors[l.faction]; }
        ctx.fill(l.path, 'evenodd');
        ctx.globalAlpha = l.charted ? 0.75 : l.single ? 0.5 : 0.9;
        ctx.strokeStyle = colors[l.faction];
        ctx.lineWidth = (l.single ? 0.8 : 1.4) / s;
        if (l.charted) ctx.setLineDash([5 / s, 4 / s]); // last known, not confirmed
        ctx.stroke(l.path);
        if (l.charted) ctx.setLineDash([]);
      });
      // Emblems, faint, at each faction's label: sized by its systems while the map is zoomed out, but never past EMBLEM_MAX px on screen (the images
      // are 100 px), then faded out as the map zooms in further: gone once the territory would draw it at EMBLEM_GONE px.
      m.factionLabels.forEach(function (f) {
        var img = emblem(f.faction), px = Math.max(20, Math.min(200, Math.sqrt(f.n) * 7)) * s;
        if (!img || !f.path || px < 28 || px >= EMBLEM_GONE) return;
        var size = Math.min(px, EMBLEM_MAX) / s; // in light years
        ctx.save();
        ctx.clip(f.path, 'evenodd');
        ctx.globalAlpha = 0.32 * Math.min(1, (EMBLEM_GONE - px) / (EMBLEM_GONE - EMBLEM_MAX));
        ctx.translate(f.x, f.y); ctx.scale(1, -1); // images are drawn y down
        ctx.drawImage(img, -size / 2, -size / 2, size, size);
        ctx.restore();
      });
      ctx.globalAlpha = 1;
      // Clusters and nebulae the kit gives a size: a faint ellipse.
      ctx.strokeStyle = 'rgba(232,228,214,0.35)';
      ctx.lineWidth = 1 / s;
      m.visible.forEach(function (i) {
        var z = D.systems[i].s;
        if (!z) return;
        ctx.beginPath();
        ctx.ellipse(X[i], Y[i], z[0], z[1], -(z[2] || 0) * Math.PI / 180, 0, 2 * Math.PI);
        ctx.stroke();
      });
      // The route.
      if (route && route.path.length > 1) {
        ctx.strokeStyle = '#f2b800'; ctx.lineWidth = 3 / s;
        ctx.beginPath();
        route.path.forEach(function (i, k) { if (k) ctx.lineTo(X[i], Y[i]); else ctx.moveTo(X[i], Y[i]); });
        ctx.stroke();
      }
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);

      // Stars.
      var r = Math.max(1, Math.min(3.2, s * 0.9)), pad = 40;
      var last = -2;
      for (var k = 0; k < m.byColor.length; k++) {
        var i = m.byColor[k], x = sx(X[i]), y = sy(Y[i]);
        if (x < -pad || y < -pad || x > W + pad || y > H + pad) continue;
        if (m.fac[i] !== last) { last = m.fac[i]; ctx.fillStyle = m.kind[i] === KIND.abandoned ? '#6b6b6b' : dotColors[last]; }
        var rr = m.rank[i] ? r + 1 : r;
        if (rr < 2) ctx.fillRect(x - rr, y - rr, 2 * rr, 2 * rr);
        else { ctx.beginPath(); ctx.arc(x, y, rr, 0, 2 * Math.PI); ctx.fill(); }
      }
      // Inline, around the command's system: how far one jump reaches, and the rest of the map dimmed towards the edges, so the eye lands on it.
      if (inline && here >= 0) {
        var hx = sx(X[here]), hy = sy(Y[here]);
        if (!routeDest) { var f = fogImage(); ctx.drawImage(f, hx - 1.5 * W, hy - 1.5 * H, 3 * W, 3 * H); } // a route's map isn't centred on the command
        ctx.setLineDash([6, 5]);
        ctx.strokeStyle = 'rgba(242,184,0,0.55)'; ctx.lineWidth = 1.5;
        ctx.beginPath(); ctx.arc(hx, hy, JUMP * s, 0, 2 * Math.PI); ctx.stroke();
        ctx.setLineDash([]);
        ctx.font = '700 10px ' + displayFont; ctx.fillStyle = 'rgba(242,184,0,0.8)'; ctx.textAlign = 'center';
        if ('letterSpacing' in ctx) ctx.letterSpacing = '1px';
        ctx.fillText('1 JUMP · ' + JUMP + ' LY', hx, hy + JUMP * s + 12);
        ctx.textAlign = 'left';
        if ('letterSpacing' in ctx) ctx.letterSpacing = '0px';
      }
      labels(m, r);
      if (route) route.path.forEach(function (i) { ring(i, 5, '#f2b800', 2); });
      if (hover >= 0 && hover !== selected) ring(hover, 7, 'rgba(232,228,214,0.7)', 1.5);
      if (selected >= 0) ring(selected, 9, '#f2b800', 2);
      if (here >= 0) { // where the command is: a glow and a filled yellow dot, a ring rippling out from it (placeRipple)
        var gx = sx(X[here]), gy = sy(Y[here]), glow = ctx.createRadialGradient(gx, gy, 0, gx, gy, 36);
        glow.addColorStop(0, 'rgba(242,184,0,0.45)'); glow.addColorStop(1, 'rgba(242,184,0,0)');
        ctx.fillStyle = glow;
        ctx.beginPath(); ctx.arc(gx, gy, 36, 0, 2 * Math.PI); ctx.fill();
        ctx.fillStyle = '#f2b800';
        ctx.beginPath(); ctx.arc(sx(X[here]), sy(Y[here]), 5, 0, 2 * Math.PI); ctx.fill();
      }
      placeRipple();
    }
    // The command's marker ripples: a ring spreading out from the dot and fading, on an element over the canvas animated by the stylesheet (redrawing the whole map each
    // frame for it would be slow), moved with the marker on each draw.
    var ripple = null;
    function placeRipple() {
      if (here < 0) return;
      if (!ripple) {
        ripple = document.createElement('div');
        ripple.className = 'starmap-ripple';
        ripple.setAttribute('aria-hidden', 'true');
        ripple.innerHTML = '<span></span>';
        canvas.insertAdjacentElement('afterend', ripple);
      }
      var x = sx(X[here]), y = sy(Y[here]);
      ripple.hidden = x < -60 || y < -60 || x > W + 60 || y > H + 60;
      ripple.style.transform = 'translate(' + x.toFixed(1) + 'px,' + y.toFixed(1) + 'px)';
    }
    function ring(i, r, color, w) {
      ctx.strokeStyle = color; ctx.lineWidth = w;
      ctx.beginPath(); ctx.arc(sx(X[i]), sy(Y[i]), r, 0, 2 * Math.PI); ctx.stroke();
    }
    function width(font, text) {
      var k = font + '|' + text, w = widths.get(k);
      if (w === undefined) { ctx.font = font; w = ctx.measureText(text).width; widths.set(k, w); }
      return w;
    }
    // Labels, placed so none overlaps another: the route's stops, the selected and hovered systems first, then capitals by rank and, closer in, every system.
    // Zoomed out, the factions' names instead.
    function labels(m, r) {
      var s = view.scale, boxes = [], cell = 80, grid = new Map(), placed = new Set();
      function free(b) {
        var x0 = Math.floor(b[0] / cell), x1 = Math.floor(b[2] / cell), y0 = Math.floor(b[1] / cell), y1 = Math.floor(b[3] / cell);
        for (var cx = x0; cx <= x1; cx++) for (var cy = y0; cy <= y1; cy++) {
          var a = grid.get(cx * 1000 + cy);
          if (a) for (var k = 0; k < a.length; k++) { var o = a[k]; if (b[0] < o[2] && b[2] > o[0] && b[1] < o[3] && b[3] > o[1]) return false; }
        }
        return true;
      }
      function take(b) {
        var x0 = Math.floor(b[0] / cell), x1 = Math.floor(b[2] / cell), y0 = Math.floor(b[1] / cell), y1 = Math.floor(b[3] / cell);
        for (var cx = x0; cx <= x1; cx++) for (var cy = y0; cy <= y1; cy++) {
          var a = grid.get(cx * 1000 + cy);
          if (a) a.push(b); else grid.set(cx * 1000 + cy, [b]);
        }
        boxes.push(b);
      }
      ctx.textBaseline = 'middle';
      ctx.lineJoin = 'round';
      function put(i, font, color, force, gap) {
        if (placed.has(i)) return;
        placed.add(i);
        var x = sx(X[i]), y = sy(Y[i]);
        if (x < -100 || y < -20 || x > W + 20 || y > H + 20) return;
        var name = D.systems[i].n, w = width(font, name), h = +/([\d.]+)px/.exec(font)[1]; // the font's size, after its weight
        var g = gap || r + 3; // from the dot's centre to the label
        var b = [x + g, y - h / 2 - 1, x + g + 2 + w, y + h / 2 + 1];
        if (!force && !free(b)) { b = [x - g - 2 - w, b[1], x - g, b[3]]; if (!free(b)) return; }
        take(b);
        ctx.font = font;
        ctx.lineWidth = 3; ctx.strokeStyle = BG; ctx.strokeText(name, b[0] + 1, y);
        ctx.fillStyle = color; ctx.fillText(name, b[0] + 1, y);
      }
      if (here >= 0) { // first, so nothing covers them: the force's tag above its system, and the system's name beside it
        forceTag(here, take);
        put(here, '700 17px ' + displayFont, '#f2b800', true, 16);
      }
      // Faction names, faded out as the map zooms in (and fainter inline, where the command's system matters most).
      var fade = Math.max(0, Math.min(1, (2.2 - s) / 1.2)) * (inline ? 0.7 : 1);
      if (fade > 0) {
        ctx.textAlign = 'center';
        m.factionLabels.forEach(function (f) {
          var size = Math.round(Math.max(10, Math.min(26, Math.sqrt(f.n) * s * 5)));
          if (size < 10.5 && f.n < 40) return;
          var font = '700 ' + size + 'px ' + displayFont, text = f.name.toUpperCase(), w = width(font, text) + size * 0.08 * text.length;
          var x = sx(f.x), y = sy(f.y), b = [x - w / 2, y - size / 2, x + w / 2, y + size / 2];
          if (b[2] < 0 || b[0] > W || b[3] < 0 || b[1] > H || !free(b)) return;
          take(b);
          ctx.globalAlpha = fade;
          ctx.font = font;
          if ('letterSpacing' in ctx) ctx.letterSpacing = Math.round(size * 0.08) + 'px';
          ctx.lineWidth = 4; ctx.strokeStyle = BG; ctx.strokeText(text, x, y);
          ctx.fillStyle = mix(colors[f.faction], 0.55); ctx.fillText(text, x, y);
          if ('letterSpacing' in ctx) ctx.letterSpacing = '0px';
        });
        ctx.globalAlpha = 1;
        ctx.textAlign = 'left';
      }
      var forced = [];
      if (route) forced = forced.concat(route.path);
      if (selected >= 0) forced.push(selected);
      if (hover >= 0) forced.push(hover);
      forced.forEach(function (i) { put(i, '700 14px ' + displayFont, '#f2e7c4', true); });
      if (s < 0.9) return;
      for (var k = 0; k < m.byRank.length; k++) {
        var i = m.byRank[k], rank = m.rank[i];
        if (inline && s < 4 && rank < 2) break; // inline, until zoomed in: the national and district capitals only
        if (!rank && s < 2.4) break; // byRank puts capitals first
        if (rank === 1 && s < 1.5) continue;
        put(i, rank ? '700 13px ' + displayFont : '400 12.5px ' + displayFont, rank ? '#e8e4d6' : '#c4c0b2', false);
      }
    }
    // The force's tag: its name in a yellow box above its system, pointing down at it (data-force; nothing without one).
    function forceTag(i, take) {
      var name = (root.dataset.force || '').toUpperCase();
      if (!name) return;
      var font = '700 13px ' + displayFont, x = sx(X[i]), y = sy(Y[i]);
      ctx.font = font;
      if ('letterSpacing' in ctx) ctx.letterSpacing = '1px';
      var w = ctx.measureText(name).width + 18, h = 24, top = y - 22 - h;
      take([x - w / 2, top, x + w / 2, y - 18]);
      ctx.fillStyle = '#f2b800';
      ctx.beginPath();
      ctx.rect(x - w / 2, top, w, h);
      ctx.moveTo(x - 6, top + h); ctx.lineTo(x, top + h + 6); ctx.lineTo(x + 6, top + h); // the pointer
      ctx.fill();
      ctx.lineWidth = 1; ctx.strokeStyle = 'rgba(11,12,14,0.9)'; ctx.strokeRect(x - w / 2 + 0.5, top + 0.5, w - 1, h - 1);
      ctx.fillStyle = '#111'; ctx.textAlign = 'center'; ctx.textBaseline = 'middle';
      ctx.fillText(name, x, top + h / 2 + 1);
      ctx.textAlign = 'left';
      if ('letterSpacing' in ctx) ctx.letterSpacing = '0px';
    }
    var displayFont = getComputedStyle(document.documentElement).getPropertyValue('--display') || 'sans-serif';

    // ---- The view ----
    function clampScale(s) { return Math.max(MIN_SCALE, Math.min(MAX_SCALE, s)); }
    function zoomAt(px, py, factor) {
      var s = clampScale(view.scale * factor);
      var wx = view.cx + (px - W / 2) / view.scale, wy = view.cy - (py - H / 2) / view.scale;
      view.scale = s;
      view.cx = wx - (px - W / 2) / s; view.cy = wy + (py - H / 2) / s;
      redraw();
    }
    var flight = 0, flying = null; // flying: where the view is heading while it moves
    function flyTo(x, y, s, animate, ms) {
      cancelAnimationFrame(flight);
      s = clampScale(s);
      flying = null;
      if (!animate || matchMedia('(prefers-reduced-motion: reduce)').matches) { view.cx = x; view.cy = y; view.scale = s; redraw(); return; }
      flying = { cx: x, cy: y, scale: s };
      var from = { cx: view.cx, cy: view.cy, scale: view.scale }, t0 = performance.now(), dur = ms || 450;
      (function step(now) {
        var t = Math.min(1, (now - t0) / dur), e = t < 0.5 ? 2 * t * t : 1 - Math.pow(-2 * t + 2, 2) / 2;
        view.cx = from.cx + (x - from.cx) * e; view.cy = from.cy + (y - from.cy) * e;
        view.scale = Math.exp(Math.log(from.scale) + (Math.log(s) - Math.log(from.scale)) * e);
        draw();
        if (t < 1) flight = requestAnimationFrame(step); else flying = null;
      })(t0);
    }
    // The Inner Sphere and its near Periphery: the era's systems within 700 light years of Terra.
    function fit(animate) {
      var minX = 1e9, minY = 1e9, maxX = -1e9, maxY = -1e9;
      model.visible.forEach(function (i) {
        if (X[i] * X[i] + Y[i] * Y[i] > 700 * 700) return;
        minX = Math.min(minX, X[i]); maxX = Math.max(maxX, X[i]); minY = Math.min(minY, Y[i]); maxY = Math.max(maxY, Y[i]);
      });
      if (minX > maxX) { minX = -500; maxX = 500; minY = -500; maxY = 500; }
      flyTo((minX + maxX) / 2, (minY + maxY) / 2, Math.min(W / (maxX - minX), H / (maxY - minY)) * 0.95, animate);
    }
    // Inline: back to the command's system (or the one to show), close in.
    function home(animate) {
      var c = here;
      if (c < 0) { fit(animate); return; }
      flyTo(X[c], Y[c], INLINE_SCALE, animate);
    }
    // The visible system nearest a point on screen, within 12 pixels; -1 if none.
    function pick(px, py) {
      var wx = view.cx + (px - W / 2) / view.scale, wy = view.cy - (py - H / 2) / view.scale, r = 12 / view.scale, best = -1, bd = r * r;
      near(model.grid, wx, wy, r, function (i) { var d = (X[i] - wx) * (X[i] - wx) + (Y[i] - wy) * (Y[i] - wy); if (d <= bd) { bd = d; best = i; } });
      return best;
    }

    // ---- Input ----
    function bindInput() {
      var pointers = new Map(), down = null, pinch = null;
      canvas.addEventListener('pointerdown', function (ev) {
        canvas.setPointerCapture(ev.pointerId);
        pointers.set(ev.pointerId, { x: ev.offsetX, y: ev.offsetY });
        cancelAnimationFrame(flight);
        if (pointers.size === 1) down = { x: ev.offsetX, y: ev.offsetY, moved: 0 };
        else { down = null; pinch = pinchState(); }
      });
      canvas.addEventListener('pointermove', function (ev) {
        var p = pointers.get(ev.pointerId);
        if (!p) { // hovering
          if (ev.pointerType === 'mouse') {
            var h = pick(ev.offsetX, ev.offsetY);
            if (h !== hover) { hover = h; canvas.style.cursor = h >= 0 ? 'pointer' : ''; redraw(); }
          }
          return;
        }
        var dx = ev.offsetX - p.x, dy = ev.offsetY - p.y;
        p.x = ev.offsetX; p.y = ev.offsetY;
        if (pointers.size === 1 && down) {
          down.moved += Math.abs(dx) + Math.abs(dy);
          view.cx -= dx / view.scale; view.cy += dy / view.scale;
          redraw();
        } else if (pointers.size === 2 && pinch) {
          var now = pinchState();
          view.cx -= (now.x - pinch.x) / view.scale; view.cy += (now.y - pinch.y) / view.scale;
          zoomAt(now.x, now.y, now.d / pinch.d);
          pinch = now;
        }
      });
      function end(ev) {
        if (!pointers.has(ev.pointerId)) return;
        pointers.delete(ev.pointerId);
        if (down && down.moved < 6 && ev.type === 'pointerup' && !routeDest) {
          var i = pick(ev.offsetX, ev.offsetY);
          if (i >= 0) select(i, false); else if (selected >= 0) select(-1, false);
        }
        down = null;
        pinch = pointers.size === 2 ? pinchState() : null;
      }
      canvas.addEventListener('pointerup', end);
      canvas.addEventListener('pointercancel', end);
      canvas.addEventListener('pointerleave', function () { if (hover >= 0) { hover = -1; redraw(); } });
      function pinchState() {
        var a = Array.from(pointers.values());
        return { x: (a[0].x + a[1].x) / 2, y: (a[0].y + a[1].y) / 2, d: Math.max(1, Math.hypot(a[0].x - a[1].x, a[0].y - a[1].y)) };
      }
      // A mouse wheel turns in notches (lines, or whole multiples of 120 with no sideways movement); a trackpad sends small, often fractional or two-axis steps.
      function wheelNotch(ev) {
        return ev.deltaMode !== 0 || (ev.deltaX === 0 && Number.isInteger(ev.deltaY) && (ev.wheelDeltaY !== undefined ? ev.wheelDeltaY % 120 === 0 : Math.abs(ev.deltaY) >= 50));
      }
      canvas.addEventListener('wheel', function (ev) {
        if (inline && !ev.ctrlKey && !ev.metaKey) return; // the page scrolls; Ctrl (or a pinch) zooms
        ev.preventDefault();
        if (!ev.ctrlKey && !ev.metaKey && !wheelNotch(ev)) { // a trackpad's two-finger drag: pan, as dragging the map does
          cancelAnimationFrame(flight);
          view.cx += ev.deltaX / view.scale; view.cy -= ev.deltaY / view.scale;
          redraw();
          return;
        }
        var dy = ev.deltaY * (ev.deltaMode === 1 ? 16 : ev.deltaMode === 2 ? H : 1);
        zoomAt(ev.offsetX, ev.offsetY, Math.exp(-dy * (ev.ctrlKey ? 0.01 : 0.0018))); // ctrlKey: a trackpad's pinch
      }, { passive: false });
      canvas.addEventListener('dblclick', function (ev) { zoomAt(ev.offsetX, ev.offsetY, 2); });
      // The buttons zoom smoothly about the centre; clicks during a zoom add up (from where it is heading, not where it is).
      function zoomStep(f) { var t = flying || view; flyTo(t.cx, t.cy, t.scale * f, true, 200); }
      part('zoom-in').addEventListener('click', function () { zoomStep(1.6); });
      part('zoom-out').addEventListener('click', function () { zoomStep(1 / 1.6); });
      part('fit').addEventListener('click', function () { if (routeDest && route) showRoute(); else if (inline) home(true); else fit(true); });
      if (inline) return;
      eraSelect.addEventListener('change', function () { setEra(eraIndex[eraSelect.value]); });
      search(part('search'), function (i) { select(i, true); });
      search(fromInput, function (i) { setEnd('from', i); });
      search(toInput, function (i) { setEnd('to', i); });
    }

    function setEra(e) {
      era = e;
      model = modelFor(e);
      // A system the map leaves out in this era can't stay selected or on the route.
      if (selected >= 0 && model.fac[selected] < 0) selected = -1;
      if (routeFrom >= 0 && model.fac[routeFrom] < 0) { routeFrom = -1; fromInput.value = ''; }
      if (routeTo >= 0 && model.fac[routeTo] < 0) { routeTo = -1; toInput.value = ''; }
      showSystem();
      plot();
      syncURL();
      redraw();
    }

    // ---- Search ----
    var index = []; // [system, text as typed, the same folded for matching]
    function fold(s) { return s.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase().replace(/[^a-z0-9]+/g, ' ').trim(); }
    function buildSearchIndex() {
      D.systems.forEach(function (s, i) {
        index.push([i, s.n, fold(s.n), false]);
        if (s.a) s.a.split(/[,;]/).forEach(function (a) {
          a = a.replace(/\(.*?\)/g, '').trim();
          if (a && fold(a) !== fold(s.n)) index.push([i, a, fold(a), true]);
        });
      });
    }
    function byName(name) {
      if (!name) return -1;
      var f = fold(name);
      for (var k = 0; k < index.length; k++) if (index[k][2] === f && !index[k][3]) return index[k][0];
      for (k = 0; k < index.length; k++) if (index[k][2] === f) return index[k][0];
      return -1;
    }
    // The era's systems matching what's typed: a name or other name that is just that first (Terra is Sol), then names starting with it, then other names
    // starting with it, then names containing it.
    function matches(q) {
      var f = fold(q), out = [], seen = {};
      if (!f) return out;
      [function (e) { return e[2] === f; }, function (e) { return !e[3] && e[2].indexOf(f) === 0; }, function (e) { return e[3] && e[2].indexOf(f) === 0; }, function (e) { return e[2].indexOf(f) > 0; }].forEach(function (test) {
        for (var k = 0; k < index.length && out.length < 10; k++) {
          var e = index[k];
          if (seen[e[0]] || model.fac[e[0]] < 0 || !test(e)) continue;
          seen[e[0]] = true;
          out.push(e);
        }
      });
      return out;
    }
    // A search box: suggestions as typed, picked by click, Enter or the arrow keys.
    function search(input, onPick) {
      var list = input.parentNode.querySelector('.starmap-results'), items = [], at = -1;
      if (!list.id) list.id = input.id + '-results';
      input.setAttribute('aria-controls', list.id);
      function close() { list.hidden = true; input.setAttribute('aria-expanded', 'false'); at = -1; }
      function show() {
        items = matches(input.value);
        list.textContent = '';
        items.forEach(function (e, k) {
          var i = e[0], li = el('li', 'starmap-result');
          li.id = list.id + '-' + k;
          li.setAttribute('role', 'option');
          var sw = el('span', 'swatch');
          sw.style.background = colors[model.fac[i]];
          li.appendChild(sw);
          li.appendChild(el('b', null, D.systems[i].n));
          li.appendChild(el('span', 'muted', e[3] ? e[1] : ownerName(i) + (model.charted[i] ? ' (' + model.charted[i] + ')' : '')));
          li.addEventListener('pointerdown', function (ev) { ev.preventDefault(); choose(k); });
          list.appendChild(li);
        });
        list.hidden = !items.length;
        input.setAttribute('aria-expanded', items.length ? 'true' : 'false');
        at = items.length ? 0 : -1;
        mark();
      }
      function mark() {
        Array.prototype.forEach.call(list.children, function (li, k) { li.classList.toggle('active', k === at); li.setAttribute('aria-selected', k === at ? 'true' : 'false'); });
        if (at >= 0) input.setAttribute('aria-activedescendant', list.id + '-' + at); else input.removeAttribute('aria-activedescendant');
      }
      function choose(k) {
        var i = items[k][0];
        close();
        onPick(i);
      }
      input.addEventListener('input', show);
      input.addEventListener('focus', function () { if (input.value) show(); });
      input.addEventListener('blur', close);
      input.addEventListener('keydown', function (ev) {
        if (ev.key === 'ArrowDown' || ev.key === 'ArrowUp') {
          if (list.hidden) show();
          if (!items.length) return;
          at = (at + (ev.key === 'ArrowDown' ? 1 : items.length - 1)) % items.length;
          mark();
          ev.preventDefault();
        } else if (ev.key === 'Enter') {
          if (at >= 0 && !list.hidden) { choose(at); ev.preventDefault(); }
        } else if (ev.key === 'Escape') close();
      });
    }

    // ---- The selected system ----
    function ownerName(i) {
      var m = model, f = m.fac[i];
      if (f < 0) return '';
      if (m.fac2[i] >= 0) return 'Disputed: ' + D.factions[f].name + ' / ' + D.factions[m.fac2[i]].name;
      return D.factions[f].name;
    }
    function select(i, fly) {
      selected = i;
      showSystem();
      if (i >= 0 && fly) flyTo(X[i], Y[i], Math.max(view.scale, 3), true);
      syncURL();
      redraw();
    }
    function showSystem() {
      if (!systemBox) return;
      systemBox.textContent = '';
      systemBox.hidden = selected < 0;
      if (selected < 0) return;
      var i = selected, s = D.systems[i], m = model;
      var head = el('div', 'starmap-system-head');
      head.appendChild(el('h2', null, s.n));
      var close = el('button', 'starmap-close', '×');
      close.type = 'button';
      close.setAttribute('aria-label', 'Close');
      close.addEventListener('click', function () { select(-1, false); });
      head.appendChild(close);
      systemBox.appendChild(head);
      if (s.a) systemBox.appendChild(el('p', 'muted starmap-alt', s.a));
      var owner = el('p', 'starmap-owner');
      var sw = el('span', 'swatch');
      sw.style.background = m.fac2[i] >= 0 ? 'linear-gradient(135deg, ' + colors[m.fac[i]] + ' 50%, ' + colors[m.fac2[i]] + ' 50%)' : colors[m.fac[i]];
      owner.appendChild(sw);
      var f = D.factions[m.fac[i]];
      if (f.link && m.fac2[i] < 0) {
        var a = el('a', null, f.name);
        a.href = 'https://www.sarna.net/wiki/' + f.link; a.target = '_blank'; a.rel = 'noopener noreferrer';
        owner.appendChild(a);
      } else owner.appendChild(document.createTextNode(ownerName(i)));
      systemBox.appendChild(owner);
      if (m.region[i]) systemBox.appendChild(el('p', 'starmap-region', m.region[i].split('|').join(' · ')));
      if (m.charted[i]) systemBox.appendChild(el('p', 'starmap-charted', 'Last charted in ' + m.charted[i] + ': no later record, so the last known owner stands.'));
      if (inline) { inlineSystem(i); return; }
      var dist = Math.hypot(X[i], Y[i]);
      systemBox.appendChild(el('p', 'muted starmap-coords', 'X ' + fmt(X[i]) + ' · Y ' + fmt(Y[i]) + (dist ? ' · ' + fmt(dist) + ' LY from Terra' : '')));
      var actions = el('div', 'starmap-actions');
      actions.appendChild(action('Route from here', function () { setEnd('from', i); }));
      actions.appendChild(action('Route to here', function () { setEnd('to', i); }));
      if (s.l) {
        var link = el('a', 'starmap-sarna', 'Sarna');
        link.href = 'https://www.sarna.net/wiki/' + s.l; link.target = '_blank'; link.rel = 'noopener noreferrer';
        actions.appendChild(link);
      }
      systemBox.appendChild(actions);
    }
    // Inline, the card's last lines: You are here on the command's system, then the full map at it and Sarna.
    function inlineSystem(i) {
      var s = D.systems[i];
      if (i === here) { var you = el('p', 'starmap-route-sum'); you.appendChild(el('b', null, 'You are here')); systemBox.appendChild(you); }
      var actions = el('div', 'starmap-actions');
      var full = el('a', null, 'Open on the star map');
      full.href = fullAt(i);
      actions.appendChild(full);
      if (s.l) {
        var link = el('a', 'starmap-sarna', 'Sarna');
        link.href = 'https://www.sarna.net/wiki/' + s.l; link.target = '_blank'; link.rel = 'noopener noreferrer';
        actions.appendChild(link);
      }
      systemBox.appendChild(actions);
    }
    function pathLength(path) {
      var total = 0;
      for (var k = 1; k < path.length; k++) total += Math.hypot(X[path[k]] - X[path[k - 1]], Y[path[k]] - Y[path[k - 1]]);
      return total;
    }
    function action(label, f) { var b = el('button', null, label); b.type = 'button'; b.addEventListener('click', f); return b; }
    function fmt(v) { return (Math.round(v * 10) / 10).toLocaleString('en-US', { maximumFractionDigits: 1 }).replace('-', '−'); }

    // ---- Routes ----
    function setEnd(which, i, quiet) {
      if (which === 'from') { routeFrom = i; fromInput.value = D.systems[i].n; } else { routeTo = i; toInput.value = D.systems[i].n; }
      plot();
      if (!quiet) syncURL();
      redraw();
    }
    function plot() {
      if (!routeResult) return;
      routeResult.textContent = '';
      route = null;
      if (routeFrom < 0 || routeTo < 0) {
        if (routeFrom >= 0 || routeTo >= 0) routeResult.appendChild(el('p', 'muted', 'Pick the other end.'));
        return;
      }
      var path = jumps(routeFrom, routeTo);
      if (!path) {
        routeResult.appendChild(el('p', 'form-error', D.systems[routeTo].n + ' can’t be reached from ' + D.systems[routeFrom].n + ' in jumps of ' + JUMP + ' LY or less.'));
        return;
      }
      var total = pathLength(path);
      route = { path: path, total: total };
      var jumpsN = path.length - 1;
      var sum = el('p', 'starmap-route-sum');
      sum.appendChild(el('b', null, jumpsN + (jumpsN === 1 ? ' jump' : ' jumps')));
      sum.appendChild(document.createTextNode(' · ' + fmt(total) + ' LY'));
      routeResult.appendChild(sum);
      var ol = el('ol', 'starmap-stops');
      path.forEach(function (i, k) {
        var li = el('li');
        var sw = el('span', 'swatch');
        sw.style.background = colors[model.fac[i]];
        li.appendChild(sw);
        var name = el('button', 'starmap-stop', D.systems[i].n);
        name.type = 'button';
        name.addEventListener('click', function () { select(i, true); });
        li.appendChild(name);
        if (k) li.appendChild(el('span', 'muted', fmt(Math.hypot(X[i] - X[path[k - 1]], Y[i] - Y[path[k - 1]])) + ' LY'));
        ol.appendChild(li);
      });
      routeResult.appendChild(ol);
      var row = el('div', 'starmap-actions');
      row.appendChild(action('Show route', function () { showRoute(); }));
      row.appendChild(action('Clear', function () { routeFrom = routeTo = -1; fromInput.value = toInput.value = ''; plot(); syncURL(); redraw(); }));
      routeResult.appendChild(row);
    }
    // A route map's destination: the jump route from the command's system to it, framed (Find a contract moves it as a contract is picked). Before the data
    // is in, it is kept for init.
    function routeToSystem(name, animate) {
      routeDest = name;
      root.dataset.to = name;
      if (!D) return;
      var dest = byName(name);
      var path = here >= 0 && dest >= 0 ? jumps(here, dest) : null;
      selected = dest;
      root.dataset.jumps = path ? path.length - 1 : '';
      if (path && path.length > 1) {
        route = { path: path, total: pathLength(path) };
        showRoute(animate);
      } else {
        route = null;
        home(animate);
      }
      redraw();
    }
    function showRoute(animate) {
      var minX = 1e9, minY = 1e9, maxX = -1e9, maxY = -1e9;
      route.path.forEach(function (i) { minX = Math.min(minX, X[i]); maxX = Math.max(maxX, X[i]); minY = Math.min(minY, Y[i]); maxY = Math.max(maxY, Y[i]); });
      flyTo((minX + maxX) / 2, (minY + maxY) / 2, Math.min(W / (maxX - minX + 60), H / (maxY - minY + 60)) * 0.8, animate !== false);
    }
    // The fewest jumps of at most JUMP light years from a to b between the era's systems, the shortest of those; null if b can't be reached.
    function jumps(a, b) {
      if (a === b) return [a];
      var g = model.jumpGrid || (model.jumpGrid = hashGrid(model.visible, JUMP));
      var cost = new Float64Array(N).fill(Infinity), prev = new Int32Array(N).fill(-1), heap = [];
      function push(i, c) { heap.push([c, i]); var k = heap.length - 1; while (k) { var p = (k - 1) >> 1; if (heap[p][0] <= heap[k][0]) break; var t = heap[p]; heap[p] = heap[k]; heap[k] = t; k = p; } }
      function pop() {
        var top = heap[0], last = heap.pop();
        if (heap.length) {
          heap[0] = last;
          var k = 0;
          for (;;) { var l = 2 * k + 1, r = l + 1, mn = k; if (l < heap.length && heap[l][0] < heap[mn][0]) mn = l; if (r < heap.length && heap[r][0] < heap[mn][0]) mn = r; if (mn === k) break; var t = heap[mn]; heap[mn] = heap[k]; heap[k] = t; k = mn; }
        }
        return top;
      }
      var JUMP_COST = 1e5; // a jump outweighs any distance, so fewer jumps always win and distance breaks ties
      cost[a] = 0;
      push(a, 0);
      while (heap.length) {
        var top = pop(), c = top[0], i = top[1];
        if (c > cost[i]) continue;
        if (i === b) break;
        near(g, X[i], Y[i], JUMP, function (j) {
          var d = Math.hypot(X[j] - X[i], Y[j] - Y[i]);
          if (d > JUMP || j === i) return;
          var nc = c + JUMP_COST + d;
          if (nc < cost[j]) { cost[j] = nc; prev[j] = i; push(j, nc); }
        });
      }
      if (prev[b] < 0) return null;
      var path = [b];
      while (path[0] !== a) path.unshift(prev[path[0]]);
      return path;
    }

    // Inline: the full map's URL (data-full, at the command's era) with a system selected.
    function fullAt(i) {
      var u = new URL(root.dataset.full || '/starmap/', location.href);
      u.searchParams.set('sys', D.systems[i].n);
      return u.pathname + u.search;
    }

    // ---- The URL keeps the year, the selected system and the route, so a reload or a link shows the same ----
    function syncURL() {
      if (inline) return;
      var q = new URLSearchParams();
      q.set('era', D.eras[era].key);
      if (selected >= 0) q.set('sys', D.systems[selected].n);
      if (routeFrom >= 0) q.set('from', D.systems[routeFrom].n);
      if (routeTo >= 0) q.set('to', D.systems[routeTo].n);
      history.replaceState(null, '', location.pathname + '?' + q.toString());
    }

    return { routeTo: function (name) { routeToSystem(name, true); } };
  }
})();
