import { useCallback, useEffect, useRef, useState } from 'react';
import {
  equipmentAPI as api,
  type Device,
  type EquipmentResult,
} from '../equipment/equipment-api';
import { equipmentType } from '../equipment/equipment-layout';
import { formatDate } from '../equipment/network-format';
import { Button } from '../../shared/ui/Button';
import { Checkbox } from '../../shared/ui/Checkbox';
import { DataBlock } from '../../shared/ui/DataBlock';
import { DataTable } from '../../shared/ui/DataTable';
import { useWorkspace } from '../../shared/workspace-context';

const TRASH_POLL_MS = 10_000;
const THIRTY_DAYS_MS = 30 * 24 * 3600 * 1000;

function purgeDateText(trashedAt?: string): string {
  if (!trashedAt) return '—';
  const ts = Date.parse(trashedAt);
  return Number.isFinite(ts)
    ? formatDate(new Date(ts + THIRTY_DAYS_MS).toISOString())
    : '—';
}

function sameTrashScope(
  res: EquipmentResult,
  profile: string,
  activation: string,
) {
  return res.profile_id === profile && res.activation_id === activation;
}

function useTrashList(
  p: {
    profile: string;
    activation: string;
    connected: boolean;
    onRestored?: () => void;
  },
  sectionRef: React.RefObject<HTMLElement | null>,
) {
  const setTrashedCount = useWorkspace()?.setTrashedCount;
  const [devices, setDevices] = useState<Device[]>([]);
  const [ready, setReady] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  const [selected, setSelected] = useState<string[]>([]);
  const mounted = useRef(true);

  const load = useCallback(async () => {
    if (!p.profile || !p.connected) return;
    const doc = sectionRef.current?.ownerDocument;
    if (!doc || doc.hidden) return;
    const canPublish = () => mounted.current && !doc.hidden;
    try {
      const res = await api.listTrashed(p.profile, p.activation, '', 0);
      if (!canPublish() || !sameTrashScope(res, p.profile, p.activation))
        return;
      if (res.code === 'OK') {
        const data = res.data ?? { devices: [], trashed_count: undefined };
        const list = data.devices ?? [];
        setDevices(list);
        setReady(true);
        setError('');
        setTrashedCount?.(data.trashed_count ?? list.length);
      } else setError('Não foi possível carregar a Lixeira.');
    } catch {
      if (canPublish()) setError('Não foi possível carregar a Lixeira.');
    }
  }, [p.profile, p.activation, p.connected, setTrashedCount, sectionRef]);

  useEffect(() => {
    mounted.current = true;
    const doc = sectionRef.current?.ownerDocument;
    const initial = setTimeout(() => void load(), 0);
    const timer = setInterval(() => void load(), TRASH_POLL_MS);
    const onVis = () => {
      if (!doc?.hidden) void load();
    };
    doc?.addEventListener('visibilitychange', onVis);
    return () => {
      mounted.current = false;
      clearTimeout(initial);
      clearInterval(timer);
      doc?.removeEventListener('visibilitychange', onVis);
    };
  }, [load, sectionRef]);

  const restoreList = async (items: Device[]) => {
    if (!items.length || busy) return;
    setBusy(true);
    setNotice('');
    setError('');
    try {
      for (const d of items) {
        const res = await api.restore(
          p.profile,
          p.activation,
          d.id,
          crypto.randomUUID(),
          d.revision,
        );
        if (res.code !== 'OK') {
          setError(`Falha ao restaurar ${d.name} (${res.code}).`);
          break;
        }
      }
      setSelected([]);
      setNotice('Restaurado com o histórico.');
      await load();
      p.onRestored?.();
    } finally {
      if (mounted.current) setBusy(false);
    }
  };

  return {
    devices,
    ready,
    error,
    notice,
    busy,
    selected,
    setSelected,
    restoreList,
  };
}

function TrashTable(p: {
  devices: Device[];
  ready: boolean;
  busy: boolean;
  locked: boolean;
  selected: string[];
  setSelected: React.Dispatch<React.SetStateAction<string[]>>;
  restoreList: (items: Device[]) => Promise<void>;
}) {
  const toggleOne = (id: string, checked: boolean) =>
    p.setSelected((prev) =>
      checked
        ? Array.from(new Set([...prev, id]))
        : prev.filter((x) => x !== id),
    );
  return (
    <DataTable
      tableId="lixeira"
      aria-label="Lixeira"
      ready={p.ready}
      selection={{ ids: p.selected, change: p.setSelected }}
      emptyMessage={() => 'A lixeira está vazia'}
    >
      <thead>
        <tr>
          <th className="inventory-check" />
          <th data-column="equipment">Equipamento</th>
          <th data-column="address">IP</th>
          <th data-column="role">Papel</th>
          <th data-column="trashed_at">Excluído em</th>
          <th data-column="purge_at">Apagado de vez em</th>
          <th data-column="action" />
        </tr>
      </thead>
      <tbody>
        {p.devices.map((d) => (
          <tr key={d.id} data-row-id={d.id}>
            <td className="inventory-check">
              <Checkbox
                aria-label={`Selecionar ${d.name}`}
                checked={p.selected.includes(d.id)}
                onChange={(e) => toggleOne(d.id, e.target.checked)}
              />
            </td>
            <td>{d.name}</td>
            <td>{d.address}</td>
            <td>{equipmentType(d.role)}</td>
            <td>{d.trashed_at ? formatDate(d.trashed_at) : '—'}</td>
            <td>{purgeDateText(d.trashed_at)}</td>
            <td>
              <Button
                disabled={p.busy || p.locked}
                onClick={() => void p.restoreList([d])}
              >
                Restaurar
              </Button>
            </td>
          </tr>
        ))}
      </tbody>
    </DataTable>
  );
}

export function EquipmentTrash(p: {
  profile: string;
  activation: string;
  connected: boolean;
  locked: boolean;
  onRestored?: () => void;
}) {
  const sectionRef = useRef<HTMLElement>(null);
  const t = useTrashList(p, sectionRef);
  return (
    <section ref={sectionRef}>
      <h1>Lixeira</h1>
      {t.notice && (
        <p className="muted" role="status">
          {t.notice}
        </p>
      )}
      {t.error && (
        <p className="msg-erro" role="alert">
          {t.error}
        </p>
      )}
      <DataBlock
        title="Equipamentos excluídos"
        source="cadastro local"
        age="agora"
        data={{
          state: t.ready ? 'ready' : 'loading',
          content: (
            <>
              <p className="muted">
                Excluir manda o equipamento para cá: ele some da lista e para
                toda coleta. Restaurar traz de volta com o histórico. Depois de
                30 dias ele é apagado de vez.
              </p>
              {t.selected.length > 0 && (
                <div className="inventory-selection" role="status">
                  <b>
                    {t.selected.length} selecionado
                    {t.selected.length === 1 ? '' : 's'}
                  </b>
                  <Button
                    disabled={t.busy || p.locked}
                    onClick={() =>
                      void t.restoreList(
                        t.devices.filter((d) => t.selected.includes(d.id)),
                      )
                    }
                  >
                    Restaurar selecionados
                  </Button>
                  <span className="grow" />
                  <Button onClick={() => t.setSelected([])}>
                    Limpar seleção
                  </Button>
                </div>
              )}
              <TrashTable
                devices={t.devices}
                ready={t.ready}
                busy={t.busy}
                locked={p.locked}
                selected={t.selected}
                setSelected={t.setSelected}
                restoreList={t.restoreList}
              />
            </>
          ),
        }}
      />
    </section>
  );
}
