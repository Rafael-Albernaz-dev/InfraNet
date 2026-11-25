import { render, screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import { FieldValue } from './field-value';

it('preserva zero e mostra o motivo somente quando o valor está ausente', () => {
  const { rerender } = render(<FieldValue value={0} reason="Sem amostra" />);
  expect(screen.getByText('0')).toBeInTheDocument();

  rerender(<FieldValue reason="Sem amostra" />);
  expect(screen.getByText('—')).toHaveAttribute('title', 'Sem amostra');

  rerender(<FieldValue value="" />);
  expect(screen.getByText('Não informado nesta leitura')).toBeInTheDocument();
});
