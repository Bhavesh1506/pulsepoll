import React, { useMemo, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { AlertCircle, ArrowLeft, Clock, Eye, Loader2, Plus, Trash2 } from 'lucide-react';
import { pollsApi } from '../api/polls';
import { ApiError } from '../api/client';
import { useToast } from '../context/ToastContext';

const MIN_QUESTION = 3;
const MAX_QUESTION = 280;
const MIN_OPTIONS = 2;
const MAX_OPTIONS = 10;
const MAX_OPTION_LEN = 120;

type ExpiryPreset = 'none' | '15m' | '1h' | '24h' | 'custom';

export function CreatePollPage() {
  const navigate = useNavigate();
  const { success } = useToast();

  const [question, setQuestion] = useState('');
  const [options, setOptions] = useState<string[]>(['', '']);
  const [expiryPreset, setExpiryPreset] = useState<ExpiryPreset>('none');
  const [customExpiry, setCustomExpiry] = useState('');
  const [showResultsBeforeVote, setShowResultsBeforeVote] = useState(true);

  const [formError, setFormError] = useState('');
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [isSubmitting, setIsSubmitting] = useState(false);

  // Detect duplicate options live (case-insensitive, trimmed)
  const duplicateSet = useMemo(() => {
    const counts = new Map<string, number>();
    options.forEach((raw) => {
      const normalized = raw.trim().toLowerCase();
      if (normalized) {
        counts.set(normalized, (counts.get(normalized) ?? 0) + 1);
      }
    });
    const dups = new Set<string>();
    counts.forEach((count, key) => {
      if (count > 1) dups.add(key);
    });
    return dups;
  }, [options]);

  const handleOptionChange = (index: number, value: string) => {
    setOptions((prev) => prev.map((opt, i) => (i === index ? value : opt)));
    if (fieldErrors.options || fieldErrors[`options.${index}`]) {
      setFieldErrors((prev) => {
        const next = { ...prev };
        delete next.options;
        delete next[`options.${index}`];
        return next;
      });
    }
  };

  const addOption = () => {
    if (options.length >= MAX_OPTIONS) return;
    setOptions((prev) => [...prev, '']);
  };

  const removeOption = (index: number) => {
    if (options.length <= MIN_OPTIONS) return;
    setOptions((prev) => prev.filter((_, i) => i !== index));
  };

  const computeExpiresAt = (): string | undefined => {
    if (expiryPreset === 'none') return undefined;
    if (expiryPreset === '15m') return new Date(Date.now() + 15 * 60 * 1000).toISOString();
    if (expiryPreset === '1h') return new Date(Date.now() + 60 * 60 * 1000).toISOString();
    if (expiryPreset === '24h') return new Date(Date.now() + 24 * 60 * 60 * 1000).toISOString();
    if (expiryPreset === 'custom' && customExpiry) {
      return new Date(customExpiry).toISOString();
    }
    return undefined;
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setFormError('');
    setFieldErrors({});

    const localErrors: Record<string, string> = {};
    const trimmedQuestion = question.trim();
    if (trimmedQuestion.length < MIN_QUESTION || trimmedQuestion.length > MAX_QUESTION) {
      localErrors.question = `Question must be between ${MIN_QUESTION} and ${MAX_QUESTION} characters.`;
    }

    const trimmedOptions = options.map((o) => o.trim());
    if (trimmedOptions.some((o) => o.length === 0)) {
      localErrors.options = 'Please fill in all option fields or remove empty ones.';
    } else if (duplicateSet.size > 0) {
      localErrors.options = 'All poll options must be unique.';
    }

    if (expiryPreset === 'custom') {
      if (!customExpiry) {
        localErrors.expires_at = 'Please choose an expiration date and time.';
      } else if (new Date(customExpiry).getTime() <= Date.now() + 60_000) {
        localErrors.expires_at = 'Expiration time must be at least 1 minute in the future.';
      }
    }

    if (Object.keys(localErrors).length > 0) {
      setFieldErrors(localErrors);
      return;
    }

    setIsSubmitting(true);
    try {
      const res = await pollsApi.create({
        question: trimmedQuestion,
        options: trimmedOptions,
        expires_at: computeExpiresAt(),
        show_results_before_vote: showResultsBeforeVote,
      });
      success('Poll created! Share the link or QR code to go live.');
      navigate(`/p/${res.poll.slug}?share=1`, { replace: true });
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.details) setFieldErrors(err.details);
        setFormError(err.message);
      } else {
        setFormError('Failed to create poll. Please try again.');
      }
    } finally {
      setIsSubmitting(false);
    }
  };

  return (
    <main className="mx-auto max-w-2xl px-4 py-10 sm:px-6">
      <Link
        to="/dashboard"
        className="inline-flex items-center gap-1.5 text-sm font-medium text-slate-500 transition hover:text-slate-900"
      >
        <ArrowLeft className="h-4 w-4" />
        Back to dashboard
      </Link>

      <div className="mt-5 rounded-2xl border border-slate-200 bg-white p-6 shadow-sm sm:p-8">
        <h1 className="text-2xl font-bold tracking-tight text-slate-900">Create a live poll</h1>
        <p className="mt-1 text-sm text-slate-500">
          Your poll goes live immediately with a shareable link and QR code.
        </p>

        {formError && Object.keys(fieldErrors).length === 0 && (
          <div className="mt-5 flex items-start gap-2.5 rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-3 text-sm text-rose-700">
            <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
            <span>{formError}</span>
          </div>
        )}

        <form onSubmit={handleSubmit} className="mt-7 space-y-6">
          {/* Question */}
          <div>
            <div className="mb-1.5 flex items-center justify-between">
              <label htmlFor="question" className="text-sm font-medium text-slate-800">
                Question
              </label>
              <span
                className={`text-xs tabular-nums ${
                  question.length > MAX_QUESTION ? 'font-semibold text-rose-600' : 'text-slate-400'
                }`}
              >
                {question.length}/{MAX_QUESTION}
              </span>
            </div>
            <textarea
              id="question"
              rows={3}
              maxLength={MAX_QUESTION}
              value={question}
              onChange={(e) => {
                setQuestion(e.target.value);
                if (fieldErrors.question) {
                  setFieldErrors((prev) => ({ ...prev, question: '' }));
                }
              }}
              placeholder="What topic should we cover next in today's session?"
              className={`w-full resize-none rounded-xl border bg-white px-4 py-3 text-sm text-slate-900 placeholder:text-slate-400 transition focus:outline-none focus:ring-2 ${
                fieldErrors.question
                  ? 'border-rose-300 focus:border-rose-500 focus:ring-rose-100'
                  : 'border-slate-200 focus:border-indigo-500 focus:ring-indigo-100'
              }`}
            />
            {fieldErrors.question && (
              <p className="mt-1.5 text-xs font-medium text-rose-600">{fieldErrors.question}</p>
            )}
          </div>

          {/* Options */}
          <div>
            <div className="mb-2 flex items-center justify-between">
              <label className="text-sm font-medium text-slate-800">
                Options <span className="font-normal text-slate-400">({options.length}/{MAX_OPTIONS})</span>
              </label>
            </div>

            <div className="space-y-2.5">
              {options.map((opt, index) => {
                const isDup =
                  opt.trim().length > 0 && duplicateSet.has(opt.trim().toLowerCase());
                return (
                  <div key={index} className="flex items-center gap-2">
                    <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-slate-100 font-mono text-xs font-semibold text-slate-500">
                      {index + 1}
                    </span>
                    <input
                      type="text"
                      maxLength={MAX_OPTION_LEN}
                      value={opt}
                      onChange={(e) => handleOptionChange(index, e.target.value)}
                      placeholder={`Option ${index + 1}`}
                      className={`min-w-0 flex-1 rounded-xl border bg-white px-3.5 py-2.5 text-sm text-slate-900 placeholder:text-slate-400 transition focus:outline-none focus:ring-2 ${
                        isDup || fieldErrors[`options.${index}`]
                          ? 'border-rose-300 focus:border-rose-500 focus:ring-rose-100'
                          : 'border-slate-200 focus:border-indigo-500 focus:ring-indigo-100'
                      }`}
                    />
                    <button
                      type="button"
                      disabled={options.length <= MIN_OPTIONS}
                      onClick={() => removeOption(index)}
                      className="rounded-lg p-2 text-slate-400 transition hover:bg-rose-50 hover:text-rose-600 disabled:cursor-not-allowed disabled:opacity-30"
                      aria-label={`Remove option ${index + 1}`}
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  </div>
                );
              })}
            </div>

            {duplicateSet.size > 0 && (
              <p className="mt-2 text-xs font-medium text-rose-600">
                Duplicate option detected — each option must be unique.
              </p>
            )}
            {fieldErrors.options && duplicateSet.size === 0 && (
              <p className="mt-2 text-xs font-medium text-rose-600">{fieldErrors.options}</p>
            )}

            {options.length < MAX_OPTIONS && (
              <button
                type="button"
                onClick={addOption}
                className="mt-3 inline-flex items-center gap-1.5 rounded-lg border border-dashed border-slate-300 px-3 py-2 text-xs font-medium text-slate-600 transition hover:border-slate-400 hover:bg-slate-50 hover:text-slate-900"
              >
                <Plus className="h-3.5 w-3.5" />
                Add option
              </button>
            )}
          </div>

          {/* Expiration */}
          <div>
            <div className="mb-2 flex items-center gap-1.5 text-sm font-medium text-slate-800">
              <Clock className="h-4 w-4 text-slate-400" />
              Auto-close timer <span className="font-normal text-slate-400">(optional)</span>
            </div>
            <div className="flex flex-wrap gap-2">
              {(
                [
                  { id: 'none', label: 'No expiry' },
                  { id: '15m', label: '15 min' },
                  { id: '1h', label: '1 hour' },
                  { id: '24h', label: '24 hours' },
                  { id: 'custom', label: 'Custom' },
                ] as { id: ExpiryPreset; label: string }[]
              ).map((preset) => (
                <button
                  key={preset.id}
                  type="button"
                  onClick={() => {
                    setExpiryPreset(preset.id);
                    if (fieldErrors.expires_at) {
                      setFieldErrors((prev) => ({ ...prev, expires_at: '' }));
                    }
                  }}
                  className={`rounded-lg px-3 py-1.5 text-xs font-medium transition ${
                    expiryPreset === preset.id
                      ? 'bg-slate-900 text-white shadow-sm'
                      : 'border border-slate-200 bg-white text-slate-600 hover:bg-slate-50'
                  }`}
                >
                  {preset.label}
                </button>
              ))}
            </div>

            {expiryPreset === 'custom' && (
              <div className="mt-3">
                <input
                  type="datetime-local"
                  value={customExpiry}
                  onChange={(e) => setCustomExpiry(e.target.value)}
                  className="w-full rounded-xl border border-slate-200 bg-white px-3.5 py-2.5 text-sm text-slate-900 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-100 sm:w-auto"
                />
              </div>
            )}
            {fieldErrors.expires_at && (
              <p className="mt-1.5 text-xs font-medium text-rose-600">{fieldErrors.expires_at}</p>
            )}
          </div>

          {/* Results visibility toggle */}
          <div className="flex items-start justify-between gap-4 rounded-xl border border-slate-200 bg-slate-50/70 p-4">
            <div className="flex items-start gap-3">
              <div className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-white text-slate-600 shadow-sm ring-1 ring-slate-200">
                <Eye className="h-4 w-4" />
              </div>
              <div>
                <p className="text-sm font-medium text-slate-900">Show live results before voting</p>
                <p className="mt-0.5 text-xs text-slate-500">
                  When off, audience members only see vote counts after submitting their vote (helps prevent anchoring bias).
                </p>
              </div>
            </div>

            <button
              type="button"
              role="switch"
              aria-checked={showResultsBeforeVote}
              onClick={() => setShowResultsBeforeVote((v) => !v)}
              className={`relative mt-1 inline-flex h-6 w-11 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors focus:outline-none focus:ring-2 focus:ring-indigo-500 focus:ring-offset-2 ${
                showResultsBeforeVote ? 'bg-indigo-600' : 'bg-slate-300'
              }`}
            >
              <span
                className={`pointer-events-none inline-block h-5 w-5 transform rounded-full bg-white shadow transition ${
                  showResultsBeforeVote ? 'translate-x-5' : 'translate-x-0'
                }`}
              />
            </button>
          </div>

          {/* Submit */}
          <div className="flex items-center justify-end gap-3 border-t border-slate-100 pt-5">
            <Link
              to="/dashboard"
              className="rounded-xl border border-slate-200 bg-white px-4 py-2.5 text-sm font-medium text-slate-700 transition hover:bg-slate-50"
            >
              Cancel
            </Link>
            <button
              type="submit"
              disabled={isSubmitting}
              className="inline-flex items-center gap-2 rounded-xl bg-slate-900 px-6 py-2.5 text-sm font-semibold text-white shadow-sm transition hover:bg-slate-800 disabled:cursor-not-allowed disabled:opacity-60"
            >
              {isSubmitting && <Loader2 className="h-4 w-4 animate-spin" />}
              {isSubmitting ? 'Launching...' : 'Launch poll'}
            </button>
          </div>
        </form>
      </div>
    </main>
  );
}
