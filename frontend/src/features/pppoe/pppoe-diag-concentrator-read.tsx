import type { ReactNode } from 'react';
import type { PPReadResult } from '../../platform/wails/presentation';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import { HeaderAction } from '../../shared/ui/HeaderAction';
import { equipmentAccessFailure } from '../equipment/equipment-access-state';
import type { Device } from '../equipment/equipment-api';
import {
  concentratorFailure,
  useConcentratorJob,
} from './pppoe-diag-concentrator-job';

type Props = {
  profile: string;
  activation: string;
  device: Device;
  scope: string;
  secondary?: string;
  title: string;
  blocked: boolean;
  embedded?: boolean;
  children: (
    result: PPReadResult,
    secondary?: PPReadResult,
    stale?: boolean,
  ) => ReactNode;
};

function blockReason(device: Device, blocked: boolean) {
  const failure = equipmentAccessFailure(device);
  if (failure) return `Sem acesso ao concentrador: ${failure.cause}.`;
  if (!device.active) return 'Equipamento inativo.';
  if (!device.credential_id) return 'Selecione uma credencial em Acesso.';
  if (!device.fingerprint) return 'Confirme a chave SSH em Acesso.';
  if (blocked) return 'A leitura está indisponível agora.';
  return '';
}

export function ConcentratorRead(p: Props) {
  const reason = blockReason(p.device, p.blocked);
  if (reason)
    return (
      <DataBlock
        title={p.title}
        source="SSH"
        data={{ state: 'empty', message: reason }}
      />
    );
  return (
    <ConcentratorReadJob
      key={`${p.profile}/${p.activation}/${p.device.id}/${p.device.revision}/${p.scope}/${p.secondary || ''}`}
      {...p}
    />
  );
}

type Sample =
  ReturnType<typeof useConcentratorJob>['samples'][string] | undefined;

function lastSample(sample: Sample) {
  return sample?.state === 'ready' ? sample.result : sample?.previous;
}

function failedSample(main: Sample, secondary: Sample) {
  if (main?.state === 'failed') return main;
  if (secondary?.state === 'failed') return secondary;
  return undefined;
}

function ConcentratorReadJob(p: Props) {
  const { root, samples, refresh } = useConcentratorJob(
    {
      profile: p.profile,
      activation: p.activation,
      deviceId: p.device.id,
      revision: p.device.revision,
      scope: p.scope,
    },
    p.secondary,
  );
  return (
    <div ref={root}>
      <ConcentratorReadContent {...p} samples={samples} refresh={refresh} />
    </div>
  );
}

function ConcentratorReadContent({
  scope,
  secondary,
  title,
  children,
  embedded,
  samples,
  refresh,
}: Props & Pick<ReturnType<typeof useConcentratorJob>, 'samples' | 'refresh'>) {
  const main = samples[scope];
  const extra = secondary ? samples[secondary] : undefined;
  const last = lastSample(main);
  const extraLast = lastSample(extra);
  const failure = failedSample(main, extra);
  if (failure)
    return (
      <DataBlock
        title={title}
        source="SSH"
        data={{
          state: 'failed',
          reason: concentratorFailure(failure.code),
          technical: failure.reason || failure.code,
          retry: refresh,
          previous: last && (
            <>
              <p>
                Última leitura bem-sucedida às{' '}
                {new Date(
                  (failure.previous ?? last).ended_at,
                ).toLocaleTimeString()}
                .
              </p>
              {children(last, extraLast, true)}
            </>
          ),
        }}
      />
    );
  if (!last)
    return <DataBlock title={title} source="SSH" data={{ state: 'loading' }} />;
  return (
    <>
      {!embedded && (
        <HeaderAction>
          <Button className="primary" onClick={refresh}>
            Atualizar
          </Button>
        </HeaderAction>
      )}
      {children(last, extraLast)}
    </>
  );
}
