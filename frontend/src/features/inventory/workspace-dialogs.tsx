import { useState } from 'react';
import { Button } from '../../shared/ui/Button';
import { Dialog } from '../../shared/ui/Dialog';
import { Select } from '../../shared/ui/Select';
import type { DeviceContextTarget } from '../../shared/workspace-context';

const MAX_NOTE_CHARS = 500;
const MAX_MAINT_DAYS = 30;

export function WindowLimitDialog({ onClose }: { onClose: () => void }) {
  return (
    <Dialog title="Limite de janelas" close={onClose}>
      <p>
        Já há 6 janelas abertas além da principal. Feche uma para abrir outra.
      </p>
      <p className="muted">
        Cada janela com dado ao vivo usa memória do computador; fora de foco ela
        para de ler.
      </p>
      <div className="actions">
        <Button kind="primary" onClick={onClose}>
          Entendi
        </Button>
      </div>
    </Dialog>
  );
}

export function DeviceNoteDialog({
  device,
  busy,
  onSave,
  onClose,
}: {
  device: DeviceContextTarget;
  busy: boolean;
  onSave: (note: string) => Promise<string | null>;
  onClose: () => void;
}) {
  const [text, setText] = useState(device.note || '');
  const [error, setError] = useState('');
  const chars = Array.from(text.trim()).length;

  const submit = async () => {
    if (chars > MAX_NOTE_CHARS) {
      setError(`A observação deve ter no máximo ${MAX_NOTE_CHARS} caracteres.`);
      return;
    }
    setError('');
    const err = await onSave(text);
    if (err) setError(err);
    else onClose();
  };

  return (
    <Dialog title={`Observação · ${device.name}`} close={onClose}>
      <label className="lg-field">
        <span>Observação</span>
        <textarea
          className="ws-note-area"
          rows={4}
          value={text}
          onChange={(e) => {
            setText(e.target.value);
            if (error) setError('');
          }}
        />
      </label>
      <p className="muted">
        {chars} / {MAX_NOTE_CHARS} caracteres. Fica só neste computador. Aparece
        na ficha e na coluna Observação.
      </p>
      {error && (
        <p className="msg-erro" role="alert">
          {error}
        </p>
      )}
      <div className="actions">
        <Button disabled={busy} onClick={onClose}>
          Cancelar
        </Button>
        <Button kind="primary" disabled={busy} onClick={() => void submit()}>
          Salvar
        </Button>
      </div>
    </Dialog>
  );
}

type MaintenancePreset = '1h' | '4h' | 'eod' | 'custom';

function computeMaintenanceUntil(
  preset: MaintenancePreset,
  customValue: string,
): { until?: string; error?: string } {
  const now = new Date();
  if (preset === '1h') {
    return { until: new Date(now.getTime() + 3600 * 1000).toISOString() };
  }
  if (preset === '4h') {
    return { until: new Date(now.getTime() + 4 * 3600 * 1000).toISOString() };
  }
  if (preset === 'eod') {
    const end = new Date(now);
    end.setHours(23, 59, 59, 0);
    if (end.getTime() <= now.getTime()) {
      end.setTime(now.getTime() + 3600 * 1000);
    }
    return { until: end.toISOString() };
  }
  if (!customValue) {
    return { error: 'Escolha a data e a hora do fim da manutenção.' };
  }
  const parsed = new Date(customValue);
  if (Number.isNaN(parsed.getTime()) || parsed.getTime() <= now.getTime()) {
    return { error: 'O prazo deve ser no futuro.' };
  }
  const maxMs = MAX_MAINT_DAYS * 24 * 3600 * 1000;
  if (parsed.getTime() - now.getTime() > maxMs) {
    return { error: `O prazo máximo é de ${MAX_MAINT_DAYS} dias.` };
  }
  return { until: parsed.toISOString() };
}

export function DeviceMaintenanceDialog({
  device,
  busy,
  onStart,
  onClose,
}: {
  device: DeviceContextTarget;
  busy: boolean;
  onStart: (until: string, reason: string) => Promise<string | null>;
  onClose: () => void;
}) {
  const [preset, setPreset] = useState<MaintenancePreset>('1h');
  const [customDate, setCustomDate] = useState('');
  const [reason, setReason] = useState('');
  const [error, setError] = useState('');

  const submit = async () => {
    const calc = computeMaintenanceUntil(preset, customDate);
    if (calc.error || !calc.until) {
      setError(calc.error || 'Prazo inválido.');
      return;
    }
    setError('');
    const err = await onStart(calc.until, reason.trim());
    if (err) setError(err);
    else onClose();
  };

  return (
    <Dialog title={`Manutenção · ${device.name}`} close={onClose}>
      <label className="lg-field">
        <span>Até</span>
        <Select
          value={preset}
          onChange={(e) => {
            setPreset(e.target.value as MaintenancePreset);
            setError('');
          }}
        >
          <option value="1h">1 hora</option>
          <option value="4h">4 horas</option>
          <option value="eod">Fim do dia</option>
          <option value="custom">Escolher data e hora</option>
        </Select>
      </label>
      {preset === 'custom' && (
        <label className="lg-field">
          <span>Data e hora</span>
          <input
            type="datetime-local"
            value={customDate}
            onChange={(e) => {
              setCustomDate(e.target.value);
              setError('');
            }}
          />
        </label>
      )}
      <label className="lg-field">
        <span>Motivo</span>
        <input
          value={reason}
          placeholder="troca de rádio"
          onChange={(e) => setReason(e.target.value)}
        />
      </label>
      <p className="muted">
        Durante a manutenção: sem alerta, e a queda não conta na
        disponibilidade. A coleta continua. Os filhos dele também ficam em
        manutenção.
      </p>
      {error && (
        <p className="msg-erro" role="alert">
          {error}
        </p>
      )}
      <div className="actions">
        <Button disabled={busy} onClick={onClose}>
          Cancelar
        </Button>
        <Button kind="primary" disabled={busy} onClick={() => void submit()}>
          Começar manutenção
        </Button>
      </div>
    </Dialog>
  );
}

export function DeviceTrashDialog({
  device,
  busy,
  onConfirm,
  onClose,
}: {
  device: DeviceContextTarget;
  busy: boolean;
  onConfirm: () => Promise<string | null>;
  onClose: () => void;
}) {
  const [error, setError] = useState('');
  const submit = async () => {
    setError('');
    const err = await onConfirm();
    if (err) setError(err);
    else onClose();
  };
  return (
    <Dialog title={`Excluir ${device.name}?`} close={onClose}>
      <p>
        Vai para a Lixeira: some da lista e para toda coleta. Dá para restaurar
        com o histórico por 30 dias; depois é apagado de vez.
      </p>
      {error && (
        <p className="msg-erro" role="alert">
          {error}
        </p>
      )}
      <div className="actions">
        <Button disabled={busy} onClick={onClose}>
          Cancelar
        </Button>
        <Button kind="primary" disabled={busy} onClick={() => void submit()}>
          Excluir
        </Button>
      </div>
    </Dialog>
  );
}
