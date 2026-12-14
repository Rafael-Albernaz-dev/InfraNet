import { BlockSection } from '../../../shared/ui/BlockSection';
import { useState, type ReactNode } from 'react';
import { collectorAPI } from '../../../platform/wails/collector';
import { Button } from '../../../shared/ui/Button';
import { KeyValues } from '../../../shared/ui/KeyValues';
import { collectorClock, useCollector } from './collector-context';
import { useCollectorJourney } from './collector-journey-context';
import { CollectorUsers } from './collector-users';

export function CollectorSettings(p: { healthCard?: ReactNode }) {
  const { status, technician } = useCollector();
  return (
    <>
      <CollectorCard />
      {p.healthCard}
      {status.selected && !technician && <CollectorUsers />}
    </>
  );
}

export function CollectorCard() {
  const { status, technician, account, update } = useCollector();
  const journey = useCollectorJourney();
  const [busy, setBusy] = useState(false);
  const [feedback, setFeedback] = useState('');
  const test = async () => {
    setBusy(true);
    setFeedback('');
    try {
      const result = await collectorAPI.test(status.host);
      if (result.code === 'OK') update(result);
      setFeedback(
        result.connected
          ? 'Conectado ao coletor.'
          : 'Sem resposta. Confira a VPN.',
      );
    } catch {
      setFeedback('Não foi possível testar a conexão.');
    } finally {
      setBusy(false);
    }
  };
  return (
    <BlockSection title="Coletor desta empresa" className="collector-settings">
      <p className="muted">
        Quem lê os equipamentos o tempo todo e guarda o histórico que o MCP e a
        IA consultam.
      </p>
      <KeyValues
        rows={[
          ['Servidor', status.selected ? status.host : 'Neste computador'],
          ['Identidade', status.fingerprint || '—'],
          [
            'Situação',
            status.selected ? (
              <CollectorConnection
                connected={status.connected}
                lastResponse={status.last_response}
                age={status.collection_age}
              />
            ) : (
              'Conta local'
            ),
          ],
          [
            'Entrou como',
            account + (technician ? ' · Técnico' : ' · Administrador'),
          ],
          [
            'Este computador',
            status.selected
              ? status.machine_name || 'Registrado com chave própria'
              : 'Coleta enquanto estiver ligado',
          ],
          ['Versão do serviço', <CollectorVersion />],
          ['Outras empresas neste coletor', status.other_companies ?? '—'],
          [
            'Equipamentos coletados',
            status.selected ? status.equipment_count : '—',
          ],
          [
            'Cofre',
            status.selected ? 'Próprio do servidor' : 'Cofre deste computador',
          ],
        ]}
      />
      <div className="actions">
        {status.selected && (
          <Button disabled={busy} onClick={() => void test()}>
            Testar conexão
          </Button>
        )}
        {!status.selected && !technician && journey && (
          <Button kind="primary" onClick={() => journey.open('migrate')}>
            Levar para um servidor
          </Button>
        )}
      </div>
      {feedback && <p role="status">{feedback}</p>}
    </BlockSection>
  );
}

function CollectorConnection(p: {
  connected: boolean;
  lastResponse: string;
  age: number;
}) {
  if (!p.connected)
    return (
      <span className="st-off">
        Sem resposta desde {collectorClock(p.lastResponse)}
      </span>
    );
  return (
    <>
      <span className="st-on">Conectado</span>
      {p.age >= 0 && ` · última coleta há ${p.age} s`}
    </>
  );
}

function CollectorVersion() {
  const { status, technician } = useCollector();
  const journey = useCollectorJourney();
  return (
    <>
      {status.version || '—'}
      {status.update_available && !technician && journey && (
        <Button onClick={() => journey.open('update')}>
          Atualizar coletor
        </Button>
      )}
    </>
  );
}
