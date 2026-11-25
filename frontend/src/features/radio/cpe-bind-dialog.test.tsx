import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { equipmentAPI } from '../equipment/equipment-api';
import { radioAPI } from '../equipment/radio-api';
import { RadioCodes } from '../equipment/radio-contract';
import { BindCPE } from './cpe-bind-dialog';
import { response } from '../../shared/testing/radio-test-fixtures';

vi.mock('../equipment/radio-api', async () =>
  (await import('../../shared/testing/radio-api-mock')).radioAPIMock({}),
);
vi.mock('../equipment/equipment-api', async (importOriginal) => {
  const { equipmentMessage } =
    await importOriginal<typeof import('../equipment/equipment-api')>();
  const { equipmentAPIMock } =
    await import('../../shared/testing/equipment-api-mock');
  return equipmentAPIMock({ equipmentMessage });
});

afterEach(() => vi.restoreAllMocks());

function mockSavedCredential() {
  vi.mocked(equipmentAPI.credentials).mockResolvedValue({
    code: 'OK',
    profile_id: 'company',
    activation_id: 'active',
    data: {
      credentials: [
        { id: 'saved', alias: 'Rádio', user: 'reader', revision: 1, links: 0 },
      ],
      credential_defaults: { cpe: 'saved' },
      devices: [],
      next_cursor: 0,
      vault_available: true,
    },
  });
}

const target = {
  ap: 'radio-01',
  apName: 'AP de teste',
  concentrator: 'concentrator',
  mac: '02:00:00:00:10:03',
  interface: 'wlan1',
  login: 'cliente-teste',
  address: '198.51.100.10',
  observation: 'original',
  row: 'old-row',
};

it('reports unsupported firmware in the SSH step and leaves the later steps unexecuted', async () => {
  mockSavedCredential();
  vi.mocked(radioAPI.start).mockResolvedValue(
    response({ job: { id: 'bind', state: 'RUNNING', code: 'OK' } }),
  );
  vi.mocked(radioAPI.status).mockResolvedValue(
    response({
      job: {
        id: 'bind',
        state: 'FAILED',
        code: RadioCodes.UNSUPPORTED,
        cpe_bind_stage: 'cpe_read',
      },
      cpe_note: 'Intelbras WOM',
    }),
  );
  const openEquipment = vi.fn();
  render(
    <BindCPE
      profile="company"
      activation="active"
      target={target}
      openEquipment={openEquipment}
    />,
  );
  fireEvent.click(screen.getByRole('button', { name: 'Vincular' }));
  const submit = screen.getByRole('button', { name: 'Vincular e abrir a CPE' });
  await waitFor(() => expect(submit).toBeEnabled());
  fireEvent.click(submit);
  const failure = await screen.findByRole('alert');
  expect(failure).toHaveTextContent(
    'Firmware não suportado pelo InfraNet: Intelbras WOM',
  );
  expect(failure.closest('li')).toHaveAttribute('aria-current', 'step');
  expect(screen.getAllByText(/Não executada/)).toHaveLength(2);
  expect(openEquipment).not.toHaveBeenCalled();
  expect(radioAPI.start).toHaveBeenCalledTimes(1);
});

it('links from a dialog kept open for three minutes using session identity', async () => {
  const now = vi.spyOn(Date, 'now').mockReturnValue(10_000);
  mockSavedCredential();
  vi.mocked(radioAPI.start).mockResolvedValue(
    response({ job: { id: 'bind', state: 'RUNNING', code: 'OK' } }),
  );
  vi.mocked(radioAPI.status).mockResolvedValue(
    response({
      job: { id: 'bind', state: 'SUCCEEDED', code: 'OK' },
      link: { cpe_id: 'bound' } as NonNullable<
        ReturnType<typeof response>['data']
      >['link'],
    }),
  );
  vi.mocked(radioAPI.cancel).mockResolvedValue(response());
  const openEquipment = vi.fn();
  const p = { profile: 'company', activation: 'active', openEquipment };
  const ui = render(<BindCPE {...p} target={target} />);
  fireEvent.click(screen.getByRole('button', { name: 'Vincular' }));
  const submit = screen.getByRole('button', { name: 'Vincular e abrir a CPE' });
  await waitFor(() => expect(submit).toBeEnabled());
  now.mockReturnValue(190_000);
  ui.rerender(
    <BindCPE
      {...p}
      target={{ ...target, observation: 'updated', row: 'new-row' }}
    />,
  );
  fireEvent.click(submit);
  ui.rerender(<BindCPE {...p} />);
  const success = await screen.findByRole('dialog', {
    name: 'CPE vinculada com sucesso',
  });
  expect(success.querySelectorAll('li.feito')).toHaveLength(4);
  expect(openEquipment).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole('button', { name: 'Fechar' }));
  expect(openEquipment).toHaveBeenCalledWith('bound');
  expect(radioAPI.start).toHaveBeenCalledWith(
    'company',
    'active',
    expect.objectContaining({
      observation_id: 'original',
      session_identity: {
        login: 'cliente-teste',
        caller_id: '02:00:00:00:10:03',
        address: '198.51.100.10',
      },
    }),
  );
});

it('shows the live SSH stage and keeps the dialog open on a CPE timeout', async () => {
  mockSavedCredential();
  vi.mocked(radioAPI.start).mockResolvedValue(
    response({
      job: {
        id: 'bind',
        state: 'RUNNING',
        code: 'OK',
        cpe_bind_stage: 'ap_registration',
      },
    }),
  );
  vi.mocked(radioAPI.status)
    .mockResolvedValueOnce(
      response({
        job: {
          id: 'bind',
          state: 'RUNNING',
          code: 'OK',
          cpe_bind_stage: 'cpe_read',
        },
      }),
    )
    .mockResolvedValue(
      response({
        job: {
          id: 'bind',
          state: 'FAILED',
          code: 'DEADLINE_EXCEEDED',
          cpe_bind_stage: 'cpe_read',
        },
      }),
    );
  const openEquipment = vi.fn();
  render(
    <BindCPE
      profile="company"
      activation="active"
      target={target}
      openEquipment={openEquipment}
    />,
  );
  fireEvent.click(screen.getByRole('button', { name: 'Vincular' }));
  const submit = screen.getByRole('button', { name: 'Vincular e abrir a CPE' });
  await waitFor(() => expect(submit).toBeEnabled());
  fireEvent.click(submit);
  const ssh = await screen.findByText(
    'Conectar por SSH e ler modelo, firmware e sinal',
  );
  await waitFor(() =>
    expect(ssh.closest('li')).toHaveAttribute('aria-current', 'step'),
  );
  expect(
    screen.getByText('Confirmar a estação na Registration do AP').closest('li'),
  ).toHaveClass('feito');
  expect(screen.getByRole('button', { name: 'Vinculando…' })).toBeDisabled();
  expect(await screen.findByRole('alert')).toHaveTextContent(
    'A CPE demorou a responder por SSH.',
  );
  expect(screen.getByRole('alert')).toHaveTextContent(
    'Gerenciamento via Terminal (SSH2)',
  );
  expect(screen.getByRole('alert')).toHaveTextContent('leitura do MAC da WLAN');
  expect(screen.getByRole('dialog')).toBeVisible();
  expect(submit).toBeEnabled();
  expect(openEquipment).not.toHaveBeenCalled();
});

it('reports an unavailable daemon at the last SSH stage', async () => {
  mockSavedCredential();
  vi.mocked(radioAPI.start).mockResolvedValue(
    response({ job: { id: 'bind', state: 'RUNNING', code: 'OK' } }),
  );
  vi.mocked(radioAPI.status)
    .mockResolvedValueOnce(
      response({
        job: {
          id: 'bind',
          state: 'RUNNING',
          code: 'OK',
          cpe_bind_stage: 'cpe_read',
        },
      }),
    )
    .mockResolvedValue({
      code: 'SERVICE_UNAVAILABLE',
      profile_id: '',
      activation_id: '',
    });
  vi.mocked(radioAPI.cancel).mockResolvedValue(response());
  render(
    <BindCPE
      profile="company"
      activation="active"
      target={target}
      openEquipment={vi.fn()}
    />,
  );
  fireEvent.click(screen.getByRole('button', { name: 'Vincular' }));
  const submit = screen.getByRole('button', { name: 'Vincular e abrir a CPE' });
  await waitFor(() => expect(submit).toBeEnabled());
  fireEvent.click(submit);
  expect(await screen.findByRole('alert')).toHaveTextContent(
    /serviço.*indisponível/i,
  );
  expect(
    screen
      .getByText('Conectar por SSH e ler modelo, firmware e sinal')
      .closest('li'),
  ).toHaveAttribute('aria-current', 'step');
});

it('keeps the running bind open across backdrop clicks and a delayed status reply', async () => {
  mockSavedCredential();
  vi.mocked(radioAPI.start)
    .mockClear()
    .mockResolvedValue(
      response({ job: { id: 'bind', state: 'RUNNING', code: 'OK' } }),
    );
  vi.mocked(radioAPI.status)
    .mockClear()
    .mockResolvedValueOnce({ ...response(), code: 'DEADLINE_EXCEEDED' })
    .mockResolvedValue(
      response({
        job: { id: 'bind', state: 'SUCCEEDED', code: 'OK' },
        link: { cpe_id: 'bound' } as NonNullable<
          ReturnType<typeof response>['data']
        >['link'],
      }),
    );
  const openEquipment = vi.fn();
  const openRow = vi.fn();
  render(
    <div onClick={openRow}>
      <BindCPE
        profile="company"
        activation="active"
        target={target}
        openEquipment={openEquipment}
      />
    </div>,
  );
  fireEvent.click(screen.getByRole('button', { name: 'Vincular' }));
  const submit = screen.getByRole('button', { name: 'Vincular e abrir a CPE' });
  await waitFor(() => expect(submit).toBeEnabled());
  fireEvent.click(submit);
  const dialog = screen.getByRole('dialog');
  fireEvent.click(dialog.parentElement!);
  expect(dialog).toBeVisible();
  expect(openRow).not.toHaveBeenCalled();
  const close = await screen.findByRole('button', { name: 'Fechar' });
  expect(openEquipment).not.toHaveBeenCalled();
  fireEvent.click(close);
  expect(openEquipment).toHaveBeenCalledWith('bound');
  expect(radioAPI.start).toHaveBeenCalledTimes(1);
  expect(radioAPI.status).toHaveBeenCalledTimes(2);
});
