import { it, expect } from 'vitest';
import { trafficScale } from './session-traffic-scale';
it('uses a 1 Mbps floor for blocked traffic and leaves 15 percent above plan or peak', () => {
  expect(trafficScale(30000, 2000, 1800)).toEqual([0, 1000000]);
  expect(trafficScale(10000000, 1, 2)[1]).toBeCloseTo(11500000);
  expect(trafficScale(10000000, 1, 20000000)[1]).toBeCloseTo(23000000);
});
