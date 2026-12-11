import { useState } from 'react';
import { DataBlock } from '../../shared/ui/DataBlock';
import { Tabs } from '../../shared/ui/Tabs';
import { ScreenReadStatus } from '../../shared/ui/ScreenReadStatus';
import type { ScreenReadStatus as ReadStatus } from '../../shared/read-deadline';

type SessionTab = 'traffic' | 'information' | 'link' | 'history';
export function SessionLoading(p: {
  tab?: SessionTab;
  onTab?: (tab: SessionTab) => void;
  login?: string;
  device: string;
  error?: string;
  readStatus?: ReadStatus;
  back: () => void;
}) {
  const [tab, setTab] = useState<SessionTab>('information');
  const status = p.readStatus;
  return (
    <section
      className="session-screen"
      aria-label="Detalhes da sessão"
      aria-busy={!p.error}
    >
      <div className="head">
        <div className="grow">
          <h1>{p.error ? 'Sessão' : p.login || 'Sessão'}</h1>
          <SessionOpeningStatus error={p.error} status={status} />
        </div>
      </div>
      {!p.error && !status?.timedOut && (
        <>
          <Tabs
            label="Detalhes da sessão"
            items={[
              ['information', 'Resumo'],
              ['traffic', 'Tráfego'],
              ['link', 'Enlace'],
              ['history', 'Histórico'],
            ]}
            value={p.tab || tab}
            onChange={p.onTab || setTab}
          />
          <div className="session-grid">
            {['Resumo', 'Tráfego'].map((title) => (
              <DataBlock
                key={title}
                title={title}
                source={`SSH (${p.device})`}
                data={{ state: 'loading' }}
              />
            ))}
          </div>
        </>
      )}
    </section>
  );
}

function SessionOpeningStatus({
  error,
  status,
}: {
  error?: string;
  status?: ReadStatus;
}) {
  if (status && status.elapsed >= 3)
    return <ScreenReadStatus status={status} operation="Abrir sessão" />;
  return (
    <div className="meta">
      <span
        className={error ? undefined : 'spin'}
        role={error ? 'alert' : 'status'}
      >
        {error || 'Carregando sessão…'}
      </span>
      {!error && <span className="state">Abrindo…</span>}
    </div>
  );
}
