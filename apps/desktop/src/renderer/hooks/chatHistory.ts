import type { ChatMessagePayload, Role } from '@mlab/types';

/**
 * Mensagem do chat na tela. `from_history` marca as privadas do primeiro carregamento, que não contam como não lidas
 * (066/RF-6609).
 */
export type ChatMessage = ChatMessagePayload & { id?: string; sender_role?: Role; from_history?: boolean };

const idOf = (m: ChatMessage) => m.message_id || m.id;

/** `chat-history`: troca só as públicas; as privadas continuam (066/RF-6606). */
export function replacePublicHistory<T extends ChatMessage>(prev: T[], history: T[]): T[] {
  return [...history, ...prev.filter((m) => m.is_private === true)];
}

/**
 * `private-chat-history`: une às privadas já exibidas, sem duplicar (066/RF-6606). No primeiro carregamento as
 * mensagens entram como lidas; numa reconexão, as que chegaram durante a queda contam como não lidas (RF-6609).
 */
export function mergePrivateHistory<T extends ChatMessage>(prev: T[], history: T[], firstLoad: boolean): T[] {
  const known = new Map(prev.filter((m) => m.is_private === true).map((m) => [idOf(m), m]));
  const incoming = history.map((m) => {
    const old = known.get(idOf(m));
    known.delete(idOf(m));
    return { ...m, from_history: old ? old.from_history : firstLoad };
  });
  return [...prev.filter((m) => m.is_private !== true), ...known.values(), ...incoming];
}

/** Privadas recebidas de quem está do outro lado (`from`), fora do primeiro histórico (066/RF-6607, RF-6609). */
export function countReceivedPrivate(messages: ChatMessage[], from: Role): number {
  return messages.filter((m) => m.is_private === true && (m.role || m.sender_role) === from && !m.from_history).length;
}

/** Mensagens que podem contar no contador geral do chat (066/RF-6609). */
export function countNew(messages: ChatMessage[]): number {
  return messages.filter((m) => !m.from_history).length;
}
