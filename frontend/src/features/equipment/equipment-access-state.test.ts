import { RadioCodes } from './radio-contract';
import { expect, it } from 'vitest';
import type { Device } from './equipment-api';
import {
  equipmentDisplayState,
  equipmentAccessFailure,
  noAccessState,
} from './equipment-access-state';

const now = Date.parse('2026-11-21T15:00:00Z');
const checked_at = new Date(now).toISOString();

it.each([
  [RadioCodes.REMOTE_AUTH_FAILED, 'senha recusada'],
  ['TRUST_CHANGED', 'a chave SSH mudou'],
  [RadioCodes.SSH_NEGOTIATION_FAILED, 'criptografia não negociada'],
  [RadioCodes.SSH_AUTH_METHOD_UNSUPPORTED, 'não aceita login por senha'],
])('reports %s only while the device responds', (code, cause) => {
  const online = {
    id: 'd',
    active: true,
    pulse: {
      checked_at,
      state: 'ONLINE',
      since: checked_at,
      last_reply: checked_at,
    },
  } as Device;
  const failed = {
    ...online,
    access_failure: { code, at: checked_at },
  };
  expect(equipmentDisplayState(failed, now)).toBe(noAccessState);
  expect(equipmentAccessFailure(failed)?.cause).toBe(cause);
  expect(
    equipmentDisplayState(
      {
        ...failed,
        pulse: { ...failed.pulse!, state: 'OFFLINE' },
      },
      now,
    ),
  ).toBe('OFFLINE');
  expect(equipmentDisplayState(online, now)).toBe('ONLINE');
});
