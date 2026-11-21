// uPlot initializes its number formatter during import. WebKit can report
// the POSIX locale as "C", which Intl does not accept as a language tag.
try {
  Intl.getCanonicalLocales(navigator.language);
} catch {
  Object.defineProperties(navigator, {
    language: { value: 'pt-BR', configurable: true },
    languages: { value: Object.freeze(['pt-BR']), configurable: true },
  });
}

export {};
