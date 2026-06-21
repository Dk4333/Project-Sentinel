import { useEffect, useRef, useCallback, useState } from 'react';

/**
 * useWebSocket — connects to the backend metrics WebSocket.
 *
 * Design: Uses a subscribe(callback) pattern so components can receive
 * data without triggering React re-renders on every message (~10/sec).
 *
 * Only `connectionStatus` triggers React re-renders (rare event).
 * High-frequency data flows through imperative callbacks.
 */
export default function useWebSocket() {
  const [connectionStatus, setConnectionStatus] = useState('disconnected');
  const wsRef = useRef(null);
  const subscribersRef = useRef(new Set());
  const reconnectTimeoutRef = useRef(null);
  const reconnectDelayRef = useRef(1000);
  const latestDataRef = useRef(null);

  const connect = useCallback(() => {
    // Build WebSocket URL relative to current host
    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const wsUrl = `${protocol}//${window.location.host}/ws`;

    try {
      const ws = new WebSocket(wsUrl);
      wsRef.current = ws;

      ws.onopen = () => {
        setConnectionStatus('connected');
        reconnectDelayRef.current = 1000; // Reset backoff
      };

      ws.onmessage = (event) => {
        try {
          const data = JSON.parse(event.data);
          latestDataRef.current = data;

          // Notify all subscribers (imperative, no React re-render)
          subscribersRef.current.forEach((callback) => {
            try {
              callback(data);
            } catch (e) {
              console.error('[WS] Subscriber error:', e);
            }
          });
        } catch (e) {
          console.error('[WS] Parse error:', e);
        }
      };

      ws.onclose = () => {
        setConnectionStatus('disconnected');
        wsRef.current = null;

        // Exponential backoff reconnect: 1s, 2s, 4s, max 10s
        const delay = reconnectDelayRef.current;
        reconnectDelayRef.current = Math.min(delay * 2, 10000);

        reconnectTimeoutRef.current = setTimeout(connect, delay);
      };

      ws.onerror = (err) => {
        console.error('[WS] Error:', err);
        ws.close();
      };
    } catch (e) {
      console.error('[WS] Connection failed:', e);
      const delay = reconnectDelayRef.current;
      reconnectDelayRef.current = Math.min(delay * 2, 10000);
      reconnectTimeoutRef.current = setTimeout(connect, delay);
    }
  }, []);

  // Connect on mount, cleanup on unmount
  useEffect(() => {
    connect();

    return () => {
      if (reconnectTimeoutRef.current) {
        clearTimeout(reconnectTimeoutRef.current);
      }
      if (wsRef.current) {
        wsRef.current.close();
      }
    };
  }, [connect]);

  // Subscribe function: components register callbacks for data updates.
  // Returns an unsubscribe function.
  const subscribe = useCallback((callback) => {
    subscribersRef.current.add(callback);
    return () => subscribersRef.current.delete(callback);
  }, []);

  return { connectionStatus, latestData: latestDataRef, subscribe };
}
