import type {
  PublicPollResults,
  WSConnectionStatus,
  WSVoteUpdateData,
} from '../types/poll';
import { buildPollWebSocketUrl } from './apiClient';

export interface PollWebSocketCallbacks {
  onStatusChange?: (status: WSConnectionStatus) => void;
  onResultsSnapshot?: (snapshot: PublicPollResults) => void;
  onVoteUpdate?: (update: WSVoteUpdateData) => void;
  onPollClosed?: () => void;
  onPollExpired?: () => void;
  onServerError?: (message: string) => void;
}

const INITIAL_RECONNECT_MS = 500;
const MAX_RECONNECT_MS = 5000;

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

function isValidResultsSnapshot(data: unknown): data is PublicPollResults {
  if (!isRecord(data)) return false;
  return (
    typeof data.pollId === 'string' &&
    typeof data.question === 'string' &&
    typeof data.totalVotes === 'number' &&
    Array.isArray(data.options)
  );
}

function isValidVoteUpdate(data: unknown): data is WSVoteUpdateData {
  if (!isRecord(data)) return false;
  return (
    typeof data.pollId === 'string' &&
    typeof data.totalVotes === 'number' &&
    isRecord(data.optionCounts)
  );
}

/**
 * Connects to the public poll WebSocket room (/ws/polls/:slug) with bounded
 * exponential backoff reconnection and clean unmount teardown.
 */
export function connectToPollUpdates(
  slug: string,
  callbacks: PollWebSocketCallbacks,
): () => void {
  const cleanSlug = slug.trim();
  if (!cleanSlug || typeof WebSocket === 'undefined') {
    callbacks.onStatusChange?.('disconnected');
    return () => {};
  }

  let disposed = false;
  let socket: WebSocket | null = null;
  let reconnectTimer: number | null = null;
  let retryDelay = INITIAL_RECONNECT_MS;
  let hasConnectedOnce = false;

  const clearReconnectTimer = () => {
    if (reconnectTimer !== null) {
      window.clearTimeout(reconnectTimer);
      reconnectTimer = null;
    }
  };

  const scheduleReconnect = () => {
    if (disposed) return;
    clearReconnectTimer();
    callbacks.onStatusChange?.('reconnecting');
    const delay = retryDelay;
    retryDelay = Math.min(retryDelay * 2, MAX_RECONNECT_MS);

    reconnectTimer = window.setTimeout(() => {
      reconnectTimer = null;
      if (!disposed) {
        connect();
      }
    }, delay);
  };

  const connect = () => {
    if (disposed) return;
    if (socket && (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING)) {
      return;
    }

    callbacks.onStatusChange?.(hasConnectedOnce ? 'reconnecting' : 'connecting');

    let ws: WebSocket;
    try {
      ws = new WebSocket(buildPollWebSocketUrl(cleanSlug));
    } catch {
      scheduleReconnect();
      return;
    }

    socket = ws;

    ws.onopen = () => {
      if (disposed || socket !== ws) {
        ws.close();
        return;
      }
      hasConnectedOnce = true;
      retryDelay = INITIAL_RECONNECT_MS;
      callbacks.onStatusChange?.('connected');
    };

    ws.onmessage = (event: MessageEvent) => {
      if (disposed || socket !== ws || typeof event.data !== 'string') {
        return;
      }

      let parsed: unknown;
      try {
        parsed = JSON.parse(event.data);
      } catch {
        return;
      }

      if (!isRecord(parsed) || typeof parsed.type !== 'string') {
        return;
      }

      switch (parsed.type) {
        case 'results_snapshot':
          if (isValidResultsSnapshot(parsed.data)) {
            callbacks.onResultsSnapshot?.(parsed.data);
          }
          break;
        case 'vote_update':
          if (isValidVoteUpdate(parsed.data)) {
            callbacks.onVoteUpdate?.(parsed.data);
          }
          break;
        case 'poll_closed':
          callbacks.onPollClosed?.();
          break;
        case 'poll_expired':
          callbacks.onPollExpired?.();
          break;
        case 'error':
          if (isRecord(parsed.data) && typeof parsed.data.message === 'string') {
            callbacks.onServerError?.(parsed.data.message);
          }
          break;
        default:
          break;
      }
    };

    ws.onerror = () => {
      // onclose will handle cleanup and reconnection
    };

    ws.onclose = () => {
      if (socket === ws) {
        socket = null;
      }
      if (disposed) {
        callbacks.onStatusChange?.('disconnected');
        return;
      }
      scheduleReconnect();
    };
  };

  connect();

  return () => {
    disposed = true;
    clearReconnectTimer();
    if (socket) {
      const activeSocket = socket;
      socket = null;
      activeSocket.onopen = null;
      activeSocket.onmessage = null;
      activeSocket.onerror = null;
      activeSocket.onclose = null;
      if (
        activeSocket.readyState === WebSocket.OPEN ||
        activeSocket.readyState === WebSocket.CONNECTING
      ) {
        activeSocket.close();
      }
    }
    callbacks.onStatusChange?.('disconnected');
  };
}
