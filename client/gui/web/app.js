"use strict";
// The page talks to the local gui program, which talks TAP to the server.
// Server text is only ever inserted with textContent, never as HTML.

const token = location.hash.slice(1);
const $ = (id) => document.getElementById(id);
const DIRECTIONS = ["north", "south", "east", "west", "up", "down"];
const REFRESH_MS = 3000;
const REFRESH_GAP_MS = 700;

let connected = false;
let refreshing = false;
let again = false;
let me = "";
let inviter = "";

async function api(path, body) {
  const options = body ? { method: "POST", body: JSON.stringify(body) } : {};
  const response = await fetch(`${path}?token=${encodeURIComponent(token)}`, options);
  if (!response.ok) throw new Error(`gui program refused the request (${response.status})`);
  return response.json();
}

function append(id, text, className) {
  const box = $(id);
  const line = document.createElement("div");
  line.textContent = text;
  if (className) line.className = className;
  box.append(line);
  while (box.childElementCount > 500) box.firstChild.remove();
  box.scrollTop = box.scrollHeight;
}
const log = (text, className) => append("log", text, className);

function setConnected(value, why) {
  connected = value;
  $("game").disabled = !value;
  $("quit").disabled = !value;
  $("state").textContent = value ? `Playing as ${me}` : why || "Not connected";
  if (!value) $("invite").hidden = true;
}

// run sends one command. Quiet commands are the background refresh.
async function run(line, quiet) {
  let r;
  try {
    r = await api("/api/command", { line });
  } catch (err) {
    r = { ok: false, code: 0, message: err.message };
  }
  if (!quiet) {
    log(`> ${line}`);
    if (r.ok) log(`OK ${r.data}`);
    else log(r.code ? `ERR ${r.code} ${r.message}` : r.message, "error");
  }
  if (r.ok) handle(line, r.data);
  return r;
}

// command is what buttons and forms use: send, then bring the view up to date.
async function command(line) {
  const r = await run(line);
  const verb = line.split(" ")[0].toUpperCase();
  if (verb === "QUIT" && r.ok) return setConnected(false, "You left the game");
  if (["MOVE", "TAKE", "DROP", "ATTACK", "DEFEND", "FLEE", "REST", "USE", "TALK", "QUEST"].includes(verb)) refresh();
}

// refresh asks for a new view. Requests are merged, and rounds are spaced out
// so that a busy room never pushes us into the server's rate limit.
function refresh() {
  if (refreshing) { again = true; return; }
  if (!connected) return;
  refreshing = true;
  setTimeout(async () => {
    again = false;
    for (const line of ["LOOK", "INVENTORY", "STATUS"]) {
      if (connected) await run(line, true);
    }
    setTimeout(() => {
      refreshing = false;
      if (again) refresh();
    }, REFRESH_GAP_MS);
  }, 0);
}

function json(text) {
  try { return JSON.parse(text); } catch { return null; }
}

// displayName derives a readable name from an ID such as "item.loaf_bread.2".
// Servers may also send objects with their own name.
function resource(entry) {
  if (typeof entry === "object" && entry) return { id: entry.id || entry.name, name: entry.name || entry.id };
  const id = String(entry);
  const parts = id.replace(/^(item|npc|loc)\./, "").split(/[.#]/);
  const number = /^\d+$/.test(parts[parts.length - 1]) && parts.length > 1 ? ` ${parts.pop()}` : "";
  const name = parts.join(" ").replace(/_/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());
  return { id, name: name + number };
}

function list(id, entries, actions) {
  const ul = $(id);
  // Rebuild only on change, so a refresh never swallows a click.
  const key = JSON.stringify(entries);
  if (ul.dataset.key === key) return;
  ul.dataset.key = key;
  ul.replaceChildren();
  for (const entry of entries) {
    const item = resource(entry);
    const li = document.createElement("li");
    const label = document.createElement("span");
    label.textContent = item.name;
    if (item.name !== item.id) {
      const small = document.createElement("small");
      small.textContent = item.id;
      label.append(small);
    }
    li.append(label);
    for (const verb of actions) li.append(button(verb, () => command(`${verb} ${item.id}`)));
    ul.append(li);
  }
  if (!entries.length) {
    const li = document.createElement("li");
    li.textContent = "none";
    ul.append(li);
  }
}

function button(text, onClick) {
  const b = document.createElement("button");
  b.type = "button";
  b.textContent = text;
  b.addEventListener("click", onClick);
  return b;
}

function showRoom(look) {
  const room = look.room || {};
  $("roomName").textContent = room.name || room.id || "-";
  $("roomDesc").textContent = room.description || "";
  const exits = room.exits || {};
  const key = JSON.stringify(exits);
  if ($("exits").dataset.key !== key) {
    $("exits").dataset.key = key;
    const directions = [...new Set([...DIRECTIONS, ...Object.keys(exits)])];
    $("exits").replaceChildren(...directions.map((d) => {
      const b = button(d, () => command(`MOVE ${d}`));
      b.disabled = !exits[d];
      b.title = exits[d] || "no exit";
      return b;
    }));
  }
  const players = look.players || [];
  $("roomCount").textContent = players.length;
  list("players", players.map((p) => ({ id: p, name: p })), []);
  list("items", look.items || [], ["TAKE"]);
  list("npcs", look.npcs || [], ["TALK", "ATTACK", "QUEST"]);
}

function handle(line, data) {
  const [verb, ...rest] = line.split(" ");
  const parsed = json(data);
  switch (verb.toUpperCase()) {
    case "LOOK":
      if (parsed) showRoom(parsed);
      break;
    case "INVENTORY":
      if (Array.isArray(parsed)) list("inventory", parsed, ["DROP", "USE"]);
      break;
    case "STATUS":
      if (parsed && parsed.hp !== undefined) {
        $("hpBar").max = parsed.max_hp || 100;
        $("hpBar").value = parsed.hp;
        $("hp").textContent = `${parsed.hp}/${parsed.max_hp} ${parsed.status || ""}`;
      }
      break;
    case "WHO": {
      // RFC: "players=N". Some servers answer with JSON instead.
      const match = /players=(\d+)/.exec(data);
      const count = match ? match[1] : parsed && parsed.server;
      if (count !== undefined && count !== null) $("serverCount").textContent = count;
      break;
    }
    case "TALK":
      append("dialogue", `${rest.join(" ")}: ${(parsed && parsed.dialogue) || data}`);
      break;
    case "QUEST":
      if (parsed) {
        append("dialogue", `Quest ${parsed.quest_id} [${parsed.status}] ${parsed.progress || ""}\n${parsed.description || ""}\nReward: ${parsed.reward || "-"}`);
      } else append("dialogue", data);
      break;
    case "QUESTS":
      if (Array.isArray(parsed)) {
        append("dialogue", parsed.length
          ? parsed.map((q) => `${q.quest_id}: ${q.status} ${q.progress || ""}`).join("\n")
          : "No quests yet.");
      }
      break;
    case "ATTACK":
    case "DEFEND":
      if (parsed) append("dialogue", `Combat: you dealt ${parsed.damage ?? 0}, enemy HP ${parsed.target_hp ?? "?"}, your HP ${parsed.attacker_hp ?? "?"} (${parsed.status})`);
      break;
  }
}

function onEvent(ev) {
  if (ev.category === "CLOSED") return setConnected(false, "Connection closed by the server");
  if (ev.category === "STATS") {
    const match = /players=(\d+)/.exec(ev.type);
    if (match) $("serverCount").textContent = match[1];
    return;
  }
  if (ev.type === "CHAT") {
    const space = ev.data.indexOf(" ");
    const tab = document.querySelector(`[data-tab="${ev.category}"]`);
    if (tab) {
      append(`chat-${ev.category}`, `${ev.data.slice(0, space)}: ${ev.data.slice(space + 1)}`);
      if (!tab.classList.contains("on")) tab.classList.add("unread");
      return;
    }
  }
  log(ev.raw);
  if (ev.category === "GROUP" && ev.type === "INVITE") {
    inviter = ev.data;
    $("inviteText").textContent = `${inviter} invites you to a group.`;
    $("invite").hidden = false;
  }
  if (ev.category === "GROUP" && ev.type !== "INVITE") append("chat-GROUP", `* ${ev.data} ${ev.type === "JOIN" ? "joined" : "left"} the group`);
  if (["ROOM", "COMBAT", "QUEST"].includes(ev.category)) refresh();
}

$("login").addEventListener("submit", async (e) => {
  e.preventDefault();
  setConnected(false, "Connecting...");
  me = $("name").value.trim();
  // Clear before connecting: a server may send events right after CONNECT.
  for (const id of ["log", "dialogue", "chat-GLOBAL", "chat-ROOM", "chat-GROUP"]) $(id).replaceChildren();
  const r = await api("/api/connect", { server: $("server").value.trim(), name: me });
  if (!r.ok) return setConnected(false, r.message);
  setConnected(true);
  await run("WHO", true);
  refresh();
});

for (const b of document.querySelectorAll("[data-cmd]")) {
  b.addEventListener("click", () => command(b.dataset.cmd));
}
for (const [attribute, input] of [["target", "target"], ["player", "player"]]) {
  for (const b of document.querySelectorAll(`[data-${attribute}]`)) {
    b.addEventListener("click", () => {
      const value = $(input).value.trim();
      if (value) command(`${b.dataset[attribute]} ${value}`);
    });
  }
}
for (const tab of document.querySelectorAll("[data-tab]")) {
  tab.addEventListener("click", () => {
    for (const other of document.querySelectorAll("[data-tab]")) {
      other.classList.toggle("on", other === tab);
      $(`chat-${other.dataset.tab}`).hidden = other !== tab;
    }
    tab.classList.remove("unread");
  });
}
$("say").addEventListener("submit", (e) => {
  e.preventDefault();
  const text = $("message").value.trim();
  const scope = document.querySelector("[data-tab].on").dataset.tab;
  if (text) command(`CHAT ${scope} ${text}`);
  $("message").value = "";
});
$("raw").addEventListener("submit", (e) => {
  e.preventDefault();
  const line = $("rawLine").value.trim();
  if (line) command(line);
  $("rawLine").value = "";
});
$("acceptInvite").addEventListener("click", () => {
  $("invite").hidden = true;
  command(`GROUP JOIN ${inviter}`);
});

const stream = new EventSource(`/api/events?token=${encodeURIComponent(token)}`);
stream.onmessage = (e) => onEvent(JSON.parse(e.data));
api("/api/config").then((c) => { $("server").value = c.server; })
  .catch((err) => { $("state").textContent = `${err.message}. Open the exact URL the program printed.`; });
setInterval(refresh, REFRESH_MS);
