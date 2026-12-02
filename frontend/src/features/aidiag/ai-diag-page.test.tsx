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
