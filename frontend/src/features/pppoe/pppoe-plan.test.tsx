import { SessionPlanBlock } from './pppoe-session-summary-blocks';
import { act, render, screen, fireEvent } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { PPPoESessionsTable } from './pppoe-sessions-view';
import { SessionAuthContent } from './pppoe-session-auth-content';
import { SessionLoading } from './pppoe-session-loading';
import { pppoeAPI, type PPRow } from '../../platform/wails/presentation';
import type { PPContext } from '../../platform/wails/pppoe-types';
import type { Device } from '../equipment/equipment-api';

const context: PPContext = {
  association: 'associated',
  secret_state: 'disabled',
  profile: 'SGP-PLANO-ID3',
  upload_limit: '1000000',
  download_limit: '1000000',
  profile_upload_limit: '20000000',
  profile_download_limit: '100000000',
};
const row: PPRow = {
  row_id: 'r',
  remote_id: '*1',
  session_id: 's',
  login: 'synthetic',
  address: '192.0.2.1',
  caller_id: '02:00:00:00:00:01',
  duplicates: 0,
  uptime: { known: true, min: 0, max: 0 },
  context,
};
it('always shows the disabled SGP plan with applied queue and warns only when both rates are known', () => {
  const view = render(<PPPoESessionsTable rows={[row]} onDetail={() => {}} />);
  expect(screen.getByText('SGP-PLANO-ID3')).toBeVisible();
  expect(screen.getByText('≠ plano')).toHaveClass('diverge');
  expect(screen.getByText('≠ plano')).toHaveAttribute(
    'title',
    expect.stringContaining('aplicada'),
  );
  expect(screen.getByText('1/1 Mbps')).toBeVisible();
  view.rerender(
    <PPPoESessionsTable
      rows={[
        { ...row, context: { ...context, profile_upload_limit: undefined } },
      ]}
      onDetail={() => {}}
    />,
  );
  expect(screen.getByText('1/1 Mbps')).toBeVisible();
  expect(screen.queryByText('≠ plano')).not.toBeInTheDocument();
  view.rerender(
    <PPPoESessionsTable
      rows={[
        {
          ...row,
          context: {
            ...context,
            profile_upload_limit: '1000000',
            profile_download_limit: '1000000',
          },
        },
      ]}
      onDetail={() => {}}
    />,
  );
  expect(screen.queryByText('≠ plano')).not.toBeInTheDocument();
});
it('identifies the SGP plan and applied speed in session information', () => {
  render(
    <SessionAuthContent
      selected={row}
      current={{
        observation_id: 'o',
        count: 1,
        provenance: { ended_at: '' },
        quality: { status: 'complete' },
      }}
      profile="p"
      activation="a"
      device={{ id: 'd' } as Device}
    />,
  );
  expect(
    screen
      .getAllByText('Plano (cadastro do SGP)')
      .find((element) => !element.closest('details')),
  ).toBeVisible();
  expect(
    screen
      .getAllByText('SGP-PLANO-ID3')
      .find((element) => !element.closest('details')),
  ).toBeInTheDocument();
  expect(
    screen
      .getAllByText('Velocidade aplicada agora')
      .find((element) => !element.closest('details')),
  ).toBeVisible();
});
it('shows the loading spinner and skeleton blocks while waiting for the first session data', () => {
  const view = render(
    <SessionLoading login="synthetic" device="CCR" back={() => {}} />,
  );
  expect(screen.getByText('Carregando sessão…')).toHaveClass('spin');
  expect(view.container.querySelectorAll('.skel')).toHaveLength(6);
  expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual([
    'Resumo',
    'Tráfego',
    'Histórico',
    'Enlace',
    'Cadastro',
  ]);
  view.rerender(
    <SessionLoading
      login="synthetic"
      device="CCR"
      error="Leitura mudou"
      back={() => {}}
    />,
  );
  expect(screen.getByRole('alert')).toHaveTextContent('Leitura mudou');
  expect(
    screen.queryByRole('heading', { name: 'synthetic' }),
  ).not.toBeInTheDocument();
});
it('shows missing applied speed without inventing the plan when queue has no rate-limit, and shows router fields', () => {
  render(
    <SessionAuthContent
      selected={{
        ...row,
        mtu: 1492,
        encoding: 'MPPE128 stateless',
        context: {
          ...context,
          service: 'PPPoE-Fibra',
          interface: 'vlan100',
          vlan: 100,
          upload_limit: undefined,
          download_limit: undefined,
        },
      }}
      current={{
        observation_id: 'o',
        count: 1,
        provenance: { ended_at: '' },
        quality: { status: 'complete' },
      }}
      profile="p"
      activation="a"
      device={{ id: 'd' } as Device}
    />,
  );
  const speedLabel = screen
    .getAllByText('Velocidade aplicada agora')
    .find((el) => !el.closest('details'))!;
  expect(speedLabel.nextElementSibling).toHaveTextContent(
    'Não informado nesta leitura',
  );
  expect(screen.getByText('1492')).toBeVisible();
  expect(screen.getByText(/MPPE128 stateless/)).toBeVisible();
  expect(screen.getByText('100 / PPPoE-Fibra / vlan100')).toBeVisible();
  expect(screen.getByText('02:00:00:00:00:01')).toBeVisible();
});

it('explains the absence of a local router registration in the session', () => {
  const selected = { ...row, context: undefined, catalog_missing: true };
  render(
    <SessionPlanBlock
      selected={selected}
      current={{
        observation_id: 'o',
        count: 1,
        provenance: { ended_at: '' },
        quality: { status: 'complete' },
      }}
    />,
  );
  expect(screen.getByText('Plano (cadastro PPP)')).toBeVisible();
  expect(
    screen.getAllByText(
      'Sem cadastro local no roteador (autentica pelo RADIUS)',
    ),
  ).toHaveLength(2);
});

it('refreshes the ERP reference on the same observation and stops on unmount', async () => {
  vi.useFakeTimers();
  const selected = { ...row, context: undefined };
  const detail = vi
    .spyOn(pppoeAPI, 'detail')
    .mockResolvedValueOnce({
      code: 'OK',
      profile_id: 'p',
      activation_id: 'a',
      data: { total: 1, rows: [{ ...selected, catalog_missing: true }] },
    })
    .mockResolvedValue({
      code: 'OK',
      profile_id: 'p',
      activation_id: 'a',
      data: {
        total: 1,
        rows: [
          { ...selected, client: 'Cliente A', catalog_profile: 'Plano A' },
        ],
      },
    });
  try {
    const view = render(
      <SessionPlanBlock
        source={{ profile: 'p', activation: 'a', device: 'd' }}
        selected={selected}
        current={{
          observation_id: 'o',
          count: 1,
          provenance: { ended_at: '' },
          quality: { status: 'complete' },
        }}
      />,
    );
    expect(detail).not.toHaveBeenCalled();
    await act(() => vi.advanceTimersByTimeAsync(10000));
    expect(
      screen.getAllByText(
        'Sem cadastro local no roteador (autentica pelo RADIUS)',
      ),
    ).toHaveLength(2);
    await act(() => vi.advanceTimersByTimeAsync(10000));
    expect(screen.getByText('Cliente A')).toBeVisible();
    expect(screen.getByText(/Plano A · cadastro PPP/)).toBeVisible();
    view.unmount();
    await act(() => vi.advanceTimersByTimeAsync(20000));
    expect(detail).toHaveBeenCalledTimes(2);
  } finally {
    detail.mockRestore();
    vi.useRealTimers();
  }
});

it('distinguishes a conflicting catalog from a missing ERP reference', () => {
  render(
    <SessionPlanBlock
      selected={{ ...row, catalog_ambiguous: true }}
      current={{
        observation_id: 'o',
        count: 1,
        provenance: { ended_at: '' },
        quality: { status: 'complete' },
      }}
    />,
  );
  expect(
    screen.getByText('Mais de um cadastro no roteador para este login'),
  ).toBeVisible();
  expect(
    screen.getByText('Nome não identificado nos cadastros do roteador'),
  ).toBeVisible();
  expect(
    screen.queryByText(
      'Sem cadastro local no roteador (autentica pelo RADIUS)',
    ),
  ).not.toBeInTheDocument();
  expect(screen.queryByText('SGP-PLANO-ID3')).not.toBeInTheDocument();
});

it('shows the local registration reason in both list columns and clears opening after ten seconds', async () => {
  vi.useFakeTimers();
  try {
    const missing = { ...row, context: undefined, catalog_missing: true };
    render(<PPPoESessionsTable rows={[missing]} onDetail={() => {}} />);
    fireEvent.click(screen.getByRole('button', { name: 'Colunas' }));
    fireEvent.click(screen.getByRole('checkbox', { name: 'Cliente' }));
    expect(
      screen.getAllByText(
        'Sem cadastro local no roteador (autentica pelo RADIUS)',
      ),
    ).toHaveLength(2);
    await act(async () =>
      screen.getByRole('button', { name: /Detalhar synthetic/ }).click(),
    );
    expect(screen.getByText('Abrindo…')).toBeVisible();
    await act(() => vi.advanceTimersByTimeAsync(10000));
    expect(screen.queryByText('Abrindo…')).toBeNull();
  } finally {
    vi.useRealTimers();
  }
});
