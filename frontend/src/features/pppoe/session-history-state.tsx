import { useState } from 'react';
import { useOwnerDocument } from '../../shared/hooks/use-owner-document';
import { useScreenRead } from '../../shared/hooks/use-screen-read';
import {
  pppoeAPI,
  type PPSessionHistory,
} from '../../platform/wails/presentation';
import type { Device } from '../equipment/equipment-api';
export type HistoryProps = {
  profile: string;
  activation: string;
  device: Device;
  login: string;
};
type HistoryPage = { rows: PPSessionHistory[]; next: string; error?: string };
function useHistoryPage(
  p: HistoryProps,
  reason: string,
  days: number,
  cursor: string,
) {
  const [saved, setSaved] = useState<{ key: string; page: HistoryPage }>();
  const [doc, attachRoot] = useOwnerDocument();
  const key = JSON.stringify([
    p.profile,
    p.activation,
    p.device.id,
    p.login,
    reason,
    days,
    cursor,
  ]);
  const status = useScreenRead({
    doc,
    enabled: Boolean(p.profile && p.login),
    scope: key,
    cadence: cursor ? 0 : 10_000,
    read: async (current) => {
      const r = await pppoeAPI
        .history(
          p.profile,
          p.activation,
          p.device.id,
          p.login,
          reason,
          days,
          cursor,
        )
        .catch(() => undefined);
      if (!current()) return;
      const page =
        r?.code === 'OK' &&
        r.profile_id === p.profile &&
        r.activation_id === p.activation
          ? { rows: r.data?.history || [], next: r.data?.next_cursor || '' }
          : { rows: [], next: '', error: 'Falhou a leitura do histórico.' };
      setSaved({ key, page });
    },
  });
  return {
    result: saved?.key === key ? saved.page : undefined,
    attachRoot,
    retry: status.retry,
  };
}
function exportNotice(code: string) {
  if (code === 'OK') return 'Arquivo CSV salvo.';
  if (code === 'EXPORT_CANCELLED') return '';
  return 'Falhou a exportação.';
}
export function useSessionHistory(p: HistoryProps) {
  const [days, setDays] = useState(30),
    [reason, setReason] = useState(''),
    [cursor, setCursor] = useState('');
  const [notice, setNotice] = useState('');
  const { result, attachRoot, retry } = useHistoryPage(p, reason, days, cursor);
  const change = () => {
    setCursor('');
  };
  const exportCSV = async () => {
    try {
      setNotice(
        exportNotice(
          await pppoeAPI.exportHistory(
            p.profile,
            p.activation,
            p.device.id,
            p.login,
            reason,
            days,
          ),
        ),
      );
    } catch {
      setNotice('Falhou a exportação.');
    }
  };
  return {
    days,
    setDays,
    reason,
    setReason,
    cursor,
    setCursor,
    result,
    notice,
    attachRoot,
    change,
    exportCSV,
    retry: () => {
      change();
      retry();
    },
  };
}
export type HistoryState = ReturnType<typeof useSessionHistory>;
