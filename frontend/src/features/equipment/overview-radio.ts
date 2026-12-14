import { radioAPI } from '../../platform/wails/radio';
import type { Device } from './equipment-api';

export async function readRadioOverview(
  devices: Device[],
  scope: { profile: string; activation: string },
  current: () => boolean,
) {
  const { profile, activation } = scope;
  const apByCpe = new Map<string, string>();
  const apLimits = new Map<string, number>();
  const candidates = devices.filter((d) => d.active);
  for (let i = 0; i < candidates.length && current(); i += 4) {
    await Promise.all(
      candidates.slice(i, i + 4).map(async (device) => {
        const result = await radioAPI
          .firstPage(profile, activation, device.id)
          .catch(() => undefined);
        if (
          result?.code !== 'OK' ||
          result.profile_id !== profile ||
          result.activation_id !== activation
        )
          return;
        const data = result.data;
        const ap = data?.link?.ap_id;
        if (ap) apByCpe.set(device.id, ap);
        const critical = data?.profile?.critical;
        if (critical && critical > 0) apLimits.set(device.id, critical);
      }),
    );
  }
  return { apByCpe, apLimits };
}
