import { Field } from '../../../shared/ui/Field';
import type { Policy } from '../../../platform/wails/pulse-policy';

import {
  fieldDefinitions,
  fieldError,
  type PolicyDraft,
} from './policy-values';

export function PolicyFields(p: {
  values: PolicyDraft;
  change: (values: PolicyDraft) => void;
  disabled?: boolean;
  inherited?: Policy;
  company?: boolean;
}) {
  return (
    <div className="pulse-policy-fields">
      {fieldDefinitions.map(({ key, label, unit, min, max }) => (
        <div className="pulse-policy-field" key={key}>
          <Field
            label={label}
            layout="form"
            aria-label={p.company ? `${label} (padrão da empresa)` : label}
            type="number"
            inputMode="numeric"
            min={min}
            max={max}
            value={p.values[key]}
            placeholder={p.inherited && `herda: ${p.inherited[key]}`}
            aria-invalid={Boolean(fieldError(key, p.values[key], !!p.company))}
            disabled={p.disabled}
            onChange={(event) =>
              p.change({ ...p.values, [key]: event.target.value })
            }
          >
            <span className="pulse-policy-unit">{unit}</span>
          </Field>
        </div>
      ))}
    </div>
  );
}
