import { fireEvent, render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import App from './App';
import { access, type Result } from '../platform/wails/presentation';

vi.mock('../platform/wails/presentation', async () =>
  (await import('../shared/testing/presentation-mock')).presentationMock({}),
);

function status(setup: boolean): Result {
  return {
    code: 'OK',
    request_id: 'fixture',
    instance_id: 'fixture',
    activation_id: '',
    profile_id: '',
    heartbeat: 1,
    setup,
    authenticated: false,
    name: '',
    theme: 'light',
    recovery: '',
    companies: [],
    collector_workflows: true,
  };
}

it('first access offers administrator setup and an invitation from one entry screen', async () => {
  vi.mocked(access.status).mockResolvedValue(status(true));
  render(<App />);
  await screen.findByRole('heading', { name: 'Bem-vindo ao InfraNet' });
  expect(screen.queryByLabelText('Usuário')).not.toBeInTheDocument();
  expect(
    screen.getByRole('button', { name: 'Entrar com convite' }),
  ).toBeVisible();
  fireEvent.click(
    screen.getByRole('button', { name: 'Criar conta de administrador' }),
  );
  expect(screen.getByLabelText('Confirmar senha')).toBeVisible();
  expect(access.register).not.toHaveBeenCalled();
});

it('after login shows independently authorized, denied and unreachable collectors before choosing a company', async () => {
  vi.mocked(access.status).mockResolvedValue(status(false));
  vi.mocked(access.login).mockResolvedValue({
    ...status(false),
    authenticated: true,
    name: 'fixture',
    companies: [
      { id: 'a', name: 'Empresa A' },
      { id: 'b', name: 'Empresa B' },
      { id: 'c', name: 'Empresa C' },
    ],
    company_access: {
      a: { status: 'remembered', role: 'admin', host: '192.0.2.10' },
      b: { status: 'login', host: '192.0.2.11' },
      c: {
        status: 'unreachable',
        host: '192.0.2.12',
        since: '2026-11-30T17:02:00Z',
      },
    },
  });
  render(<App />);
  await screen.findByText('Primeira vez?');
  fireEvent.change(screen.getByLabelText('Usuário'), {
    target: { value: 'fixture' },
  });
  fireEvent.change(screen.getByLabelText('Senha', { exact: true }), {
    target: { value: 'synthetic password' },
  });
  fireEvent.click(screen.getByRole('button', { name: /^Entrar$/ }));
  await screen.findByRole('heading', { name: 'Empresas' });
  expect(screen.getByText('Sessão lembrada')).toBeVisible();
  expect(screen.getByText('Pede login')).toBeVisible();
  expect(screen.getByText(/Sem resposta desde/)).toBeVisible();
  expect(access.selectCompany).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole('cell', { name: 'Empresa B' }));
  expect(screen.getByRole('dialog')).toHaveTextContent('Entrar em Empresa B');
  expect(access.selectCompany).not.toHaveBeenCalled();
});

it('collects a password only after choosing a company when there is no previous destination', async () => {
  vi.mocked(access.status).mockResolvedValue({
    ...status(false),
    login_choices: [
      { id: 'a', name: 'Empresa A' },
      { id: 'b', name: 'Empresa B' },
    ],
  });
  render(<App />);
  fireEvent.click(
    await screen.findByRole('button', { name: 'Escolher empresa' }),
  );
  expect(screen.queryByLabelText('Senha', { exact: true })).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Empresa B' }));
  expect(screen.getByRole('dialog')).toHaveTextContent('Entrar em Empresa B');
  expect(screen.getByLabelText('Senha', { exact: true })).toBeVisible();
  expect(access.login).not.toHaveBeenCalled();
});
