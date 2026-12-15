import { localTableKey } from '../../shared/ui/local-table-storage';
import { fireEvent, render, screen, within } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { PPPoESessionsTable } from './pppoe-sessions-view';
import { usePPPoEViewState } from './pppoe-view-state';
import { pppColumns } from './ppp-columns';
import type { PPRow } from '../../platform/wails/presentation';
vi.mock('../../platform/wails/presentation', async () =>
  (await import('../../shared/testing/presentation-mock')).presentationMock(),
);
function SavedSessions({ rows = [] }: { rows?: PPRow[] }) {
  const s = usePPPoEViewState('p', 'a', 'sessions');
  return (
    <PPPoESessionsTable
      rows={rows}
      onDetail={() => {}}
      control={{
        ...s,
        change: (q) => s.setQuery((old) => ({ ...old, ...q })),
      }}
    />
  );
}
it('shows compact default session columns and keeps optional fields in Colunas', () => {
  const expected = [
    'Login PPPoE',
    'IP',
    'Plano',
    'Download',
    'Upload',
    'Estado',
    'Sinal no AP',
    'Sinal na CPE',
  ];
  const direct = render(<PPPoESessionsTable rows={[]} onDetail={() => {}} />);
  const headers = () =>
    within(screen.getByRole('table', { name: 'Sessões PPPoE' }))
      .getAllByRole('columnheader')
      .map((h) => h.textContent);
  expect(headers()).toEqual(expected);
  direct.unmount();
  render(<SavedSessions />);
  expect(headers()).toEqual(expected);
  const menu = [...expected];
  menu.push('Concentrador');
  expect(
    pppColumns('sessions', true)
      .filter((c) => !c.optional)
      .map((c) => c.label),
  ).toEqual(menu);
  fireEvent.click(screen.getByRole('button', { name: 'Colunas' }));
  for (const name of ['Cliente', 'Conectado há', 'CPE']) {
    const optional = screen.getByRole('checkbox', { name });
    expect(optional).not.toBeChecked();
  }
});

it('keeps headers and cells aligned when hiding Cliente and Plano and sorting by Download', () => {
  const row: PPRow = {
    row_id: 'r1',
    remote_id: '*1',
    session_id: 's1',
    login: 'cliente-01',
    client: 'Assinante Um',
    address: '10.10.0.1',
    caller_id: '02:00:00:00:00:01',
    state: 'ONLINE',
    uptime: { known: true, min: 60e9, max: 60e9 },
    download: { min: 15_000_000, max: 15_000_000 },
    upload: { min: 5_000_000, max: 5_000_000 },
    duplicates: 1,
    context: {
      association: 'secret',
      profile: '50M',
      download_limit: '50000000',
      upload_limit: '25000000',
    },
  };
  render(<SavedSessions rows={[row]} />);
  fireEvent.click(screen.getByRole('button', { name: 'Colunas' }));
  fireEvent.click(screen.getByRole('checkbox', { name: 'Cliente' }));
  fireEvent.click(screen.getByRole('checkbox', { name: 'Plano' }));
  const table = within(screen.getByRole('table', { name: 'Sessões PPPoE' }));
  fireEvent.click(table.getByRole('button', { name: 'Download' }));
  const headers = table.getAllByRole('columnheader').map((h) => h.textContent);
  const cells = within(
    table.getByRole('row', { name: /cliente-01/ }),
  ).getAllByRole('cell');
  expect(cells).toHaveLength(headers.length);
  const byCol = Object.fromEntries(
    headers.map((h, i) => [
      h?.replace(/[▲▼]/g, '').trim(),
      cells[i].textContent,
    ]),
  );
  expect(byCol['IP']).toBe('10.10.0.1');
  expect(byCol['Download']).toBe('15 Mbps');
  expect(byCol['Upload']).toBe('5 Mbps');
});

it('adds the signal columns once while keeping the saved order, search and page size', () => {
  const key = localTableKey('p', 'sessions');
  localStorage.setItem(
    key,
    JSON.stringify({
      columns: ['upload', 'state', 'linked_device'],
      filters: {},
      search: 'fixture',
      sort: { column: 'upload', desc: false },
      manual: [],
      page_size: 25,
    }),
  );
  const view = render(<SavedSessions />);
  const headers = () =>
    within(screen.getByRole('table', { name: 'Sessões PPPoE' }))
      .getAllByRole('columnheader')
      .map(
        (h) =>
          within(h).getByRole('button').getAttribute('aria-label') ||
          h.textContent,
      );
  expect(headers().map((label) => label?.replace(/[▲▼]/g, ''))).toEqual([
    'Login PPPoE',
    'Upload',
    'Estado',
    'Sinal no AP',
    'Sinal na CPE',
    'CPE',
  ]);
  expect(screen.getByPlaceholderText('Buscar em todas as colunas')).toHaveValue(
    'fixture',
  );
  expect(screen.queryByLabelText('Linhas por página')).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole('button', { name: 'Colunas' }));
  fireEvent.click(screen.getByRole('checkbox', { name: 'Sinal na CPE' }));
  view.unmount();
  expect(JSON.parse(localStorage.getItem(key) || '{}')).toMatchObject({
    search: 'fixture',
    page_size: 25,
  });
  render(<SavedSessions />);
  expect(
    screen.queryByRole('columnheader', { name: 'Sinal na CPE' }),
  ).not.toBeInTheDocument();
  localStorage.removeItem(key);
});

it('updates 50 session links from the page without per-row reads for five minutes', async () => {
  const { radioAPI, equipmentAPI } =
    await import('../../platform/wails/presentation');
  const { act } = await import('@testing-library/react');
  vi.useFakeTimers();
  try {
    const open = vi.fn();
    const page = (n: number) => (
      <PPPoESessionsTable
        profile="p"
        activation="a"
        observation={String(n)}
        deviceId="d"
        onDetail={vi.fn()}
        openEquipment={open}
        rows={Array.from(
          { length: 50 },
          (_, i) =>
            ({
              uptime: { known: false },
              row_id: String(i),
              login: 'login' + i,
              linked_device_id: i ? '' : 'opaque',
              linked_device_name: i ? '' : 'CPE ' + n,
            }) as PPRow,
        )}
      />
    );
    const view = render(page(0));
    fireEvent.click(screen.getByRole('button', { name: 'Colunas' }));
    fireEvent.click(screen.getByRole('checkbox', { name: 'CPE' }));
    for (let i = 1; i <= 30; i++) {
      await act(() => vi.advanceTimersByTimeAsync(10000));
      view.rerender(page(i));
    }
    expect(radioAPI.link).not.toHaveBeenCalled();
    expect(equipmentAPI.get).not.toHaveBeenCalled();
    expect(screen.getAllByText('Sem vínculo')).toHaveLength(49);
    fireEvent.click(screen.getByText('CPE 30'));
    expect(open).toHaveBeenCalledWith('opaque');
  } finally {
    vi.useRealTimers();
  }
});
