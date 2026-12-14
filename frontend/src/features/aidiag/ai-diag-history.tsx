import type { AIHistoryItem } from '../../platform/wails/aidiag';
import { DataBlock } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';

export function AIDiagHistory({
  items,
  selectedId,
  onSelect,
}: {
  items: AIHistoryItem[];
  selectedId?: string;
  onSelect?: (item: AIHistoryItem) => void;
}) {
  return (
    <DataBlock
      title="Perguntas anteriores"
      source="registro"
      age="agora"
      data={{
        state: 'ready',
        content: (
          <DataTable
            tableId="iahist"
            defaultColumns={[
              'column-0',
              'column-1',
              'column-2',
              'column-3',
              'column-4',
              'column-5',
              'column-6',
            ]}
            className="ai-history-table"
            aria-label="Perguntas anteriores"
            emptyMessage={() => 'Nenhuma pergunta ainda'}
            onRowSelect={(id) => {
              const found = items.find((item) => item.id === id);
              if (found) onSelect?.(found);
            }}
          >
            <thead>
              <tr>
                <th>Quando</th>
                <th>Quem</th>
                <th>IA</th>
                <th>Sobre</th>
                <th>Pergunta</th>
                <th>O que leu</th>
                <th>Resultado</th>
                <th>Tempo</th>
              </tr>
            </thead>
            <tbody>
              {items.map((row) => (
                <tr
                  key={row.id}
                  data-row-id={row.id}
                  className="click"
                  tabIndex={0}
                  aria-selected={row.id === selectedId ? 'true' : undefined}
                  onClick={() => onSelect?.(row)}
                >
                  <td title={row.when}>{row.when}</td>
                  <td title={row.who}>{row.who}</td>
                  <td title={row.ai}>{row.ai}</td>
                  <td title={row.scope}>{row.scope}</td>
                  <td className="table-text-long" title={row.question}>
                    {row.question}
                  </td>
                  <td className="table-text-long" title={row.what_read}>
                    {row.what_read}
                  </td>
                  <td
                    title={row.result || row.status}
                    className={
                      row.status === 'UNAVAILABLE' ? 'st-aviso' : undefined
                    }
                  >
                    {row.result || row.status}
                  </td>
                  <td title={row.duration}>{row.duration}</td>
                </tr>
              ))}
            </tbody>
          </DataTable>
        ),
      }}
    />
  );
}
