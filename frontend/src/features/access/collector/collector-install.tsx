import type { Result } from '../../../platform/wails/access';
import { Button } from '../../../shared/ui/Button';
import { ProductBrand } from '../../../shared/ui/ProductBrand';
import type { CollectorJourney } from './collector-journey-context';
import {
  AdminFields,
  CompanyFields,
  CollectorAdminFields,
  ExistingCollectorFields,
  IdentityFields,
  InstallRecovery,
  ServerFields,
} from './collector-install-forms';
import {
  installError,
  useCollectorInstall,
  type InstallState,
  type InstallStep,
} from './collector-install-state';
import '../../../shared/ui/collector.css';

const labels: Record<InstallStep, string> = {
  account: 'Sua conta',
  company: 'Empresa',
  server: 'Servidor',
  identity: 'Identidade',
  'collector-admin': 'Administrador',
  existing: 'Coletor existente',
  install: 'Instalação',
  recovery: 'Recuperação',
};

const titles: Record<Exclude<CollectorJourney, 'invite'>, string> = {
  admin: 'Criar conta de administrador',
  company: 'Criar empresa',
  migrate: 'Levar para um servidor',
  update: 'Atualizar coletor',
};

export function CollectorInstall(p: {
  mode: Exclude<CollectorJourney, 'invite'>;
  host: string;
  close: () => void;
  accept: (result?: Result) => void;
}) {
  const s = useCollectorInstall(p.mode, p.host, p.accept);
  return (
    <div className="solo collector-wizard">
      <div className="lg-brand">
        <ProductBrand />
      </div>
      <section className="card">
        <h1>{titles[p.mode]}</h1>
        <InstallTrail step={s.step} state={s} />
        <InstallBody state={s} close={p.close} />
        {s.status.error && (
          <p role="alert" className="msg-erro">
            {s.status.error}
          </p>
        )}
      </section>
    </div>
  );
}

function InstallTrail(p: { step: InstallStep; state: InstallState }) {
  const trail: InstallStep[] = [];
  if (p.state.mode === 'admin') trail.push('account');
  if (p.state.mode === 'admin' || p.state.mode === 'company')
    trail.push('company');
  if (!p.state.local)
    trail.push(
      'server',
      'identity',
      p.step === 'existing' ? 'existing' : 'install',
    );
  return (
    <p className="collector-wizard-trail" aria-label="Etapas">
      {trail.map((step, index) => (
        <span
          key={step}
          aria-current={p.step === step ? 'step' : undefined}
          className={p.step === step ? '' : 'muted'}
        >
          {index + 1}. {labels[step]}
        </span>
      ))}
    </p>
  );
}

function InstallBody(p: { state: InstallState; close: () => void }) {
  switch (p.state.step) {
    case 'account':
      return <AdminFields {...p} />;
    case 'company':
      return <CompanyFields {...p} />;
    case 'server':
      return <ServerFields {...p} />;
    case 'identity':
      return <IdentityFields state={p.state} />;
    case 'collector-admin':
      return <CollectorAdminFields state={p.state} />;
    case 'existing':
      return <ExistingCollectorFields state={p.state} />;
    case 'recovery':
      return <InstallRecovery state={p.state} />;
    case 'install':
      return <InstallExecution state={p.state} />;
  }
}

const executionSteps = [
  ['system', 'Conferir o sistema'],
  ['package', 'Enviar o pacote do coletor'],
  ['service', 'Instalar o serviço'],
  ['vault', 'Criar o cofre do servidor'],
  ['relay', 'Criar o usuário do relay'],
  ['pairing', 'Parear com a empresa'],
  ['admin', 'Criar a conta de Administrador'],
];

function InstallExecution({ state: s }: { state: InstallState }) {
  const progress = s.progress;
  const failed = Boolean(progress?.Code && progress.Code !== 'OK');
  const completed = progress?.Code === 'OK';
  let steps = executionSteps;
  if (s.mode === 'update') steps = executionSteps.slice(0, 3);
  else if (s.mode === 'migrate') steps = executionSteps.slice(0, 6);
  const activeIndex = steps.findIndex(
    ([id]) => id === (progress?.Step || 'system'),
  );
  return (
    <>
      <ul className="collector-install-steps">
        {steps.map(([id, label], index) => (
          <li
            key={id}
            data-step={id}
            aria-current={
              !completed && index === activeIndex ? 'step' : undefined
            }
          >
            <span aria-hidden="true">
              {stepMarker(
                completed || index < activeIndex,
                failed && index === activeIndex,
              )}
            </span>
            {label}
            {!completed && !failed && index === activeIndex && (
              <span
                className="collector-install-percent"
                role="progressbar"
                aria-label={label}
                aria-valuenow={progress?.Percent ?? 0}
              >
                {progress?.Percent ?? 0}%
              </span>
            )}
          </li>
        ))}
      </ul>
      {failed && <InstallFailure state={s} label={steps[activeIndex]?.[1]} />}
      {completed && (
        <div className="actions">
          <Button kind="primary" onClick={s.finish}>
            {s.mode === 'update' || s.mode === 'admin'
              ? 'Continuar'
              : 'Abrir a empresa'}
          </Button>
        </div>
      )}
      {!completed && !failed && (
        <p className="muted">
          Em andamento · {Math.floor((progress?.ElapsedMS ?? 0) / 1000)} s
        </p>
      )}
    </>
  );
}

function stepMarker(completed: boolean, failed: boolean) {
  if (completed) return '✓';
  return failed ? '✗' : '○';
}

function InstallFailure(p: { state: InstallState; label?: string }) {
  const progress = p.state.progress;
  return (
    <>
      <div className="note" role="alert">
        <b>A instalação parou em {p.label || 'Conferir o sistema'}.</b>{' '}
        {installError(progress?.Code || '')}
        {progress?.RolledBack && ' Alterações desfeitas no servidor.'}
      </div>
      <div className="actions">
        <Button
          kind="primary"
          onClick={() =>
            p.state.setStep(p.state.mode === 'admin' ? 'account' : 'server')
          }
        >
          Tentar de novo
        </Button>
      </div>
    </>
  );
}
