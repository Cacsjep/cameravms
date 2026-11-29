/** Stable colour per channel for the fake picture, so a camera looks the same everywhere. */
export function hueOf(id: string): number {
  let h = 0
  for (const c of id) h = (h * 31 + c.charCodeAt(0)) % 360
  return h
}
