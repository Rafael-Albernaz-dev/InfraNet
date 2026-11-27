// Normaliza os modelos gerados pelo Wails v3 (enums tipados e ponteiros/slices anuláveis)
// para o contrato estável consumido pelas telas, mantendo o frontend fora de platform/wails inalterado.
export type WailsCompat<T> = T extends string
  ? string
  : T extends (infer U)[]
    ? WailsCompat<U>[]
    : T extends object
      ? { [K in keyof T]: WailsCompat<Exclude<T[K], null>> }
      : T;
