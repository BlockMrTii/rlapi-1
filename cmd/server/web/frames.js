// Decode locally. Retain only geometry, timings, scores and team colours.
import init, { get_replay_frames_data } from "./lib/rl_replay_subtr_actor.js"

export async function decode(bytes, wasm) {
  await init(wasm ? { module_or_path: wasm } : undefined)
  const { frame_data: frames, goal_events: events } = get_replay_frames_data(bytes)
  const meta = frames.metadata_frames,
    count = meta.length
  if (count < 2 || count > 150000 || !frames.players.length || frames.players.length > 16)
    throw Error("unsupported size")
  const begin = meta[0].time
  const times = Float32Array.from(meta, (m) => m.time - begin)
  const clocks = Int32Array.from(meta, (m) => m.seconds_remaining ?? -1)
  if (!(times.at(-1) > 0) || times.some((x, i) => !Number.isFinite(x) || (i > 0 && x < times[i - 1])))
    throw Error("invalid timeline")

  function track(source, ball = false) {
    const poses = new Float32Array(count * 8).fill(NaN)
    let team = 0
    for (let i = 0; i < count; i++) {
      const d = source.frames[i]?.Data,
        body = d?.rigid_body
      if (!body) continue
      const { location: p, rotation: q } = body
      team = d.is_team_0 === false ? 1 : 0
      // Unreal X/Y/Z to Three.js X/Z/Y. Rotation axes flip under reflection.
      poses.set([p.x / 100, p.z / 100, p.y / 100, -q.x, -q.z, -q.y, q.w, d.boost_active ? 1 : 0], 8 * i)
    }
    if (ball && !poses.some(Number.isFinite)) throw Error("no ball data")
    return { poses, team }
  }
  const tracks = [track(frames.ball_data, true), ...frames.players.map(([, p]) => track(p))]
  const goals = events
    .map((g) => ({
      t: g.time - begin,
      blue: g.team_zero_score,
      orange: g.team_one_score,
      team: g.scoring_team_is_team_0 ? 0 : 1,
    }))
    .filter((g) => g.t >= 0 && g.t <= times.at(-1))
  return { duration: times.at(-1), times, clocks, goals, tracks }
}

if (typeof self !== "undefined" && typeof document === "undefined") {
  self.onmessage = async ({ data }) => {
    try {
      const result = await decode(new Uint8Array(data))
      self.postMessage(result, [
        result.times.buffer,
        result.clocks.buffer,
        ...result.tracks.map((t) => t.poses.buffer),
      ])
    } catch {
      self.postMessage({ error: true })
    }
  }
}
