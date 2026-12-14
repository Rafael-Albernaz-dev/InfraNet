import { describe, expect, it } from 'vitest';
import { formatSessionAvailability } from './session-availability';

describe('formatSessionAvailability', () => {
  it('formats the percentage with one decimal in Portuguese', () => {
    expect(
      formatSessionAvailability({
        base_seconds: 86400,
        no_base: false,
        percent: 99.6,
      }),
    ).toEqual({ value: '99,6 %' });
  });

  it('preserves measured zero and one hundred', () => {
    for (const percent of [0, 100]) {
      expect(
        formatSessionAvailability({
          base_seconds: 86400,
          no_base: false,
          percent,
        }),
      ).toEqual({ value: `${percent},0 %` });
    }
  });

  it('supplies the reason for the dash when there is no base', () => {
    expect(
      formatSessionAvailability({ base_seconds: 3599, no_base: true }),
    ).toEqual({ reason: expect.stringContaining('1 h observada') });
  });
});
