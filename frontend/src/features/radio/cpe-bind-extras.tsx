import { useState } from 'react';
import {
  equipmentAPI,
  equipmentMessage,
  type Credential,
  type CredentialInput,
} from '../equipment/equipment-api';
import type { CPEBindStage } from '../equipment/radio-api';
import { CredentialFormFields } from '../equipment/equipment-credential-fields';
import { useCredentialDraft } from '../equipment/use-credential-draft';
import { Button } from '../../shared/ui/Button';
import { Dialog } from '../../shared/ui/Dialog';
import { KeyValues } from '../../shared/ui/KeyValues';
import {
  BIND_STEP_LABELS,
  BIND_STEP_ORDER,
  type CPEBindFailureKind,
} from './cpe-bind-job';
import type { CPEBindTarget } from './cpe-bind-target';

const HOW_TO_CHECK: Record<CPEBindFailureKind, string> = {
  senha:
    'Entre na web da antena com essa credencial. Na Intelbras WOM, a senha ' +
    'do SSH é separada da senha web. Se a senha mudou, crie uma credencial ' +
    'nova aqui mesmo no diálogo.',
  firmware:
    'Nada a fazer na antena. Dá para vincular sem entrar (pelo MAC visto no ' +
    'AP): a CPE fica sem leitura até o InfraNet suportar este firmware.',
  prazo:
    'Confira o endereço de gerência e se a rede ou VPN alcança a porta SSH. ' +
    'Na Intelbras WOM, confira Sistema › Gerenciamento de Acesso › ' +
    'Gerenciamento via Terminal (SSH2).',
  mac:
    'Confira se o IP da sessão ainda é deste cliente (ele pode ter ' +
    'reconectado) e se a antena certa está nesse IP. Nada foi gravado.',
  other:
    'Confira o acesso de gerência da antena e tente novamente. Nada foi ' +
    'gravado no InfraNet.',
};

export function InlineNewCredential(p: {
  profile: string;
  activation: string;
  disabled: boolean;
  onCancel: () => void;
  onCreated: (credential: Credential) => void;
}) {
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const save = async (draft: CredentialInput) => {
    setSaving(true);
    setError('');
    try {
      const res = await equipmentAPI.putCredential(
        p.profile,
        p.activation,
        draft,
      );
      if (res.code === 'OK') {
        const created: Credential = res.data?.credential || {
          id: draft.id,
          alias: draft.alias,
          user: draft.user,
          revision: 1,
          links: 0,
        };
        p.onCreated(created);
        return res;
      }
      setError(equipmentMessage(res.code));
      return res;
    } catch {
      setError(equipmentMessage('SERVICE_UNAVAILABLE'));
      return undefined;
    } finally {
      setSaving(false);
    }
  };
  const form = useCredentialDraft({ disabled: p.disabled || saving, save });
  return (
    <fieldset className="inline-cred">
      <legend>Nova credencial</legend>
      <CredentialFormFields
        draft={form.draft}
        setDraft={form.setDraft}
        disabled={p.disabled || saving}
        attrs={form.validation.attrs}
        message={form.validation.message}
      />
      <p
        className="muted"
        title="Salva no cofre da empresa. A senha não será exibida novamente."
      >
        Na WOM, use a senha do SSH.
      </p>
      {error && <p role="alert">{error}</p>}
      <div className="actions">
        <Button disabled={saving} onClick={p.onCancel}>
          Cancelar
        </Button>
        <Button
          kind="primary"
          disabled={p.disabled || saving}
          onClick={() => form.submit(false)}
        >
          {saving ? 'Salvando…' : 'Salvar no cofre e usar'}
        </Button>
      </div>
    </fieldset>
  );
}

export function BindWhyFailedDialog(p: {
  target: CPEBindTarget;
  stage?: CPEBindStage;
  error: string;
  kind: CPEBindFailureKind;
  back: () => void;
}) {
  const stage = p.stage;
  const index = stage ? BIND_STEP_ORDER.indexOf(stage) : -1;
  const done = BIND_STEP_ORDER.slice(0, Math.max(0, index));
  const skipped = BIND_STEP_ORDER.slice(index + 1);
  const label = p.target.login || p.target.mac;
  return (
    <Dialog
      title={`Por que o vínculo de ${label} falhou`}
      close={p.back}
      portal
      showClose={false}
    >
      <KeyValues
        rows={[
          [
            'Onde parou',
            stage
              ? `Etapa ${index + 1} de ${BIND_STEP_ORDER.length} · ${BIND_STEP_LABELS[stage]}`
              : 'Antes de começar · conferência do cadastro',
          ],
          ['O que aconteceu', p.error],
          [
            'Já conferido',
            done.length ? (
              <div>
                {done.map((step) => (
                  <div key={step}>✓ {BIND_STEP_LABELS[step]}</div>
                ))}
              </div>
            ) : (
              'Nenhuma etapa concluída'
            ),
          ],
          [
            'Não executado',
            skipped.length ? (
              <div>
                {skipped.map((step) => (
                  <div key={step}>{BIND_STEP_LABELS[step]}</div>
                ))}
              </div>
            ) : (
              'Nenhuma'
            ),
          ],
          [
            'Gravado',
            'Nada. O vínculo só é salvo na última etapa; nada mudou na antena.',
          ],
        ]}
      />
      <h3>Como conferir</h3>
      <p>{HOW_TO_CHECK[p.kind]}</p>
      <div className="actions bind-dialog-actions">
        <Button kind="primary" onClick={p.back}>
          Voltar ao vínculo
        </Button>
      </div>
    </Dialog>
  );
}
