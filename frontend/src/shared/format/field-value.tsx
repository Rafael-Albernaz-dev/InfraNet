import type { ReactNode } from 'react';

export function FieldValue({
  value,
  reason,
}: {
  value?: ReactNode;
  reason?: string;
}) {
  if (value !== undefined && value !== null && value !== '') return value;
  if (!reason) return 'Não informado nesta leitura';
  return (
    <span title={reason} aria-label={`Sem valor: ${reason}`}>
      —
    </span>
  );
}
