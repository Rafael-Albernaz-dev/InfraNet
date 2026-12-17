import { DataBlock } from '../../shared/ui/DataBlock';
import { KeyValues } from '../../shared/ui/KeyValues';
import { FieldValue } from '../../shared/format/field-value';
import { readingAge } from '../equipment/equipment-reading-format';
import { PPPoEReadPanel } from './pppoe-diagnostics';
import { SessionQualityBlock } from './pppoe-session-quality';
import type { PPPoESessionDetailProps } from './pppoe-session-props';
import { SessionPlanBlock } from './pppoe-session-summary-blocks';
import { SessionTimeline } from './session-timeline-table';

export function SessionConnections(
  p: PPPoESessionDetailProps & { beforePing: () => Promise<void> },
) {
  return (
    <>
      <SessionQualityBlock {...p} observation={p.current.observation_id} />
      <div className="sp10" />
      <SessionTimeline
        profile={p.profile}
        activation={p.activation}
        device={p.device}
        login={p.selected.login}
      />
    </>
  );
}

export function SessionRegistration(p: PPPoESessionDetailProps) {
  const { selected, profile, activation, device, current, disabled } = p;
  return (
    <>
      <div className="grid chart-grid">
        <SessionPlanBlock
          source={{ profile, activation, device: device.id }}
          selected={selected}
          current={current}
          fastTrack={p.fastTrack}
          registration
        />
        <DataBlock
          title="Endereços"
          source={`SSH (${device.name})`}
          age={readingAge(current.provenance.ended_at)}
          data={{
            state: 'ready',
            content: (
              <KeyValues
                rows={[
                  ['IP', selected.address || '—'],
                  [
                    'Prefixo IPv6 (delegado)',
                    <FieldValue
                      value={selected.context?.delegated_prefix}
                      reason="Sem prefixo IPv6 delegado"
                    />,
                  ],
                  ['Caller ID', selected.caller_id || '—'],
                  ['Interface', selected.context?.interface || '—'],
                  ['MTU', selected.mtu ?? '—'],
                  ['Session ID', selected.session_id || '—'],
                ]}
              />
            ),
          }}
        />
      </div>
      <div className="sp10" />
      <PPPoEReadPanel
        profile={profile}
        activation={activation}
        device={device}
        observation={current.observation_id}
        rows={[]}
        logRow={selected.row_id}
        evidence="secret"
        panel
        blocked={disabled || selected.state === 'OFFLINE'}
      />
    </>
  );
}
