import { useState } from 'react';
import type {
  Company,
  CompanyAccess,
  DesktopProps,
} from '../features/access/desktop-model';
import { SettingsPassword } from '../features/access/settings-password';
import { AISettings } from '../features/aidiag/ai-settings';
import { CollectorSettings } from '../features/access/collector/collector-settings';
import {
  collectorClock,
  useCollector,
} from '../features/access/collector/collector-context';
import { useCollectorJourney } from '../features/access/collector/collector-journey-context';
import { CollectorHealthCard } from '../features/monitoring/collector-health-card';
import { CompanyLogin } from './company-login';
import '../shared/ui/collector.css';
import { Button } from '../shared/ui/Button';
import { DataTable } from '../shared/ui/DataTable';
import { ProductBrand } from '../shared/ui/ProductBrand';
export function CompanyList({ p }: { p: DesktopProps }) {
  const journey = useCollectorJourney();
  const [login, setLogin] = useState<Company>();
  function enter(company: Company) {
    if (company.disabled) return;
    if (p.companyAccess?.[company.id]?.status === 'login') setLogin(company);
    else p.enter(company.id);
  }
  return (
    <div
      className="solo companies-page"
      data-collector-companies={journey ? 'true' : undefined}
    >
      <div className="lg-brand">
        <ProductBrand />
      </div>
      <div className="card">
        <div className="toolbar">
          <h1 className="grow">Empresas</h1>
          {journey && (
            <Button onClick={() => journey.open('invite')}>
              Entrar com convite
            </Button>
          )}
          <Button
            kind="primary"
            disabled={p.busy || !p.connected}
            onClick={() => (journey ? journey.open('company') : p.create())}
          >
            Criar empresa
          </Button>
        </div>
        <DataTable tableId="desktop-pages" plain={!!journey}>
          <thead>
            <tr>
              <th>Empresa</th>
              {journey ? <CompanyColumns /> : <th>Equipamentos</th>}
            </tr>
          </thead>
          <tbody>
            {p.companies.map((company) => (
              <tr
                key={company.id}
                className="click"
                tabIndex={0}
                onClick={() => enter(company)}
                onKeyDown={(e) => {
                  if (
                    (e.key === 'Enter' || e.key === ' ') &&
                    !company.disabled
                  ) {
                    e.preventDefault();
                    enter(company);
                  }
                }}
              >
                <td>
                  {company.name}
                  {company.id === p.activeProfile && <span> · Atual</span>}
                </td>
                {journey ? (
                  <CompanyCells
                    company={company}
                    entry={p.companyAccess?.[company.id]}
                    account={p.account}
                  />
                ) : (
                  <LegacyCompanyCount count={company.count} />
                )}
              </tr>
            ))}
            {!p.companies.length && (
              <tr>
                <td colSpan={journey ? 4 : 2}>Nenhuma empresa cadastrada</td>
              </tr>
            )}
          </tbody>
        </DataTable>
      </div>
      {!p.companies.length && (
        <Button onClick={() => p.navigate('settings')}>Configurações</Button>
      )}
      {p.error && <p role="alert">{p.error}</p>}
      {login && p.loginCompany && (
        <CompanyLogin
          company={login}
          account={p.account}
          host={p.companyAccess?.[login.id]?.host}
          busy={p.busy}
          error={p.error || ''}
          close={() => setLogin(undefined)}
          login={p.loginCompany}
        />
      )}
    </div>
  );
}

function CompanyColumns() {
  return (
    <>
      <th>Onde coleta</th>
      <th>Situação</th>
      <th>Entrou como</th>
    </>
  );
}

function LegacyCompanyCount({ count }: { count?: number }) {
  if (count === undefined) return <td>Não informado nesta leitura</td>;
  return (
    <td data-value={count}>
      {count ? `${count} equipamentos` : 'Nenhum equipamento'}
    </td>
  );
}

function CompanyCells({
  company,
  entry,
  account,
}: {
  company: Company;
  entry?: CompanyAccess;
  account: string;
}) {
  const location = entry?.host ? `Coletor ${entry.host}` : 'Neste computador';
  const role = entry?.role === 'admin' ? 'Administrador' : 'Técnico';
  return (
    <>
      <td>{location}</td>
      <td>{companySituation(entry, company.count)}</td>
      <td>
        {entry?.role && entry.status !== 'login' ? `${account} · ${role}` : '—'}
      </td>
    </>
  );
}

function companySituation(entry?: CompanyAccess, count?: number) {
  if (entry?.status === 'unreachable')
    return (
      <>
        <span className="st-off">
          Sem resposta desde {collectorClock(entry.since || '')}
        </span>{' '}
        · confira a VPN
      </>
    );
  if (entry?.status === 'login') return 'Pede login';
  if (entry?.status === 'remembered') return 'Sessão lembrada';
  if (entry?.status === 'connected')
    return (
      <>
        <span className="st-on">Conectado</span>
        {count === undefined ? '' : ` · ${count} equipamentos`}
      </>
    );
  return 'Conta local';
}
export function Settings({ p }: { p: DesktopProps }) {
  const { status, technician } = useCollector();
  const healthCard =
    p.collectorHealthCard !== undefined ? (
      p.collectorHealthCard
    ) : (
      <CollectorHealthCard
        selected={status.selected}
        onOpenDetails={() => p.navigate('saude')}
      />
    );
  return (
    <>
      <h1>Configurações</h1>
      <SettingsPassword p={p} />
      {!technician && (
        <div className="card settings-card">
          <h2>Código de recuperação</h2>
          <Button onClick={p.security} disabled={p.busy || !p.connected}>
            Gerar novo código
          </Button>
        </div>
      )}
      <CollectorSettings healthCard={healthCard} />
      <AISettings />
    </>
  );
}
