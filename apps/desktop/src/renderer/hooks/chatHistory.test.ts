import { describe, expect, it } from 'vitest';
import { countNew, countReceivedPrivate, mergePrivateHistory, replacePublicHistory, type ChatMessage } from './chatHistory';

const msg = (id: string, role: 'aluno' | 'professor', is_private: boolean): ChatMessage => ({
  message_id: id,
  name: role,
  role,
  content: id,
  is_private,
});
const ids = (list: ChatMessage[]) => list.map((m) => m.message_id);

describe('chatHistory (066)', () => {
  it('chat-history troca só as públicas (RF-6606)', () => {
    const prev = [msg('velha', 'aluno', false), msg('p1', 'aluno', true)];
    expect(ids(replacePublicHistory(prev, [msg('nova', 'aluno', false)]))).toEqual(['nova', 'p1']);
  });

  it('une as privadas sem duplicar, mantém as públicas e atualiza a fixação (RF-6605, RF-6606)', () => {
    const prev = [msg('pub', 'aluno', false), msg('p1', 'aluno', true)];
    const next = mergePrivateHistory(prev, [{ ...msg('p1', 'aluno', true), pinned: true }, msg('p2', 'professor', true)], false);
    expect(ids(next)).toEqual(['pub', 'p1', 'p2']);
    expect(next[1].pinned).toBe(true);
  });

  it('histórico vazio não apaga o que já está na tela', () => {
    expect(ids(mergePrivateHistory([msg('p1', 'aluno', true)], [], false))).toEqual(['p1']);
  });

  it('primeiro carregamento não conta; mensagem da queda conta; a própria não conta (RF-6607, RF-6609)', () => {
    let list = mergePrivateHistory([], [msg('p1', 'professor', true), msg('p2', 'aluno', true)], true);
    expect(countReceivedPrivate(list, 'professor')).toBe(0);
    expect(countNew(list)).toBe(0);

    list = mergePrivateHistory(list, [...list, msg('p3', 'professor', true), msg('p4', 'aluno', true)], false);
    expect(countReceivedPrivate(list, 'professor')).toBe(1);
    expect(countReceivedPrivate(list, 'aluno')).toBe(1);
    expect(countNew(list)).toBe(2);
  });
});
