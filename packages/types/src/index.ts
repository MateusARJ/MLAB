/**
 * @mlab/types
 * DTOs, enums e eventos WebSocket compartilhados entre apps/desktop e apps/web.
 * Fonte dos contratos: spec-kit/specs/<feature>/contracts/.
 */

// ── Roles ────────────────────────────────────────────────────────────────────

export type Role = 'professor' | 'aluno';

// ── Room ─────────────────────────────────────────────────────────────────────

export type RoomStatus = 'waiting' | 'publishing' | 'reconnecting' | 'closed';

export interface Room {
  id: string;
  slug: string;
  title?: string;
  professorName?: string;
  roomSlug?: string;
  professorSlug?: string;
  status: RoomStatus;
  ownerId: string;
  maxParticipants: number;
  createdAt: string;
  closedAt?: string;
}

export interface CreateRoomRequest {
  title?: string;
  professor_name?: string;
  max_participants?: number;
}

export interface CreateRoomResponse {
  room_id: string;
  slug: string;
  link: string;
  ip_link?: string;
  /** Link com o nome mDNS anunciado por este backend (mlab.local, mlab-2.local…); ausente sem anúncio. */
  mdns_link?: string;
  short_ip_link?: string;
  short_mdns_link?: string;
  status: RoomStatus;
  created_at: string;
  id?: string;
  join_url?: string;
}

export interface RoomLinkResponse {
  room_id: string;
  link: string;
  ip_link?: string;
  /** Nome mDNS anunciado no momento; pode mudar durante a sessão após conflito (012, RF-125). */
  mdns_link?: string;
  short_ip_link?: string;
  short_mdns_link?: string;
}

/** Resposta de GET /rooms/{id}/info (`001/contracts/room-api.md`). */
export interface RoomInfoResponse {
  room_id: string;
  slug: string;
  title: string;
  professor_name: string;
  status: RoomStatus;
  /** Se o join exige matrícula; `false` quando o professor libera a entrada sem matrícula (062, RF-6201). */
  student_id_required: boolean;
}

/** Payload de PUT /rooms/{id}/join-policy (062, RF-6202). */
export interface RoomJoinPolicyRequest {
  student_id_required: boolean;
}

/** Resposta de PUT /rooms/{id}/join-policy (062, RF-6202). */
export interface RoomJoinPolicyResponse {
  student_id_required: boolean;
}

// ── Participant ───────────────────────────────────────────────────────────────

export interface Participant {
  id: string;
  roomId: string;
  role: Role;
  name: string;
  studentId?: string; // obrigatório quando role === 'aluno'
  joinedAt: string;
  leftAt?: string;
  handRaised?: boolean;
  handRaisedAt?: string;
  hand_raised?: boolean;
  hand_raised_at?: string;
}

// ── ChatMessage ───────────────────────────────────────────────────────────────

export interface ChatMessage {
  id: string;
  roomId: string;
  participantId: string;
  name: string;
  role: Role;
  content: string;
  sentAt: string;
  pinned?: boolean;
}

// ── Auth ─────────────────────────────────────────────────────────────────────

/** Payload de POST /auth/session (o professor informa só o nome — ADR 0006). */
export interface SessionRequest {
  name: string;
}

/** Resposta de POST /auth/session (`contracts/auth.md`). */
export interface SessionResponse {
  token: string;
  expires_at?: string;
  name?: string;
}

/** Payload de POST /rooms/{id}/join (`001/contracts/room-api.md`). */
export type JoinRoomRequest = {
  name: string;
  /** Pode ser vazia só quando o info da sala traz `student_id_required: false` (062, RF-6204). */
  student_id: string;
};

export type JoinRoomResponse = {
  token: string;
  expires_at: string;
  participant_id: string;
  room_status: RoomStatus;
  room_id: string;
  ws_url: string;
  ice_servers: any[];
  professor_name?: string;
  room_title?: string;
};

// ── WebSocket Events (Signaling + Chat) ──────────────────────────────────────

export type WsMessageType =
  | 'join'
  | 'offer'
  | 'answer'
  | 'ice-candidate'
  | 'publish-request'
  | 'publish-approved'
  | 'subscribe-request'
  | 'session-state'
  | 'participant-joined'
  | 'participant-left'
  | 'room-closed'
  | 'chat-message'
  | 'private-chat-history'
  | 'pin-message'
  | 'chat-message-pinned'
  | 'ice-servers'
  | 'raise-hand'
  | 'lower-hand'
  | 'hand-updated'
  | 'chat-message-deleted'
  | 'chat-muted'
  | 'chat-paused'
  | 'moderator-notice'
  | 'publisher-renegotiate'
  | 'quality-report'
  | 'error';

export interface RaiseHandPayload {
  raised: boolean;
}

export interface LowerHandPayload {
  participantId?: string;
  participant_id?: string;
}

export interface HandUpdatedPayload {
  participantId?: string;
  participant_id?: string;
  name: string;
  studentId?: string;
  student_id?: string;
  raised: boolean;
  raisedAt?: string;
  raised_at?: string;
}

export interface WsMessage<T = unknown> {
  type: WsMessageType;
  payload: T;
}

export type SessionStatus = 'waiting' | 'publishing' | 'reconnecting' | 'closed';

export interface SessionStatePayload {
  status: SessionStatus;
  participantsCount?: number;
}

export interface ChatMessagePayload {
  messageId?: string;
  message_id?: string;
  participantId?: string;
  participant_id?: string;
  name: string;
  role: Role;
  studentId?: string;
  student_id?: string;
  content: string;
  isPrivate?: boolean;
  is_private?: boolean;
  targetId?: string;
  target_id?: string;
  sentAt?: string;
  sent_at?: string;
  pinned?: boolean;
  /** Mensagem apagada pelo painel de diagnóstico: o conteúdo chega vazio (058/RF-5824). */
  deleted?: boolean;
}

/** Servidor → cliente, ao conectar: a própria conversa (aluno) ou todas (professor); pode vir vazio (066/RF-6604). */
export interface PrivateChatHistoryPayload {
  messages: ChatMessagePayload[];
}

export interface PinMessagePayload {
  messageId?: string;
  message_id?: string;
  pinned: boolean;
  isPrivate?: boolean;
  is_private?: boolean;
  targetId?: string;
  target_id?: string;
}

export interface ChatMessagePinnedPayload {
  messageId?: string;
  message_id?: string;
  pinned: boolean;
  isPrivate?: boolean;
  is_private?: boolean;
  targetId?: string;
  target_id?: string;
}

// ── Moderação pelo painel de diagnóstico (058 — contracts/signaling-moderation.md) ─────────────────────────────

/** Close code do aluno removido ou banido pelo moderador: não reconecta (058/RF-5820, RF-5829). */
export const CLOSE_REMOVED_BY_MODERATOR = 4003;

/** Textos exibidos ao aluno e ao professor (058/C-5805). */
export const MODERATION_TEXT = {
  removed: 'Você foi removido pelo moderador da transmissão',
  deletedMessage: 'Mensagem apagada pelo moderador da transmissão',
  muted: 'Você está silenciado pelo moderador da transmissão',
  chatPaused: 'O chat está pausado pelo moderador da transmissão',
  noticeLabel: 'Aviso do moderador da transmissão',
  chatPausedForProfessor: 'O chat dos alunos está pausado',
} as const;

export interface ChatMessageDeletedPayload {
  message_id: string;
}

export interface ChatMutedPayload {
  muted: boolean;
  /** RFC 3339; ausente com muted = até a sala fechar. */
  until?: string;
}

export interface ChatPausedPayload {
  paused: boolean;
}

export interface ModeratorNoticePayload {
  /** Texto já sanitizado pelo servidor; vazio remove o aviso. */
  text: string;
}

// ── Mídia (059 — contracts/signaling-media.md) ────────────────────────────────────────────────────────────────

/** Aluno → servidor: assinatura; `ice_restart` pede ICE restart na mesma conexão de mídia (059/RF-5907). */
export interface SubscribeRequestPayload {
  publisher_id?: string;
  ice_restart?: boolean;
}

/** Servidor → professor: o vídeo não chegou à SFU; refazer a publicação (no máximo 2 por publicação). */
export interface PublisherRenegotiatePayload {
  attempt: number;
  /** Hoje sempre "no-video"; outros valores são tratados igual. */
  reason: string;
}

/**
 * Aluno → servidor, a cada 2 s com a mídia conectada (059/RF-5913): o que o navegador do aluno recebe e decodifica,
 * do `inbound-rtp` de vídeo. Inteiros não negativos; contadores acumulados desde o início da conexão de mídia. O
 * servidor descarta o relatório inteiro se algum campo faltar ou sair da faixa (C-5910).
 */
export interface QualityReportPayload {
  /** FPS decodificado, 0–120. */
  fps: number;
  frames_received: number;
  frames_decoded: number;
  frames_dropped: number;
  freeze_count: number;
  packets_lost: number;
  packets_received: number;
  /** Resolução recebida, 0–7680. */
  width: number;
  height: number;
}

// ── API do painel de diagnóstico (058 — contracts/ops-api.md) ─────────────────────────────────────────────────

export interface OpsRoom {
  room_id: string;
  title: string;
  professor_name: string;
  status: string;
  created_at: string;
  students_connected: number;
  locked: boolean;
  chat_paused: boolean;
  notice: string;
}

export interface OpsSubscriberMetrics {
  connection_state: string;
  rtt_ms: number;
  bitrate_kbps: number;
  packet_loss: number;
  jitter_ms: number;
  /** Camada de vídeo entregue ao aluno (059/RF-5914): "f", "h", "q", ou "" sem vídeo; sem simulcast, "f". */
  layer: string;
  /** Motivo da última troca de camada (bandwidth, loss, decode, freeze, stable, unavailable), ou "" antes da primeira. */
  layer_reason: string;
}

export interface OpsParticipant {
  participant_id: string;
  role: 'professor' | 'aluno';
  name: string;
  student_id: string;
  ip: string;
  user_agent: string;
  browser: string;
  os: string;
  connected_at: string;
  muted: boolean;
  muted_until: string;
  metrics: OpsSubscriberMetrics | null;
}

export interface OpsMessage {
  message_id: string;
  name: string;
  student_id: string;
  role: string;
  content: string;
  sent_at: string;
  pinned: boolean;
  deleted: boolean;
}

export interface OpsRoomDetail {
  room: OpsRoom;
  participants: OpsParticipant[];
  messages: OpsMessage[];
  bans: { student_ids: string[]; ips: string[] };
}

export type OpsAuditKind =
  | 'join' | 'connect' | 'disconnect' | 'refused' | 'kick' | 'ban' | 'unban' | 'mute' | 'unmute'
  | 'delete' | 'lock' | 'unlock' | 'pause' | 'resume' | 'notice';

export interface OpsAuditEvent {
  at: string;
  kind: OpsAuditKind;
  actor: 'aluno' | 'professor' | 'ops';
  name?: string;
  student_id?: string;
  ip?: string;
  detail?: string;
}

export interface OpsLogLine {
  seq: number;
  text: string;
}

export interface IceServer {
  urls: string[];
  username?: string;
  credential?: string;
}

export interface IceServersPayload {
  iceServers: IceServer[];
}

export interface ErrorPayload {
  code: string;
  message: string;
}

// ── Session Metrics ───────────────────────────────────────────────────────────

export interface SessionMetrics {
  fps?: number;
  bitrateKbps?: number;
  rttMs?: number;
  packetLossPct?: number;
  firstFrameAt?: string;
  transportState: 'connecting' | 'connected' | 'disconnected' | 'failed';
}

// ── Capture & Recording ──────────────────────────────────────────────────────

export type CaptureSourceType = 'screen' | 'window';

export interface CaptureSource {
  id: string;
  name: string;
  thumbnail: string;
  type: CaptureSourceType;
  /** display_id do Electron (somente telas) — usado para mapear o cursor no monitor correto */
  displayId?: string;
}

export interface CursorState {
  /** true = cursor deve aparecer para os alunos e na gravação */
  visible: boolean;
  /** Retângulo do cursor normalizado [0..1] relativo à fonte capturada; null = fora da fonte */
  rect: { x: number; y: number; w: number; h: number } | null;
  /** Limites em coordenadas DIP da tela da fonte capturada (monitor ou janela) */
  targetBounds?: { x: number; y: number; w: number; h: number } | null;
  /** true quando a janela principal do MLab está em foco ou sob o cursor */
  mlabFocused?: boolean;
}

export type RecordingFormat = 'webm';

export type RecordingStatus = 'idle' | 'recording' | 'paused' | 'stopped';

// ── Media Permissions ────────────────────────────────────────────────────────

export type MediaPermissionStatus = 'granted' | 'denied' | 'prompt' | 'not-determined' | 'unknown';

export interface SystemMediaPermissions {
  microphone: MediaPermissionStatus;
  screen: MediaPermissionStatus;
}

// ── Annotation & Spotlight Tools (PDF-style Editor + Lupa) ───────────────────

export type AnnotationTool = 'cursor' | 'pen' | 'highlighter' | 'arrow' | 'rect' | 'eraser';

export interface AnnotationPoint {
  x: number;
  y: number;
}

export interface AnnotationStroke {
  id: string;
  tool: 'pen' | 'highlighter' | 'arrow' | 'rect';
  color: string;
  size: number;
  points: AnnotationPoint[];
}

export interface SpotlightState {
  enabled: boolean;
  /** Coordenada X normalizada [0..1] do centro do foco */
  x: number;
  /** Coordenada Y normalizada [0..1] do centro do foco */
  y: number;
  /** Raio normalizado [0..1] em relação à menor dimensão do quadro */
  radius: number;
  /** Nível de ampliação dentro da lupa (1 = apenas foco luminoso, 1.5x ou 2x = lente de aumento) */
  zoom: 1 | 1.5 | 2;
  /** true quando o mouse está sendo movido diretamente sobre o visualizador do MLab */
  activeInViewer?: boolean;
}

export interface AnnotationOverlayState {
  strokes: AnnotationStroke[];
  activeStroke: AnnotationStroke | null;
  spotlight: SpotlightState;
  captureMode?: CaptureSourceType;
  externalOverlayActive?: boolean;
}

export type AnnotationShortcutCommand =
  | 'toggle-collapse'
  | 'tool-cursor'
  | 'tool-pen'
  | 'tool-highlighter'
  | 'tool-arrow'
  | 'tool-rect'
  | 'tool-eraser'
  | 'toggle-spotlight'
  | 'cycle-zoom'
  | 'undo'
  | 'redo'
  | 'clear';

export interface AnnotationSessionState {
  activeTool: AnnotationTool;
  strokeColor: string;
  strokeSize: number;
  strokes: AnnotationStroke[];
  redoStrokes: AnnotationStroke[];
  activeStroke: AnnotationStroke | null;
  spotlight: SpotlightState;
  collapsed: boolean;
  toolbarPos?: { x: number; y: number } | null;
}

/**
 * Retângulo da barra de marcação (e do popover de cores) em px CSS do overlay (= DIP), relativo ao canto do overlay.
 * Usado pelo hit-test do main no Linux (009, RF-902).
 */
export interface AnnotationToolbarRect {
  x: number;
  y: number;
  width: number;
  height: number;
}

// ── App Info (021) ───────────────────────────────────────────────────────────

/**
 * Informações do MLab exibidas no rodapé e no diálogo "Sobre" do app desktop (021, RF-2101/RF-2102).
 * Enviadas pelo main ao renderer pelo canal IPC `get-app-info`.
 */
export interface AppInfo {
  /** Nome do produto (`build.productName`). */
  name: string;
  /** Versão `MAJOR.MINOR.PATCH` do app em execução (`app.getVersion()`). */
  version: string;
  /** Descrição única do produto (`description` do `package.json` do desktop). */
  description: string;
  /** `Copyright © <ano do build> <titular>`. */
  copyright: string;
}

// ── Atualização automática do app desktop (060) ──────────────────────────────

/**
 * Como a atualização funciona nesta instalação (060/C-6006): `auto` baixa e instala (Windows, AppImage),
 * `notify` só avisa e abre a página da release (macOS, .deb), `off` desliga (edição HTTPS, app não empacotado).
 */
export type UpdateMode = 'auto' | 'notify' | 'off';

/**
 * Situação da atualização (060, spec §8): `idle` nada a mostrar, `checking` verificando, `downloading` baixando
 * `version` (auto), `ready` `version` baixada e pronta para instalar (auto), `available` `version` disponível para
 * baixar (notify).
 */
export type UpdateStatus = 'idle' | 'checking' | 'downloading' | 'ready' | 'available';

/** Resultado de "Verificar agora" (060/RF-6010). */
export type UpdateCheckResult = 'latest' | 'available' | 'failed';

/**
 * Estado da atualização enviado pelo main ao renderer (`update:get-state`, evento `update:state`;
 * contrato `060-atualizacao-automatica-desktop/contracts/ipc-update.md`).
 */
export interface UpdateState {
  mode: UpdateMode;
  status: UpdateStatus;
  /** Versão nova `MAJOR.MINOR.PATCH`; presente em `downloading`, `ready` e `available`. */
  version?: string;
  /** Progresso inteiro de 0 a 100; presente só em `downloading`. */
  percent?: number;
  /** Preferência "Verificar atualizações automaticamente" (padrão `true`). */
  autoCheck: boolean;
  /** `true` enquanto há sala ativa: a interface não oferece ações (060/RF-6004). */
  roomActive: boolean;
  /** Último resultado de "Verificar agora" nesta execução; ausente até a primeira. */
  lastManualResult?: UpdateCheckResult;
}
