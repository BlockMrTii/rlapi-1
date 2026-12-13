import * as T from "./lib/three.module.min.js"

const colors = [0x4c9dff, 0xff8844]
const vector = (x, y, z) => new T.Vector3(x, y, z)
function mesh(parent, geometry, material, x, y, z) {
  const m = new T.Mesh(geometry, material)
  parent.add(m)
  m.position.set(x, y, z)
  return m
}
const solid = (color) => new T.MeshStandardMaterial({ color, roughness: 0.55, metalness: 0.1 })
const lit = (color) => new T.MeshBasicMaterial({ color })
function box(parent, size, material, x, y, z) {
  return mesh(parent, new T.BoxGeometry(...size), material, x, y, z)
}
function trail(parent, points, color) {
  const geometry = new T.BufferGeometry().setFromPoints(points.map(([x, z]) => vector(x, 0.035, z)))
  parent.add(new T.Line(geometry, new T.LineBasicMaterial({ color })))
}

function pitch(scene) {
  const perimeter = [
    [-30, -51.2],
    [30, -51.2],
    [41, -40],
    [41, 40],
    [30, 51.2],
    [-30, 51.2],
    [-41, 40],
    [-41, -40],
    [-30, -51.2],
  ]
  const shape = new T.Shape(perimeter.map(([x, y]) => new T.Vector2(x, y)))
  const floor = mesh(scene, new T.ShapeGeometry(shape), solid(0x1d4e4c), 0, 0, 0)
  floor.rotation.x = -Math.PI / 2
  for (let i = 0; i < 16; i++) {
    const z = -48 + i * 6.4
    if (i % 2 === 0)
      box(scene, [Math.min(81, 58 + 2 * (48 - Math.abs(z))), 0.02, 6.39], solid(0x225754), 0, 0.005, z)
  }
  trail(
    scene,
    [
      [-41, 0],
      [41, 0],
    ],
    0xb5e7cc,
  )
  trail(scene, perimeter, 0xe3fdec)
  for (const [x, z, r] of [
    [0, 0, 9.5],
    [0, 0, 1.9],
    [0, -40, 6],
    [0, 40, 6],
  ]) {
    const ring = mesh(scene, new T.RingGeometry(r - 0.17, r, 80), lit(0xa6cdbc), x, 0.04, z)
    ring.rotation.x = -Math.PI / 2
  }
  for (let i = 0; i < perimeter.length - 1; i++) {
    const [x, z] = perimeter[i],
      [u, v] = perimeter[i + 1]
    const len = Math.hypot(u - x, v - z)
    const group = new T.Group()
    scene.add(group)
    group.position.set((x + u) / 2, 0, (z + v) / 2)
    group.rotation.y = -Math.atan2(v - z, u - x)
    const tint = lit(z + v < 0 ? colors[0] : z + v > 0 ? colors[1] : 0x70b0a7)
    for (const dir of [-1, 1]) {
      const gap = z === v ? 9 : 0,
        w = len / 2 - gap
      box(group, [w, 1.4, 0.35], solid(0x182b3e), dir * (gap + w / 2), 0.7, 0)
      box(group, [w, 0.12, 0.4], tint, dir * (gap + w / 2), 1.43, 0)
    }
    for (let n = 0; n < 3; n++)
      box(group, [len + 2, 1.1, 2], solid(n === 1 ? 0x203247 : 0x172437), 0, 1.3 + n * 1.65, -4 - n * 1.6)
    box(group, [len, 0.12, 0.2], tint, 0, 5.25, -7.2)
  }
  for (const side of [-1, 1]) {
    const color = colors[side > 0 ? 1 : 0],
      beam = lit(color)
    const goal = new T.Group()
    scene.add(goal)
    goal.position.z = side * 51.2
    for (const x of [-9, 9]) {
      box(goal, [0.42, 6.5, 0.42], beam, x, 3.25, 0)
      box(goal, [0.28, 6.5, 6], solid(0x385572), x, 3.25, side * 3)
    }
    box(goal, [18.3, 0.42, 0.42], beam, 0, 6.5, 0)
    box(goal, [18.2, 6.45, 0.25], solid(0x0d1828), 0, 3.2, side * 6)
    for (let j = -8; j <= 8; j++) box(goal, [0.05, 6.5, 0.08], beam, j, 3.25, side * 5.8)
    for (let j = 0; j <= 6; j++) box(goal, [18, 0.04, 0.05], beam, 0, j, side * 5.8)
    trail(
      scene,
      [
        [-20, side * 51],
        [-20, side * 35],
        [20, side * 35],
        [20, side * 51],
      ],
      color,
    )
    for (const x of [-1, 1]) {
      for (const [xx, z] of [
        [32, 40],
        [32, 14],
        [19, 24],
        [9, 27],
        [0, 10],
        [22, 7],
        [15, 43],
      ]) {
        if (!xx && x < 0) continue
        const pad = mesh(scene, new T.RingGeometry(0.33, 0.56, 16), lit(0xffc969), x * xx, 0.05, z * side)
        pad.rotation.x = -Math.PI / 2
      }
    }
  }
}

function car(index) {
  const root = new T.Group(),
    body = new T.Group()
  root.add(body)
  body.scale.setScalar(1.33)
  const paint = solid(colors[index]),
    glass = solid(0x132030),
    trim = lit(0xdff9ff)
  box(body, [1.34, 0.33, 0.79], paint, 0, 0.105, 0)
  box(body, [0.69, 0.24, 0.64], glass, -0.08, 0.365, 0)
  box(body, [0.61, 0.045, 0.58], paint, -0.12, 0.5, 0)
  box(body, [0.17, 0.065, 0.98], paint, -0.63, 0.43, 0)
  for (const side of [-1, 1]) {
    box(body, [0.04, 0.095, 0.21], trim, 0.67, 0.17, side * 0.24)
    box(body, [0.04, 0.11, 0.21], lit(0xff4530), -0.67, 0.18, side * 0.23)
    box(body, [0.06, 0.23, 0.04], glass, -0.6, 0.33, side * 0.27)
    for (const x of [-0.42, 0.42]) {
      const tire = mesh(
        body,
        new T.CylinderGeometry(0.167, 0.167, 0.155, 16),
        solid(0x0a0e14),
        x,
        0,
        side * 0.39,
      )
      tire.rotation.x = Math.PI / 2
      mesh(
        body,
        new T.CylinderGeometry(0.085, 0.085, 0.16, 12),
        lit(0x8195a3),
        x,
        0,
        side * 0.39,
      ).rotation.x = Math.PI / 2
    }
  }
  const boost = mesh(body, new T.ConeGeometry(0.18, 1.8, 12), lit(0xfaf38a), -1.6, 0.135, 0)
  boost.rotation.z = Math.PI / 2
  root.userData.boost = boost
  return root
}

export function arena(stage) {
  const renderer = new T.WebGLRenderer({ antialias: true, powerPreference: "low-power" })
  renderer.setPixelRatio(Math.min(window.devicePixelRatio, 1.8))
  stage.append(renderer.domElement)
  const scene = new T.Scene(),
    camera = new T.PerspectiveCamera(54, 2, 0.15, 470)
  scene.background = new T.Color(0x0b1725)
  scene.fog = new T.Fog(0x0b1725, 130, 220)
  scene.add(new T.HemisphereLight(0xeeffff, 0xc0adcc, 1.9))
  const sun = new T.DirectionalLight(0xfff1de, 2.1)
  sun.position.set(45, 65, 21)
  scene.add(sun)
  pitch(scene)
  const ball = new T.Group()
  mesh(ball, new T.IcosahedronGeometry(0.935, 1), solid(0xfff9d6), 0, 0, 0)
  mesh(
    ball,
    new T.IcosahedronGeometry(0.948, 1),
    new T.MeshBasicMaterial({ color: 0x49556c, wireframe: true }),
    0,
    0,
    0,
  )
  const bodies = [ball],
    shadows = [],
    teams = []
  scene.add(ball)
  const shadowMat = new T.MeshBasicMaterial({ color: 0x09161e, transparent: true, opacity: 0.58 })
  const rings = [0, 1].map((i) => lit(colors[i]))
  const pool = [[], []]
  function setup(count, team) {
    while (bodies.length > 1) {
      const o = bodies.pop()
      scene.remove(o)
      pool[teams.pop()].push(o)
    }
    while (shadows.length <= count) {
      const o = mesh(scene, new T.CircleGeometry(0.95, 20), shadowMat, 0, 0.075, 0)
      o.rotation.x = -Math.PI / 2
      shadows.push(o)
      if (shadows.length > 1) mesh(o, new T.RingGeometry(1.16, 1.27, 32), rings[0], 0, 0, 0.025)
    }
    for (let i = 1; i <= count; i++) {
      const index = team(i),
        model = pool[index].pop() || car(index)
      bodies.push(model)
      teams.push(index)
      scene.add(model)
      shadows[i].children[0].material = rings[index]
    }
    for (let i = count + 1; i < shadows.length; i++) shadows[i].visible = false
  }
  function resize() {
    if (!stage.clientWidth || !stage.clientHeight) return
    renderer.setSize(stage.clientWidth, stage.clientHeight, false)
    camera.aspect = stage.clientWidth / stage.clientHeight
    camera.updateProjectionMatrix()
  }
  function draw(view, az, elev, zoom) {
    bodies.forEach((b, i) => {
      shadows[i].visible = b.visible
      shadows[i].position.set(b.position.x, 0.075, b.position.z)
    })
    const target = vector(0, 1, 0)
    let d = 99 * Math.max(1, 1.43 / camera.aspect) * zoom
    if (view === "ball" && ball.visible) {
      target.copy(ball.position)
      d = 27 * zoom
      elev = 0.55
    }
    if (view === "overhead") {
      az = 0
      elev = Math.PI / 2 - 0.0001
      d = 110 * Math.max(1, 0.82 / camera.aspect) * zoom
    }
    camera.position
      .copy(target)
      .add(
        vector(Math.cos(az) * Math.cos(elev), Math.sin(elev), Math.sin(az) * Math.cos(elev)).multiplyScalar(
          d,
        ),
      )
    camera.lookAt(target)
    renderer.render(scene, camera)
  }
  return { setup, resize, draw, bodies, canvas: renderer.domElement }
}
