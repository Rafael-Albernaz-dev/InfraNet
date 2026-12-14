import { useState } from 'react';
import { Button } from '../../shared/ui/Button';
import { DataBlock, type DataState } from '../../shared/ui/DataBlock';
import { KeyValues } from '../../shared/ui/KeyValues';
import type { APConcentrator, InterfaceAPs } from '../equipment/radio-api';
import type { RadioEquipmentState } from './radio-equipment-state';
import { bindingsForAP } from './ap-interface-bindings';
import { APConcentratorDialog } from './ap-concentrator-dialog';

export function RadioAPPPP({ state }: { state: RadioEquipmentState }) {
  const [dialogDoc, setDialogDoc] = useState<Document>();
  const { device, apBindings, radio } = state;
  const view = apBindings.view;
  const bindings = bindingsForAP(view?.data?.interface_aps || [], device.id);
  const observed = radio.view?.ap_concentrators || [];
  let data: DataState = {
    state: 'ready',
    content: <APPPPContent bindings={bindings} observed={observed} />,
  };
  if (!view) data = { state: 'loading' };
  else if (view.code !== 'OK')
    data = {
      state: 'failed',
      reason: 'Falhou a leitura local',
      technical: view.code,
      retry: apBindings.status.retry,
    };
  return (
    <>
      <DataBlock
        title="Ligado ao PPPoE"
        source="cadastro local"
        note={
          bindings.length
            ? 'Clientes destas interfaces procuram a CPE neste AP.'
            : undefined
        }
        actions={
          data.state === 'ready' && (
            <Button
              disabled={state.blocked}
              onClick={(event) =>
                setDialogDoc(event.currentTarget.ownerDocument)
              }
            >
              {bindings.length ? 'Ligar outra VLAN' : 'Ligar a um concentrador'}
            </Button>
          )
        }
        data={data}
        readStatus={apBindings.status}
      />
      {dialogDoc && (
        <APConcentratorDialog
          state={state}
          doc={dialogDoc}
          close={() => setDialogDoc(undefined)}
        />
      )}
    </>
  );
}

function APPPPContent({
  bindings,
  observed,
}: {
  bindings: InterfaceAPs[];
  observed: APConcentrator[];
}) {
  if (bindings.length)
    return (
      <KeyValues
        rows={bindings.map((row) => [
          row.concentrator_name || row.concentrator_id,
          (row.service || 'Não informado nesta leitura') +
            ' · ' +
            row.interface,
        ])}
      />
    );
  return (
    <>
      {observed.length > 0 && (
        <KeyValues
          rows={observed.map((row) => [
            row.name,
            `${row.linked_sessions} com vínculo confirmado`,
          ])}
        />
      )}
      <p>
        {observed.length
          ? 'Nenhuma VLAN mapeada para este AP.'
          : 'Nenhuma interface ligada a este AP.'}
      </p>
    </>
  );
}
