import { dateTime, el, keyName, nistTexts, number, plural, setDefault, setText, start, t, winnerItem } from "./i18n.js";

const $ = (id) => document.getElementById(id);
const settingsForm = $("settings");
const gate = $("gate-form");
let csrf = "";
let setup = false;
let state = null;
let events = null;
let namesDirty = false;
let settingsDirty = false;

async function call(path, body) {
  let res;
  try {
    res = await fetch("api/" + path, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf },
      body: JSON.stringify(body ?? {}),
    });
  } catch {
    throw new Error("network");
  }
  const reply = await res.json().catch(() => ({ error: "network" }));
  if (res.ok) return reply;
  if (reply.error === "signed_out") showGate();
  throw new Error(reply.error);
}

function say(node, text = "", good = false) {
  node.textContent = text;
  node.classList.toggle("good", good);
}

// act runs one action and reports its outcome next to the control.
async function act(node, action, done) {
  say(node);
  try {
    await action();
    if (done) say(node, done, true);
    return true;
  } catch (e) {
    say(node, t("err_" + e.message));
    return false;
  }
}

/* Signing in */

async function openSession() {
  let s;
  try {
    s = await (await fetch("api/session")).json();
  } catch {
    $("offline").hidden = false;
    setTimeout(openSession, 3000);
    return;
  }
  $("offline").hidden = true;
  setDefault(s.language);
  setup = s.setup;
  csrf = s.csrf;
  if (s.signedIn) showPanel();
  else showGate();
}

function showGate() {
  events?.close();
  events = null;
  $("panel").hidden = $("sign-out").hidden = true;
  $("gate").hidden = false;
  gate.password.value = "";
  renderGate();
  (setup ? gate.code : gate.password).focus();
}

function renderGate() {
  $("gate-title").textContent = t(setup ? "setupTitle" : "signIn");
  $("gate-submit").textContent = t(setup ? "create" : "signIn");
  $("gate-help").hidden = $("gate-code").hidden = $("gate-hint").hidden = !setup;
  gate.code.required = setup;
  gate.password.autocomplete = setup ? "new-password" : "current-password";
}

gate.addEventListener("submit", async (e) => {
  e.preventDefault();
  const body = { code: gate.code.value, password: gate.password.value };
  const ok = await act(gate.querySelector(".message"), async () => {
    csrf = (await call(setup ? "setup" : "login", body)).csrf;
  });
  if (ok) {
    setup = false;
    showPanel();
  }
});

$("sign-out").addEventListener("click", async () => {
  await call("logout").catch(() => {});
  showGate();
});

function showPanel() {
  $("gate").hidden = true;
  $("panel").hidden = $("sign-out").hidden = false;
  gate.password.value = "";
  connect();
}

function connect() {
  events?.close();
  const source = (events = new EventSource("api/events"));
  source.onmessage = (e) => {
    $("offline").hidden = true;
    state = JSON.parse(e.data);
    render();
  };
  source.onerror = () => {
    $("offline").hidden = false;
    if (source.readyState === EventSource.CLOSED && events === source) setTimeout(openSession, 3000);
  };
}

/* Drawing the page */

function details(node, rows) {
  node.replaceChildren(...rows.flatMap(([k, v]) => [el("dt", "", t(k)), el("dd", "", v)]));
}

function render() {
  if (!$("gate").hidden) renderGate();
  if (!state) return;
  const { settings, status, nist, nistRun } = state;

  if (!namesDirty) $("names").value = state.entries.map((e) => e.name).join("\n");
  renderCount();
  $("spin").disabled = !!state.spin || state.source === "none" || namesDirty || state.entries.length === 0;
  $("spin-help").textContent = namesDirty ? t("saveFirst") : state.spin ? t("spinning") : nextDraw();
  $("auto-remove").checked = settings.autoRemove;
  const leaving = state.entries.find((e) => e.id === state.pendingRemoval);
  $("auto-remove-help").textContent = leaving ? t("pending", { name: leaving.name }) : t("autoRemoveHelp");
  $("no-winners").hidden = state.winners.length > 0;
  $("winners").replaceChildren(...state.winners.map(winnerItem));
  $("clear").disabled = !!state.spin || state.winners.length === 0;

  $("key").textContent = t(status.simulated ? "source_simulated" : "key_" + status.state);
  $("key").className = "state " + (status.simulated ? "wait" : { healthy: "good", warming: "wait", unhealthy: "bad" }[status.state] ?? "");
  $("key-error").textContent = status.error;
  const rows = [];
  if (status.state !== "missing") {
    rows.push(["keyType", keyName(status.kind)], ["serial", status.serial], ["entropy", `${t(status.kind === "truerng" ? "perBitOut" : "perBit", { n: number(status.entropyPerBit, 3) })} (${t("expected", { n: number(status.expectedPerBit, 3) })})`]);
  }
  if (status.failures) rows.push(["failures", number(status.failures)]);
  details($("key-details"), rows);

  $("verdict").textContent = t("v_" + nist.verdict);
  $("verdict").className = "state " + ({ passed: "good", failed: "bad" }[nist.verdict] ?? "wait");
  const words = nistTexts(nist, status.kind);
  setText($("nist-note"), words.note);
  details($("nist-details"), nist.result ? [
    ["measured", t(words.perBit, { n: number(nist.result.minEntropy, 3) })],
    ["required", t(words.perBit, { n: number(nist.threshold, 3) })],
    [words.samples, number(nist.result.samples)],
    ["key", `${keyName(nist.result.kind)}, ${nist.result.serial}`],
    ["tested", dateTime(nist.result.time)],
  ] : []);
  $("estimates").hidden = !nist.result;
  $("estimate-rows").replaceChildren(...(nist.result?.estimates ?? []).map((e) => {
    const row = el("tr");
    row.append(el("td", "", t("e_" + e.name)), el("td", "", number(e.value, 4)));
    return row;
  }));
  $("run-nist").disabled = !!nistRun || status.state !== "healthy";
  $("nist-progress").textContent = nistRun ? t("nistRunning_" + nistRun.stage, { n: nistRun.done, total: nistRun.total }) : "";
  if (state.nistError) say($("nist-message"), t("nistFailed", { error: state.nistError }));
  $("show-nist").checked = settings.showNist;
  $("require-key").checked = settings.requireKey;
  $("hide-fallback").checked = settings.hideFallback;

  if (!settingsDirty) {
    for (const input of settingsForm.elements) {
      if (!input.name) continue;
      const value = settings[input.name];
      input.value = Array.isArray(value) ? value.join("\n") : value;
    }
  }
}

function nextDraw() {
  const text = t("next_" + state.source, { key: keyName(state.keyType) });
  return state.source === "fallback" && state.settings.hideFallback ? `${text} ${t("hidden")}` : text;
}

/* Draw */

$("spin").addEventListener("click", () => act($("draw-message"), () => call("spin")));

function toggle(id, field, message) {
  $(id).addEventListener("change", async (e) => {
    const ok = await act($(message), () => call("settings", { [field]: e.target.checked }));
    if (!ok) e.target.checked = !e.target.checked;
  });
}
toggle("auto-remove", "autoRemove", "draw-message");
toggle("show-nist", "showNist", "nist-message");
toggle("require-key", "requireKey", "fallback-message");
toggle("hide-fallback", "hideFallback", "fallback-message");

$("clear").addEventListener("click", () => {
  $("confirm").returnValue = "";
  $("confirm").showModal();
});
$("confirm").addEventListener("close", () => {
  if ($("confirm").returnValue === "yes") act($("draw-message"), () => call("winners/clear"));
});

/* Names */

const typedNames = () => $("names").value.split(/\r?\n/).map((n) => n.trim()).filter(Boolean);

function renderCount() {
  const count = plural("count", typedNames().length);
  $("count").textContent = namesDirty ? `${count}. ${t("unsaved")}` : count;
  $("count").classList.toggle("unsaved", namesDirty);
  $("save-names").disabled = $("undo-names").disabled = !namesDirty;
}

function editNames() {
  namesDirty = true;
  say($("names-message"));
  render();
}
$("names").addEventListener("input", editNames);

$("save-names").addEventListener("click", () => act($("names-message"), async () => {
  await call("names", { names: typedNames() });
  namesDirty = false;
  // The live update may have arrived before the flag changed.
  state = await (await fetch("api/state")).json();
  render();
}, t("saved")));

$("undo-names").addEventListener("click", () => {
  namesDirty = false;
  render();
});

$("import").addEventListener("click", () => $("file").click());
$("file").addEventListener("change", async () => {
  const [file] = $("file").files;
  $("file").value = "";
  if (!file) return;
  const bytes = await file.arrayBuffer();
  let text;
  try {
    text = new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch {
    text = new TextDecoder("windows-1252").decode(bytes); // older Excel exports
  }
  const csv = /\.csv$/i.test(file.name);
  const added = text.split(/\r?\n/).map((line) => (csv ? firstCell(line) : line).trim()).filter(Boolean);
  $("names").value = [...typedNames(), ...added].join("\n");
  editNames();
});

function firstCell(line) {
  const quoted = line.match(/^\s*"((?:[^"]|"")*)"/);
  return quoted ? quoted[1].replaceAll('""', '"') : line.split(/[,;\t]/)[0];
}

/* Generator and settings */

$("run-nist").addEventListener("click", () => act($("nist-message"), () => call("nist")));

settingsForm.addEventListener("input", () => {
  settingsDirty = true;
});
settingsForm.addEventListener("submit", (e) => {
  e.preventDefault();
  const body = {};
  for (const input of settingsForm.elements) {
    if (!input.name) continue;
    if (input.name === "trustedProxies") body[input.name] = input.value.split(/\r?\n/);
    else body[input.name] = input.type === "number" ? Number(input.value) : input.value;
  }
  const message = settingsForm.querySelector(".message");
  const oldPort = state.settings.adminPort;
  act(message, async () => {
    await call("settings", body);
    settingsDirty = false;
  }).then((ok) => {
    if (!ok) return;
    if (body.adminPort !== oldPort && location.port === String(oldPort)) {
      const url = new URL(location.href);
      url.port = body.adminPort;
      say(message, t("moved", { url: url.href }), true);
    } else {
      say(message, t("saved"), true);
    }
  });
});

$("password").addEventListener("submit", async (e) => {
  e.preventDefault();
  const form = e.target;
  const ok = await act(form.querySelector(".message"), async () => {
    csrf = (await call("password", { current: form.current.value, password: form.password.value })).csrf;
  }, t("saved"));
  if (ok) {
    form.reset();
    connect();
  }
});

start(render);
setDefault("auto");
openSession();
