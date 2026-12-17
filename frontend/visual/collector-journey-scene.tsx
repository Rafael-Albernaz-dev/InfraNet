import { useState } from 'react';
import { CompanyList, Settings } from '../src/app/desktop-pages';
import { AccessScreen } from '../src/features/access/access-screen';
import {
  CollectorContext,
  localCollector,
} from '../src/features/access/collector/collector-context';
import { CollectorInstall } from '../src/features/access/collector/collector-install';
import { CollectorInvitation } from '../src/features/access/collector/collector-invitation';
import {
  CollectorJourneyContext,
  type CollectorJourney,
} from '../src/features/access/collector/collector-journey-context';

const noop = () => {};
const stamp = '2026-11-30T14:02:00-03:00';

export function CollectorJourneyScene(p: { scene: string; theme: string }) {
  const [journey, open] = useState<CollectorJourney>();
  const close = () => open(undefined);
  return (
    <div className="app" data-theme={p.theme}>
      <CollectorJourneyContext.Provider value={{ open }}>
        <CollectorJourneyContent {...p} journey={journey} close={close} />
      </CollectorJourneyContext.Provider>
    </div>
  );
}

function CollectorJourneyContent(p: {
  scene: string;
  theme: string;
  journey?: CollectorJourney;
  close: () => void;
}) {
  if (p.journey === 'invite')
    return (
      <CollectorInvitation
        accept={noop}
        close={p.close}
        backLabel="Voltar ao login"
      />
    );
  if (p.journey)
    return (
      <CollectorInstall
        mode={p.journey}
        host=""
        accept={noop}
        close={p.close}
      />
    );
  if (
    p.scene === 'collector-1b-companies' ||
    p.scene === 'collector-1b-company-login'
  )
    return <CollectorCompanyFixture theme={p.theme} />;
  if (p.scene === 'collector-1b-settings' || p.scene === 'collector-migrate')
    return <CollectorSettingsFixture local={p.scene === 'collector-migrate'} />;
  return (
    <AccessScreen
      theme={p.theme}
      setup={!['collector-1b-login', 'collector-1b-error'].includes(p.scene)}
      busy={false}
      connected={
        !['collector-1b-opening', 'collector-1b-slow'].includes(p.scene)
      }
      error={
        p.scene === 'collector-1b-error' ? 'Usuário ou senha incorretos.' : ''
      }
      recovery=""
      acknowledge={noop}
      submit={noop}
    />
  );
}

function CollectorCompanyFixture({ theme }: { theme: string }) {
  return (
    <CompanyList
      p={{
        page: 'companies',
        theme,
        account: 'admin-01',
        connected: true,
        busy: false,
        brand: { name: '', logo: '', accent: 'teal' },
        activeProfile: 'a',
        companies: [
          { id: 'a', name: 'Empresa-0001', count: 17 },
          { id: 'b', name: 'Cliente-0002' },
          { id: 'c', name: 'Cliente-0003' },
          { id: 'd', name: 'Laboratório' },
        ],
        companyAccess: {
          a: { host: '192.0.2.10', role: 'admin', status: 'connected' },
          b: {
            host: '198.51.100.20',
            role: 'technician',
            status: 'unreachable',
            since: stamp,
          },
          c: { host: '203.0.113.5', status: 'login' },
          d: { status: 'local' },
        },
        enter: noop,
        create: noop,
        setTheme: noop,
        navigate: noop,
        logout: noop,
        unavailable: noop,
        loginCompany: async () => true,
      }}
    />
  );
}

function CollectorSettingsFixture({ local }: { local: boolean }) {
  const status = local
    ? localCollector
    : {
        ...localCollector,
        host: '192.0.2.10',
        selected: true,
        connected: true,
        version: '0.8.0',
        equipment_count: 17,
        collection_age: 3,
        machine_name: 'PC-0001',
        fingerprint: 'SHA256:Q2xhdWRlRXhlbXBsb0ZpbmdlcnByaW50MDAw',
        other_companies: 2,
        update_available: true,
      };
  return (
    <CollectorContext.Provider
      value={{ status, account: 'admin-01', technician: false, update: noop }}
    >
      <main>
        <Settings
          p={{
            page: 'settings',
            theme: 'light',
            account: 'admin-01',
            connected: true,
            busy: false,
            brand: { name: 'Empresa-0001', logo: '', accent: 'teal' },
            activeProfile: 'a',
            companies: [{ id: 'a', name: 'Empresa-0001', count: 17 }],
            enter: noop,
            create: noop,
            setTheme: noop,
            navigate: noop,
            logout: noop,
            unavailable: noop,
            security: noop,
            changePassword: async () => true,
          }}
        />
      </main>
    </CollectorContext.Provider>
  );
}
