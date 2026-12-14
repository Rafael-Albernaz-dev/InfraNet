import { useEffect, useRef, useState } from 'react';
import { pulsePolicy } from '../../../platform/wails/equipment';
import type { PolicyCatalog } from '../../../platform/wails/pulse-policy';
import { useOwnerDocument } from '../../../shared/hooks/use-owner-document';
import { useScreenRead } from '../../../shared/hooks/use-screen-read';
import { useScreenActive } from '../../../shared/screen-visibility';
import { observeVisibleDocument } from '../../../shared/observe-visible-document';
import type { PolicyCommand } from './policy-dialog';

export function usePulsePolicies(profile: string, activation: string) {
  const [doc, attach] = useOwnerDocument();
  const [catalog, setCatalog] = useState<PolicyCatalog>();
  const [readError, setReadError] = useState('');
  const [received, setReceived] = useState(0);
  const status = useScreenRead({
    doc,
    enabled: !!profile && !!activation,
    scope: `${profile}|${activation}`,
    cadence: 8000,
    onFocus: true,
    read: async (current) => {
      const result = await pulsePolicy
        .list(profile, activation)
        .catch(() => ({ code: 'UNAVAILABLE', catalog: undefined }));
      if (!current()) return;
      if (result.catalog) {
        setCatalog(result.catalog);
        setReceived(Date.parse(result.catalog.read_at) || Date.now());
      }
      setReadError(result.catalog ? '' : result.code);
    },
  });
  return { attach, doc, catalog, readError, status, received };
}

export function usePolicyAge(doc: Document | undefined, received: number) {
  const active = useScreenActive();
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    if (!doc || !active) return;
    return observeVisibleDocument(doc, () => {
      setNow(Date.now());
      const interval = setInterval(() => setNow(Date.now()), 1000);
      return () => clearInterval(interval);
    });
  }, [doc, active]);
  return received
    ? `há ${Math.max(0, Math.floor((now - received) / 1000))} s`
    : '';
}

function saveError(code: string) {
  if (code === 'PERMISSION_DENIED') return 'Só o Administrador altera.';
  if (code === 'REVISION_CONFLICT')
    return 'A regra mudou. Confira o valor salvo antes de tentar novamente.';
  return 'Falhou ao salvar. Tentar novamente.';
}

export function usePolicyWrite(
  profile: string,
  activation: string,
  refresh: () => void,
) {
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const pending = useRef<{
    stamp: string;
    operation: string;
    sending: boolean;
  }>(undefined);
  const submit = async (command: PolicyCommand) => {
    if (pending.current?.sending) return false;
    const stamp = JSON.stringify(command);
    const operation =
      pending.current?.stamp === stamp
        ? pending.current.operation
        : crypto.randomUUID();
    pending.current = { stamp, operation, sending: true };
    setSaving(true);
    setError('');
    try {
      const result = await pulsePolicy.write(
        profile,
        activation,
        {
          ...command.target,
          operation_id: operation,
          revision: command.revision,
          policy: command.policy,
        },
        !!command.remove,
      );
      if (result.code === 'OK') return true;
      setError(result.error || saveError(result.code));
      return false;
    } catch {
      setError(saveError('UNAVAILABLE'));
      return false;
    } finally {
      setSaving(false);
      if (pending.current) pending.current.sending = false;
      refresh();
    }
  };
  return { saving, error, submit, clearError: () => setError('') };
}
