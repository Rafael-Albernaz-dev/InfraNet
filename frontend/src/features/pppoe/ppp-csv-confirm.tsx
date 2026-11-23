import { Button } from '../../shared/ui/Button';
import { Dialog } from '../../shared/ui/Dialog';

/** Confirmation dialog warning about subscriber PII before exporting CSV. */
export function PPPCSVConfirmDialog({
  open,
  onClose,
  onConfirm,
}: {
  open: boolean;
  onClose: () => void;
  onConfirm: () => void;
}) {
  if (!open) return null;
  return (
    <Dialog title="Exportar CSV?" close={onClose}>
      <p className="msg-erro">
        O arquivo contém dados identificáveis de assinantes: login, nome, IP e
        Caller ID.
      </p>
      <p>Para compartilhar, use o JSON sanitizado.</p>
      <div className="foot">
        <Button onClick={onClose}>Cancelar</Button>
        <Button kind="primary" onClick={onConfirm}>
          Exportar CSV
        </Button>
      </div>
    </Dialog>
  );
}
