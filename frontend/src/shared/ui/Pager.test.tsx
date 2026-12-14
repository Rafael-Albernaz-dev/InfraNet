import { render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { TablePager } from './Pager';

it('mostra só o total para 25 linhas e oferece paginação a partir de 26', () => {
  const props = {
    page: 1,
    pages: 1,
    size: 25,
    onPage: vi.fn(),
    resize: vi.fn(),
  };
  const view = render(<TablePager {...props} total={25} />);
  expect(screen.getByText('25 linhas')).toBeVisible();
  expect(screen.queryByRole('button', { name: 'Próxima' })).toBeNull();
  expect(screen.queryByRole('combobox')).toBeNull();
  view.rerender(<TablePager {...props} total={26} pages={2} />);
  expect(screen.getByRole('button', { name: 'Próxima' })).toBeEnabled();
});
