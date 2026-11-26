import type { PPReadResult } from '../../platform/wails/presentation';
import { ConcBlock, ConcSummary, ConcTable } from './concentrator-blocks';
import {
  concFields,
  flag,
  matchingRows,
  value,
  type Column,
  type Fields,
} from './concentrator-fields';

export function ConcentratorAddresses({ result }: { result: PPReadResult }) {
  return (
    <ConcBlock title="Endereços" result={result}>
      <ConcTable
        disabledRows
        title="Endereços"
        rows={matchingRows(result, 'addresses')}
        columns={[
          ['Endereço', 'address'],
          ['Rede', 'network'],
          ['Interface', 'interface'],
          ['Tipo', () => 'Estático'],
          [
            'Comentário',
            (row) => value(row.comment, 'Sem comentário configurado'),
          ],
        ]}
      />
    </ConcBlock>
  );
}

export function ConcentratorRoutes({ result }: { result: PPReadResult }) {
  const defaultRoutes = matchingRows(result, 'default-route').filter(
    (row) => row.active === 'yes',
  );
  return (
    <ConcBlock title="Rotas" result={result}>
      <ConcSummary
        fields={concFields(result, 'route-count')}
        columns={[
          [
            'Rota padrão',
            () =>
              value(
                defaultRoutes
                  .map((row) => row.gateway)
                  .filter(Boolean)
                  .join(', '),
                'Nenhuma rota padrão ativa',
              ),
          ],
          ['Total', 'count'],
        ]}
      />
      <ConcTable
        disabledRows
        title="Rotas (sem as das sessões)"
        rows={matchingRows(result, 'routes-v6', 'routes-v7')}
        columns={[
          ['Destino', 'dst-address'],
          ['Gateway', 'gateway'],
          ['Distância', 'distance'],
          ['Tipo', () => 'Estática'],
          ['Ativa', (row) => value(flag(row.active))],
          [
            'Comentário',
            (row) => value(row.comment, 'Sem comentário configurado'),
          ],
        ]}
      />
    </ConcBlock>
  );
}

export function ConcentratorDNS({ result }: { result: PPReadResult }) {
  const dns = concFields(result, 'dns');
  return (
    <ConcBlock title="DNS" result={result}>
      <ConcSummary
        fields={dns}
        columns={[
          [
            'Servidores',
            (row) =>
              value(
                [row.servers, row['dynamic-servers']]
                  .filter(Boolean)
                  .join(', '),
                'Nenhum servidor configurado ou recebido',
              ),
          ],
          [
            'Responde a outros (servidor DNS)',
            (row) =>
              dns['allow-remote-requests'] === 'yes' ? (
                <span className="st-aviso">Sim · confira o firewall</span>
              ) : (
                value(flag(row['allow-remote-requests']))
              ),
          ],
          ['Cache', (row) => value(cacheUsage(row))],
        ]}
      />
    </ConcBlock>
  );
}

function cacheUsage(row: Fields) {
  if (row['cache-used'] && row['cache-size'])
    return `${row['cache-used']} de ${row['cache-size']}`;
  return row['cache-size'];
}

function poolRows(result: PPReadResult) {
  const counts = matchingRows(result, 'ipv4-used');
  const profiles = matchingRows(result, 'pool-profile');
  return matchingRows(result, 'ipv4-pools').map((row) => ({
    ...row,
    count: counts.find((entry) => entry.name === row.name)?.count,
    profiles: profiles
      .filter((entry) => entry.pool === row.name)
      .map((entry) => entry.name)
      .join(', '),
  }));
}

const ipv4Columns: Column[] = [
  ['Pool', 'name'],
  ['Faixas', 'ranges'],
  [
    'Em uso',
    (row) =>
      value(row.count && row.size ? `${row.count} de ${row.size}` : row.count),
  ],
  ['Ocupação', (row) => occupancy(row)],
  [
    'Próximo pool',
    (row) =>
      value(
        row['next-pool'] === 'none' ? undefined : row['next-pool'],
        'Sem próximo pool configurado',
      ),
  ],
  [
    'Usado por',
    (row) => value(row.profiles, 'Nenhum perfil PPP usa este pool'),
  ],
];

function occupancy(row: Fields) {
  if (row.count === undefined || !row.size || Number(row.size) === 0)
    return value();
  const percentage = Math.round((Number(row.count) * 100) / Number(row.size));
  return (
    <span className={percentage > 90 ? 'st-aviso' : undefined}>
      {percentage} %
    </span>
  );
}

function aggregatedOnly() {
  return value(
    undefined,
    'O RouterOS informa somente o uso agregado na leitura',
  );
}

export function ConcentratorPools({ result }: { result: PPReadResult }) {
  return (
    <>
      <ConcBlock title="Pools IPv4" result={result}>
        <ConcTable
          title="Pools IPv4"
          rows={poolRows(result)}
          columns={ipv4Columns}
        />
      </ConcBlock>
      <div className="sp10" />
      <ConcBlock title="Pools IPv6 (prefixo delegado)" result={result}>
        <ConcSummary
          fields={concFields(result, 'ipv6-used')}
          columns={[['Total de prefixos em uso', 'count']]}
        />
        <ConcTable
          title="Pools IPv6"
          rows={matchingRows(result, 'ipv6-pools')}
          columns={[
            ['Pool', 'name'],
            ['Prefixo', 'prefix'],
            [
              'Tamanho entregue',
              (row) =>
                value(
                  row['prefix-length'] &&
                    `/${row['prefix-length'].replace(/bits$/, '')}`,
                ),
            ],
            ['Em uso', aggregatedOnly],
            ['Ocupação', aggregatedOnly],
          ]}
        />
      </ConcBlock>
    </>
  );
}
