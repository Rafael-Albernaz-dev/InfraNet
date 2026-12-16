import { expect, it } from 'vitest';
import { formatPPUptime } from './pppoe-format';

it.each([
  ['2d3h', '2 d 3 h'],
  ['11d', '11 d'],
  ['5h12m', '5 h 12 min'],
  ['3h25s', '3 h'],
  ['40m', '40 min'],
  ['2d4m', '2 d'],
])('compacts %s in cells', (raw, expected) => {
  expect(formatPPUptime(raw)).toBe(expected);
});

it.each([
  ['3h25s', '3 h 0 min 25 s'],
  ['2d3h', '2 d 3 h 0 min'],
  ['3h7m25s', '3 h 7 min 25 s'],
])('keeps intermediate units for %s in the header', (raw, expected) => {
  expect(formatPPUptime(raw, 'header')).toBe(expected);
});
