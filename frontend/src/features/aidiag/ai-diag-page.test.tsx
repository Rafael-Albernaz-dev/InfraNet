import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AIDiagPage } from './ai-diag-page';
import { clearCachedAIJobs } from './ai-diag-state';
import { aiDiagAPI, type AIAskResult } from '../../platform/wails/aidiag';

vi.mock('../../platform/wails/aidiag', () => ({
  aiDiagAPI: {
    status: vi.fn(),
    askStart: vi.fn(),
    askStatus: vi.fn(),
    askCancel: vi.fn(),
    history: vi.fn(),
  },
}));

const mocked = vi.mocked(aiDiagAPI);

const CLAUDE_LOGGED = [
  { id: 'claude', name: 'Claude', status: 'logado', available: true },
  {
    id: 'agy',
    name: 'Gemini (agy)',
    status: 'não encontrado neste computador',
    available: false,
  },
];

const LINKED = {
  default: 'claude',
  timeout_sec: 120,
  providers: {
    claude: {
      provider: 'claude',
      model: 'sonnet',
      effort: 'medium' as const,
      tested_at: '',
      test_ms: 50,
    },
  },
};

beforeEach(() => {
  vi.clearAllMocks();
  clearCachedAIJobs();
});

describe('AIDiagPage without a binding', () => {
  it('keeps a detected logged-in CLI unavailable until linked', async () => {
    mocked.status.mockResolvedValue({ code: 'OK', clis: CLAUDE_LOGGED });
    mocked.history.mockResolvedValue({ code: 'OK', items: [] });
    render(
      <AIDiagPage
        profile="company-alpha"
        activation="act-1"
        onClearScope={vi.fn()}
        onOpenEvents={vi.fn()}
        onConfigure={vi.fn()}
      />,
    );
    expect(await screen.findByText(/Nenhuma IA vinculada\./i)).toBeTruthy();
    expect(
      screen.getByText(
        /vê nomes, IPs e logins reais pelo MCP do InfraNet, mas nunca senhas, chaves, secrets do PPPoE nem convites/,
      ),
    ).toBeInTheDocument();
    expect(screen.queryByLabelText('Pergunta')).toBeNull();
    expect(
      screen.getAllByRole('button', { name: 'Configurar IA' }),
    ).toHaveLength(2);
    expect(screen.queryByRole('button', { name: 'Perguntar' })).toBeNull();
  });
});

describe('AIDiagPage ask, cancel, and timeout', () => {
  it('runs a question, displays history, and cancels active job', async () => {
    mocked.status.mockResolvedValue({
      code: 'OK',
      clis: CLAUDE_LOGGED,
      settings: LINKED,
    });
    mocked.history.mockResolvedValue({
      code: 'OK',
      items: [
        {
          id: 'h1',
          when: 'hoje 14:20',
          who: 'tecnico-02',
          ai: 'Claude',
          scope: 'AP-NORTE',
          question: 'O que aconteceu com AP-NORTE nas últimas 24 h?',
          what_read: 'eventos · log',
          duration: '14 s',
          status: 'OK',
          occurred_at: '2026-12-01T14:20:00Z',
        },
      ],
    });
    const runningRes: AIAskResult = {
      code: 'OK',
      job: {
        id: 'job-1',
        state: 'RUNNING',
        provider: 'claude',
        provider_label: 'Claude',
        scope: 'AP-NORTE',
        question: 'O que aconteceu com AP-NORTE nas últimas 24 h?',
        elapsed_sec: 1,
      },
    };
    mocked.askStart.mockResolvedValue(runningRes);
    mocked.askStatus.mockResolvedValue(runningRes);
    mocked.askCancel.mockResolvedValue({
      code: 'OK',
      job: { ...runningRes.job!, state: 'CANCELLED' },
    });

    render(
      <AIDiagPage
        profile="company-alpha"
        activation="act-1"
        scope="AP-NORTE"
        onClearScope={vi.fn()}
        onOpenEvents={vi.fn()}
        onConfigure={vi.fn()}
      />,
    );
    fireEvent.click(await screen.findByRole('button', { name: 'Perguntar' }));
    const stopButtons = await screen.findAllByRole('button', {
      name: 'Cancelar',
    });
    fireEvent.click(stopButtons[0]);
    await waitFor(() => {
      expect(mocked.askCancel).toHaveBeenCalledWith('job-1');
    });
    expect(await screen.findByText('tecnico-02')).toBeTruthy();
  });

  it('shows clear timeout/error message with retry button without freezing', async () => {
    mocked.status.mockResolvedValue({
      code: 'OK',
      clis: CLAUDE_LOGGED,
      settings: LINKED,
    });
    mocked.history.mockResolvedValue({ code: 'OK', items: [] });
    mocked.askStart.mockResolvedValue({
      code: 'OK',
      job: {
        id: 'job-err',
        state: 'FAILED',
        provider: 'claude',
        provider_label: 'Claude',
        scope: 'Toda a empresa',
        question: 'Por que este cliente caiu?',
        elapsed_sec: 120,
        error: 'tempo esgotado executando claude',
      },
    });

    render(
      <AIDiagPage
        profile="company-alpha"
        activation="act-1"
        onClearScope={vi.fn()}
        onOpenEvents={vi.fn()}
        onConfigure={vi.fn()}
      />,
    );
    fireEvent.click(
      await screen.findByRole('button', { name: 'Por que este cliente caiu?' }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Perguntar' }));
    expect(
      await screen.findByText(/tempo esgotado executando claude/i),
    ).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Tentar de novo' })).toBeTruthy();
  });
});

describe('AIDiagPage history conversation reopening', () => {
  it('opens original answer, header, question, and steps when clicking a history row', async () => {
    mocked.status.mockResolvedValue({
      code: 'OK',
      clis: CLAUDE_LOGGED,
      settings: LINKED,
    });
    mocked.history.mockResolvedValue({
      code: 'OK',
      items: [
        {
          id: 'h-real',
          when: '03/12 14:10',
          who: 'admin-01',
          ai: 'Claude',
          provider: 'claude',
          provider_label: 'Claude Code',
          model: 'sonnet',
          effort: 'medium',
          scope: 'AP-NORTE',
          question: 'O que aconteceu com o AP-NORTE nas últimas 24 h?',
          answer:
            'O AP-NORTE (192.0.2.10) caiu às 14:10 e voltou às 14:12; 18 clientes reconectaram.',
          steps: ['eventos AP-NORTE · 0,4 s', 'sessões AP-NORTE · 0,6 s'],
          what_read: 'eventos · sessoes_pppoe',
          duration: '21 s',
          elapsed_sec: 21,
          status: 'OK',
          result: 'Respondida',
          occurred_at: '2026-12-03T14:10:00Z',
        },
        {
          id: 'h-old',
          when: '02/12 10:00',
          who: 'admin-01',
          ai: 'Claude',
          provider: 'claude',
          scope: 'AP-NORTE',
          question: 'O que aconteceu com cliente-0007?',
          what_read: 'somente leitura via MCP',
          duration: '9 s',
          elapsed_sec: 9,
          status: 'OK',
          result: 'Respondida',
          occurred_at: '2026-12-02T10:00:00Z',
        },
      ],
    });

    render(
      <AIDiagPage
        profile="company-alpha"
        activation="act-1"
        onClearScope={vi.fn()}
        onOpenEvents={vi.fn()}
        onConfigure={vi.fn()}
      />,
    );

    const answeredCell = await screen.findByText(
      'O que aconteceu com o AP-NORTE nas últimas 24 h?',
    );
    fireEvent.click(answeredCell);

    expect(
      await screen.findByText(/Claude Code · Sonnet · Médio · 21 s/),
    ).toBeTruthy();
    expect(screen.getAllByText('03/12 14:10').length).toBeGreaterThan(0);
    expect(
      screen.getByText(/192\.0\.2\.10.*14:10.*18 clientes reconectaram/),
    ).toBeTruthy();
    expect(screen.getByText('Passos (2)')).toBeTruthy();
    expect(screen.getByText('eventos AP-NORTE · 0,4 s')).toBeTruthy();

    fireEvent.click(screen.getByText('O que aconteceu com cliente-0007?'));
    expect(await screen.findByText('Resposta não guardada')).toBeTruthy();
    expect(screen.getByText(/Pergunta:/)).toBeTruthy();
  });
});
