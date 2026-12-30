import { dateTime, el, keyName, nistTexts, number, plural, setDefault, setText, start, t, winnerItem } from "./i18n.js";

const $ = (id) => document.getElementById(id);
const canvas = $("wheel");
const TURN = 2 * Math.PI;
const colours = ["#fff2d5", "#e5472d", "#f6b62f", "#86cdc8"];
const inks = ["#14363a", "#ffffff", "#2b1d00", "#0d2629"];
const calm = matchMedia("(prefers-reduced-motion: reduce)");

let state = null;
let angle = 0; // rotation of the wheel
let motion = null; // the spin being animated
let entries = []; // what the wheel shows
let picture = null; // the wheel drawn once, then only rotated

function paint() {
  const size = Math.round(canvas.clientWidth * Math.min(devicePixelRatio || 1, 2));
  if (!size) return;
  if (!picture || picture.width !== size || picture.entries !== entries) {
    picture = document.createElement("canvas");
    picture.width = picture.height = size;
    picture.entries = entries;
    drawWheel(picture.getContext("2d"), size);
  }
  if (canvas.width !== size) canvas.width = canvas.height = size;
  const c = canvas.getContext("2d");
  c.clearRect(0, 0, size, size);
  c.save();
  c.translate(size / 2, size / 2);
  c.rotate(angle);
  c.drawImage(picture, -size / 2, -size / 2);
  c.restore();
}

function colourOf(i, n) {
  // Neighbours never share a colour, the last and first slices included.
  return i === n - 1 && i > 0 && i % 4 === 0 ? 2 : i % 4;
}

function drawWheel(c, size) {
  const r = size / 2;
  const n = entries.length;
  c.translate(r, r);
  c.fillStyle = "#0d2629";
  c.beginPath();
  c.arc(0, 0, r, 0, TURN);
  c.fill();
  const rim = r * 0.955;
  if (!n) {
    c.fillStyle = "#24494c";
    c.beginPath();
    c.arc(0, 0, rim, 0, TURN);
    c.fill();
  }
  const slice = TURN / (n || 1);
  const font = Math.min(r * 0.1, slice * rim * 0.62);
  for (let i = 0; i < n; i++) {
    const colour = colourOf(i, n);
    c.fillStyle = colours[colour];
    c.beginPath();
    c.moveTo(0, 0);
    c.arc(0, 0, rim, i * slice, (i + 1) * slice);
    c.fill();
    if (font < size / 110) continue; // too thin to read: the readout shows the name
    c.save();
    c.rotate((i + 0.5) * slice);
    c.fillStyle = inks[colour];
    c.font = `600 ${font}px "Segoe UI", system-ui, sans-serif`;
    c.textAlign = "right";
    c.textBaseline = "middle";
    const room = rim * 0.76;
    const width = c.measureText(entries[i].name).width;
    if (width > room) c.font = `600 ${Math.max(font * 0.55, (font * room * 0.98) / width)}px "Segoe UI", system-ui, sans-serif`;
    c.fillText(fit(c, entries[i].name, room), rim * 0.95, 0);
    c.restore();
  }
  c.fillStyle = "#0d2629";
  c.beginPath();
  c.arc(0, 0, r * 0.16, 0, TURN);
  c.fill();
  c.fillStyle = "#fff2d5";
  c.beginPath();
  c.arc(0, 0, r * 0.06, 0, TURN);
  c.fill();
}

function fit(c, name, width) {
  if (c.measureText(name).width <= width) return name;
  const letters = [...name];
  while (letters.length > 1 && c.measureText(letters.join("") + "…").width > width) letters.pop();
  return letters.join("") + "…";
}

// The pointer is at the top, a quarter turn before angle zero.
function underPointer() {
  const at = (((-TURN / 4 - angle) % TURN) + TURN) % TURN;
  return entries[Math.min(entries.length - 1, Math.floor((at / TURN) * entries.length))];
}

function begin(spin) {
  entries = spin.entries;
  const slice = TURN / entries.length;
  const target = -TURN / 4 - (spin.winner + spin.offset) * slice;
  const turns = Math.max(3, Math.round(spin.durationMs / 1100));
  const from = angle % TURN;
  motion = {
    spin, from,
    to: target + TURN * (turns + Math.ceil((from - target) / TURN)),
    start: performance.now() - spin.elapsedMs,
  };
  $("announce").textContent = "";
  requestAnimationFrame(frame);
}

function frame(now) {
  if (!motion) return;
  const p = Math.min(1, (now - motion.start) / motion.spin.durationMs);
  if (p < 1 && calm.matches) {
    setTimeout(() => requestAnimationFrame(frame), 100);
    readout(t("spinning"), "", "moving");
    return;
  }
  const eased = 1 - (1 - p) ** 4;
  angle = motion.from + (motion.to - motion.from) * eased;
  paint();
  if (p < 1) {
    readout(t("spinning"), underPointer().name, "moving");
    requestAnimationFrame(frame);
    return;
  }
  const { spin } = motion;
  motion = null;
  const name = spin.entries[spin.winner].name;
  won(name, spin.source);
  $("announce").textContent = `${t("winner")}: ${name}`;
}

function readout(kicker, text, mode, source) {
  const box = $("readout");
  if (box.className !== "readout " + mode) box.className = "readout " + mode;
  $("kicker").textContent = kicker;
  $("current").textContent = text;
  const warn = source === "fallback" || source === "simulated";
  $("warning").hidden = !warn;
  if (warn) $("warning").textContent = t("source_" + source);
}

const won = (name, source) => readout(t("winner"), name, "won", source);

function render() {
  if (!state) return;
  document.title = $("title").textContent = state.title || t("wheel");
  if (state.spin && motion?.spin.round !== state.spin.round) begin(state.spin);
  if (!motion && !state.spin) {
    const same = entries.length === state.entries.length && entries.every((e, i) => e.id === state.entries[i].id);
    if (!same) {
      entries = state.entries;
      paint();
    }
    const last = state.winners[0];
    if (last) won(last.name, last.source);
    else readout(entries.length ? plural("ready", entries.length) : t("noNames"), "", "idle");
  }
  $("no-winners").hidden = state.winners.length > 0;
  $("winners").replaceChildren(...state.winners.map(winnerItem));
  $("source").textContent = state.source && t("next_" + state.source, { key: keyName(state.keyType) });
  renderNist(state.nist);
}

function renderNist(nist) {
  const box = $("nist");
  box.hidden = !nist;
  if (!nist) return;
  box.className = nist.verdict;
  $("verdict").textContent = t("v_" + nist.verdict);
  const words = nistTexts(nist, state.keyType);
  setText($("nist-note"), words.note);
  const rows = [];
  if (nist.result) {
    rows.push(
      ["measured", t(words.perBit, { n: number(nist.result.minEntropy, 3) })],
      ["required", t(words.perBit, { n: number(nist.threshold, 3) })],
      [words.samples, number(nist.result.samples)],
      ["tested", dateTime(nist.result.time)],
    );
  }
  $("nist-details").replaceChildren(...rows.flatMap(([k, v]) => [el("dt", "", t(k)), el("dd", "", v)]));
}

function connect() {
  const events = new EventSource("api/events");
  events.onmessage = (e) => {
    $("offline").hidden = true;
    state = JSON.parse(e.data);
    setDefault(state.language);
    render();
  };
  events.onerror = () => {
    $("offline").hidden = false;
    if (events.readyState === EventSource.CLOSED) setTimeout(connect, 3000);
  };
}

start(render);
setDefault("auto");
new ResizeObserver(paint).observe(canvas);
connect();
