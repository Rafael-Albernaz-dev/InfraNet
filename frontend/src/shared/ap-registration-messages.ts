export const apRegistrationMessages: Record<string, string> = {
  AP_REGISTRATION_TIMEOUT:
    'O AP não respondeu à leitura da Registration (tempo esgotado).',
  AP_REGISTRATION_UNREACHABLE:
    'A leitura do AP tem mais de 5 min e a nova não chegou: conexão SSH indisponível.',
  AP_REGISTRATION_AUTH_FAILED:
    'A leitura do AP tem mais de 5 min e a nova não chegou: acesso SSH recusado.',
  AP_REGISTRATION_FAILED:
    'A leitura do AP tem mais de 5 min e a nova não chegou: Registration incompleta ou incompatível.',
  AP_REGISTRATION_STATION_MODE:
    'Este rádio está em modo estação: ele se liga a outro AP e não tem clientes próprios. CPU, log e interfaces continuam sendo lidos.',
};
