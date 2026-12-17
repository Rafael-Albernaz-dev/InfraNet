export function trafficScale(
  plan: number,
  down?: number,
  up?: number,
): [number, number] {
  return [0, Math.max(1e6, Math.max(plan, down ?? 0, up ?? 0) * 1.15)];
}
