import type { AIBindingInput, AIEffort } from '../../platform/wails/aidiag';
import { Select } from '../../shared/ui/Select';

import { effortLabels, models } from './ai-options';

export function AIOptions({
  value,
  onChange,
  disabled,
  effortLabel = 'Esforço',
}: {
  value: AIBindingInput;
  onChange: (value: AIBindingInput) => void;
  disabled?: boolean;
  effortLabel?: string;
}) {
  const choices = models[value.provider] || [];
  return (
    <>
      <label>
        Modelo{' '}
        <Select
          value={value.model}
          disabled={disabled}
          onChange={(event) =>
            onChange({ ...value, model: event.target.value })
          }
        >
          {!choices.some((model) => model.id === value.model) && (
            <option value={value.model}>{value.model}</option>
          )}
          {choices.map((model) => (
            <option key={model.id} value={model.id}>
              {model.name}
            </option>
          ))}
        </Select>
      </label>
      <label>
        {effortLabel}{' '}
        <Select
          value={value.effort}
          disabled={disabled}
          onChange={(event) =>
            onChange({ ...value, effort: event.target.value as AIEffort })
          }
        >
          {Object.entries(effortLabels).map(([id, label]) => (
            <option key={id} value={id}>
              {label}
            </option>
          ))}
        </Select>
      </label>
    </>
  );
}
