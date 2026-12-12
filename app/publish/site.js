"use strict";
const $ = (selector) => document.querySelector(selector);
const theme = $("#theme");
function setDark(dark) {
  document.documentElement.classList.toggle("dark", dark);
  theme.setAttribute("aria-pressed", String(dark));
  theme.title = dark ? "Use light theme" : "Use dark theme";
}
let dark = matchMedia("(prefers-color-scheme:dark)").matches;
try {
  dark = (localStorage.groveTheme || (dark ? "dark" : "light")) === "dark";
} catch {}
setDark(dark);
theme.hidden = false;
theme.onclick = () => {
  setDark(!document.documentElement.classList.contains("dark"));
  try {
    localStorage.groveTheme = document.documentElement.className || "light";
  } catch {}
};

const dialog = $("dialog"),
  find = $("#find"),
  results = $("dialog nav");
function search() {
  const query = find.value.trim().toLowerCase();
  results.replaceChildren();
  for (const note of groveNotes) {
    if (query && !note.text.includes(query)) continue;
    const link = document.createElement("a");
    link.href = note.path;
    link.textContent = note.title;
    results.append(link);
  }
  if (!results.childElementCount) results.textContent = "No matching notes";
}
if (groveNotes.length) {
  $("#search").hidden = false;
  $("#search").onclick = () => {
    dialog.showModal();
    find.value = "";
    find.focus();
    search();
  };
  $("#close").onclick = () => dialog.close();
  find.oninput = search;
  find.onkeydown = (e) => {
    if (e.key === "Enter") results.querySelector("a")?.click();
  };
  document.addEventListener("keydown", (e) => {
    if (!dialog.open && (e.key === "/" || ((e.metaKey || e.ctrlKey) && e.key === "k"))) {
      e.preventDefault();
      $("#search").click();
    }
  });
}

// The same family of trefoil curves as the portfolio's Orbit.
if ($("#trefoil")) {
  const { sin, cos, PI } = Math,
    step = PI / 9;
  const strand = (phase) => {
    const a = 74 + 32 * cos(phase),
      b = 116 + 34 * sin(phase);
    function point(t, offset = 0) {
      const x = a * sin(t) + b * sin(2 * t) + offset * (a * cos(t) + 2 * b * cos(2 * t));
      const y = a * cos(t) - b * cos(2 * t) + offset * (-a * sin(t) + 2 * b * sin(2 * t));
      return x.toFixed(1) + " " + y.toFixed(1);
    }
    let path = "M" + point(0) + "C" + point(0, step / 3);
    for (let i = 1; i <= 6; i++)
      path += (i === 1 ? " " : "S") + point(i * step, -step / 3) + " " + point(i * step);
    return path;
  };
  $("#trefoil").setAttribute("d", Array.from({ length: 72 }, (_, i) => strand((i * PI) / 36)).join(""));
  $(".orbit").removeAttribute("hidden");
  const title = $(".brand").textContent.trim();
  const split = title.lastIndexOf(" ") + 1;
  const ending = $(".hero h1 span");
  ending.textContent = title.slice(split);
  $(".hero h1").replaceChildren(title.slice(0, split), ending);
}

const headings = [...document.querySelectorAll("article h2,article h3,section h2")];
if (headings.length) {
  $("aside").hidden = $("#contents").hidden = false;
  const links = headings.map((el, i) => {
    el.id = "section-" + (i + 1);
    const link = document.createElement("a");
    link.textContent = el.textContent;
    link.href = "#" + el.id;
    $("#contents nav").append(link);
    return link;
  });
  function trackSection() {
    const index = headings.findLastIndex((h) => h.getBoundingClientRect().top <= 80);
    links.forEach((a, i) => {
      if (i === index) a.setAttribute("aria-current", "location");
      else a.removeAttribute("aria-current");
    });
  }
  addEventListener("scroll", trackSection, { passive: true });
  trackSection();
}

const current = groveNotes.find(
  (n) =>
    location.pathname.endsWith("/" + n.path) || location.pathname.endsWith("/" + n.path.slice(0, -5)),
);
const nodes = new Map(groveNotes.map((n, i) => [n.path, { ...n, neighbors: new Set(), color: i % 4 }]));
for (const n of nodes.values()) {
  for (const target of n.links || []) {
    n.neighbors.add(target);
    nodes.get(target).neighbors.add(n.path);
  }
}
const graph = $(".graph");
if (graph && nodes.size) initGraph();

function initGraph() {
  const map = $(".map"),
    buttons = graph.querySelectorAll("button");
  const entries = new Map(
    [...document.querySelectorAll(".entry")].map((a) => [a.getAttribute("href"), a]),
  );
  const ordered = [...nodes.values()].sort((a, b) => b.neighbors.size - a.neighbors.size);
  const center = current ? nodes.get(current.path) : ordered[0];
  const near = current ? [center, ...Array.from(center.neighbors, (p) => nodes.get(p))] : ordered;
  if (near.length < 2) return;
  if (current) $("aside").hidden = $("#related").hidden = false;
  graph.hidden = false;
  let zoom = 1,
    selected = center;
  function svg(tag, attrs, parent = map) {
    const el = document.createElementNS(map.namespaceURI, tag);
    for (const [key, value] of Object.entries(attrs)) el.setAttribute(key, value);
    parent.append(el);
    return el;
  }
  for (const [path, entry] of entries) {
    const n = nodes.get(path);
    entry.dataset.color = n.color;
    entry.onmouseenter = entry.onfocus = () => highlight(n);
    entry.onmouseleave = entry.onblur = () => highlight(center);
  }
  let points, edges, label, caption, w, h;
  function highlight(n) {
    selected = n;
    if (!points?.has(n.path)) {
      draw();
      return;
    }
    const { x, y } = points.get(n.path);
    for (const [path, p] of points) p.link.classList.toggle("active", path === n.path);
    for (const [path, entry] of entries)
      entry.classList.toggle("active", path === n.path && n !== center);
    for (const e of edges) e.line.classList.toggle("hot", e.from === n.path || e.to === n.path);
    const limit = Math.min(30, Math.floor((w - 50) / 9));
    caption.textContent = n.title.length > limit ? n.title.slice(0, limit - 1) + "…" : n.title;
    const width = Math.min(w - 16, caption.getComputedTextLength() + 26);
    const left = Math.max(8, Math.min(w - width - 8, x - width / 2));
    label.firstChild.setAttribute("width", width);
    caption.setAttribute("x", width / 2);
    label.setAttribute("transform", "translate(" + left + " " + (y > h - 90 ? y - 48 : y + 18) + ")");
  }
  function draw() {
    w = map.clientWidth;
    h = map.clientHeight;
    if (!w || !h) return;
    map.replaceChildren();
    // Bound SVG size on large libraries. A focused row always joins the graph.
    const visible = near.slice(0, 180);
    if (!visible.includes(selected)) visible.push(selected);
    const count = visible.length;
    points = new Map();
    edges = [];
    visible.forEach((n, i) => {
      // Small networks need a vertical spread as well as a horizontal one.
      const angle = count <= 3 ? (i === 1 ? -0.8 : 2.42) : i * 2.4 - 2.85;
      const radius = zoom * Math.sqrt(i / (count - 1));
      const x = w / 2 + Math.cos(angle) * radius * (w / 2 - 36);
      const y = h / 2 + Math.sin(angle) * radius * (h / 2 - 46);
      points.set(n.path, { x, y });
    });
    // Draw linked clusters together without allowing nodes to pile up.
    const pairs = [];
    for (const [path, p] of points) {
      for (const target of nodes.get(path).neighbors) {
        if (path < target && points.has(target)) pairs.push([p, points.get(target)]);
      }
    }
    const positions = [...points.values()];
    const gap = Math.min(70, Math.sqrt((w * h) / count) * 0.65) * zoom;
    for (let pass = 0; pass < 32; pass++) {
      for (const [p, q] of pairs) {
        const dx = q.x - p.x,
          dy = q.y - p.y;
        if (Math.hypot(dx, dy) < gap * 2.4) continue;
        p.x += dx * 0.017;
        p.y += dy * 0.017;
        q.x -= dx * 0.017;
        q.y -= dy * 0.017;
      }
      for (let i = 0; i < count; i++) {
        const p = positions[i];
        for (let j = i + 1; j < count; j++) {
          const q = positions[j];
          const dx = q.x - p.x,
            dy = q.y - p.y,
            d = Math.hypot(dx, dy);
          if (d >= gap) continue;
          const push = ((gap - d) / Math.max(d, 1)) * 0.28;
          p.x -= dx * push;
          p.y -= dy * push;
          q.x += dx * push;
          q.y += dy * push;
        }
        p.x = Math.max(20, Math.min(w - 20, p.x));
        p.y = Math.max(22, Math.min(h - 52, p.y));
      }
    }
    for (const [path, p] of points) {
      for (const target of nodes.get(path).neighbors) {
        const q = points.get(target);
        if (!q || path > target) continue;
        const mx = (p.x + q.x) / 2 + (q.y - p.y) * 0.09,
          my = (p.y + q.y) / 2 + (p.x - q.x) * 0.09;
        const line = svg("path", {
          d: "M" + p.x + " " + p.y + " Q" + mx + " " + my + " " + q.x + " " + q.y,
        });
        edges.push({ from: path, to: target, line });
      }
    }
    for (const [path, p] of points) {
      const n = nodes.get(path);
      const a = (p.link = svg("a", { href: path, "aria-label": n.title, "data-color": n.color }));
      svg("circle", { cx: p.x, cy: p.y, r: 14, opacity: 0 }, a);
      svg("circle", { cx: p.x, cy: p.y, r: Math.min(11, 4 + Math.sqrt(n.neighbors.size) * 2) }, a);
      a.onmouseenter = a.onfocus = () => highlight(n);
      a.onmouseleave = a.onblur = () => highlight(center);
    }
    label = svg("g", { "pointer-events": "none", "aria-hidden": "true" });
    svg("rect", { height: 29, rx: 14 }, label);
    caption = svg("text", { y: 19 }, label);
    highlight(selected);
  }
  buttons[0].onclick = () => {
    zoom = Math.max(0.45, zoom - 0.2);
    draw();
  };
  buttons[1].onclick = () => {
    zoom = Math.min(1.6, zoom + 0.2);
    draw();
  };
  buttons[2].onclick = () => {
    const expanded = graph.classList.toggle("expanded");
    buttons[2].setAttribute("aria-pressed", String(expanded));
    buttons[2].setAttribute("aria-label", expanded ? "Collapse graph" : "Expand graph");
    zoom = 1;
    draw();
  };
  addEventListener("keydown", (e) => {
    if (e.key === "Escape" && !dialog.open && graph.classList.contains("expanded")) buttons[2].click();
  });
  new ResizeObserver(draw).observe(map);
  draw();
  document.fonts.ready.then(() => highlight(selected));
}
