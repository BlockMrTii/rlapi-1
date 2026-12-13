const $ = (id) => document.getElementById(id)
const labels = { 10: "1v1", 11: "2v2", 13: "3v3", 6: "Privat" }
const modes = [
  [10, "Einzel"],
  [11, "Doppel"],
  [13, "Standard"],
]
const tiers = [
  "Bronze",
  "Silber",
  "Gold",
  "Platin",
  "Diamant",
  "Champion",
  "Grand Champion",
  "Supersonic Legend",
]
const colors = ["#f7ad86", "#d2e1ec", "#fac563", "#71ecde", "#7ebcff", "#c29afd", "#ff8d8d", "#f0f3ff"]
const roman = ["I", "II", "III", "IV"]
const number = (x) => x.toLocaleString("de-DE")
const date = (x, long = false) =>
  x
    ? new Date(x * 1000).toLocaleString("de-DE", {
        day: "2-digit",
        month: "2-digit",
        ...(long ? { year: "numeric", hour: "2-digit", minute: "2-digit" } : {}),
      })
    : "â€“"
const time = (x) => new Date(x * 1000).toLocaleTimeString("de-DE", { hour: "2-digit", minute: "2-digit" })
const sync = (x) => (x ? "Stand " + date(x) + " " + time(x) : "Noch keine Messung")
const el = (tag, cls, text) => {
  const e = document.createElement(tag)
  if (cls) e.className = cls
  if (text != null) e.textContent = text
  return e
}
const empty = (text) => el("div", "empty", text)
let mode = 11,
  days = 0,
  page = 0,
  data,
  replay,
  graphMove,
  active = "ranks"
function badge(group) {
  const detail = Array.from(
    { length: Math.max(1, Math.min(3, group - 2)) },
    (_, j) =>
      `<path d="M${10 + j * 5} ${41 + j * 10} L50 ${65 + j * 10} L${90 - j * 5} ${41 + j * 10} L${86 - j * 5} ${51 + j * 10} L50 ${73 + j * 10} L${14 + j * 5} ${51 + j * 10}Z" opacity="${1 - j * 0.25}"/>`,
  ).join("")
  return `<svg class="badge" viewBox="0 0 100 100" fill="currentColor" aria-hidden="true">
 <path d="M50 6L83 30 50 58 17 30Z" opacity=".82"/>
 <path d="M50 6L65 30H35Z" fill="#ffffffe0"/>
 <path d="M35 30H65L50 58Z" opacity=".47" fill="#00041d"/>
 <path d="M17 30L50 6 35 30ZM65 30L50 6 83 30Z" fill="#fff5"/>
 <path d="M4 23L35 53 10 40ZM96 23L65 53 90 40Z"/>${detail}</svg>`
}
const points = (id) => data.points.filter((p) => p.playlist === id)
function renderCards() {
  const cards = modes.map(([id, label]) => {
    const p = points(id).at(-1)
    const tier = p?.tier || 0,
      group = Math.floor((tier - 1) / 3)
    const name =
      tier === 22
        ? tiers[7]
        : tier > 0 && tiers[group]
          ? tiers[group] + " " + roman[(tier - 1) % 3]
          : p
            ? "Unplatziert"
            : "Keine Daten"
    const b = el("button", "card")
    b.style.setProperty("--tone", colors[group] || "#97a8be")
    b.setAttribute("aria-pressed", id === mode)
    b.dataset.mode = id
    const head = el("div", "mode")
    head.append(el("b", "", labels[id]), document.createTextNode(label))
    const stat = el("div", "stat")
    stat.append(el("b", "", tier ? number(p.mmr) : "â€“"), el("small", "", "MMR"))
    b.append(head)
    b.insertAdjacentHTML("beforeend", badge(group))
    b.append(stat, el("span", "rankName", name))
    if (tier > 0 && tier < 22) b.append(el("span", "division", "Div. " + (roman[p.division] || "â€“")))
    b.onclick = () => {
      mode = id
      for (const c of $("cards").children) c.setAttribute("aria-pressed", Number(c.dataset.mode) === mode)
      plot()
    }
    return b
  })
  $("cards").replaceChildren(...cards)
}
function plot() {
  if (!data || active !== "ranks") return
  const g = $("graph"),
    w = g.clientWidth,
    h = g.clientHeight
  if (!w) return
  const from = days ? Math.floor(Date.now() / 1000) - days * 86400 : 0
  const list = points(mode).filter((p) => p.tier > 0 && p.at >= from)
  const best = data.peaks[mode]
  const delta = list.length ? list.at(-1).mmr - list[0].mmr : 0
  $("chartTitle").textContent = labels[mode] + " Â· MMR"
  const cur = $("current")
  function restore() {
    cur.replaceChildren("HÃ¶chstwert", el("b", "", best ? number(best.mmr) : "â€“"))
    if (list.length > 1)
      cur.append(
        el("b", delta >= 0 ? "positive" : "negative", (delta > 0 ? "+" : "") + delta + " im Zeitraum"),
      )
  }
  restore()
  $("count").textContent = "Â· " + number(list.length) + (list.length === 1 ? " Messung" : " Messungen")
  $("rankSync").textContent = sync(data.ranksAt)
  graphMove = undefined
  if (!list.length) {
    g.replaceChildren(empty("Keine Rangmessungen in diesem Zeitraum."))
    return
  }
  const left = 45,
    right = w - 12,
    top = 10,
    bottom = h - 28
  const start = list[0].at,
    end = list.at(-1).at
  const values = list.map((p) => p.mmr),
    lo = Math.min(...values),
    hi = Math.max(...values)
  const step = Math.max(5, Math.ceil((hi - lo) / 20) * 5)
  const low = Math.floor(lo / step) * step
  const high = Math.max(low + 4 * step, Math.ceil(hi / step) * step)
  const x = (t) =>
    end === start ? (left + right) / 2 : left + ((t - start) / (end - start)) * (right - left)
  const y = (v) => bottom - ((v - low) / (high - low)) * (bottom - top)
  const path = list.map((p, i) => (i ? "L" : "M") + x(p.at).toFixed(2) + " " + y(p.mmr).toFixed(2)).join("")
  let grid = ""
  for (let j = 0; j <= 4; j++) {
    const v = low + ((high - low) * j) / 4
    grid += `<path class="grid" d="M${left} ${y(v)}H${right}"/><text x="0" y="${y(v) + 4}">${number(Math.round(v))}</text>`
  }
  const n = end === start ? 0 : w < 550 ? 3 : 6
  for (let j = 0; j <= n; j++) {
    const t = start + ((end - start) * j) / (n || 1)
    grid += `<text x="${x(t)}" y="${h - 2}" text-anchor="${!n ? "middle" : j === 0 ? "start" : j === n ? "end" : "middle"}">${end - start < 86400 ? time(t) : date(t)}</text>`
  }
  g.innerHTML = `<svg role="img" aria-label="Gemessene MMR-Werte"><defs><linearGradient id="tint" x1="0%" y1="0%" x2="0%" y2="100%"><stop stop-color="#bafa6a" stop-opacity=".24"/><stop offset="100%" stop-color="#bafa6a" stop-opacity="0"/></linearGradient></defs>${grid}
 <path d="${path}L${x(end)} ${bottom}H${x(start)}Z" fill="url(#tint)"/>
 <path d="${path}" class="trace"/><path id="guide"/><circle class="dot" id="point" r="6"/></svg>`
  let index = list.length - 1
  function mark(i, hover = true) {
    index = Math.max(0, Math.min(i, list.length - 1))
    const p = list[index],
      cx = x(p.at)
    $("point").setAttribute("cx", cx)
    $("point").setAttribute("cy", y(p.mmr))
    $("guide").setAttribute("d", hover ? `M${cx} ${top}V${bottom}` : "")
    if (hover) cur.replaceChildren(date(p.at, true), el("b", "", number(p.mmr) + " MMR"))
    else restore()
  }
  mark(index, false)
  graphMove = (action, clientX) => {
    if (action === "reset") {
      mark(list.length - 1, false)
      return
    }
    if (action === "left" || action === "right") {
      mark(index + (action === "left" ? -1 : 1))
      return
    }
    const px = clientX - g.getBoundingClientRect().left
    let a = 0,
      b = list.length - 1
    while (a < b) {
      const m = (a + b) >> 1
      if (x(list[m].at) < px) a = m + 1
      else b = m
    }
    mark(a && px - x(list[a - 1].at) < x(list[a].at) - px ? a - 1 : a)
  }
}
$("graph").onpointermove = (e) => graphMove?.("move", e.clientX)
$("graph").onpointerleave = () => graphMove?.("reset")
$("graph").onblur = () => graphMove?.("reset")
$("graph").onkeydown = (e) => {
  if (["ArrowLeft", "ArrowRight"].includes(e.key)) {
    e.preventDefault()
    graphMove?.(e.key === "ArrowLeft" ? "left" : "right")
  }
}
new ResizeObserver(plot).observe($("graph"))
for (const b of $("range").children)
  b.onclick = () => {
    days = Number(b.dataset.days)
    for (const other of $("range").children) other.setAttribute("aria-pressed", b === other)
    plot()
  }

function result(g) {
  if (g.team == null) return "Ergebnis"
  if (g.blue === g.orange) return "Remis"
  return (g.team === 0) === g.blue > g.orange ? "Sieg" : "Niederlage"
}
function row(g) {
  const r = result(g),
    d = el("details"),
    s = el("summary", "row")
  const score = g.team === 1 ? [g.orange, g.blue] : [g.blue, g.orange]
  s.append(
    el("span", "result " + (r === "Sieg" ? "positive" : r === "Niederlage" ? "negative" : ""), r),
    el("span", "modeTag", labels[g.playlist] || "P " + g.playlist),
    el("span", "score", score.join(" : ")),
    el("span", "map", g.map || "Unbekannte Arena"),
    el("time", "mtime", date(g.at) + " " + time(g.at)),
  )
  const info = el("div", "detail")
  function field(k, v) {
    const p = el("span")
    p.append(el("b", "", k), document.createTextNode(v))
    info.append(p)
  }
  field("Datum", date(g.at, true))
  field(
    "Dauer",
    Math.floor(g.seconds / 60) + ":" + String(g.seconds % 60).padStart(2, "0") + (g.ot ? " Â· OT" : ""),
  )
  if (g.team != null) {
    field("Team", g.team === 0 ? "Blau" : "Orange")
    for (const [k, v] of [
      ["Tore", g.goals],
      ["Vorlagen", g.assists],
      ["Paraden", g.saves],
      ["SchÃ¼sse", g.shots],
    ])
      field(k, v)
  }
  if (g.tags?.filter(Boolean).length) field("Mutatoren", g.tags.filter(Boolean).join(", "))
  d.dataset.id = g.id
  d.append(s, info)
  return d
}
function games() {
  if (!data) return
  const subset = data.games.filter(
    (g) =>
      (!$("playlist").value || g.playlist === Number($("playlist").value)) &&
      (!$("result").value || result(g) === $("result").value),
  )
  const pages = Math.max(1, Math.ceil(subset.length / 10))
  page = Math.min(pages - 1, Math.max(0, page))
  $("prev").disabled = !page
  $("next").disabled = page === pages - 1
  $("page").textContent = `${page + 1} / ${pages}`
  $("matchCount").textContent = `${subset.length} ${subset.length === 1 ? "Match" : "Matches"}`
  $("matchSync").textContent = sync(data.matchesAt)
  for (const [target, rows] of [
    ["recent", data.games.slice(0, 4)],
    ["matchesList", subset.slice(page * 10, page * 10 + 10)],
  ]) {
    const parent = $(target),
      wasOpen = new Set([...parent.querySelectorAll("details[open]")].map((d) => d.dataset.id))
    parent.replaceChildren(
      ...(rows.length
        ? rows.map((g) => {
            const d = row(g)
            d.open = wasOpen.has(g.id)
            return d
          })
        : [empty("Keine passenden Matches vorhanden.")]),
    )
  }
}
$("next").onclick = () => {
  page++
  games()
}
$("prev").onclick = () => {
  page--
  games()
}
$("playlist").onchange = $("result").onchange = () => {
  page = 0
  games()
}

async function navigate() {
  const tab = location.hash.slice(1)
  active = ["ranks", "matches", "replay"].includes(tab) ? tab : "ranks"
  for (const a of document.querySelectorAll("nav a")) {
    const enabled = a.hash === "#" + active
    $(a.hash.slice(1)).hidden = !enabled
    if (enabled) a.setAttribute("aria-current", "page")
    else a.removeAttribute("aria-current")
  }
  document.title = "RLAPI Â· " + $(active).querySelector("h1").textContent
  window.scrollTo(0, 0)
  if (active === "replay") {
    try {
      const module = await import("./replay.js")
      replay ??= module.start()
      replay.resize()
    } catch {
      $("stageError").hidden = false
      $("stageError").textContent =
        "3D-Ansicht nicht verfÃ¼gbar. Verwende einen Browser mit aktiviertem WebGL 2."
      for (const id of ["openFile", "play", "example", "scrub", "speed", "camera", "fullscreen"])
        $(id).disabled = true
    }
  } else {
    replay?.pause()
    plot()
  }
}
function display(fresh) {
  $("status").className = fresh.demo ? "demo" : fresh.online ? "online" : ""
  $("status").textContent = fresh.demo ? "Demodaten" : fresh.online ? "PsyNet online" : "Offline"
  $("notice").hidden = !fresh.message
  $("notice").textContent = fresh.message
  const changed =
    !data || fresh.ranksAt !== data.ranksAt || fresh.matchesAt !== data.matchesAt || fresh.demo !== data.demo
  data = fresh
  if (changed) {
    renderCards()
    plot()
    games()
  }
}
let retry = 2000
function subscribe() {
  const url = new URL("/ws", location.href)
  url.protocol = location.protocol === "https:" ? "wss:" : "ws:"
  const socket = new WebSocket(url)
  socket.onmessage = (event) => {
    display(JSON.parse(event.data))
    retry = 2000
  }
  socket.onclose = async () => {
    try {
      const res = await fetch("/api/state", { signal: AbortSignal.timeout(7000) })
      if (!res.ok) throw Error()
      display(await res.json())
    } catch {
      $("status").textContent = "Offline"
      $("status").className = ""
      $("notice").hidden = false
      $("notice").textContent = "Keine Verbindung zum lokalen Tracker. Neuer Versuch in wenigen Sekunden."
    }
    setTimeout(subscribe, retry)
    retry = Math.min(30000, retry * 2)
  }
}
window.addEventListener("hashchange", navigate)
navigate()
subscribe()
