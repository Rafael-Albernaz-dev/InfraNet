import {
  deviceLogAPI,
  type LogPeriod,
  type LogRow,
} from '../../platform/wails/presentation';
import type { HistoryProps } from './session-history-state';
export type Read = { rows: LogRow[]; error?: string };

export async function readSessionLog(
  p: HistoryProps & { onFullLog?: () => void },
  period: LogPeriod,
  current: () => boolean,
): Promise<Read | undefined> {
  const rows: LogRow[] = [];
  for (;;) {
    const result = await deviceLogAPI.list(p.profile, p.activation, {
      device_id: p.device.id,
      category: 'ppp',
      login: p.login,
      period,
      offset: rows.length,
      limit: p.onFullLog ? 4 : 100,
    });
    if (!current()) return undefined;
    if (result.code !== 'OK' || !result.data)
      return { rows: [], error: result.code };
    if (
      result.profile_id !== p.profile ||
      result.activation_id !== p.activation
    )
      return undefined;
    rows.push(...result.data.rows);
    if (p.onFullLog || !result.data.more || !result.data.rows.length)
      return { rows };
  }
}
