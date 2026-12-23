import React, { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ArrowRight, BarChart3, QrCode, Radio, Zap } from 'lucide-react';
import { useAuth } from '../context/AuthContext';

function parsePollSlug(input: string): string | null {
  const trimmed = input.trim();
  if (!trimmed) return null;

  // Handle full URL like https://app.example.com/p/k7m2p9qx
  try {
    if (trimmed.includes('://')) {
      const url = new URL(trimmed);
      const match = url.pathname.match(/\/p\/([a-zA-Z0-9_-]+)/);
      return match ? match[1] : null;
    }
  } catch {
    // Fall through to plain slug check
  }

  const pathMatch = trimmed.match(/\/p\/([a-zA-Z0-9_-]+)/);
  if (pathMatch) return pathMatch[1];

  if (/^[a-zA-Z0-9_-]{3,32}$/.test(trimmed)) {
    return trimmed;
  }
  return null;
}

export function LandingPage() {
  const { user } = useAuth();
  const navigate = useNavigate();
  const [joinInput, setJoinInput] = useState('');
  const [joinError, setJoinError] = useState('');

  const handleJoin = (e: React.FormEvent) => {
    e.preventDefault();
    const slug = parsePollSlug(joinInput);
    if (!slug) {
      setJoinError('Enter a valid poll code (e.g. k7m2p9qx) or share link.');
      return;
    }
    setJoinError('');
    navigate(`/p/${slug}`);
  };

  return (
    <main className="mx-auto max-w-6xl px-4 pb-20 pt-14 sm:px-6 sm:pt-24">
      {/* Hero */}
      <section className="mx-auto max-w-3xl text-center">
        <div className="inline-flex items-center gap-2 rounded-full border border-slate-200 bg-white px-3.5 py-1 text-xs font-medium text-slate-600 shadow-sm">
          <span className="h-1.5 w-1.5 animate-pulse rounded-full bg-emerald-500" />
          Real-time polling powered by Go, Redis & MongoDB
        </div>

        <h1 className="mt-6 text-4xl font-bold tracking-tight text-slate-900 sm:text-6xl sm:leading-[1.08]">
          Ask a question. Watch the room respond{' '}
          <span className="text-indigo-600">live.</span>
        </h1>

        <p className="mx-auto mt-5 max-w-xl text-base leading-relaxed text-slate-600 sm:text-lg">
          Create clean, instant polls in seconds. Share a link or QR code—no audience signup required—and watch votes stream in with zero refreshes.
        </p>

        {/* Primary CTAs */}
        <div className="mt-8 flex flex-col items-center justify-center gap-3 sm:flex-row">
          <Link
            to={user ? '/create' : '/signup'}
            className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-slate-900 px-6 py-3 text-sm font-semibold text-white shadow-sm transition hover:bg-slate-800 sm:w-auto"
          >
            {user ? 'Create a poll' : 'Start creating for free'}
            <ArrowRight className="h-4 w-4" />
          </Link>
          <Link
            to={user ? '/dashboard' : '/login'}
            className="inline-flex w-full items-center justify-center rounded-xl border border-slate-200 bg-white px-6 py-3 text-sm font-semibold text-slate-700 shadow-sm transition hover:bg-slate-50 sm:w-auto"
          >
            {user ? 'Open dashboard' : 'Sign in'}
          </Link>
        </div>

        {/* Quick join by code/link */}
        <form onSubmit={handleJoin} className="mx-auto mt-10 max-w-md">
          <div className="flex items-center gap-2 rounded-2xl border border-slate-200 bg-white p-1.5 pl-4 shadow-sm focus-within:border-indigo-400 focus-within:ring-2 focus-within:ring-indigo-100">
            <input
              type="text"
              value={joinInput}
              onChange={(e) => {
                setJoinInput(e.target.value);
                if (joinError) setJoinError('');
              }}
              placeholder="Paste poll link or enter code..."
              className="min-w-0 flex-1 bg-transparent text-sm text-slate-900 placeholder:text-slate-400 focus:outline-none"
              aria-label="Poll code or link"
            />
            <button
              type="submit"
              className="shrink-0 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white transition hover:bg-indigo-700"
            >
              Join
            </button>
          </div>
          {joinError && <p className="mt-2 text-xs font-medium text-rose-600">{joinError}</p>}
        </form>
      </section>

      {/* 3-Step Flow */}
      <section className="mt-20 grid gap-5 sm:mt-24 sm:grid-cols-3">
        {[
          {
            step: '01',
            icon: Zap,
            title: 'Create in seconds',
            description:
              'Add your question, 2–10 options, an optional expiration timer, and choose whether results appear before voting.',
          },
          {
            step: '02',
            icon: QrCode,
            title: 'Share anywhere',
            description:
              'Copy a short /p/code link or display a crisp fullscreen QR code. Audience members vote straight from their phone.',
          },
          {
            step: '03',
            icon: Radio,
            title: 'Watch results live',
            description:
              'Atomic Redis counters and Pub/Sub WebSockets broadcast every vote instantly to every connected viewer.',
          },
        ].map(({ step, icon: Icon, title, description }) => (
          <div
            key={step}
            className="rounded-2xl border border-slate-200 bg-white p-6 shadow-sm transition hover:border-slate-300"
          >
            <div className="flex items-center justify-between">
              <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-slate-100 text-slate-900">
                <Icon className="h-5 w-5" />
              </div>
              <span className="font-mono text-xs font-semibold text-slate-400">{step}</span>
            </div>
            <h2 className="mt-5 text-base font-semibold text-slate-900">{title}</h2>
            <p className="mt-2 text-sm leading-relaxed text-slate-600">{description}</p>
          </div>
        ))}
      </section>

      {/* Architecture highlight strip */}
      <section className="mt-16 flex flex-wrap items-center justify-center gap-x-8 gap-y-3 rounded-2xl border border-slate-200/80 bg-white/60 px-6 py-4 text-xs font-medium text-slate-500">
        <span className="inline-flex items-center gap-1.5">
          <BarChart3 className="h-3.5 w-3.5 text-indigo-600" />
          Lock-free Redis HINCRBY counters
        </span>
        <span className="hidden text-slate-300 sm:inline">•</span>
        <span>Pub/Sub horizontal WebSocket fan-out</span>
        <span className="hidden text-slate-300 sm:inline">•</span>
        <span>Durable MongoDB persistence & auto-hydration</span>
        <span className="hidden text-slate-300 sm:inline">•</span>
        <span>Duplicate-vote & rate-limit guards</span>
      </section>
    </main>
  );
}
