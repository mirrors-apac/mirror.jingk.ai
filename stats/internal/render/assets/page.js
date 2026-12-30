import { Globe } from "./globe.js";

const still = matchMedia("(prefers-reduced-motion: reduce)").matches;
const narrow = matchMedia("(max-width: 860px)");
const $ = (id) => document.getElementById(id);
const clamp01 = (v) => Math.min(1, Math.max(0, v));
const glide = (v) => v * v * v * (v * (v * 6 - 15) + 10);
const mix = (a, b, t) => a + (b - a) * t;
const JOURNEY = 2.8;
const REWIND = 3000;
const DOCK_ORDER = [0, 2, 1, 3];
const make = (tag, className, ...children) => {
  const node = document.createElement(tag);
  node.className = className;
  node.append(...children);
  return node;
};

class Counter {
  constructor(node) {
    this.node = node;
    this.values = [];
  }

  show(text) {
    const parts = text.split(/([\d,]+(?:\.\d+)?)/);
    const goals = parts.filter((_, i) => i % 2).map((s) => parseFloat(s.replaceAll(",", "")));
    const from = goals.map((_, i) => this.values[i] ?? 0);
    const began = performance.now();
    cancelAnimationFrame(this.running);
    this.values = goals;
    if (still) {
      this.node.textContent = text;
      return;
    }
    const step = (now) => {
      const t = clamp01((now - began) / 1600), k = 1 - Math.pow(1 - t, 4);
      this.node.textContent = t === 1 ? text : parts.map((s, i) => {
        if (i % 2 === 0) return s;
        const digits = (s.split(".")[1] ?? "").length, n = (i - 1) / 2;
        return mix(from[n], goals[n], k).toLocaleString("en", { minimumFractionDigits: digits, maximumFractionDigits: digits });
      }).join("");
      if (t < 1) this.running = requestAnimationFrame(step);
    };
    this.running = requestAnimationFrame(step);
  }
}

class Logos {
  constructor({ icons, repos }) {
    this.icons = icons;
    this.repos = repos;
  }

  has(repo) {
    return repo in this.repos;
  }

  draw(repo) {
    if (!this.has(repo)) return make("span", "logo letter", repo[0].toUpperCase());
    const { icon, color } = this.repos[repo];
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg"), path = document.createElementNS(svg.namespaceURI, "path");
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("class", "logo");
    svg.setAttribute("aria-hidden", "true");
    svg.style.fill = color;
    path.setAttribute("d", this.icons[icon]);
    svg.append(path);
    return svg;
  }
}

class Rewind {
  constructor(node) {
    const [year, month] = node.dataset.since.split("-").map(Number);
    const today = new Date(), goal = year * 12 + month - 1, start = today.getFullYear() * 12 + today.getMonth();
    const names = new Intl.DateTimeFormat("en", { month: "long" });
    const began = performance.now();
    const step = (now) => {
      const t = clamp01((now - began) / REWIND), at = Math.round(mix(start, goal, glide(t)));
      node.lastElementChild.textContent = `${names.format(new Date(2000, at % 12))} ${Math.floor(at / 12)}`;
      if (t < 1) requestAnimationFrame(step);
    };
    if (!still) step(began);
  }
}

class Page {
  constructor(data, logos, globe, start) {
    this.logos = logos;
    this.data = data;
    this.globe = globe;
    this.cards = data[start].kpis.map(({ label }) => {
      const value = make("p", "value"), note = make("p", "note");
      const back = make("i", "back"), card = make("div", "kpi", back, make("p", "label", label), value, note);
      $("kpis").append(card);
      return { card, back, note, counter: new Counter(value) };
    });
    this.show(start);
    this.tabs = [...document.querySelectorAll("[role=tab]")];
    this.tabs.forEach((tab, i) => {
      tab.addEventListener("click", () => this.pick(i));
      tab.addEventListener("keydown", (e) => {
        const step = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
        if (step) this.pick((i + step + this.tabs.length) % this.tabs.length).focus();
      });
    });
    document.querySelector("nav").addEventListener("click", (e) => e.target.dataset.range && this.show(e.target.dataset.range));
    $("cue").addEventListener("click", () => scrollTo({ top: 40, behavior: "smooth" }));
    this.sliding = [document.querySelector("nav"), $("daily")];
    this.measure();
    new ResizeObserver(() => this.measure()).observe($("slots").parentElement);
    addEventListener("resize", () => this.measure());
    this.place(performance.now());
  }

  show(range) {
    const d = this.data[range];
    document.querySelectorAll("[data-range]").forEach((b) => b.setAttribute("aria-pressed", b.dataset.range === range));
    d.kpis.forEach(({ value, note }, i) => {
      this.cards[i].counter.show(value);
      this.cards[i].note.textContent = note;
      this.cards[i].note.title = note;
    });
    $("said").textContent = `${d.period}: ${d.kpis.map(({ label, value }) => `${label} ${value}`).join(", ")}`;
    $("countries").replaceChildren(...this.rows(d.countries, new Set(d.globe?.points.map((p) => p.code))));
    $("repos").replaceChildren(...this.rows(d.repos, new Set()));
    $("releases").replaceChildren(...(d.releases.length ? d.releases.map((r) => this.release(r)) : [this.empty()]));
    $("sync").replaceChildren(...(d.sync.length ? d.sync.map((s, i) => this.repo(s, i)) : [this.empty()]));
    this.days(d.daily);
    $("updated").textContent = d.updated;
    if (this.tabs) this.replay();
    this.globe?.setTraffic(d.globe);
  }

  pick(chosen) {
    this.tabs.forEach((tab, i) => {
      tab.setAttribute("aria-selected", i === chosen);
      tab.tabIndex = i === chosen ? 0 : -1;
      $(tab.getAttribute("aria-controls")).hidden = i !== chosen;
    });
    this.replay();
    return this.tabs[chosen];
  }

  replay() {
    $("tabs").classList.remove("shown");
    void $("tabs").offsetWidth;
    $("tabs").classList.toggle("shown", document.body.classList.contains("away"));
  }

  empty() {
    return make("p", "empty", "Nothing recorded yet");
  }

  rows(all, places) {
    return all.length ? all.map((r, i) => this.row(r, i, places.has(r.code))) : [this.empty()];
  }

  row(r, i, flies) {
    const logo = this.logos.has(r.name) ? [this.logos.draw(r.name)] : [];
    const bar = make("i", ""), node = make(flies ? "button" : "div", "row", make("span", "who", ...logo, r.name), make("span", "meter", bar), make("span", "n", r.bytes), make("span", "p", r.percent));
    bar.style.setProperty("--w", r.width);
    node.style.setProperty("--i", i);
    if (flies && this.globe) {
      node.addEventListener("click", () => this.globe.fly(r.code));
      node.addEventListener("pointerenter", () => { this.globe.lit = r.code; });
      node.addEventListener("pointerleave", () => { this.globe.lit = null; });
    }
    return node;
  }

  release(r) {
    const stack = make("div", "stack", ...r.parts.map((p) => { const n = make("i", p.other ? "other" : ""); n.style.width = p.width + "%"; return n; }));
    return make("div", "release", make("p", "", r.distro), stack, make("div", "keys", ...r.parts.map((p) => make("span", "key", make("i", p.other ? "other" : ""), `${p.release} ${p.percent}`))));
  }

  repo(s, i) {
    const badge = s.coverage ? [make("span", `badge ${s.coverage.toLowerCase()}`, s.coverage)] : [];
    const name = make(s.listing ? "a" : "span", "name", s.repo);
    if (s.listing) {
      name.href = s.listing;
      name.title = `See this mirror on ${s.repo}'s official list`;
    }
    const dot = make("i", s.late ? "dot late" : "dot"), when = make("span", "when", s.late ? `${s.status} · ${s.lag}` : s.lag, dot);
    when.title = `${s.status}, last synced ${s.lag} ago`;
    const node = make("div", "repo", this.logos.draw(s.repo), name, ...badge, when);
    if (s.keeps?.length) node.append(make("span", "keeps", ...s.keeps.map((k) => make("span", "badge", k))));
    node.style.setProperty("--i", i);
    return node;
  }

  days(daily) {
    $("daily").hidden = !daily;
    if (!daily) return;
    $("daily-title").textContent = daily.title;
    const every = Math.ceil(daily.bars.length / 5), box = document.querySelector(".days");
    box.classList.toggle("dense", daily.bars.length > 40);
    box.replaceChildren(...daily.bars.map((d, i) => {
      const web = make("b", "http"), rsync = make("b", "rsync");
      web.style.setProperty("--h", d.http);
      rsync.style.setProperty("--h", d.rsync);
      const label = i % every === Math.floor(every / 2) ? make("span", "", d.label) : "";
      const node = make("div", d.partial ? "day partial" : "day", make("div", "plot", rsync, web), make("div", "label", label));
      node.title = d.tip;
      return node;
    }));
  }

  place(now) {
    requestAnimationFrame((next) => this.place(next));
    const dt = Math.min(0.05, Math.max(0, (now - (this.at ?? now)) / 1000));
    this.at = now;
    if (scrollY > 6) this.open = true;
    else if (scrollY < 1) this.open = still;
    this.travel = this.travel === undefined || still ? Number(this.open) : clamp01(this.travel + (this.open ? dt : -dt) / JOURNEY);
    if (this.travel === this.drawn) return;
    this.drawn = this.travel;
    this.draw(glide(this.travel));
  }

  measure() {
    const box = (n) => n.getBoundingClientRect();
    this.wide = innerWidth;
    this.tall = innerHeight;
    this.small = narrow.matches;
    this.hero = Math.min(4.2, (this.wide - 40) / 190);
    this.slots = [...$("slots").children].map(box);
    const docks = [...$("docks").children].map(box);
    this.docks = DOCK_ORDER.map((i) => docks[i]);
    $("brand").style.fontSize = `${20 * this.hero}px`;
    this.cards.forEach(({ card }, i) => { card.style.width = this.small ? "" : `${this.docks[i].width}px`; });
    if (this.globe) this.globe.room = this.small
      ? Math.min(0.62, 0.92 * this.wide / this.tall)
      : Math.min(0.8, Math.max(0.5, (this.wide - 2 * $("side").offsetWidth - 96) / this.tall));
    this.drawn = undefined;
  }

  draw(p) {
    const settle = clamp01((p - 0.7) / 0.3), away = p > 0.72;
    if (this.globe) this.globe.progress = p;
    document.body.classList.toggle("moving", p > 0 && p < 1);
    if (document.body.classList.contains("away") !== away) {
      document.body.classList.toggle("away", away);
      this.replay();
    }
    this.brand(p);
    $("cue").style.opacity = $("shade").style.opacity = 1 - clamp01(p * 4);
    $("cue").style.visibility = p > 0.25 ? "hidden" : "";
    $("veil").style.opacity = settle;
    $("side").style.visibility = $("panels").style.visibility = $("foot").style.visibility = settle < 0.02 ? "hidden" : "";
    $("panels").style.opacity = $("foot").style.opacity = settle;
    $("panels").style.transform = `translateX(${mix(-40, 0, settle)}px)`;
    for (const node of this.sliding) {
      node.style.opacity = settle;
      node.style.transform = `translateX(${mix(40, 0, settle)}px)`;
    }
    this.cards.forEach(({ card, back }, i) => {
      card.style.transform = this.small ? `translateY(${mix(Math.max(0, this.tall - 372), 0, p)}px)` : this.flight(i, p);
      back.style.opacity = this.small ? 1 : p;
    });
  }

  brand(p) {
    const left = this.small ? 0 : Math.max(0, this.wide / 2 - 604), top = this.tall * (this.small ? 0.14 : 0.2);
    $("brand").style.transform = `translate(${mix(left, 0, p)}px,${mix(top, 0, p)}px) scale(${mix(1, 1 / this.hero, p)})`;
    if ($("since")) $("since").style.transform = `translate(${mix(left + 3, 0, p)}px,${mix(top + 27 * this.hero, 26, p)}px) scale(${mix(1, this.small ? 0.8 : 0.58, p)})`;
  }

  flight(i, p) {
    const a = this.slots[i], b = this.docks[i], arc = (i % 2 ? 1 : -1) * 52 * Math.sin(Math.PI * p);
    return `translate(${mix(a.left, b.left, p)}px,${mix(a.top, b.top, p) + arc}px) scale(${mix(Math.min(1.5, a.width / b.width), 1, p)})`;
  }
}

if ($("since")) new Rewind($("since"));

const openGlobe = () => {
  try {
    const globe = new Globe($("space"), still);
    globe.loadMaps().catch((err) => console.error(err));
    return globe;
  } catch (err) {
    console.error(err);
    return null;
  }
};

const globe = openGlobe();
try {
  const [data, logos] = await Promise.all(["data.json", "logos.json"].map(async (name) => {
    const answer = await fetch(name);
    if (!answer.ok) throw new Error(`${name}: ${answer.status}`);
    return answer.json();
  }));
  new Page(data, new Logos(logos), globe, document.body.dataset.range);
} catch (err) {
  console.error(err);
  $("cue").replaceWith(make("p", "failed", "The statistics could not be loaded. Please try again in a few minutes."));
}
