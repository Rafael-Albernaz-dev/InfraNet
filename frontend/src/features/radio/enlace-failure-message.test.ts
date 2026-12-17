import { RadioCodes } from '../equipment/radio-contract';
import { expect, it } from 'vitest';
import { enlaceFailureMessage } from './enlace-failure-message';
it('explains known radio failures and changed antennas', () => {
  expect(enlaceFailureMessage(RadioCodes.LINK_UNCONFIRMED)).toContain(
    'Vínculo não confirmado',
  );
  expect(enlaceFailureMessage(RadioCodes.ANTENNA_CHANGED)).toBe(
    'Antena trocada · vincule de novo',
  );
});
