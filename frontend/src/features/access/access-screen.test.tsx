import { act, render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { AccessScreen } from './access-screen';
import { CollectorJourneyContext } from './collector/collector-journey-context';

const props = {
  connected: false,
  setup: false,
  busy: false,
  error: '',
  recovery: '',
  acknowledge: vi.fn(),
  submit: vi.fn(),
};

it('waits without controls until the session resolves and warns at 15 seconds', () => {
  vi.useFakeTimers();
  try {
    const view = render(<AccessScreen {...props} setTheme={vi.fn()} />);
    expect(screen.getByText('Abrindo o InfraNet…')).toBeVisible();
    expect(view.container.querySelector('input,button')).toBeNull();
    act(() => vi.advanceTimersByTime(14999));
    expect(screen.queryByText(/ainda não respondeu/)).toBeNull();
    act(() => vi.advanceTimersByTime(1));
    expect(screen.getByText(/ainda não respondeu/)).toBeVisible();
    expect(screen.getByRole('progressbar')).toHaveClass('lenta');
    expect(view.container.querySelector('input,button')).toBeNull();
    view.rerender(<AccessScreen {...props} connected />);
    expect(screen.getByLabelText('Usuário')).toBeVisible();
    expect(screen.queryByRole('progressbar')).toBeNull();
  } finally {
    vi.useRealTimers();
  }
});

it('shows first access hints only on welcome and places login errors before submit', () => {
  const card = (setup: boolean) => (
    <CollectorJourneyContext.Provider value={{ open: vi.fn() }}>
      <AccessScreen
        {...props}
        connected
        setup={setup}
        error={setup ? '' : 'Senha incorreta'}
      />
    </CollectorJourneyContext.Provider>
  );
  const view = render(card(true));
  expect(screen.getByText('Bem-vindo ao InfraNet')).toBeVisible();
  expect(view.container.querySelector('input')).toBeNull();
  expect(screen.getByText(/Para quem recebeu/)).toBeVisible();
  view.rerender(card(false));
  expect(screen.queryByText(/Para quem recebeu/)).toBeNull();
  expect(screen.getByText('Entrar com convite')).toHaveAttribute('title');
  expect(screen.getByRole('alert').nextElementSibling).toBe(
    screen.getByRole('button', { name: 'Entrar' }),
  );
});
