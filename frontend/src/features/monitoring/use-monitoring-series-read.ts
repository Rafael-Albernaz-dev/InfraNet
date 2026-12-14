import { useScreenRead } from '../../shared/hooks/use-screen-read';
import {
  monitoringSeriesAPI,
  type MonitoringSeriesData,
  type MonitoringSeriesKind,
  type MonitoringWindow,
} from '../../platform/wails/monitoring';

export function useSeriesRead(
  {
    profile,
    activation,
    deviceId,
    kind,
    iface,
    onData,
  }: {
    profile: string;
    activation: string;
    deviceId: string;
    kind: MonitoringSeriesKind;
    iface?: string;
    onData?: (data: MonitoringSeriesData) => void;
  },
  {
    doc,
    span,
    retryTick,
    setResult,
  }: {
    doc?: Document;
    span: MonitoringWindow;
    retryTick: number;
    setResult: (value: { code: string; data?: MonitoringSeriesData }) => void;
  },
) {
  useScreenRead({
    doc,
    enabled: Boolean(profile && deviceId),
    scope: `mseries|${profile}|${activation}|${deviceId}|${kind}|${span}|${iface || ''}|${retryTick}`,
    cadence: span === '10m' ? 2000 : 10000,
    read: async (current) => {
      try {
        const res = await monitoringSeriesAPI.series(profile, activation, {
          device_id: deviceId,
          kind,
          window: span,
          interface: iface,
        });
        if (!current()) return;
        setResult(res);
        if (res.code === 'OK' && res.data) onData?.(res.data);
      } catch {
        if (current()) setResult({ code: 'SERVICE_UNAVAILABLE' });
      }
    },
  });
}
