'use client';

import Alert from '@mui/material/Alert';
import Box from '@mui/material/Box';
import { useEffect, useRef, useState } from 'react';

const defaultLoadZXing = () => import('@zxing/browser');

/**
 * Rear camera that reports QR codes while active. Uses the browser's built-in
 * BarcodeDetector where available (Android Chrome) and loads the pinned ZXing
 * decoder only on devices without it.
 */
export function Camera({ active, onCode, loadZXing = defaultLoadZXing, interval = 250 }) {
  const video = useRef(null);
  const [error, setError] = useState(null);

  useEffect(() => {
    if (!active) return undefined;
    const el = video.current;
    let stream = null;
    let timer = null;
    let controls = null;
    let stopped = false;

    async function start() {
      const s = await navigator.mediaDevices.getUserMedia({ video: { facingMode: 'environment' }, audio: false });
      if (stopped) {
        s.getTracks().forEach((t) => t.stop());
        return;
      }
      stream = s;
      el.srcObject = s;
      await el.play?.();
      if (stopped) return;
      if ('BarcodeDetector' in window) {
        const detector = new window.BarcodeDetector({ formats: ['qr_code'] });
        let detecting = false;
        timer = setInterval(async () => {
          if (detecting) return;
          detecting = true;
          const codes = await detector.detect(el).catch(() => []);
          detecting = false;
          if (!stopped && codes.length > 0) onCode(codes[0].rawValue);
        }, interval);
      } else {
        const { BrowserQRCodeReader } = await loadZXing();
        if (stopped) return;
        const ctrl = await new BrowserQRCodeReader().decodeFromVideoElement(el, (result) => {
          if (!stopped && result) onCode(result.getText());
        });
        if (stopped) {
          ctrl.stop();
          return;
        }
        controls = ctrl;
      }
    }

    start().catch(() => {
      if (!stopped) setError('The camera is unavailable. Allow camera access, or type the code below.');
    });

    return () => {
      stopped = true;
      clearInterval(timer);
      controls?.stop();
      stream?.getTracks().forEach((t) => t.stop());
      el.srcObject = null;
    };
  }, [active, onCode, loadZXing, interval]);

  return (
    <Box sx={{ my: 2 }}>
      {/* Hidden, not unmounted, while idle: the effect needs the element. */}
      <Box
        component="video"
        ref={video}
        muted
        playsInline
        aria-label="Camera view"
        sx={{ display: active ? 'block' : 'none', width: '100%', maxHeight: '50vh', bgcolor: 'common.black', borderRadius: 2 }}
      />
      {error && <Alert severity="error" sx={{ mt: 1 }}>{error}</Alert>}
    </Box>
  );
}
