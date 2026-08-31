import React, { useCallback, useEffect, useRef, useState } from "react";
import jsQR from "jsqr";

/**
 * 网页内摄像头扫码（getUserMedia + jsQR）。
 * 识别到登录二维码后调用 onScan(ticket)。
 */
export default function QRWebScanner({ active = true, onScan, onError }) {
  const videoRef = useRef(null);
  const canvasRef = useRef(null);
  const streamRef = useRef(null);
  const rafRef = useRef(0);
  const lockedRef = useRef(false);
  const [phase, setPhase] = useState("idle"); // idle | starting | live | denied | unsupported | error
  const [hint, setHint] = useState("正在请求摄像头权限…");

  const stopCamera = useCallback(() => {
    if (rafRef.current) {
      cancelAnimationFrame(rafRef.current);
      rafRef.current = 0;
    }
    const stream = streamRef.current;
    if (stream) {
      stream.getTracks().forEach((t) => t.stop());
      streamRef.current = null;
    }
    const v = videoRef.current;
    if (v) v.srcObject = null;
  }, []);

  const extractTicket = (raw) => {
    const text = String(raw || "").trim();
    if (!text) return "";
    try {
      if (text.includes("ticket=")) {
        const u = new URL(text, window.location.origin);
        const t = (u.searchParams.get("ticket") || "").trim();
        if (t) return t;
      }
    } catch {
      /* fallthrough */
    }
    if (/^[A-Za-z0-9_-]{16,128}$/.test(text)) return text;
    return "";
  };

  useEffect(() => {
    if (!active) {
      stopCamera();
      setPhase("idle");
      return undefined;
    }

    lockedRef.current = false;
    let cancelled = false;

    const tick = () => {
      if (cancelled || lockedRef.current) return;
      const video = videoRef.current;
      const canvas = canvasRef.current;
      if (!video || !canvas || video.readyState < 2) {
        rafRef.current = requestAnimationFrame(tick);
        return;
      }
      const w = video.videoWidth;
      const h = video.videoHeight;
      if (!w || !h) {
        rafRef.current = requestAnimationFrame(tick);
        return;
      }
      canvas.width = w;
      canvas.height = h;
      const ctx = canvas.getContext("2d", { willReadFrequently: true });
      if (!ctx) {
        rafRef.current = requestAnimationFrame(tick);
        return;
      }
      ctx.drawImage(video, 0, 0, w, h);
      const imageData = ctx.getImageData(0, 0, w, h);
      const code = jsQR(imageData.data, w, h, { inversionAttempts: "attemptBoth" });
      if (code?.data) {
        const ticket = extractTicket(code.data);
        if (ticket) {
          lockedRef.current = true;
          setHint("已识别，正在登录…");
          stopCamera();
          setPhase("idle");
          onScan?.(ticket);
          return;
        }
      }
      rafRef.current = requestAnimationFrame(tick);
    };

    const start = async () => {
      if (!navigator.mediaDevices?.getUserMedia) {
        setPhase("unsupported");
        setHint("当前浏览器不支持网页摄像头，请使用 Chrome / Edge / Safari（需 HTTPS 或 localhost）");
        onError?.("unsupported");
        return;
      }
      setPhase("starting");
      setHint("请允许浏览器使用摄像头");
      try {
        const stream = await navigator.mediaDevices.getUserMedia({
          audio: false,
          video: {
            facingMode: { ideal: "environment" },
            width: { ideal: 1280 },
            height: { ideal: 720 }
          }
        });
        if (cancelled) {
          stream.getTracks().forEach((t) => t.stop());
          return;
        }
        streamRef.current = stream;
        const video = videoRef.current;
        if (!video) return;
        video.srcObject = stream;
        await video.play();
        setPhase("live");
        setHint("将登录二维码放入框内");
        rafRef.current = requestAnimationFrame(tick);
      } catch (e) {
        if (cancelled) return;
        const name = e?.name || "";
        if (name === "NotAllowedError" || name === "PermissionDeniedError") {
          setPhase("denied");
          setHint("摄像头权限被拒绝。请在浏览器地址栏允许摄像头后刷新重试。");
        } else if (name === "NotFoundError" || name === "DevicesNotFoundError") {
          setPhase("error");
          setHint("未检测到摄像头设备");
        } else {
          setPhase("error");
          setHint(e?.message || "无法打开摄像头");
        }
        onError?.(name || "error");
      }
    };

    start();
    return () => {
      cancelled = true;
      stopCamera();
    };
  }, [active, onScan, onError, stopCamera]);

  return (
    <div className="qr-web-scanner">
      <div className={`qr-web-scanner-stage${phase === "live" ? " is-live" : ""}`}>
        <video ref={videoRef} className="qr-web-scanner-video" playsInline muted autoPlay />
        <canvas ref={canvasRef} className="qr-web-scanner-canvas" aria-hidden />
        <div className="qr-web-scanner-frame" aria-hidden>
          <span className="qr-web-scanner-corner tl" />
          <span className="qr-web-scanner-corner tr" />
          <span className="qr-web-scanner-corner bl" />
          <span className="qr-web-scanner-corner br" />
          <div className="qr-web-scanner-line" />
        </div>
        {phase !== "live" && phase !== "idle" ? (
          <div className="qr-web-scanner-overlay-msg">{hint}</div>
        ) : null}
      </div>
      {phase === "live" ? <p className="qr-web-scanner-hint muted">{hint}</p> : null}
      {(phase === "denied" || phase === "unsupported" || phase === "error") && (
        <p className="error qr-web-scanner-err" role="alert">
          {hint}
        </p>
      )}
    </div>
  );
}
