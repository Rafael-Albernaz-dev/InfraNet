import { useEffect, useState, type ReactNode } from 'react';
import type {
  PPReadResult,
  PPReadRow,
} from '../../platform/wails/presentation';
import { FieldValue } from '../../shared/format/field-value';
import { DataBlock } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { KeyValues } from '../../shared/ui/KeyValues';
import { readingAge } from '../equipment/equipment-reading-format';

type Fields = Record<string, string | undefined>;
type RadiusRow = PPReadRow & { concentrator?: { fields: Fields } };

function radiusFields(result: PPReadResult, kind: string) {
  return result.rows.flatMap((row: RadiusRow) =>
    row.kind === kind && row.concentrator
      ? [{ ...row.concentrator.fields, 'row-id': row.row_id } as Fields]
      : [],
  );
}

function field(value?: string, reason?: string) {
  return <FieldValue value={value} reason={reason} />;
}

function yesNo(raw?: string) {
  if (raw === 'yes' || raw === 'true') return 'Sim';
  if (raw === 'no' || raw === 'false') return 'Não';
  return raw;
}

function joined(...fields: (string | undefined)[]) {
  return fields.filter(Boolean).join(' · ');
}

function AAA({ result }: { result: PPReadResult }) {
  const [aaa = {}] = radiusFields(result, 'aaa');
  const [incoming = {}] = radiusFields(result, 'radius-in');
  const interim = aaa['interim-update'] ?? aaa['radius-interim-update'];
  return (
    <KeyValues
      rows={[
        ['Usar RADIUS', field(yesNo(aaa['use-radius']))],
        [
          'Accounting',
          field(
            joined(
              yesNo(aaa.accounting ?? aaa['radius-accounting']),
              interim && `interim ${interim}`,
            ),
          ),
        ],
        [
          'RADIUS de entrada (CoA)',
          field(
            joined(
              yesNo(incoming.accept),
              incoming.port && `porta ${incoming.port}`,
            ),
          ),
        ],
        [
          'Sem resposta do RADIUS',
          field(
            undefined,
            'O RouterOS não informa essa política nesta leitura',
          ),
        ],
      ]}
    />
  );
}

function total(rows: Fields[], key: string) {
  const values = rows.map((row) => row[key] || '');
  if (!values.length || values.some((item) => !/^\d+$/.test(item)))
    return undefined;
  return values
    .reduce((sum, item) => sum + BigInt(item), 0n)
    .toLocaleString('pt-BR');
}

function RadiusHealth({ rows }: { rows: Fields[] }) {
  const times = [
    ...new Set(rows.map((row) => row['last-request-rtt']).filter(Boolean)),
  ];
  return (
    <KeyValues
      rows={[
        ['Respostas recusadas', field(total(rows, 'rejects'))],
        ['Sem resposta', field(total(rows, 'timeouts'))],
        ['Tempo de resposta', field(times.join(', '))],
        ['Pendentes agora', field(total(rows, 'pending'))],
      ]}
    />
  );
}

const inventoryColumns = [
  ['Flag', 'disabled'],
  ['#', 'number'],
  ['Comentário', 'comment'],
  ['Service', 'service'],
  ['Called ID', 'called-id'],
  ['Domain', 'domain'],
  ['Address', 'address'],
  ['Protocol', 'protocol'],
  ['Secret', 'radius-auth-configured'],
  ['Certificate', 'certificate'],
] as const;
const counterColumns = [
  ['Pendentes', 'pending'],
  ['Requisições', 'requests'],
  ['Aceitas', 'accepts'],
  ['Recusadas', 'rejects'],
  ['Sem resposta', 'timeouts'],
  ['Respostas inválidas', 'bad-replies'],
  ['Reenvios', 'resends'],
  ['Tempo de resposta', 'last-request-rtt'],
] as const;
const radiusColumns = [...inventoryColumns, ...counterColumns];
const defaultColumns = inventoryColumns
  .slice(1)
  .map(([, key]) => key)
  .filter((key) => key !== 'comment');

function serverCell(
  row: Fields,
  key: (typeof radiusColumns)[number][1],
  v6: boolean,
) {
  if (key === 'disabled') return row.disabled === 'yes' ? 'X' : null;
  if (key === 'radius-auth-configured') {
    if (row[key] === 'yes') return field('••••••');
    return field(
      undefined,
      row[key] === 'no'
        ? 'Sem segredo'
        : 'Presença não informada pelo roteador',
    );
  }
  if (key === 'protocol' && v6) return field(row[key] || 'UDP');
  if (key === 'certificate' && v6)
    return field(row[key], 'Esta versão do RouterOS não informa');
  return field(
    row[key],
    inventoryColumns.some(([, id]) => id === key)
      ? 'Sem valor configurado'
      : undefined,
  );
}

function RadiusServers({
  result,
  counters,
}: {
  result: PPReadResult;
  counters: Fields[];
}) {
  const byID = new Map(counters.map((row) => [row['row-id'], row]));
  const servers = radiusFields(result, 'radius-server').map((row) => ({
    ...row,
    ...byID.get(row['row-id']),
  }));
  const v6 = result.remote_version?.startsWith('6.') ?? false;
  return (
    <>
      <DataTable
        aria-label="Servidores RADIUS"
        className="tbl"
        defaultColumns={defaultColumns}
      >
        <thead>
          <tr>
            {radiusColumns.map(([label, key]) => (
              <th key={key} data-column={key} aria-label={label}>
                {key === 'disabled' ? '' : label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {servers.map((row) => (
            <tr
              key={row['row-id']}
              data-inativa={row.disabled === 'yes' ? '' : undefined}
            >
              {radiusColumns.map(([, key]) => (
                <td key={key}>{serverCell(row, key, v6)}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </DataTable>
      <p className="muted">
        Contadores acumulados desde o último reinício do concentrador.
      </p>
    </>
  );
}

function RadiusBlock({
  title,
  result,
  children,
}: {
  title: string;
  result: PPReadResult;
  children: ReactNode;
}) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  return (
    <DataBlock
      title={title}
      source="SSH"
      age={readingAge(result.ended_at, now)}
      data={{ state: 'ready', content: children }}
    />
  );
}

export function ConcentratorRadius({
  result,
  live,
}: {
  result: PPReadResult;
  live?: PPReadResult;
}) {
  const counters = live ? radiusFields(live, 'radius-counter') : [];
  return (
    <>
      <div className="grid">
        <RadiusBlock title="AAA do PPP" result={result}>
          <AAA result={result} />
        </RadiusBlock>
        {live ? (
          <RadiusBlock title="Saúde do RADIUS" result={live}>
            <RadiusHealth rows={counters} />
          </RadiusBlock>
        ) : (
          <DataBlock
            title="Saúde do RADIUS"
            source="SSH"
            data={{ state: 'loading' }}
          />
        )}
      </div>
      <div className="sp10" />
      <RadiusBlock title="Servidores RADIUS" result={result}>
        <RadiusServers result={result} counters={counters} />
      </RadiusBlock>
    </>
  );
}
