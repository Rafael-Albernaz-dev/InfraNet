import { layoutWave as wave } from './layout-fixture-data';
export function sessionTrafficPoints(requestedScene: string) {
  return Array.from({ length: 151 }, (_, i) => ({
    t: i * 2000,
    gap: i >= 89 && i <= 94,
    d: requestedScene.startsWith('r1216-04-') ? 3000 : wave(i, 11, 6) * 1e6,
    u: requestedScene.startsWith('r1216-04-')
      ? 1500
      : wave(i + 4, 1.1, 0.45) * 1e6,
  }));
}
