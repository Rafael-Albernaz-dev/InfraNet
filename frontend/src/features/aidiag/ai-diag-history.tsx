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
                  <td>{row.when}</td>
                  <td>{row.who}</td>
                  <td>{row.ai}</td>
                  <td>{row.scope}</td>
                  <td>{row.question}</td>
                  <td>{row.what_read}</td>
                  <td
                    className={
                      row.status === 'UNAVAILABLE' ? 'st-aviso' : undefined
                    }
                  >
                    {row.result || row.status}
                  </td>
                  <td>{row.duration}</td>
                </tr>
              ))}
            </tbody>
          </DataTable>
        ),
      }}
    />
  );
}
