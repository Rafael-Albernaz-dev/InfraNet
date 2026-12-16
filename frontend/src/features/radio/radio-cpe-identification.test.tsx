import { render, screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import { RadioCPEIdentification } from './radio-cpe-identification';
import { RadioFamilies } from '../equipment/radio-contract';
import type { RadioReading } from '../equipment/radio-api';
import type { Device } from '../equipment/equipment-api';

it('explains omitted WOM fields once and keeps the model visible', () => {
  render(
    <RadioCPEIdentification
      device={{ name: 'CPE', active: true, address: '192.0.2.1' } as Device}
      reading={
        { family: RadioFamilies.intelbrasWOM, model: 'WOM' } as RadioReading
      }
    />,
  );
  expect(screen.getByText('WOM')).toBeVisible();
  expect(screen.queryByText('Não informado nesta leitura')).toBeNull();
  expect(
    screen.getAllByTitle('Campo ausente na leitura da CPE').length,
  ).toBeGreaterThan(1);
  expect(screen.getByText('— Campo ausente na leitura da CPE')).toBeVisible();
});
