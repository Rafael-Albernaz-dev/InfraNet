import type { PPReadResult } from '../../platform/wails/pppoe-types';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { ConcentratorRead } from '../pppoe/pppoe-diag-concentrator-read';
import { PPPReadingAge } from '../pppoe/ppp-reading-age';
import { RadioCodes, RadioFamilies } from '../equipment/radio-contract';
import type { RadioEquipmentState } from './radio-equipment-state';

const title = 'Access list (quem pode conectar)';
const columns = [
  ['mac-address', 'MAC'],
  ['interface', 'Interface'],
  ['signal-range', 'Sinal aceito'],
  ['authentication', 'Autenticação'],
  ['forwarding', 'Encaminhamento'],
  ['comment', 'Comentário'],
] as const;
const labels: Record<string, string> = {
  yes: 'sim',
  no: 'não',
  accept: 'Aceita',
  reject: 'Rejeita',
  'query-radius': 'Consultar RADIUS',
};

function accessRuleValue(key: string, value: string) {
  if (!value) return '—';
  if (key === 'signal-range') return `${value.replaceAll('-', '−')} dBm`;
  return value;
}
function AccessRules({ result }: { result: PPReadResult }) {
  return (
    <DataTable
      tableId="ap-access-list"
      aria-label="Access list"
      className="ap-access-list-table"
    >
      <thead>
        <tr>
          {columns.map(([id, label]) => (
            <th key={id}>{label}</th>
          ))}
        </tr>
      </thead>
      <tbody>
        {result.rows.map((row, index) => {
          const fields = row.concentrator?.fields || {};
          return (
            <tr
              key={index}
              data-inativa={fields.disabled === 'yes' ? '' : undefined}
            >
              {columns.map(([key]) => {
                const value = fields[key] || '';
                const shown =
                  key === 'mac-address' &&
                  (!value || value === '00:00:00:00:00:00')
                    ? '(qualquer)'
                    : labels[value] || accessRuleValue(key, value);
                return (
                  <td key={key} title={shown}>
                    {shown}
                  </td>
                );
              })}
            </tr>
          );
        })}
      </tbody>
    </DataTable>
  );
}

function accessListData(result?: PPReadResult): DataState {
  if (
    !result ||
    result.availability?.['access-list'] === RadioCodes.UNSUPPORTED
  )
    return {
      state: 'not-supported',
      resource: 'listas de acesso',
      message: 'Esta versão não informa',
    };
  if (!result.rows.length)
    return { state: 'empty', message: 'Este AP não usa access list' };
  return { state: 'ready', content: <AccessRules result={result} /> };
}

function AccessListBlock({ result }: { result?: PPReadResult }) {
  return (
    <DataBlock
      title={title}
      source="SSH"
      age={<PPPReadingAge at={result?.ended_at} />}
      note="Regras na ordem do equipamento. A leitura usa o menu wireless ou WiFi disponível nesta versão."
      data={accessListData(result)}
    />
  );
}

export function APAccessList({ state }: { state: RadioEquipmentState }) {
  const family = state.reading?.family ?? state.device.radio_summary?.family;
  if (family === RadioFamilies.airOSV6 || family === RadioFamilies.intelbrasWOM)
    return <AccessListBlock />;
  return (
    <ConcentratorRead
      profile={state.profile}
      activation={state.activation}
      device={state.currentDevice}
      scope="ap-access-list"
      title={title}
      embedded
      blockReason={state.blocked ? 'Leitura SSH indisponível agora' : undefined}
    >
      {(result) => <AccessListBlock result={result} />}
    </ConcentratorRead>
  );
}
