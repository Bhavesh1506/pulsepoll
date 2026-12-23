import { useEffect, useRef, useState } from 'react';
import { QRCodeSVG } from 'qrcode.react';
import { Check, Copy, Download, ExternalLink, Maximize2, Minimize2, X } from 'lucide-react';
import { useToast } from '../context/ToastContext';

interface ShareModalProps {
  isOpen: boolean;
  onClose: () => void;
  slug: string;
  question: string;
}

export function ShareModal({ isOpen, onClose, slug, question }: ShareModalProps) {
  const { success, error } = useToast();
  const [copied, setCopied] = useState(false);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const qrContainerRef = useRef<HTMLDivElement>(null);

  const shareUrl = `${window.location.origin}/p/${slug}`;

  useEffect(() => {
    if (!isOpen) {
      setIsFullscreen(false);
      setCopied(false);
      return;
    }
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        if (isFullscreen) {
          setIsFullscreen(false);
        } else {
          onClose();
        }
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [isOpen, isFullscreen, onClose]);

  if (!isOpen) return null;

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(shareUrl);
      setCopied(true);
      success('Poll link copied to clipboard!');
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      error('Could not copy automatically. Please copy the link manually.');
    }
  };

  const handleDownloadQR = () => {
    const svg = qrContainerRef.current?.querySelector('svg');
    if (!svg) return;

    const svgData = new XMLSerializer().serializeToString(svg);
    const canvas = document.createElement('canvas');
    const size = 1024;
    const padding = 80;
    canvas.width = size;
    canvas.height = size;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    const img = new Image();
    const svgBlob = new Blob([svgData], { type: 'image/svg+xml;charset=utf-8' });
    const url = URL.createObjectURL(svgBlob);

    img.onload = () => {
      ctx.fillStyle = '#ffffff';
      ctx.fillRect(0, 0, size, size);
      ctx.drawImage(img, padding, padding, size - padding * 2, size - padding * 2);
      URL.revokeObjectURL(url);

      const pngUrl = canvas.toDataURL('image/png');
      const a = document.createElement('a');
      a.href = pngUrl;
      a.download = `pulsepoll-${slug}.png`;
      document.body.appendChild(a);
      a.click();
      document.body.removeChild(a);
      success('QR code downloaded as PNG.');
    };
    img.src = url;
  };

  if (isFullscreen) {
    return (
      <div className="fixed inset-0 z-50 flex flex-col items-center justify-center bg-white p-8 animate-fade-in">
        <button
          type="button"
          onClick={() => setIsFullscreen(false)}
          className="absolute right-6 top-6 inline-flex items-center gap-2 rounded-lg border border-slate-200 bg-white px-3.5 py-2 text-sm font-medium text-slate-700 shadow-sm transition hover:bg-slate-50"
        >
          <Minimize2 className="h-4 w-4" />
          Exit presentation
        </button>

        <p className="mb-3 text-sm font-semibold uppercase tracking-widest text-indigo-600">
          Scan to vote live
        </p>
        <h2 className="mb-8 max-w-3xl text-center text-3xl font-bold tracking-tight text-slate-900 sm:text-4xl">
          {question}
        </h2>

        <div
          ref={qrContainerRef}
          className="rounded-3xl border border-slate-200 bg-white p-6 shadow-xl shadow-slate-900/5"
        >
          <QRCodeSVG value={shareUrl} size={320} level="H" />
        </div>

        <div className="mt-8 flex flex-col items-center gap-2">
          <p className="font-mono text-lg font-medium text-slate-800">{shareUrl}</p>
          <p className="text-sm text-slate-500">
            Poll code: <span className="font-mono font-semibold text-slate-900">{slug}</span>
          </p>
        </div>
      </div>
    );
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/40 p-4 backdrop-blur-sm animate-fade-in"
      onClick={onClose}
      role="dialog"
      aria-modal="true"
      aria-labelledby="share-modal-title"
    >
      <div
        className="w-full max-w-md rounded-2xl border border-slate-200 bg-white p-6 shadow-2xl shadow-slate-900/15 animate-slide-up"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-start justify-between gap-4">
          <div>
            <h2 id="share-modal-title" className="text-lg font-semibold text-slate-900">
              Share this poll
            </h2>
            <p className="mt-1 line-clamp-2 text-sm text-slate-500">{question}</p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-100 hover:text-slate-700"
            aria-label="Close share modal"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        {/* QR Code */}
        <div className="mt-6 flex flex-col items-center">
          <div
            ref={qrContainerRef}
            className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm"
          >
            <QRCodeSVG value={shareUrl} size={196} level="H" />
          </div>
          <p className="mt-3 text-xs text-slate-500">
            Poll code: <span className="font-mono font-semibold text-slate-800">{slug}</span>
          </p>
        </div>

        {/* Share URL Copy Bar */}
        <div className="mt-5 flex items-center gap-2 rounded-xl border border-slate-200 bg-slate-50 p-1.5 pl-3">
          <input
            type="text"
            readOnly
            value={shareUrl}
            className="min-w-0 flex-1 bg-transparent font-mono text-xs text-slate-700 focus:outline-none sm:text-sm"
            onFocus={(e) => e.currentTarget.select()}
          />
          <button
            type="button"
            onClick={handleCopy}
            className={`inline-flex shrink-0 items-center gap-1.5 rounded-lg px-3 py-2 text-xs font-semibold transition sm:text-sm ${
              copied
                ? 'bg-emerald-600 text-white'
                : 'bg-slate-900 text-white hover:bg-slate-800'
            }`}
          >
            {copied ? <Check className="h-4 w-4" /> : <Copy className="h-4 w-4" />}
            {copied ? 'Copied' : 'Copy'}
          </button>
        </div>

        {/* Action buttons */}
        <div className="mt-4 grid grid-cols-3 gap-2">
          <button
            type="button"
            onClick={handleDownloadQR}
            className="inline-flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-700 transition hover:bg-slate-50"
          >
            <Download className="h-3.5 w-3.5" />
            Save QR
          </button>
          <button
            type="button"
            onClick={() => setIsFullscreen(true)}
            className="inline-flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-700 transition hover:bg-slate-50"
          >
            <Maximize2 className="h-3.5 w-3.5" />
            Present
          </button>
          <a
            href={shareUrl}
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center justify-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-700 transition hover:bg-slate-50"
          >
            <ExternalLink className="h-3.5 w-3.5" />
            Open
          </a>
        </div>
      </div>
    </div>
  );
}
