import { useState, type ReactNode } from 'react';
import { DataBlock } from '../../shared/ui/DataBlock';
import { KeyValues } from '../../shared/ui/KeyValues';
import { FieldValue } from '../../shared/format/field-value';
import { Tabs } from '../../shared/ui/Tabs';
import { PPPReadingAge } from '../pppoe/ppp-reading-age';
import { APDisconnections } from './ap-disconnections';
import { APAccessList } from './ap-access-list';
import { RadioInterfaces } from './radio-equipment-tables';
import {
  RadioInterfacePowerDetails,
  RadioInterfacePower,
} from './radio-equipment-parts';
import { primaryRadioInterface } from './radio-table-format';
import type { RadioEquipmentState } from './radio-equipment-state';

const radioTabs = [
  'Configuração sem fio',
  'Desempenho',
  'Interfaces sem fio',
  'Listas de acesso',
];
const clientTabs = ['Conectados', 'Desconexões'];

function APWirelessConfiguration({ state }: { state: RadioEquipmentState }) {
  const reading = state.reading;
  const radio = primaryRadioInterface(reading?.interfaces || []);
  const missing = <FieldValue reason="Não informado nesta leitura do rádio" />;
  return (
    <DataBlock
      title={
        radio ? `Configuração sem fio (${radio.name})` : 'Configuração sem fio'
      }
      source="SSH"
      age={<PPPReadingAge at={reading?.observed_at} />}
      data={
        !reading
          ? { state: 'loading' }
          : {
              state: 'ready',
              content: (
                <>
                  <KeyValues
                    rows={[
                      ['Modo', reading.mode],
                      ['SSID', radio?.ssid],
                      ['Banda', radio?.band],
                      [
                        'Frequência / largura',
                        [radio?.channel, radio?.configured_width]
                          .filter(Boolean)
                          .join(' · ') || undefined,
                      ],
                      ['Protocolo', reading.wireless_protocol],
                      ['País', missing],
                      [
                        'Potência TX',
                        radio && <RadioInterfacePower iface={radio} />,
                      ],
                      ['Segurança', missing],
                      ['Distância', missing],
                      ['Máximo de clientes', missing],
                      ['WDS', missing],
                    ]}
                  />
                  <RadioInterfacePowerDetails iface={radio} hideWhenMissing />
                </>
              ),
            }
      }
    />
  );
}

function subContent(
  state: RadioEquipmentState,
  selected: string,
  body: ReactNode,
) {
  switch (selected) {
    case 'Desconexões':
      return <APDisconnections state={state} />;
    case 'Listas de acesso':
      return <APAccessList state={state} />;
    case 'Configuração sem fio':
      return state.reading ? <APWirelessConfiguration state={state} /> : body;
    case 'Interfaces sem fio':
      return state.reading ? (
        <DataBlock
          title="Interfaces sem fio"
          source="SSH"
          data={{
            state: 'ready',
            content: (
              <RadioInterfaces state={{ ...state, reading: state.reading }} />
            ),
          }}
        />
      ) : (
        body
      );
    default:
      return body;
  }
}

export function APSubTabs({
  state,
  subTab,
  onSubTab,
  body,
  action,
  tab,
}: {
  state: RadioEquipmentState;
  subTab?: string;
  onSubTab?: (tab: string) => void;
  body: ReactNode;
  action: ReactNode;
  tab: 'Clientes' | 'Rádio';
}) {
  const [local, setLocal] = useState('');
  const tabs = tab === 'Clientes' ? clientTabs : radioTabs;
  const candidate = (onSubTab ? subTab : local) || '';
  const selected = tabs.includes(candidate) ? candidate : tabs[0];
  return (
    <>
      <Tabs
        sub
        label={`${tab} do AP`}
        items={tabs.map((label) => [label, label])}
        value={selected}
        onChange={onSubTab || setLocal}
      />
      {selected === 'Configuração sem fio' && state.reading && action}
      {subContent(state, selected, body)}
    </>
  );
}
