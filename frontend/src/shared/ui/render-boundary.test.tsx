import { fireEvent, render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { DataBlock } from './DataBlock';
import { ErrorBoundary } from './ErrorBoundary';
import { RenderErrorReporter } from './render-error-reporter';

it('isolates a failed block, reports its title and recovers on retry', () => {
  const report = vi.fn();
  const error = new Error('Synthetic render failure');
  let fail = true;
  function Reading() {
    if (fail) throw error;
    return <p>Leitura atualizada</p>;
  }

  render(
    <RenderErrorReporter.Provider value={report}>
      <DataBlock
        title="Taxas"
        source="SSH"
        data={{ state: 'ready', content: <Reading /> }}
      />
      <p>Outro bloco</p>
    </RenderErrorReporter.Provider>,
    { onCaughtError: () => {} },
  );
  expect(screen.getByRole('alert')).toHaveTextContent(
    'Esta parte da tela falhou ao desenhar. O resto continua.',
  );
  expect(screen.getByText('Outro bloco')).toBeVisible();
  expect(report).toHaveBeenCalledExactlyOnceWith(error, 'Taxas', undefined);

  fail = false;
  fireEvent.click(screen.getByRole('button', { name: 'Tentar de novo' }));
  expect(screen.getByText('Leitura atualizada')).toBeVisible();
  expect(screen.queryByRole('alert')).toBeNull();
});

it('keeps navigation outside a failed screen and opens the next route', () => {
  const report = vi.fn();
  const error = new Error('Synthetic screen failure');
  function Page(): never {
    throw error;
  }
  function Workspace({ route }: { route: string }) {
    return (
      <RenderErrorReporter.Provider value={report}>
        <nav>Menu</nav>
        <header>Cabeçalho</header>
        <ErrorBoundary screen={route} resetKey={route}>
          {route === 'events' ? <Page /> : <p>Equipamentos</p>}
        </ErrorBoundary>
      </RenderErrorReporter.Provider>
    );
  }

  const view = render(<Workspace route="events" />, {
    onCaughtError: () => {},
  });
  expect(screen.getByRole('navigation')).toBeVisible();
  expect(screen.getByText('Cabeçalho')).toBeVisible();
  expect(screen.getByRole('alert')).toBeVisible();
  expect(report).toHaveBeenCalledExactlyOnceWith(error, undefined, 'events');

  view.rerender(<Workspace route="equipment" />);
  expect(screen.getByText('Equipamentos')).toBeVisible();
});
