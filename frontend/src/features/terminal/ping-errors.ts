export function pingError(code: string) {
  switch (code) {
    case 'COLLECTOR_UNAVAILABLE':
      return 'Coletor sem resposta.';
    case 'COLLECTOR_RELAY_LIMIT':
      return 'O coletor recusou a conexão porque atingiu o limite.';
    case 'DEADLINE_EXCEEDED':
      return 'O prazo para executar o ping se esgotou.';
    case 'PING_NO_SAMPLES':
      return 'O ping terminou sem medições.';
    case 'BUSY':
      return 'Já há um ping em andamento.';
    case 'PING_CONTEXT_UNAVAILABLE':
      return 'O concentrador não informou o contexto necessário para o ping.';
    case 'PING_SESSION_CHANGED':
      return 'A sessão mudou. Abra a ficha novamente antes de repetir o ping.';
    default:
      return 'Não foi possível executar o ping.';
  }
}
