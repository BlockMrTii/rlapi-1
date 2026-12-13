import { arena } from "./arena.js"
import { Quaternion } from "./lib/three.module.min.js"

const $ = (id) => document.getElementById(id)
const stamp = (s) => Math.floor(s / 60) + ":" + String(Math.floor(s % 60)).padStart(2, "0")
const demo = {
  duration: 300,
  goals: [
    [34, 1, 0, 0],
    [72, 1, 1, 1],
    [123, 2, 1, 0],
    [181, 3, 1, 0],
    [228, 3, 2, 1],
    [282, 4, 2, 0],
  ].map(([t, blue, orange, team]) => ({ t, blue, orange, team })),
}
const clamp = (x, lo, hi) => Math.max(lo, Math.min(x, hi))
function simulate(bodies, t) {
  const goal = demo.goals.find((g) => t >= g.t - 3.5 && t <= g.t + 0.45)
  const b = bodies[0]
  b.visible = true
  const hop = (t % 2.1) / 2.1
  const x = 17 * Math.sin(0.53 * t)
  const z = 27 * Math.sin(0.32 * t)
  b.position.set(x, 0.94 + 16 * hop * (1 - hop), z)
  if (goal) {
    const u = clamp(1 + (t - goal.t) / 3.5, 0, 1.12)
    b.position.x *= 1 - Math.min(1, u)
    b.position.z = z * (1 - u) + (goal.team === 0 ? 51.2 : -51.2) * u
  }
  b.rotation.set(t * 2, t * 3, t)
  for (let i = 1; i < bodies.length; i++) {
    const c = bodies[i],
      phase = i * 1.6 + t * 0.36,
      side = i <= 2 ? -1 : 1
    c.visible = true
    c.position.set(
      17 * Math.sin(phase) + b.position.x * 0.48,
      0.18,
      b.position.z * 0.52 + side * 13 + 8 * Math.cos(phase * 1.6),
    )
    c.rotation.set(0, Math.atan2(c.position.z - b.position.z, b.position.x - c.position.x), 0)
    c.userData.boost.visible = Math.sin(phase * 4) > 0
  }
  return Math.ceil(demo.duration - t)
}

const q = new Quaternion()
function sample(bodies, clip, t) {
  const times = clip.times
  let i = 0,
    hi = times.length - 1
  while (i < hi) {
    const m = Math.ceil((i + hi) / 2)
    if (times[m] > t) hi = m - 1
    else i = m
  }
  const a = i * 8,
    b = a + 8
  const fraction = clamp((t - times[i]) / (times[i + 1] - times[i] || 1), 0, 1)
  for (let n = 0; n < bodies.length; n++) {
    const obj = bodies[n],
      p = clip.tracks[n].poses
    obj.visible = Number.isFinite(p[a])
    if (!obj.visible) continue
    obj.position.fromArray(p, a)
    obj.quaternion.fromArray(p, a + 3).normalize()
    if (obj.userData.boost) obj.userData.boost.visible = p[a + 7] > 0
    if (!Number.isFinite(p[b]) || Math.hypot(p[a] - p[b], p[a + 1] - p[b + 1], p[a + 2] - p[b + 2]) > 9)
      continue
    obj.position.x += (p[b] - p[a]) * fraction
    obj.position.y += (p[b + 1] - p[a + 1]) * fraction
    obj.position.z += (p[b + 2] - p[a + 2]) * fraction
    obj.quaternion.slerp(q.fromArray(p, b + 3).normalize(), fraction)
  }
  return clip.clocks[i]
}

export function start() {
  const scene = arena($("stage")),
    canvas = scene.canvas
  let clip = demo,
    t = 0,
    last = 0,
    raf = 0,
    az = 0.28,
    elev = 0.78,
    zoom = 1,
    drag,
    worker,
    watchdog
  const note = $("replayNote"),
    initialNote = note.textContent
  function render() {
    const seconds = clip === demo ? simulate(scene.bodies, t) : sample(scene.bodies, clip, t)
    const score = clip.goals.findLast((g) => g.t <= t)
    $("clock").textContent = seconds >= 0 ? stamp(seconds) : "–"
    $("blue").textContent = score?.blue ?? 0
    $("orange").textContent = score?.orange ?? 0
    $("elapsed").textContent = stamp(t) + " / " + stamp(clip.duration)
    $("scrub").value = t
    scene.draw($("camera").value, az, elev, zoom)
  }
  function pause() {
    cancelAnimationFrame(raf)
    raf = 0
    last = 0
    $("play").textContent = "Abspielen"
  }
  function tick(now) {
    if (last) t = Math.min(clip.duration, t + Math.min(0.2, (now - last) / 1000) * Number($("speed").value))
    last = now
    render()
    if (t >= clip.duration) pause()
    else raf = requestAnimationFrame(tick)
  }
  function load(c, label) {
    pause()
    clip = c
    t = 0
    zoom = 1
    az = 0.28
    elev = 0.78
    $("camera").value = "orbit"
    scene.setup(c === demo ? 4 : c.tracks.length - 1, (i) => (c === demo ? Number(i > 2) : c.tracks[i].team))
    $("stageLabel").textContent = label
    $("scrub").max = c.duration
    $("goals").replaceChildren(
      ...c.goals.map((goal) => {
        const b = document.createElement("button")
        b.className = goal.team ? "orange" : ""
        b.textContent = "Tor " + goal.blue + ":" + goal.orange + " · " + stamp(goal.t)
        b.title = "Drei Sekunden vor das Tor springen"
        b.onclick = () => {
          t = Math.max(0, goal.t - 3)
          last = 0
          render()
        }
        return b
      }),
    )
    resize()
  }
  function resize() {
    scene.resize()
    render()
  }
  $("play").onclick = () => {
    if (raf) {
      pause()
      return
    }
    if (t >= clip.duration) t = 0
    $("play").textContent = "Pause"
    raf = requestAnimationFrame(tick)
  }
  $("scrub").oninput = (e) => {
    t = Number(e.target.value)
    last = 0
    render()
  }
  $("camera").onchange = () => {
    zoom = 1
    render()
  }
  canvas.onpointerdown = (e) => {
    if ($("camera").value !== "orbit") return
    canvas.setPointerCapture(e.pointerId)
    drag = [e.clientX, e.clientY]
  }
  canvas.onpointermove = (e) => {
    if (!drag) return
    az += (e.clientX - drag[0]) * 0.009
    elev = clamp(elev + (e.clientY - drag[1]) * 0.007, 0.1, 1.54)
    drag = [e.clientX, e.clientY]
    render()
  }
  canvas.onlostpointercapture = () => {
    drag = null
  }
  canvas.onwheel = (e) => {
    e.preventDefault()
    zoom = clamp(zoom * Math.exp(0.001 * e.deltaY), 0.22, 2.2)
    render()
  }
  $("fullscreen").hidden = !document.fullscreenEnabled
  $("fullscreen").onclick = async () => {
    try {
      if (document.fullscreenElement) await document.exitFullscreen()
      else await document.querySelector(".player").requestFullscreen()
    } catch {
      note.textContent = "Vollbild ist in diesem Fenster nicht verfügbar."
    }
  }
  document.addEventListener("fullscreenchange", () => {
    $("fullscreen").textContent = document.fullscreenElement ? "Verkleinern" : "Vollbild"
  })
  document.addEventListener("visibilitychange", () => {
    if (document.hidden) pause()
  })
  function finish() {
    clearTimeout(watchdog)
    worker?.terminate()
    worker = null
    $("openFile").disabled = false
    $("file").value = ""
  }
  function failed() {
    finish()
    note.textContent =
      "Diese Datei konnte nicht gelesen werden. Bitte eine gültige .replay-Datei eines Standardmatches auswählen."
  }
  $("openFile").onclick = () => $("file").click()
  $("file").onchange = async (e) => {
    const file = e.target.files[0]
    if (!file) return
    if (!file.name.toLowerCase().endsWith(".replay") || file.size > 32 * 1024 * 1024 || !file.size) {
      finish()
      note.textContent = "Bitte eine .replay-Datei bis 32 MiB auswählen."
      return
    }
    pause()
    $("openFile").disabled = true
    note.textContent = "Replay wird lokal im Browser gelesen …"
    try {
      worker = new Worker(new URL("./frames.js", import.meta.url), { type: "module" })
      const current = worker
      worker.onerror = failed
      worker.onmessage = ({ data }) => {
        if (current !== worker) return
        if (data.error) {
          failed()
          return
        }
        finish()
        load(data, file.name)
        note.textContent =
          numberFormat(data.times.length) +
          " Frames · " +
          (data.tracks.length - 1) +
          " Fahrzeuge · Lokale Datei · Standardarena"
      }
      watchdog = setTimeout(failed, 45000)
      const bytes = await file.arrayBuffer()
      if (worker === current) worker.postMessage(bytes, [bytes])
    } catch {
      failed()
    }
  }
  const numberFormat = (n) => n.toLocaleString("de-DE")
  $("example").onclick = () => {
    finish()
    note.textContent = initialNote
    load(demo, "Demo · simuliert")
  }
  new ResizeObserver(resize).observe($("stage"))
  load(demo, "Demo · simuliert")
  return { pause, resize }
}
