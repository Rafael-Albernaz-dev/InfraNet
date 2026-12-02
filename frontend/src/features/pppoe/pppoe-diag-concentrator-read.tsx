import type { ReactNode } from 'react';
import type { PPReadResult } from '../../platform/wails/presentation';
import { Button } from '../../shared/ui/Button';
import { DataBlock } from '../../shared/ui/DataBlock';
import { ScreenReadStatus } from '../../shared/ui/ScreenReadStatus';
import { HeaderAction } from '../../shared/ui/HeaderAction';
import { concentratorBlockReason } from './concentrator-access-reason';
import type { Device } from '../equipment/equipment-api';
import {
  concentratorFailure,
  useConcentratorJob,
} from './pppoe-diag-concentrator-job';

export type ConcentratorReaderProps = {
  profile: string;
  activation: string;
  device: Device;
  blockReason?: string;
};

type Props = ConcentratorReaderProps & {
  scope: string;
  addressQuery?: string;
  once?: boolean;
  secondary?: string;
  title: string;
  embedded?: boolean;
  children: (
    result: PPReadResult,
    secondary?: PPReadResult,
    stale?: boolean,
  ) => ReactNode;
};

export function ConcentratorRead(p: Props) {
  const reason = p.blockReason || concentratorBlockReason(p.device);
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
      key={`${p.profile}/${p.activation}/${p.device.id}/${p.device.revision}/${p.scope}/${p.secondary || ''}/${p.addressQuery || ''}`}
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
  const { root, samples, refresh, readStatus } = useConcentratorJob(
    {
      profile: p.profile,
      activation: p.activation,
      deviceId: p.device.id,
      revision: p.device.revision,
      scope: p.scope,
      addressQuery: p.addressQuery,
    },
    p.secondary,
    p.once,
  );
  return (
    <div ref={root}>
      <ConcentratorReadContent
        {...p}
        samples={samples}
        refresh={refresh}
        readStatus={readStatus}
      />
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
  readStatus,
}: Props &
  Pick<
    ReturnType<typeof useConcentratorJob>,
    'samples' | 'refresh' | 'readStatus'
  >) {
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
  if (!last || (secondary && !extraLast))
    return (
      <DataBlock
        title={title}
        source="SSH"
        data={{ state: 'loading' }}
        readStatus={readStatus}
      />
    );
  return (
    <>
      {!embedded && (
        <HeaderAction>
          <Button className="primary" onClick={refresh}>
            Atualizar
          </Button>
        </HeaderAction>
      )}
      <ScreenReadStatus status={readStatus} operation={title} />
      {children(last, extraLast)}
    </>
  );
}
