import { createContext } from 'react';

export type DetailTrail = {
  title: string;
  parent: string;
  back: () => void;
};
export type DetailTitleValue = string | DetailTrail;

export const DetailTitle = createContext<(title: DetailTitleValue) => void>(
  () => {},
);
