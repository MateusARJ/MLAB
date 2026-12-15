import { CreateRoomResponse, RoomJoinPolicyResponse, RoomLinkResponse } from '@mlab/types';
import { getStoredToken } from './auth';

const API_BASE_URL = 'http://localhost:8080';

export async function createRoom(title: string, professorName?: string): Promise<CreateRoomResponse> {
  const token = getStoredToken();
  const profName = professorName || (typeof sessionStorage !== 'undefined' ? sessionStorage.getItem('professor_name') : null) || undefined;
  const response = await fetch(`${API_BASE_URL}/rooms`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'Authorization': `Bearer ${token}`,
    },
    body: JSON.stringify({ title, professor_name: profName }),
  });

  if (!response.ok) {
    const err = await response.json().catch(() => ({ message: 'Erro ao criar sala' }));
    throw new Error(err.message || 'Falha ao criar sala');
  }

  return response.json();
}

export async function getRoomLink(roomID: string): Promise<RoomLinkResponse> {
  const token = getStoredToken();
  const response = await fetch(`${API_BASE_URL}/rooms/${roomID}/link`, {
    headers: {
      'Authorization': `Bearer ${token}`,
    },
  });

  if (!response.ok) {
    throw new Error('Falha ao obter link da sala');
  }

  return response.json();
}

/**
 * Liga ou desliga a entrada sem matrícula na sala (PUT /rooms/{id}/join-policy — ADR 0016, 062/RF-6202).
 * `studentIdRequired = false` libera o aluno a entrar só com o nome.
 */
export async function setJoinPolicy(roomID: string, studentIdRequired: boolean): Promise<RoomJoinPolicyResponse> {
  const token = getStoredToken();
  const response = await fetch(`${API_BASE_URL}/rooms/${roomID}/join-policy`, {
    method: 'PUT',
    headers: {
      'Content-Type': 'application/json',
      'Authorization': `Bearer ${token}`,
    },
    body: JSON.stringify({ student_id_required: studentIdRequired }),
  });

  if (!response.ok) {
    throw new Error(`Falha ao alterar a entrada da sala (${response.status})`);
  }

  return response.json();
}

export async function closeRoom(roomID: string): Promise<void> {
  const token = getStoredToken();
  await fetch(`${API_BASE_URL}/rooms/${roomID}/close`, {
    method: 'POST',
    headers: {
      'Authorization': `Bearer ${token}`,
    },
  });
}
