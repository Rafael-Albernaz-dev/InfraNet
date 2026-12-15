import { useRef, useState } from 'react';
import { useOwnerDocument } from '../../shared/hooks/use-owner-document';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import { pppoeAPI, type PPRow } from '../../platform/wails/presentation';

export type RegistrationSource = {
  profile: string;
  activation: string;
  device: string;
};

// A catalog refresh may leave the PPP observation and its row ID unchanged.
export function useSessionRegistration(
  row: PPRow,
  observation: string,
  source?: RegistrationSource,
) {
  const initial = useRef('');
  const [doc, setRoot] = useOwnerDocument();
  const [loaded, setLoaded] = useState<{ key: string; value: PPRow }>();
  const key = JSON.stringify([
    source?.profile,
    source?.activation,
    source?.device,
    observation,
    row.row_id,
    row.login,
  ]);
  useScreenRead({
    doc,
    enabled: Boolean(source && observation && row.row_id),
    scope: key,
    cadence: 10000,
    read: async (current) => {
      if (!source) return;
      // The opening detail already includes the catalog. Poll only on subsequent ticks.
      if (initial.current !== key) {
        initial.current = key;
        return;
      }
      const { profile, activation, device } = source;
      const result = await pppoeAPI.detail(
        profile,
        activation,
        device,
        observation,
        row.row_id,
      );
      const value = result.data?.rows?.[0];
      if (
        !current() ||
        result.code !== 'OK' ||
        result.profile_id !== profile ||
        result.activation_id !== activation
      )
        return;
      if (value?.row_id === row.row_id && value.login === row.login)
        setLoaded({ key, value });
    },
  });
  const fresh = loaded?.key === key ? loaded.value : undefined;
  return [
    fresh
      ? {
          ...row,
          client: fresh.client,
          catalog_profile: fresh.catalog_profile,
          catalog_ambiguous: fresh.catalog_ambiguous,
          catalog_missing: fresh.catalog_missing,
        }
      : row,
    setRoot,
  ] as const;
}
