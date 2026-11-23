import { useState } from 'react';
import { pppCatalogAPI } from '../../platform/wails/presentation';
import { Button } from '../../shared/ui/Button';
import { PPPCSVConfirmDialog } from './ppp-csv-confirm';

export function PPPExportActions(p: {
  profile: string;
  activation: string;
  counts?: Record<string, number>;
  live?: boolean;
}) {
  const [busy, setBusy] = useState(false),
    [confirmCsv, setConfirmCsv] = useState(false),
    [message, setMessage] = useState('');
  const showLive = p.live ?? Boolean(p.counts);
  const save = async (format: 'csv' | 'json') => {
    setBusy(true);
    setMessage('');
    try {
      const code = await pppCatalogAPI.export(p.profile, p.activation, format);
      if (code === 'EXPORT_CANCELLED') return;
      setMessage(
        code === 'OK' ? 'Arquivo salvo.' : 'Não foi possível exportar: ' + code,
      );
    } catch {
      setMessage('Serviço indisponível. Tente novamente.');
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <div className="bar">
        {p.counts && (
          <b>
            <span className="st-on">{p.counts.ONLINE} ONLINE</span>
            {(p.counts.BLOCKED || 0) > 0 &&
              ` (${p.counts.BLOCKED} bloqueados)`}{' '}
            · <span className="st-off">{p.counts.OFFLINE} OFFLINE</span>
          </b>
        )}
        {showLive && (
          <span className="ch-vivo on">
            <i />
            Ao vivo
          </span>
        )}
        <span className="grow" />
        <Button disabled={busy} onClick={() => setConfirmCsv(true)}>
          Exportar CSV
        </Button>
        <Button disabled={busy} onClick={() => void save('json')}>
          Exportar JSON sanitizado
        </Button>
      </div>
      {message && <p role="status">{message}</p>}
      <PPPCSVConfirmDialog
        open={confirmCsv}
        onClose={() => setConfirmCsv(false)}
        onConfirm={() => {
          setConfirmCsv(false);
          void save('csv');
        }}
      />
    </>
  );
}
