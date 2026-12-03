import { useState } from 'react';
import { AccessScreen } from '../features/access/access-screen';
import type {
  PerformFn,
  useAccessSession,
} from '../features/access/access-session';
import { Statusbar } from './desktop';
import type { Intent } from '../features/access/microcopy';
import { access } from '../platform/wails/presentation';
import { Button } from '../shared/ui/Button';
import { collectorAPI } from '../platform/wails/collector';
import { LoginDestination } from './login-destination';
import { CollectorProvisionalScreen } from '../features/access/collector/collector-login';
function accessOperation(
  mode: string,
  name: string,
  password: string,
  code: string,
  remember: boolean,
) {
  return mode === 'register'
    ? access.register(name, password)
    : mode === 'recover'
      ? access.recover(name, code, password)
      : mode === 'reset'
        ? access.resetAccount(name, password)
        : access.login(name, password, remember);
}
export function UnauthenticatedShell(props: {
  setRoot: (root: HTMLDivElement | null) => void;
  theme: string;
  setTheme: (t: string) => void;
  session: ReturnType<typeof useAccessSession>;
  perform: PerformFn;
}) {
  const { setRoot, theme, setTheme, session, perform } = props;
  const {
    view,
    busy,
    connected,
    error,
    recovery,
    setRecovery,
    invalidate,
    setError,
  } = session;
  return (
    <div
      ref={setRoot}
      className="app"
      data-theme={theme}
      data-route="access"
      data-page="1"
    >
      <div className="client">
        {view.must_change_password ? (
          <CollectorProvisionalScreen
            theme={theme}
            user={view.name}
            busy={busy}
            error={error}
            save={(password) =>
              void perform(
                () => collectorAPI.finishPassword(password),
                undefined,
                true,
                'password',
              )
            }
          />
        ) : (
          <AccessScreen
            key={session.resetVerification ? 'verify-reset' : 'access'}
            resetVerification={session.resetVerification}
            theme={theme}
            setTheme={setTheme}
            setup={view.setup && !view.collector_host}
            collectorHost={view.collector_host}
            logoutPending={view.pending_collector_logouts}
            loginChoice={
              view.login_choices?.length ? (
                <LoginDestination
                  companies={view.login_choices}
                  busy={busy}
                  error={error}
                  perform={perform}
                />
              ) : undefined
            }
            joinCollector={(host, code, password) =>
              void perform(() => collectorAPI.join(host, code, password))
            }
            busy={busy}
            connected={connected}
            error={error}
            recovery={recovery}
            acknowledge={() =>
              void perform(
                () => access.ackRecovery(),
                () => setRecovery(''),
                false,
                'ack',
              )
            }
            contextChanged={() => {
              invalidate();
              setError('');
            }}
            submit={(mode, name, password, code, remember) =>
              void perform(
                () => accessOperation(mode, name, password, code, remember),
                undefined,
                true,
                mode as Intent,
              )
            }
          />
        )}
        {connected && <Statusbar connected />}
      </div>
    </div>
  );
}
export function CompanyForm({
  busy,
  error,
  save,
}: {
  busy: boolean;
  error: string;
  save: (name: string) => void;
}) {
  const [name, setName] = useState('');
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        save(name);
      }}
    >
      <div className="field">
        <label htmlFor="company-name">Nome da empresa</label>
        <input
          id="company-name"
          required
          maxLength={80}
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
      </div>
      {error && (
        <p role="alert" className="inline-error">
          {error}
        </p>
      )}
      <div className="dialog-actions">
        <Button className="btn primary" disabled={busy} type="submit">
          Criar empresa
        </Button>
      </div>
    </form>
  );
}
