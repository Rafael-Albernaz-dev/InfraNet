import { useCallback, useEffect, useRef, useState } from 'react';
import type {
  DeviceContextTarget,
  NavContextTarget,
  SessionContextTarget,
} from '../shared/workspace-context';
import { equipmentAPI, workspaceAPI } from '../platform/wails/presentation';
import { readEquipmentCounters } from '../features/equipment/equipment-counters';
import {
  WorkspaceOverlays,
  type WorkspaceDialogState,
  type WorkspaceMenuState,
} from './workspace-overlays';
import { formatWorkspaceRoute } from './workspace-route';

type ControllerInput = {
  profile: string;
  activation: string;
  connected: boolean;
  authenticated: boolean;
  isSecondaryWindow: boolean;
  openRoute: (route: string) => void;
  openInNewTab: (route: string, label?: string, foreground?: boolean) => void;
  onMutated: () => void;
  onEditDevice: (id: string) => void;
  doc?: Document;
};

function useTrashedCountPoll(p: ControllerInput) {
  const [trashedCount, setTrashedCount] = useState(0);
  useEffect(() => {
    if (p.isSecondaryWindow || !p.authenticated || !p.connected || !p.profile)
      return;
    const doc = p.doc;
    let alive = true;
    let pending = false;
    const poll = async () => {
      if (pending || doc?.hidden) return;
      pending = true;
      try {
        const res = await readEquipmentCounters(p.profile, p.activation);
        if (
          alive &&
          res.code === 'OK' &&
          res.profile_id === p.profile &&
          res.activation_id === p.activation
        ) {
          setTrashedCount(res.data?.trashed_count ?? 0);
        }
      } catch {
        // Ignore transient poll errors.
      } finally {
        pending = false;
      }
    };
    const initial = setTimeout(() => void poll(), 0);
    const id = setInterval(() => void poll(), 10_000);
    const onVis = () => {
      if (!doc?.hidden) void poll();
    };
    doc?.addEventListener('visibilitychange', onVis);
    return () => {
      alive = false;
      clearTimeout(initial);
      clearInterval(id);
      doc?.removeEventListener('visibilitychange', onVis);
    };
  }, [
    p.isSecondaryWindow,
    p.authenticated,
    p.connected,
    p.profile,
    p.activation,
    p.doc,
  ]);
  return { trashedCount, setTrashedCount };
}

function createDialogMutations(
  p: ControllerInput,
  runBusy: <T>(fn: () => Promise<T>) => Promise<T>,
  setNotice: (m: string) => void,
  setTrashedCount: React.Dispatch<React.SetStateAction<number>>,
) {
  const saveNote = (d: DeviceContextTarget, note: string) =>
    runBusy(async () => {
      const res = await equipmentAPI.setNote(
        p.profile,
        p.activation,
        d.id,
        crypto.randomUUID(),
        d.revision,
        note,
      );
      if (res.code !== 'OK') {
        return res.code === 'INVALID_REQUEST'
          ? 'A observação deve ter no máximo 500 caracteres.'
          : `Não foi possível salvar (${res.code}).`;
      }
      setNotice(`Observação de ${d.name} salva.`);
      p.onMutated();
      return null;
    });

  const startMaint = (d: DeviceContextTarget, until: string, reason: string) =>
    runBusy(async () => {
      const res = await equipmentAPI.startMaintenance(p.profile, p.activation, {
        id: d.id,
        operation_id: crypto.randomUUID(),
        revision: d.revision,
        until,
        reason,
      });
      if (res.code !== 'OK')
        return `Não foi possível iniciar manutenção (${res.code}).`;
      setNotice(`${d.name} em manutenção.`);
      p.onMutated();
      return null;
    });

  const confirmTrash = (d: DeviceContextTarget) =>
    runBusy(async () => {
      const res = await equipmentAPI.trash(
        p.profile,
        p.activation,
        d.id,
        crypto.randomUUID(),
        d.revision,
      );
      if (res.code !== 'OK') return `Não foi possível excluir (${res.code}).`;
      setNotice(`${d.name} foi para a Lixeira.`);
      setTrashedCount((n) => n + 1);
      p.onMutated();
      return null;
    });

  return { saveNote, startMaint, confirmTrash };
}

function useDeviceMutations(
  p: ControllerInput,
  setNotice: (m: string) => void,
  setTrashedCount: React.Dispatch<React.SetStateAction<number>>,
) {
  const [busy, setBusy] = useState(false);
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const runBusy = useCallback(async <T,>(fn: () => Promise<T>): Promise<T> => {
    setBusy(true);
    try {
      return await fn();
    } finally {
      if (mounted.current) setBusy(false);
    }
  }, []);

  const toggleActive = useCallback(
    (d: DeviceContextTarget) => {
      if (busy) return;
      void runBusy(async () => {
        const res = await equipmentAPI.active(
          p.profile,
          p.activation,
          d.id,
          crypto.randomUUID(),
          d.revision,
          !d.active,
        );
        if (res.code === 'OK') {
          setNotice(
            !d.active
              ? `${d.name} ativado: a coleta volta na próxima ronda.`
              : `${d.name} inativado: a coleta parou e o histórico fica.`,
          );
          p.onMutated();
        } else setNotice(`Não foi possível alterar ${d.name} (${res.code}).`);
      });
    },
    [busy, runBusy, p, setNotice],
  );

  const endMaintenance = useCallback(
    (d: DeviceContextTarget) => {
      if (busy) return;
      void runBusy(async () => {
        const res = await equipmentAPI.endMaintenance(
          p.profile,
          p.activation,
          d.id,
          crypto.randomUUID(),
          d.revision,
        );
        if (res.code === 'OK') {
          setNotice(`Manutenção de ${d.name} encerrada.`);
          p.onMutated();
        } else setNotice(`Não foi possível encerrar manutenção (${res.code}).`);
      });
    },
    [busy, runBusy, p, setNotice],
  );

  return {
    busy,
    toggleActive,
    endMaintenance,
    ...createDialogMutations(p, runBusy, setNotice, setTrashedCount),
  };
}

export function useWorkspaceController(p: ControllerInput) {
  const [menu, setMenu] = useState<WorkspaceMenuState | null>(null);
  const [dialog, setDialog] = useState<WorkspaceDialogState | null>(null);
  const [notice, setNotice] = useState('');
  const { trashedCount, setTrashedCount } = useTrashedCountPoll(p);
  const mut = useDeviceMutations(p, setNotice, setTrashedCount);

  const openInNewWindow = useCallback(async (route: string) => {
    try {
      const code = await workspaceAPI.openWindow(route);
      if (code === 'WINDOW_LIMIT') setDialog({ kind: 'window-limit' });
      else if (code !== 'OK') setNotice('Não foi possível abrir nova janela.');
    } catch {
      setNotice('Não foi possível abrir nova janela.');
    }
  }, []);

  const openAI = useCallback(
    (aiScope = '') => {
      void openInNewWindow(formatWorkspaceRoute({ route: 'ai', aiScope }));
    },
    [openInNewWindow],
  );

  const renderOverlays = () => (
    <WorkspaceOverlays
      menu={menu}
      dialog={dialog}
      busy={mut.busy}
      closeMenu={() => setMenu(null)}
      closeDialog={() => setDialog(null)}
      saveNote={mut.saveNote}
      startMaint={mut.startMaint}
      confirmTrash={mut.confirmTrash}
      handlers={{
        openRoute: p.openRoute,
        openInNewTab: p.openInNewTab,
        openInNewWindow: (r) => void openInNewWindow(r),
        openAI,
        onEditDevice: p.onEditDevice,
        toggleActive: mut.toggleActive,
        endMaintenance: mut.endMaintenance,
        setDialog,
        setNotice,
      }}
    />
  );

  return {
    openInNewWindow,
    openAI,
    openDeviceContextMenu: useCallback(
      (target: DeviceContextTarget, x: number, y: number) =>
        setMenu({ kind: 'device', target, x, y }),
      [],
    ),
    openSessionContextMenu: useCallback(
      (
        target: SessionContextTarget,
        x: number,
        y: number,
        onPing?: () => void,
      ) => setMenu({ kind: 'session', target, x, y, onPing }),
      [],
    ),
    openNavContextMenu: useCallback(
      (target: NavContextTarget, x: number, y: number) =>
        setMenu({ kind: 'nav', target, x, y }),
      [],
    ),
    trashedCount,
    setTrashedCount,
    notice,
    renderOverlays,
  };
}
