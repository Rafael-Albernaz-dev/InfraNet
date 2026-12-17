import { fireEvent, render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { useState } from 'react';
import { Button } from '../shared/ui/Button';
import { useNavigationHistory } from './use-navigation-history';
import {
  createNavigationHistory,
  type NavigationStep,
} from './navigation-history';

const overview: NavigationStep = { route: 'overview', device: '' };
const missing: NavigationStep = { route: 'equipment', device: 'missing' };
const settings: NavigationStep = { route: 'settings', device: '' };
const credentials: NavigationStep = { route: 'credentials', device: '' };
function Harness({
  failMissing = false,
  deferMissing = false,
  failedAfterList = false,
  restored,
}: {
  failMissing?: boolean;
  deferMissing?: boolean;
  failedAfterList?: boolean;
  restored: (step: NavigationStep) => void;
}) {
  const [root, setRoot] = useState<HTMLElement | null>(null);
  const [step, setStep] = useState(overview);
  useNavigationHistory({
    root,
    scope: 'company|activation',
    authenticated: true,
    blocked: false,
    step,
    restore: (next) => {
      restored(next);
      if (failMissing && next.device === 'missing') return;
      if ((deferMissing || failedAfterList) && next.device === 'missing') {
        setStep({ route: 'equipment', device: '' });
        return;
      }
      setStep(next);
    },
  });
  return (
    <main ref={setRoot}>
      <p role="status">
        {step.route}:{step.device}
      </p>
      <Button onClick={() => setStep(overview)}>Overview</Button>
      <Button onClick={() => setStep(missing)}>Sheet</Button>
      <Button onClick={() => setStep({ route: 'equipment', device: 'other' })}>
        Other sheet
      </Button>
      <Button onClick={() => setStep(settings)}>Settings</Button>
      <Button onClick={() => setStep(credentials)}>Credentials</Button>
    </main>
  );
}
function press(key: string, repeat = false) {
  fireEvent.keyDown(screen.getByRole('main').ownerDocument, {
    key,
    altKey: key === 'ArrowLeft',
    repeat,
  });
}
it.each(['Backspace', 'ArrowLeft'])(
  'ignores auto-repeat for %s and moves back only once',
  (key) => {
    const restored = vi.fn();
    render(<Harness restored={restored} />);
    fireEvent.click(screen.getByRole('button', { name: 'Sheet' }));
    fireEvent.click(screen.getByRole('button', { name: 'Settings' }));
    fireEvent.click(screen.getByRole('button', { name: 'Credentials' }));
    press(key);
    press(key, true);
    press(key, true);
    expect(screen.getByRole('status')).toHaveTextContent('settings:');
    expect(restored).toHaveBeenCalledTimes(1);
  },
);
it('records later navigation after restoring an unavailable sheet', () => {
  const restored = vi.fn();
  render(<Harness restored={restored} failMissing />);
  fireEvent.click(screen.getByRole('button', { name: 'Sheet' }));
  fireEvent.click(screen.getByRole('button', { name: 'Settings' }));
  press('Backspace');
  expect(restored).toHaveBeenLastCalledWith(missing);
  expect(screen.getByRole('status')).toHaveTextContent('settings:');
  fireEvent.click(screen.getByRole('button', { name: 'Credentials' }));
  fireEvent.click(screen.getByRole('button', { name: 'Settings' }));
  press('Backspace');
  expect(screen.getByRole('status')).toHaveTextContent('credentials:');
});
it('records another sheet after an unavailable restore', () => {
  const restored = vi.fn();
  render(<Harness restored={restored} failMissing />);
  fireEvent.click(screen.getByRole('button', { name: 'Sheet' }));
  fireEvent.click(screen.getByRole('button', { name: 'Settings' }));
  press('Backspace');
  fireEvent.click(screen.getByRole('button', { name: 'Other sheet' }));
  expect(screen.getByRole('status')).toHaveTextContent('equipment:other');
  press('Backspace');
  expect(screen.getByRole('status')).toHaveTextContent('settings:');
});
it('records new routes after an unavailable sheet leaves the list visible', () => {
  const restored = vi.fn();
  render(<Harness restored={restored} failedAfterList />);
  fireEvent.click(screen.getByRole('button', { name: 'Sheet' }));
  fireEvent.click(screen.getByRole('button', { name: 'Settings' }));
  press('Backspace');
  expect(screen.getByRole('status')).toHaveTextContent('equipment:');
  fireEvent.click(screen.getByRole('button', { name: 'Credentials' }));
  fireEvent.click(screen.getByRole('button', { name: 'Settings' }));
  press('Backspace');
  expect(screen.getByRole('status')).toHaveTextContent('credentials:');
});
it('preserves the stack through an intermediate list and a successful asynchronous sheet restore', () => {
  const restored = vi.fn();
  render(<Harness restored={restored} deferMissing />);
  fireEvent.click(screen.getByRole('button', { name: 'Sheet' }));
  fireEvent.click(screen.getByRole('button', { name: 'Settings' }));
  fireEvent.click(screen.getByRole('button', { name: 'Credentials' }));
  press('Backspace');
  expect(screen.getByRole('status')).toHaveTextContent('settings:');
  press('Backspace');
  expect(screen.getByRole('status')).toHaveTextContent('equipment:');
  fireEvent.click(screen.getByRole('button', { name: 'Sheet' }));
  expect(screen.getByRole('status')).toHaveTextContent('equipment:missing');
  press('Backspace');
  expect(screen.getByRole('status')).toHaveTextContent('overview:');
});

it('walks back and forward across sheet tabs, sub-tabs, mouse side buttons and Alt+Arrow keys', () => {
  function TabHarness() {
    const [root, setRoot] = useState<HTMLElement | null>(null);
    const [step, setStep] = useState<NavigationStep>({
      route: 'equipment',
      device: 'dev-1',
      tab: 'IP',
      subTab: 'Endereços',
    });
    const nav = useNavigationHistory({
      root,
      scope: 'company|activation',
      authenticated: true,
      blocked: false,
      step,
      restore: setStep,
    });
    return (
      <main ref={setRoot}>
        <p role="status">
          {step.route}:{step.device}:{step.tab}:{step.subTab}
        </p>
        <Button disabled={!nav.canBack} onClick={nav.back}>
          ←
        </Button>
        <Button disabled={!nav.canForward} onClick={nav.forward}>
          →
        </Button>
        <Button
          onClick={() =>
            setStep({
              route: 'equipment',
              device: 'dev-1',
              tab: 'IP',
              subTab: 'Serviços',
            })
          }
        >
          IP Serviços
        </Button>
        <Button
          onClick={() =>
            setStep({
              route: 'equipment',
              device: 'dev-1',
              tab: 'PPP',
              subTab: 'sessions',
            })
          }
        >
          Aba PPP
        </Button>
      </main>
    );
  }
  render(<TabHarness />);
  fireEvent.click(screen.getByRole('button', { name: 'IP Serviços' }));
  fireEvent.click(screen.getByRole('button', { name: 'Aba PPP' }));
  expect(screen.getByRole('status')).toHaveTextContent(
    'equipment:dev-1:PPP:sessions',
  );
  fireEvent.click(screen.getByRole('button', { name: '←' }));
  expect(screen.getByRole('status')).toHaveTextContent(
    'equipment:dev-1:IP:Serviços',
  );
  fireEvent.click(screen.getByRole('button', { name: '←' }));
  expect(screen.getByRole('status')).toHaveTextContent(
    'equipment:dev-1:IP:Endereços',
  );
  const doc = screen.getByRole('main').ownerDocument;
  fireEvent.keyDown(doc, { key: 'ArrowRight', altKey: true });
  expect(screen.getByRole('status')).toHaveTextContent(
    'equipment:dev-1:IP:Serviços',
  );
  const mouseBack = new MouseEvent('mousedown', {
    button: 3,
    bubbles: true,
    cancelable: true,
  });
  fireEvent(doc, mouseBack);
  expect(mouseBack.defaultPrevented).toBe(true);
  expect(screen.getByRole('status')).toHaveTextContent(
    'equipment:dev-1:IP:Endereços',
  );
  const mouseForward = new MouseEvent('mousedown', {
    button: 4,
    bubbles: true,
    cancelable: true,
  });
  fireEvent(doc, mouseForward);
  expect(mouseForward.defaultPrevented).toBe(true);
  expect(screen.getByRole('status')).toHaveTextContent(
    'equipment:dev-1:IP:Serviços',
  );
});

it('leaves Backspace to the focused text field', () => {
  const restored = vi.fn();
  render(
    <>
      <Harness restored={restored} />
      <input aria-label="Busca" />
    </>,
  );
  fireEvent.click(screen.getByText('Settings'));
  const field = screen.getByRole('textbox');
  field.focus();
  expect(fireEvent.keyDown(field, { key: 'Backspace' })).toBe(true);
  expect(restored).not.toHaveBeenCalled();
});

it('returns a background login to its opener after visiting another workspace', () => {
  const history = createNavigationHistory();
  const source = {
    ...missing,
    device: 'access-point',
    tab: 'Clientes',
    workspaceId: 'workspace-source',
  };
  const login = {
    ...missing,
    workspaceId: 'login',
    device: 'router',
    session: {
      device: 'router',
      login: 'alice',
      observation: 'snapshot',
      row: 'one',
    },
  };
  history.record(source);
  history.record({ ...settings, workspaceId: 'settings' });
  history.record(login, 'workspace-source');
  expect(history.back()).toEqual(source);
  expect(history.forward()).toEqual(login);
});
