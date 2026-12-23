import { useEffect, useRef, useState } from 'react';
import { getWebSocketBaseUrl } from '../api/client';
import type { WSMessage } from '../api/types';

export type WSConnectionState = 'connecting' | 'live' | 'reconnecting' | 'disconnected';

interface UsePollWebSocketOptions {
  slug: string | undefined;
  voterToken: string;
  authToken: string | null;
  enabled?: boolean;
  onMessage: (message: WSMessage) => void;
  onReconnect?: () => void;
}

const INITIAL_RETRY_MS = 1000;
const MAX_RETRY_MS = 15000;

export function usePollWebSocket({
  slug,
  voterToken,
  authToken,
  enabled = true,
  onMessage,
  onReconnect,
}: UsePollWebSocketOptions): WSConnectionState {
  const [status, setStatus] = useState<WSConnectionState>('connecting');

  const onMessageRef = useRef(onMessage);
  const onReconnectRef = useRef(onReconnect);
  useEffect(() => {
    onMessageRef.current = onMessage;
  }, [onMessage]);
  useEffect(() => {
    onReconnectRef.current = onReconnect;
  }, [onReconnect]);

  useEffect(() => {
    if (!slug || !enabled) {
      setStatus('disconnected');
      return;
    }

    let isUnmounted = false;
    let shouldStop = false;
    let socket: WebSocket | null = null;
    let retryTimer: number | null = null;
    let attempt = 0;
    let hasConnectedOnce = false;

    const connect = () => {
      if (isUnmounted || shouldStop) return;

      setStatus(hasConnectedOnce ? 'reconnecting' : 'connecting');

      const params = new URLSearchParams();
      if (voterToken) {
        params.set('voter_token', voterToken);
      }
      if (authToken) {
        params.set('token', authToken);
      }

      const qs = params.toString();
      const wsUrl = `${getWebSocketBaseUrl()}/ws/polls/${encodeURIComponent(slug)}${qs ? `?${qs}` : ''}`;

      try {
        socket = new WebSocket(wsUrl);
      } catch {
        scheduleReconnect();
        return;
      }

      socket.onopen = () => {
        if (isUnmounted || shouldStop) {
          socket?.close();
          return;
        }
        const reconnected = hasConnectedOnce;
        hasConnectedOnce = true;
        attempt = 0;
        setStatus('live');
        if (reconnected) {
          onReconnectRef.current?.();
        }
      };

      socket.onmessage = (event) => {
        if (isUnmounted) return;
        try {
          const parsed = JSON.parse(event.data) as WSMessage;
          if (parsed.type === 'poll_deleted') {
            shouldStop = true;
          }
          onMessageRef.current(parsed);
        } catch {
          // Ignore malformed payloads
        }
      };

      socket.onerror = () => {
        // onclose will trigger reconnection with backoff
      };

      socket.onclose = () => {
        if (isUnmounted || shouldStop) {
          setStatus('disconnected');
          return;
        }
        scheduleReconnect();
      };
    };

    const scheduleReconnect = () => {
      if (isUnmounted || shouldStop) return;
      setStatus('reconnecting');
      const expDelay = Math.min(INITIAL_RETRY_MS * Math.pow(2, attempt), MAX_RETRY_MS);
      const jitter = Math.random() * 400;
      attempt += 1;
      retryTimer = window.setTimeout(connect, expDelay + jitter);
    };

    connect();

    return () => {
      isUnmounted = true;
      shouldStop = true;
      if (retryTimer !== null) {
        window.clearTimeout(retryTimer);
      }
      if (socket && (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING)) {
        socket.close();
      }
    };
  }, [slug, voterToken, authToken, enabled]);

  return status;
}
