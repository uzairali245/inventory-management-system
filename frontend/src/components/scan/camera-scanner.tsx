"use client";

import { BrowserMultiFormatReader, type IScannerControls } from "@zxing/browser";
import { useEffect, useRef, useState } from "react";

/**
 * Reads barcodes from the device camera (rear camera on phones). Calls
 * onDetected once per distinct code, ignoring repeats for 2 s so one hijab
 * held in front of the camera isn't scanned many times.
 */
export default function CameraScanner({ onDetected }: { onDetected: (code: string) => void }) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const [error, setError] = useState<string | null>(null);
  const last = useRef<{ code: string; at: number } | null>(null);
  const callback = useRef(onDetected);
  useEffect(() => {
    callback.current = onDetected;
  }, [onDetected]);

  useEffect(() => {
    let controls: IScannerControls | undefined;
    let cancelled = false;
    const reader = new BrowserMultiFormatReader();
    reader
      .decodeFromConstraints({ video: { facingMode: "environment" } }, videoRef.current ?? undefined, (result) => {
        if (!result) return;
        const code = result.getText();
        const now = Date.now();
        if (last.current && last.current.code === code && now - last.current.at < 2000) return;
        last.current = { code, at: now };
        callback.current(code);
      })
      .then((c) => {
        if (cancelled) c.stop();
        else controls = c;
      })
      .catch((err: unknown) => {
        setError(err instanceof Error && err.name === "NotAllowedError" ? "Camera permission was denied." : "No camera available.");
      });
    return () => {
      cancelled = true;
      controls?.stop();
    };
  }, []);

  if (error) return <p className="text-sm text-destructive">{error}</p>;
  return (
    <video ref={videoRef} className="aspect-video w-full rounded-md bg-black object-cover" muted playsInline aria-label="Camera preview" />
  );
}
