import { showSeparatePPPoEError } from './pppoe-observation-state';
import { PPP_SCREENS } from './ppp-columns';
import { Button } from '../../shared/ui/Button';
import { HeaderAction } from '../../shared/ui/HeaderAction';
import type { PPPoETab } from './pppoe-state';
import { usePPPoEState } from './pppoe-state';
import { Tabs } from '../../shared/ui/Tabs';
import { deviceRoute, TabNavContext } from '../../shared/workspace-context';

import { pppoeAPI as api } from '../../platform/wails/presentation';
type State = ReturnType<typeof usePPPoEState>;
function concentratorPPPItems(): [PPPoETab, string][] {
  const out: [PPPoETab, string][] = [];
  for (const [id, label] of PPP_SCREENS) {
    out.push([id, label]);
    if (id === 'servers') out.push(['radius', 'RADIUS']);
  }
  return out;
}

export function PPPoEHeader({
  s,
  section,
  onTabChange,
}: {
  s: State;
  section: 'sessions' | 'services';
  onTabChange?: (tab: PPPoETab) => void;
}) {
  const items: [PPPoETab, string][] =
    section === 'services'
      ? [
          ['catalog', 'VLANs e serviços'],
          ['radius', 'RADIUS'],
        ]
      : concentratorPPPItems();
  return (
    <>
      {section === 'sessions' && !s.initialFailed && (
        <HeaderAction>
          <Button
            kind="primary"
            disabled={
              s.job
                ? s.busy
                : s.busy ||
                  s.loading ||
                  !s.device.active ||
                  !s.device.fingerprint
            }
            onClick={() =>
              s.job
                ? void s.run(() => api.cancel(s.profile, s.activation, s.job))
                : s.update()
            }
          >
            {s.job ? 'Parar' : 'Atualizar'}
          </Button>
        </HeaderAction>
      )}
      <TabNavContext.Provider
        value={(tabId, tabTitle) => ({
          title: `${s.device.name} · ${tabTitle}`,
          route: deviceRoute(s.device.id, 'PPP', tabId),
          label: `${s.device.name} · ${tabTitle}`,
          aiScope: s.device.name,
        })}
      >
        <Tabs
          label={section === 'services' ? 'Serviços' : 'PPP'}
          sub
          items={items}
          value={s.tab}
          onChange={(id) => {
            s.setTab(id);
            s.setCursor('');
            s.setHistory([]);
            onTabChange?.(id);
          }}
        />
      </TabNavContext.Provider>
    </>
  );
}
export function PPPoEStatusBanners({ s }: { s: State }) {
  const isObsTab = s.tab === 'sessions';
  const isListTab = s.tab === 'sessions';
  return (
    <>
      {s.statusFailed && s.job && (
        <Button type="submit" onClick={() => s.retryStatus((n) => n + 1)}>
          Conferir andamento
        </Button>
      )}
      {showSeparatePPPoEError(s) && isObsTab && <p role="alert">{s.error}</p>}
      {s.notice && <p role="status">{s.notice}</p>}
      {s.attempt && isListTab && <p role="status">{s.attempt}</p>}
      {s.initialFailed && !s.loading && isObsTab && (
        <Button
          type="submit"
          className="primary"
          onClick={() => {
            s.setError('');
            s.bump((n) => n + 1);
          }}
        >
          Reabrir leitura armazenada
        </Button>
      )}
      {s.loading && isListTab && (
        <p role="status">Carregando leitura armazenada…</p>
      )}
      {!s.loading && !s.initialFailed && !s.current && isListTab && (
        <p>
          Nenhuma leitura de sessões disponível. Atualize para consultar este
          concentrador.
        </p>
      )}
    </>
  );
}
