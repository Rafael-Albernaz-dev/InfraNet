import { expect, it, vi } from 'vitest';
import { deferred } from '../../shared/testing/deferred';
import type { ConfigResult } from '../../features/equipment/config-types';
import { configAPI } from './config-backup';

const { listConfig } = vi.hoisted(() => ({ listConfig: vi.fn() }));
vi.mock(
  '../../../wailsjs/infradesktop/internal/adapters/presentation/app',
  () => ({
    ListConfig: listConfig,
  }),
);

it('shares a pending config read inside its scope and starts a fresh read when it settles', async () => {
  const first = deferred<ConfigResult>();
  const other = deferred<ConfigResult>();
  listConfig
    .mockReturnValueOnce(first.promise)
    .mockReturnValueOnce(other.promise)
    .mockResolvedValueOnce({ code: 'OK' });
  const read = configAPI.list('company-a', 'activation-a', 'device');
  expect(configAPI.list('company-a', 'activation-a', 'device')).toBe(read);
  const switched = configAPI.list('company-b', 'activation-b', 'device');
  await Promise.resolve();
  expect(listConfig.mock.calls).toEqual([
    ['company-a', 'activation-a', 'device'],
    ['company-b', 'activation-b', 'device'],
  ]);
  other.resolve({ code: 'OK' });
  first.resolve({ code: 'CHANGED' });
  await expect(switched).resolves.toEqual({ code: 'OK' });
  await expect(read).resolves.toEqual({ code: 'CHANGED' });
  await expect(
    configAPI.list('company-a', 'activation-a', 'device'),
  ).resolves.toEqual({ code: 'OK' });
  expect(listConfig).toHaveBeenCalledTimes(3);
});
