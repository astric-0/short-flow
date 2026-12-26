import { useEffect, useRef, type CSSProperties } from 'react';
import type { PhotopeaActivityEntry, PhotopeaBridgeState } from '../types';

export interface PhotopeaSlotRect {
  top: number;
  left: number;
  width: number;
  height: number;
}

interface StudioPhotopeaHostProps {
  mounted: boolean;
  visible: boolean;
  wsUrl: string;
  slotRect: PhotopeaSlotRect | null;
  reconnectSeq: number;
  onStateChange: (state: PhotopeaBridgeState, photopeaReady: boolean) => void;
  onActivity: (entry: PhotopeaActivityEntry) => void;
}

function downscalePng(buf: ArrayBuffer, max: number): Promise<ArrayBuffer> {
  if (typeof createImageBitmap !== 'function' || typeof OffscreenCanvas !== 'function') {
    return Promise.resolve(buf);
  }
  return createImageBitmap(new Blob([buf]))
    .then((bmp) => {
      const s = Math.min(1, max / Math.max(bmp.width, bmp.height));
      if (s === 1) return buf;
      const c = new OffscreenCanvas(
        Math.max(1, Math.round(bmp.width * s)),
        Math.max(1, Math.round(bmp.height * s))
      );
      const ctx = c.getContext('2d');
      if (!ctx) return buf;
      ctx.imageSmoothingQuality = 'high';
      ctx.drawImage(bmp, 0, 0, c.width, c.height);
      return c.convertToBlob({ type: 'image/png' }).then((b) => b.arrayBuffer());
    })
    .catch(() => buf);
}

/**
 * Shell-level persistent Photopea iframe + WebSocket binary relay.
 * Mounted once in App.tsx so switching tabs/views never unmounts or resets the open PSD.
 * Hidden offscreen via `visibility: hidden` (never `display: none`) to preserve WebGL state.
 */
export function StudioPhotopeaHost({
  mounted,
  visible,
  wsUrl,
  slotRect,
  reconnectSeq,
  onStateChange,
  onActivity,
}: StudioPhotopeaHostProps) {
  const iframeRef = useRef<HTMLIFrameElement | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const wsReadyRef = useRef(false);
  const ppReadyRef = useRef(false);
  const pendingIdRef = useRef<string | null>(null);
  const echoBufferRef = useRef<string[]>([]);
  const fileBufferRef = useRef<ArrayBuffer | null>(null);
  const previewMaxSizeRef = useRef<number>(0);
  const reconnectTimerRef = useRef<number | null>(null);
  const reconnectDelayRef = useRef<number>(1000);

  const onStateRef = useRef(onStateChange);
  onStateRef.current = onStateChange;
  const onActivityRef = useRef(onActivity);
  onActivityRef.current = onActivity;

  const sendToWS = (obj: unknown) => {
    const ws = wsRef.current;
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify(obj));
    }
  };

  const sendFile = (id: string, buf: ArrayBuffer) => {
    const out = new Uint8Array(36 + buf.byteLength);
    for (let i = 0; i < 36; i++) {
      out[i] = id.charCodeAt(i);
    }
    out.set(new Uint8Array(buf), 36);
    const ws = wsRef.current;
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(out);
    }
  };

  const handlePhotopeaDone = () => {
    if (!ppReadyRef.current) {
      ppReadyRef.current = true;
      echoBufferRef.current = [];
      fileBufferRef.current = null;
      if (wsReadyRef.current) {
        sendToWS({ type: 'status', status: 'ready' });
        onStateRef.current('connected', true);
      }
      return;
    }
    const id = pendingIdRef.current;
    if (!id) {
      echoBufferRef.current = [];
      fileBufferRef.current = null;
      return;
    }
    pendingIdRef.current = null;

    const fileBuf = fileBufferRef.current;
    const echoes = echoBufferRef.current;
    const maxSz = previewMaxSizeRef.current;
    echoBufferRef.current = [];
    fileBufferRef.current = null;

    if (fileBuf !== null) {
      if (maxSz > 0) {
        void downscalePng(fileBuf, maxSz).then((scaled) => sendFile(id, scaled));
      } else {
        sendFile(id, fileBuf);
      }
    } else {
      const resultData = echoes.length > 0 ? echoes.join('\n') : null;
      const hasError =
        resultData !== null &&
        /^(ReferenceError|TypeError|SyntaxError|Error|RangeError):/.test(resultData);
      sendToWS({
        type: 'result',
        id,
        success: !hasError,
        data: hasError ? null : resultData,
        error: hasError ? resultData : null,
      });
    }
  };

  // Attach the Photopea iframe postMessage listener as soon as mounted=true so
  // Photopea's initial "done" handshake is never missed while wsUrl is still resolving.
  useEffect(() => {
    if (!mounted) return;

    const onWindowMessage = (event: MessageEvent) => {
      const iframe = iframeRef.current;
      if (!iframe || !iframe.contentWindow || event.source !== iframe.contentWindow) return;
      if (event.origin !== 'https://www.photopea.com' && event.origin !== 'https://photopea.com') {
        return;
      }
      const data = event.data;
      if (!ppReadyRef.current) {
        handlePhotopeaDone();
      }
      if (data instanceof ArrayBuffer) {
        fileBufferRef.current = data;
        return;
      }
      if (typeof data === 'string') {
        if (data === 'done') {
          handlePhotopeaDone();
        } else {
          echoBufferRef.current.push(data);
        }
      }
    };

    window.addEventListener('message', onWindowMessage);

    // Fallback probe: if Photopea finished loading before the listener attached,
    // a lightweight no-op script prompts Photopea to reply with "done".
    const probeTimer = window.setInterval(() => {
      if (ppReadyRef.current) {
        window.clearInterval(probeTimer);
        return;
      }
      const iframe = iframeRef.current;
      if (iframe?.contentWindow) {
        try {
          iframe.contentWindow.postMessage('app.echoToOE("sf_ready");', '*');
        } catch {
          // ignore
        }
      }
    }, 1500);

    return () => {
      window.clearInterval(probeTimer);
      window.removeEventListener('message', onWindowMessage);
    };
  }, [mounted]);

  useEffect(() => {
    if (!mounted) {
      ppReadyRef.current = false;
      wsReadyRef.current = false;
      pendingIdRef.current = null;
      echoBufferRef.current = [];
      fileBufferRef.current = null;
      if (reconnectTimerRef.current !== null) {
        window.clearTimeout(reconnectTimerRef.current);
        reconnectTimerRef.current = null;
      }
      if (wsRef.current) {
        try {
          wsRef.current.close(1000, 'Canvas unloaded');
        } catch {
          // ignore
        }
        wsRef.current = null;
      }
      onStateRef.current('unloaded', false);
      return;
    }

    if (!wsUrl) return;
    let disposed = false;

    const connectWS = () => {
      if (disposed) return;
      if (reconnectTimerRef.current !== null) {
        window.clearTimeout(reconnectTimerRef.current);
        reconnectTimerRef.current = null;
      }
      onStateRef.current('connecting', ppReadyRef.current);

      let ws: WebSocket;
      try {
        ws = new WebSocket(wsUrl);
      } catch {
        scheduleReconnect();
        return;
      }
      wsRef.current = ws;

      ws.onopen = () => {
        if (disposed || wsRef.current !== ws) return;
        reconnectDelayRef.current = 1000;
        wsReadyRef.current = true;
        if (ppReadyRef.current) {
          sendToWS({ type: 'status', status: 'ready' });
        }
        onStateRef.current('connected', ppReadyRef.current);
      };

      ws.onclose = (ev) => {
        if (wsRef.current === ws) {
          wsRef.current = null;
        }
        wsReadyRef.current = false;
        if (disposed) return;
        if (ev.code === 4001) {
          onStateRef.current('replaced', ppReadyRef.current);
          return;
        }
        onStateRef.current('disconnected', ppReadyRef.current);
        scheduleReconnect();
      };

      ws.onerror = () => {
        // onclose handles reconnect
      };

      ws.onmessage = (ev) => {
        if (typeof ev.data !== 'string') return;
        let msg: any;
        try {
          msg = JSON.parse(ev.data);
        } catch {
          return;
        }
        if (msg.type === 'execute') {
          pendingIdRef.current = msg.id;
          echoBufferRef.current = [];
          fileBufferRef.current = null;
          previewMaxSizeRef.current = msg.previewMaxSize || 0;
          const iframe = iframeRef.current;
          if (iframe?.contentWindow) {
            iframe.contentWindow.postMessage(msg.script, '*');
          }
        } else if (msg.type === 'load') {
          const id = msg.id;
          const b64 = msg.data || '';
          try {
            const binary = atob(b64);
            const bytes = new Uint8Array(binary.length);
            for (let i = 0; i < binary.length; i++) {
              bytes[i] = binary.charCodeAt(i);
            }
            const iframe = iframeRef.current;
            if (iframe?.contentWindow) {
              iframe.contentWindow.postMessage(bytes.buffer, '*');
            }
            pendingIdRef.current = id;
            echoBufferRef.current = [];
            fileBufferRef.current = null;
          } catch {
            sendToWS({ type: 'result', id, success: false, data: null, error: 'base64 decode failed' });
          }
        } else if (msg.type === 'activity' && msg.entry) {
          onActivityRef.current(msg.entry as PhotopeaActivityEntry);
        }
      };
    };

    const scheduleReconnect = () => {
      if (disposed) return;
      const delay = reconnectDelayRef.current;
      reconnectDelayRef.current = Math.min(delay + 1000, 3000);
      reconnectTimerRef.current = window.setTimeout(() => {
        reconnectTimerRef.current = null;
        connectWS();
      }, delay);
    };

    connectWS();

    return () => {
      disposed = true;
      if (reconnectTimerRef.current !== null) {
        window.clearTimeout(reconnectTimerRef.current);
        reconnectTimerRef.current = null;
      }
      if (wsRef.current) {
        try {
          wsRef.current.close(1000, 'Reconnecting');
        } catch {
          // ignore
        }
        wsRef.current = null;
      }
      wsReadyRef.current = false;
    };
  }, [mounted, wsUrl, reconnectSeq]);

  if (!mounted) return null;

  const isShown = Boolean(visible && slotRect && slotRect.width > 0 && slotRect.height > 0);
  const containerStyle: CSSProperties = isShown
    ? {
        position: 'fixed',
        top: slotRect!.top,
        left: slotRect!.left,
        width: slotRect!.width,
        height: slotRect!.height,
        visibility: 'visible',
        zIndex: 20,
      }
    : {
        position: 'fixed',
        top: 0,
        left: -9999,
        width: 1280,
        height: 720,
        visibility: 'hidden',
        pointerEvents: 'none',
        zIndex: 0,
      };

  return (
    <div style={containerStyle} className="bg-[#1e1e1e] overflow-hidden">
      <iframe
        ref={iframeRef}
        src="https://www.photopea.com#%7B%7D"
        title="Photopea Live Canvas"
        className="w-full h-full border-0 block"
      />
    </div>
  );
}
