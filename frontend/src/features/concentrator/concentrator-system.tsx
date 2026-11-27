import type { PPReadResult } from '../../platform/wails/presentation';
import { Button } from '../../shared/ui/Button';
import {
  ConcentratorSSHKeys,
  ConcentratorUserGroups,
} from './concentrator-system-inventory';
import { DataBlock } from '../../shared/ui/DataBlock';
import { ConcBlock, ConcSummary, ConcTable } from './concentrator-blocks';
export { ConcentratorClock } from './concentrator-clock';
export { ConcentratorResources } from './concentrator-resources';
import {
  concFields,
  matchingRows,
  value,
  type Fields,
} from './concentrator-fields';

function sensorType(row: Fields) {
  const name = row.name || '';
  if (name.startsWith('fan')) return 'Ventoinhas';
  if (name.startsWith('psu')) return 'Fontes';
  if (name.startsWith('poe')) return 'PoE';
  if (name.includes('temperature')) return 'Temperatura';
  if (row.type && /^(?:m?[VAW])$/.test(row.type)) return 'Tensão e corrente';
  return 'Outros';
}

function sensorStatus(row: Fields) {
  const stateSensor = /^(?:psu\d+|fan\d*)-state$/.test(row.name || '');
  const reported =
    row.status || row.state || (stateSensor ? row.value : undefined);
  if (stateSensor && reported?.toLowerCase() === 'fail')
    return <span className="st-off">falha</span>;
  if (row.type?.toUpperCase() === 'RPM' && Number(row.value) === 0)
    return 'parada';
  return value(reported, 'O RouterOS não informa situação para este sensor');
}

function sensorValue(row: Fields) {
  if (!row.value) return value();
  const unit = { C: '°C', V: 'V', RPM: 'rpm', W: 'W', A: 'A' }[row.type || ''];
  return value(unit ? `${row.value} ${unit}` : row.value);
}

export function ConcentratorHealth({ result }: { result: PPReadResult }) {
  const sensors = matchingRows(result, 'health-v7');
  if (!sensors.length)
    return (
      <DataBlock
        title="Saúde"
        source="SSH"
        data={{ state: 'empty', message: 'Este modelo não informa sensores.' }}
      />
    );
  return (
    <ConcBlock title="Saúde" result={result}>
      <ConcTable
        title="Sensores"
        rows={sensors}
        columns={[
          ['Tipo', sensorType],
          ['Sensor', 'name'],
          ['Valor', sensorValue],
          ['Situação', sensorStatus],
        ]}
      />
      {!sensors.some((row) =>
        ['Fontes', 'Ventoinhas', 'PoE'].includes(sensorType(row)),
      ) && (
        <p className="muted">
          Ventoinhas, fontes e PoE não aparecem porque este modelo não os
          informa.
        </p>
      )}
    </ConcBlock>
  );
}

export function ConcentratorBoard({
  result,
  openAccess,
}: {
  result: PPReadResult;
  openAccess?: () => void;
}) {
  const resources = concFields(result, 'resources');
  const board = concFields(result, 'board');
  return (
    <div className="grid">
      <ConcBlock title="Equipamento" result={result}>
        <ConcSummary
          fields={{ ...resources, ...board }}
          columns={[
            ['Modelo', (row) => value(row.model ?? row['board-name'])],
            ['Número de série', 'serial-number'],
            ['RouterOS', 'version'],
            [
              'Atualização disponível',
              () => value(undefined, 'O app não consulta a internet'),
            ],
            ['Firmware da placa', 'current-firmware'],
            [
              'Licença',
              () =>
                openAccess && (
                  <Button onClick={openAccess}>Ver em Acesso</Button>
                ),
            ],
            ['Arquitetura', 'architecture-name'],
          ]}
        />
      </ConcBlock>
      <ConcBlock title="Pacotes" result={result}>
        <ConcTable
          disabledRows
          title="Pacotes"
          rows={matchingRows(result, 'packages')}
          columns={[
            ['Pacote', 'name'],
            ['Versão', 'version'],
            [
              'Situação',
              (row) => value(row.disabled === 'yes' ? 'Desativado' : 'Ativo'),
            ],
          ]}
        />
      </ConcBlock>
    </div>
  );
}

export function ConcentratorUsers({
  result,
  live,
}: {
  result: PPReadResult;
  live?: PPReadResult;
}) {
  return (
    <>
      {live ? (
        <ConcBlock title="Conectados agora" result={live}>
          <ConcTable
            title="Usuários conectados agora"
            rows={matchingRows(live, 'active-users')}
            columns={[
              ['Usuário', 'name'],
              ['Por', 'via'],
              ['De', 'address'],
              ['Desde', (row) => value(row.since ?? row.when)],
            ]}
          />
        </ConcBlock>
      ) : (
        <DataBlock
          title="Conectados agora"
          source="SSH"
          data={{ state: 'loading' }}
        />
      )}
      <div className="sp10" />
      <ConcBlock title="Usuários do roteador" result={result}>
        <ConcTable
          disabledRows
          title="Usuários do roteador"
          rows={matchingRows(result, 'users')}
          columns={[
            ['Comentário', (row) => value(row.comment, 'Sem comentário')],
            ['Usuário', 'name'],
            ['Grupo', 'group'],
            [
              'Endereços permitidos',
              (row) => value(row.address || 'Qualquer endereço'),
            ],
            [
              'Último acesso',
              (row) => value(row['last-logged-in'], 'Sem acesso registrado'),
            ],
          ]}
        />
      </ConcBlock>
      <div className="sp10" />
      <ConcentratorUserGroups result={result} />
      <div className="sp10" />
      <ConcentratorSSHKeys result={result} />
    </>
  );
}
