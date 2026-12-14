import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { DataBlock } from './DataBlock';
import type { DataState } from './DataBlock';

describe('bloco de dado com um único estado', () => {
  const action = vi.fn();
  const cases: [DataState, string][] = [
    [{ state: 'unread', action }, 'Ainda sem leitura'],
    [{ state: 'loading' }, 'Carregando'],
    [
      { state: 'refreshing', content: 'Leitura anterior 42' },
      'Leitura anterior 42',
    ],
    [{ state: 'ready', content: 'Leitura válida 42' }, 'Leitura válida 42'],
    [
      { state: 'empty', message: 'Nenhum cliente encontrado' },
      'Nenhum cliente encontrado',
    ],
    [
      {
        state: 'failed',
        reason: 'Tempo esgotado',
        technical: 'TIMEOUT',
        retry: action,
      },
      'Tempo esgotado',
    ],
    [
      { state: 'not-supported', resource: 'potência por taxa' },
      'Este modelo não informa potência por taxa',
    ],
    [{ state: 'unbuilt', slice: 'L-ROT' }, 'Ainda não existe (L-ROT)'],
  ];
  it.each(cases)('apresenta $state sem apagar dado válido', (data, text) => {
    const { container } = render(
      <DataBlock title="Rádio" source="SSH" age="há 12 s" data={data} />,
    );
    if (data.state === 'loading')
      expect(screen.getByRole('status')).toHaveAccessibleName(text);
    else expect(screen.getByText(text)).toBeVisible();
    expect(container.querySelectorAll('[data-state]')).toHaveLength(1);
    if (data.state === 'refreshing') {
      const status = screen.getByRole('status');
      expect(status).toHaveTextContent('atualizando');
      expect(status.closest('.bh')).not.toBeNull();
      expect(status.closest('.bb')).toBeNull();
    }
    if (data.state === 'unread' || data.state === 'loading')
      expect(screen.queryByText(/há 12 s/)).toBeNull();
    else expect(screen.getByText(/há 12 s/)).toBeVisible();
  });
  it('encaminha a recuperação explícita e conserva o motivo técnico', () => {
    render(
      <DataBlock
        title="Rádio"
        source="SSH"
        data={{
          state: 'failed',
          reason: 'Falhou',
          technical: 'TIMEOUT',
          retry: action,
        }}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Tentar novamente' }));
    expect(action).toHaveBeenCalledOnce();
    expect(screen.getByText('Motivo: TIMEOUT')).toBeInTheDocument();
  });
  it('mantém o corpo do bloco idêntico sem inserir indicador acima da tabela ao atualizar', () => {
    const table = (
      <table>
        <tbody>
          <tr>
            <td>Linha 1</td>
          </tr>
        </tbody>
      </table>
    );
    const view = render(
      <DataBlock
        title="Sessões"
        source="SSH"
        age="há 5 s"
        data={{ state: 'ready', content: table }}
      />,
    );
    const bodyReady = view.container.querySelector('.bb')!.innerHTML;
    view.rerender(
      <DataBlock
        title="Sessões"
        source="SSH"
        age="há 5 s"
        data={{ state: 'refreshing', content: table }}
      />,
    );
    const bodyRefreshing = view.container.querySelector('.bb')!.innerHTML;
    expect(bodyRefreshing).toBe(bodyReady);
    expect(view.container.querySelector('.bh .spin')).toHaveTextContent(
      'atualizando…',
    );
    expect(view.container.querySelector('.bb .spin')).toBeNull();
  });
});

it('agrupa duas ações do bloco num controle com nome e estado acessíveis', () => {
  const refresh = vi.fn();
  render(
    <DataBlock
      title="Rádio"
      source="SSH"
      note="Regras na ordem do equipamento"
      data={{ state: 'ready', content: 'Leitura' }}
      actions={
        <>
          <button onClick={refresh}>Atualizar</button>
          <button>Ver Log</button>
        </>
      }
    />,
  );
  expect(
    screen.getByRole('button', { name: /Sobre este bloco/ }),
  ).toHaveAttribute('title', 'Regras na ordem do equipamento');
  const trigger = screen.getByRole('button', { name: 'Ações' });
  expect(trigger).toHaveAttribute('aria-expanded', 'false');
  fireEvent.click(trigger);
  const menu = screen.getByRole('menu', { name: 'Ações' });
  fireEvent.click(menu.querySelector('button')!);
  expect(refresh).toHaveBeenCalledOnce();
  fireEvent.keyDown(trigger, { key: 'Escape' });
  expect(trigger).toHaveFocus();
  expect(trigger).toHaveAttribute('aria-expanded', 'false');
});
