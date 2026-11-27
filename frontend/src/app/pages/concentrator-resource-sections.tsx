import { concentratorBlockReason } from '../../features/pppoe/concentrator-access-reason';
import type { PPReadResult } from '../../platform/wails/presentation';
import { concFields } from '../../features/concentrator/concentrator-fields';
import { DataBlock } from '../../shared/ui/DataBlock';
import {
  ConcentratorRead,
  type ConcentratorReaderProps,
} from '../../features/pppoe/pppoe-diag-concentrator-read';
import {
  ConcentratorCores,
  ConcentratorCPUProfile,
  ConcentratorHardware,
} from '../../features/concentrator/concentrator-system-inventory';
import { ConcentratorResources } from '../../features/concentrator/concentrator-resources';
import {
  formatRouterDuration,
  formatRouterSize,
} from '../../features/equipment/network-format';

const format = {
  uptime: (raw: string) => formatRouterDuration(raw, 'clock'),
  size: formatRouterSize,
};

export function ConcentratorResourceSections({
  read,
}: {
  read: ConcentratorReaderProps;
}) {
  const reason = concentratorBlockReason(read.device, read.blocked);
  if (reason)
    return (
      <DataBlock
        title="Recursos"
        source="SSH"
        data={{ state: 'empty', message: reason }}
      />
    );
  return (
    <ConcentratorRead
      {...read}
      scope="conc-resources"
      secondary="conc-hardware"
      title="Recursos"
      embedded
    >
      {(result, hardware) => (
        <ResourceTables result={result} read={read} hardware={hardware} />
      )}
    </ConcentratorRead>
  );
}

function ResourceTables({
  result,
  hardware,
  read,
}: {
  result: PPReadResult;
  hardware?: PPReadResult;
  read: ConcentratorReaderProps;
}) {
  const reboot = concFields(result, 'resources')['reboot-at'];
  const evidence = hardware ? concFields(hardware, 'reboot') : {};
  const rebootGap = Math.abs(
    Date.parse(reboot || '') - Date.parse(evidence.at || ''),
  );
  return (
    <div className="grid">
      <ConcentratorResources
        result={result}
        format={format}
        evidence={rebootGap < 5000 ? evidence.reason : undefined}
      />
      <ConcentratorRead
        {...read}
        scope="conc-cores"
        title="CPU por núcleo"
        embedded
      >
        {(sample) => <ConcentratorCores result={sample} />}
      </ConcentratorRead>
      <ConcentratorCPUProfile read={read} />
      {hardware ? (
        <ConcentratorHardware result={hardware} />
      ) : (
        <DataBlock title="Hardware" source="SSH" data={{ state: 'loading' }} />
      )}
    </div>
  );
}
