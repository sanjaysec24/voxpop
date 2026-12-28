import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  AlertCircle,
  ArrowLeft,
  Check,
  CheckCircle2,
  Clock,
  Copy,
  Loader2,
  RefreshCw,
  Send,
  Users,
  Wifi,
  WifiOff,
} from 'lucide-react';
import { ApiError } from '../../services/apiClient';
import {
  getPublicPoll,
  getPublicPollResults,
  submitPublicVote,
} from '../../services/publicPollApiService';
import { connectToPollUpdates } from '../../services/pollWebSocketService';
import type { PublicPollItem } from '../../types/explore';
import type {
  PublicPollDetails,
  PublicPollOptionResult,
  PublicPollResults,
  WSConnectionStatus,
} from '../../types/poll';
import { computePublicOptionShares } from '../../utils/explorePollsHelpers';
import { CategoryBadge } from '../../components/explore/CategoryBadge';
import { PollTopicIllustration } from '../../components/explore/PollTopicIllustration';

export interface PublicPollDetailPageProps {
  /** Authoritative backend poll slug (from /p/:slug). */
  slug?: string | null;
  /** Optional curated demo poll when opened from ExplorePollsPage. */
  poll?: PublicPollItem | null;
  votedOptionId?: string | null;
  onSubmitVote?: (pollId: string, optionId: string) => void;
  onBackToExplore?: () => void;
  backLabel?: string;
}

function computePercentage(votes: number, totalVotes: number): number {
  if (totalVotes <= 0) return 0;
  return Math.round((votes / totalVotes) * 10000) / 100;
}

function formatExpiryLabel(poll: PublicPollDetails): string {
  if (poll.isExpired) return 'Expired';
  if (poll.status === 'closed') return 'Closed';
  if (!poll.expiresAt) return 'No expiry';
  const ts = Date.parse(poll.expiresAt);
  if (Number.isNaN(ts)) return 'Active';
  return `Closes ${new Date(ts).toLocaleString(undefined, {
    month: 'short',
    day: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
  })}`;
}

export function PublicPollDetailPage({
  slug = null,
  poll: demoPoll = null,
  votedOptionId: demoVotedOptionId = null,
  onSubmitVote: onDemoSubmitVote,
  onBackToExplore,
  backLabel = 'Back to Explore Polls',
}: PublicPollDetailPageProps) {
  const isLiveBackendMode = Boolean(slug);

  // Live backend state
  const [livePoll, setLivePoll] = useState<PublicPollDetails | null>(null);
  const [liveResults, setLiveResults] = useState<PublicPollResults | null>(null);
  const [isLoading, setIsLoading] = useState<boolean>(isLiveBackendMode);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [notFound, setNotFound] = useState<boolean>(false);

  const [selectedOptionIds, setSelectedOptionIds] = useState<string[]>([]);
  const [hasVotedLive, setHasVotedLive] = useState<boolean>(false);
  const [voteNotice, setVoteNotice] = useState<string | null>(null);
  const [isSubmitting, setIsSubmitting] = useState<boolean>(false);
  const [wsStatus, setWsStatus] = useState<WSConnectionStatus>('disconnected');

  // Shared UI state
  const [demoSelectedId, setDemoSelectedId] = useState<string | null>(demoVotedOptionId);
  const [validationError, setValidationError] = useState<string | null>(null);
  const [copiedLink, setCopiedLink] = useState(false);

  const mountedRef = useRef(true);
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const loadLivePollAndResults = useCallback(async () => {
    if (!slug) return;
    setIsLoading(true);
    setLoadError(null);
    setNotFound(false);

    try {
      const [pollData, resultsData] = await Promise.all([
        getPublicPoll(slug),
        getPublicPollResults(slug),
      ]);
      if (!mountedRef.current) return;
      setLivePoll(pollData);
      setLiveResults(resultsData);
    } catch (err) {
      if (!mountedRef.current) return;
      if (err instanceof ApiError && err.isNotFound) {
        setNotFound(true);
        setLoadError('This poll could not be found or is no longer available.');
      } else if (err instanceof ApiError) {
        setLoadError(err.message);
      } else {
        setLoadError('Unable to load poll details. Please check your connection.');
      }
    } finally {
      if (mountedRef.current) {
        setIsLoading(false);
      }
    }
  }, [slug]);

  useEffect(() => {
    if (!isLiveBackendMode || !slug) return;
    setSelectedOptionIds([]);
    setHasVotedLive(false);
    setVoteNotice(null);
    setValidationError(null);
    void loadLivePollAndResults();
  }, [isLiveBackendMode, slug, loadLivePollAndResults]);

  // Connect WebSocket for live updates once poll is loaded
  useEffect(() => {
    if (!isLiveBackendMode || !slug || !livePoll) return;

    const disconnect = connectToPollUpdates(slug, {
      onStatusChange: (status) => {
        if (mountedRef.current) setWsStatus(status);
      },
      onResultsSnapshot: (snapshot) => {
        if (!mountedRef.current) return;
        setLiveResults(snapshot);
        if (snapshot.status === 'closed') {
          setLivePoll((prev) => (prev ? { ...prev, status: 'closed' } : prev));
        }
      },
      onVoteUpdate: (update) => {
        if (!mountedRef.current) return;
        setLiveResults((prev) => {
          if (!prev || prev.pollId !== update.pollId) return prev;
          const totalVotes = update.totalVotes;
          const updatedOptions: PublicPollOptionResult[] = prev.options.map((opt) => {
            const votes = update.optionCounts[opt.id] ?? 0;
            return {
              id: opt.id,
              text: opt.text,
              votes,
              percentage: computePercentage(votes, totalVotes),
            };
          });
          return {
            ...prev,
            totalVotes,
            options: updatedOptions,
          };
        });
      },
      onPollClosed: () => {
        if (!mountedRef.current) return;
        setLivePoll((prev) => (prev ? { ...prev, status: 'closed' } : prev));
      },
      onPollExpired: () => {
        if (!mountedRef.current) return;
        setLivePoll((prev) =>
          prev ? { ...prev, status: 'closed', isExpired: true } : prev,
        );
      },
    });

    return () => {
      disconnect();
    };
  }, [isLiveBackendMode, slug, livePoll?.slug]);

  const shareUrl = useMemo(() => {
    const origin =
      typeof window !== 'undefined' ? window.location.origin : 'http://localhost:3000';
    const activeSlug = slug || demoPoll?.shareSlug || '';
    return `${origin}/p/${activeSlug}`;
  }, [slug, demoPoll?.shareSlug]);

  const handleCopyShareUrl = () => {
    if (navigator.clipboard?.writeText) {
      navigator.clipboard.writeText(shareUrl).catch(() => {});
    }
    setCopiedLink(true);
    window.setTimeout(() => setCopiedLink(false), 2500);
  };

  // --- Live Backend Render ---
  if (isLiveBackendMode) {
    if (isLoading) {
      return (
        <section
          aria-label="Loading public poll"
          className="rounded-[24px] border border-[#EDE3DC] bg-white p-8 sm:p-12 shadow-[0_14px_34px_-16px_rgba(23,23,23,0.08)] flex flex-col items-center justify-center gap-3"
        >
          <Loader2 className="h-7 w-7 animate-spin text-[#F15A24]" aria-hidden="true" />
          <p className="text-sm font-semibold text-[#5F5A56]">Loading live poll...</p>
        </section>
      );
    }

    if (loadError || !livePoll) {
      return (
        <section
          role="alert"
          className="rounded-[24px] border border-[#EDE3DC] bg-white p-8 sm:p-12 shadow-[0_14px_34px_-16px_rgba(23,23,23,0.08)] flex flex-col items-center justify-center text-center"
        >
          <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-[#FEE2E2] text-[#DC2626]">
            <AlertCircle className="h-6 w-6" aria-hidden="true" />
          </div>
          <h1 className="mt-4 text-xl font-extrabold text-[#171717]">
            {notFound ? 'Poll Not Found' : 'Unable to Load Poll'}
          </h1>
          <p className="mt-1.5 max-w-md text-sm text-[#5F5A56]">
            {loadError ?? 'This poll is unavailable.'}
          </p>
          <div className="mt-5 flex flex-wrap items-center gap-3">
            {onBackToExplore ? (
              <button
                type="button"
                onClick={onBackToExplore}
                className="inline-flex min-h-[40px] items-center gap-1.5 rounded-full border border-[#EDE3DC] bg-[#FAF7F2] px-4 text-xs sm:text-sm font-semibold text-[#171717] hover:bg-[#FFF0E7] cursor-pointer"
              >
                <ArrowLeft className="h-4 w-4" aria-hidden="true" />
                <span>{backLabel}</span>
              </button>
            ) : null}
            {!notFound ? (
              <button
                type="button"
                onClick={() => void loadLivePollAndResults()}
                className="inline-flex min-h-[40px] items-center gap-1.5 rounded-full bg-gradient-to-r from-[#FF6A1A] to-[#F04400] px-5 text-xs sm:text-sm font-bold text-white cursor-pointer"
              >
                <RefreshCw className="h-4 w-4" aria-hidden="true" />
                <span>Retry</span>
              </button>
            ) : null}
          </div>
        </section>
      );
    }

    const isPollClosedOrExpired = livePoll.status === 'closed' || livePoll.isExpired;
    const showResultsMode = hasVotedLive || isPollClosedOrExpired;
    const totalVotes = liveResults?.totalVotes ?? 0;

    const displayOptions: PublicPollOptionResult[] =
      liveResults?.options && liveResults.options.length > 0
        ? liveResults.options
        : livePoll.options.map((opt) => ({
            id: opt.id,
            text: opt.text,
            votes: 0,
            percentage: 0,
          }));

    const handleToggleOption = (optionId: string) => {
      if (showResultsMode || isSubmitting) return;
      setValidationError(null);
      if (livePoll.allowMultipleSelections) {
        setSelectedOptionIds((prev) =>
          prev.includes(optionId)
            ? prev.filter((id) => id !== optionId)
            : [...prev, optionId],
        );
      } else {
        setSelectedOptionIds([optionId]);
      }
    };

    const handleLiveVoteSubmit = async () => {
      if (showResultsMode || isSubmitting) return;

      if (selectedOptionIds.length === 0) {
        setValidationError('Please select at least one option before submitting your vote.');
        return;
      }
      if (!livePoll.allowMultipleSelections && selectedOptionIds.length > 1) {
        setValidationError('This poll only allows selecting one option.');
        return;
      }

      setValidationError(null);
      setIsSubmitting(true);

      try {
        await submitPublicVote(livePoll.slug, selectedOptionIds);
        if (!mountedRef.current) return;
        setHasVotedLive(true);
        setVoteNotice('Vote recorded for this browser.');
        const latest = await getPublicPollResults(livePoll.slug);
        if (mountedRef.current) {
          setLiveResults(latest);
        }
      } catch (err) {
        if (!mountedRef.current) return;
        if (err instanceof ApiError) {
          if (err.isConflict) {
            // 409: already voted or poll closed/expired
            if (err.message.toLowerCase().includes('already voted')) {
              setHasVotedLive(true);
              setVoteNotice("You've already voted on this poll.");
            } else {
              setLivePoll((prev) => (prev ? { ...prev, status: 'closed' } : prev));
              setValidationError(err.message);
            }
            try {
              const latest = await getPublicPollResults(livePoll.slug);
              if (mountedRef.current) setLiveResults(latest);
            } catch {
              // Ignore secondary refresh failure
            }
          } else {
            setValidationError(err.message);
          }
        } else {
          setValidationError('Unable to submit your vote. Please try again.');
        }
      } finally {
        if (mountedRef.current) {
          setIsSubmitting(false);
        }
      }
    };

    return (
      <section
        aria-label="Public poll voting detail"
        className="rounded-[24px] border border-[#EDE3DC] bg-white p-5 sm:p-8 shadow-[0_14px_34px_-16px_rgba(23,23,23,0.08)]"
      >
        <div className="flex flex-wrap items-center justify-between gap-3">
          {onBackToExplore ? (
            <button
              type="button"
              onClick={onBackToExplore}
              className="inline-flex min-h-[38px] items-center gap-1.5 rounded-full border border-[#EDE3DC] bg-[#FAF7F2] px-4 text-xs sm:text-sm font-semibold text-[#171717] hover:bg-[#FFF0E7] hover:text-[#F04400] transition-colors cursor-pointer"
            >
              <ArrowLeft className="h-4 w-4" aria-hidden="true" />
              <span>{backLabel}</span>
            </button>
          ) : (
            <span className="inline-flex items-center gap-2 rounded-full border border-[#EDE3DC] bg-[#FAF7F2] px-3.5 py-1.5 text-xs font-bold text-[#171717]">
              {wsStatus === 'connected' ? (
                <>
                  <Wifi className="h-3.5 w-3.5 text-[#16A34A]" aria-hidden="true" />
                  <span>Live Results</span>
                </>
              ) : wsStatus === 'reconnecting' || wsStatus === 'connecting' ? (
                <>
                  <Loader2 className="h-3.5 w-3.5 animate-spin text-[#F15A24]" aria-hidden="true" />
                  <span>{wsStatus === 'reconnecting' ? 'Reconnecting...' : 'Connecting...'}</span>
                </>
              ) : (
                <>
                  <WifiOff className="h-3.5 w-3.5 text-[#77716D]" aria-hidden="true" />
                  <span>Offline</span>
                </>
              )}
            </span>
          )}

          <button
            type="button"
            onClick={handleCopyShareUrl}
            className="inline-flex min-h-[38px] items-center gap-1.5 rounded-full border border-[#EDE3DC] bg-white px-4 text-xs font-semibold text-[#171717] hover:border-[#FF5A0A] hover:text-[#FF5A0A] transition-colors cursor-pointer"
          >
            {copiedLink ? (
              <>
                <Check className="h-3.5 w-3.5 text-[#16A34A]" aria-hidden="true" />
                <span>Link Copied</span>
              </>
            ) : (
              <>
                <Copy className="h-3.5 w-3.5" aria-hidden="true" />
                <span>Copy Public Link</span>
              </>
            )}
          </button>
        </div>

        <div className="mt-5 grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
          <div className="lg:col-span-8">
            <div className="flex flex-wrap items-center gap-2.5">
              <span
                className={`rounded-full px-3 py-1 text-xs font-bold ${
                  isPollClosedOrExpired
                    ? 'bg-[#F3F4F6] text-[#171717]'
                    : 'bg-[#FFF0E7] text-[#F15A24]'
                }`}
              >
                {livePoll.isExpired
                  ? 'Expired'
                  : livePoll.status === 'closed'
                    ? 'Closed'
                    : 'Live Poll'}
              </span>
              <span className="rounded-full border border-[#EDE3DC] bg-[#FAF7F2] px-3 py-1 text-xs font-semibold text-[#5F5A56]">
                {livePoll.allowMultipleSelections ? 'Multiple choice' : 'Single choice'}
              </span>
              <span className="inline-flex items-center gap-1 text-xs font-semibold text-[#5F5A56]">
                <Clock className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{formatExpiryLabel(livePoll)}</span>
              </span>
            </div>

            <h1 className="mt-3 text-2xl sm:text-[30px] font-extrabold leading-tight tracking-[-0.025em] text-[#171717]">
              {livePoll.question}
            </h1>

            {livePoll.description ? (
              <p className="mt-2 text-sm sm:text-[15px] leading-relaxed text-[#5F5A56]">
                {livePoll.description}
              </p>
            ) : null}

            <div
              role={livePoll.allowMultipleSelections ? 'group' : 'radiogroup'}
              aria-label="Poll answer options"
              className="mt-6 space-y-3"
            >
              {displayOptions.map((option) => {
                const isSelected = selectedOptionIds.includes(option.id);

                if (showResultsMode) {
                  return (
                    <div
                      key={option.id}
                      className={`relative overflow-hidden rounded-2xl border px-4 py-3.5 transition-all ${
                        isSelected && hasVotedLive
                          ? 'border-[#FF5A0A] bg-[#FFF8F3]'
                          : 'border-[#EDE3DC] bg-[#FAF7F2]/60'
                      }`}
                    >
                      <div
                        className="pointer-events-none absolute inset-y-0 left-0 bg-[#FFE3D0]/55 transition-all duration-500"
                        style={{ width: `${Math.min(100, Math.max(0, option.percentage))}%` }}
                        aria-hidden="true"
                      />
                      <div className="relative z-10 flex items-center justify-between gap-3">
                        <span className="inline-flex items-center gap-2 text-sm font-bold text-[#171717]">
                          {isSelected && hasVotedLive ? (
                            <CheckCircle2
                              className="h-4.5 w-4.5 text-[#FF5A0A] shrink-0"
                              aria-hidden="true"
                            />
                          ) : null}
                          <span>{option.text}</span>
                        </span>
                        <span className="text-xs sm:text-sm font-extrabold text-[#171717] tabular-nums">
                          {option.percentage}%{' '}
                          <span className="font-medium text-[#5F5A56]">
                            ({option.votes.toLocaleString()})
                          </span>
                        </span>
                      </div>
                    </div>
                  );
                }

                return (
                  <button
                    key={option.id}
                    type="button"
                    role={livePoll.allowMultipleSelections ? 'checkbox' : 'radio'}
                    aria-checked={isSelected}
                    disabled={isSubmitting}
                    onClick={() => handleToggleOption(option.id)}
                    className={`flex w-full items-center justify-between gap-3 rounded-2xl border px-4 py-3.5 text-left transition-all cursor-pointer disabled:opacity-65 ${
                      isSelected
                        ? 'border-[#FF5A0A] bg-[#FFF4EC] ring-2 ring-[#FFE3D0]'
                        : 'border-[#EDE3DC] bg-[#FAF7F2]/70 hover:border-[#F5CBB5] hover:bg-white'
                    }`}
                  >
                    <span className="flex items-center gap-3">
                      <span
                        className={`flex h-5 w-5 shrink-0 items-center justify-center border-2 ${
                          livePoll.allowMultipleSelections ? 'rounded-md' : 'rounded-full'
                        } ${isSelected ? 'border-[#FF5A0A]' : 'border-[#9CA3AF]'}`}
                      >
                        {isSelected ? (
                          <span
                            className={`h-2.5 w-2.5 bg-[#FF5A0A] ${
                              livePoll.allowMultipleSelections ? 'rounded-xs' : 'rounded-full'
                            }`}
                          />
                        ) : null}
                      </span>
                      <span className="text-sm font-bold text-[#171717]">
                        {option.text}
                      </span>
                    </span>
                  </button>
                );
              })}
            </div>

            {validationError ? (
              <p role="alert" className="mt-2.5 text-xs font-semibold text-[#DC2626]">
                {validationError}
              </p>
            ) : null}

            <div className="mt-6 flex flex-wrap items-center justify-between gap-3 border-t border-[#F2E5DC] pt-5">
              <div className="flex items-center gap-4 text-xs sm:text-sm font-semibold text-[#5F5A56]">
                <span className="inline-flex items-center gap-1.5 text-[#171717] font-bold tabular-nums">
                  <Users className="h-4 w-4 text-[#FF5A0A]" aria-hidden="true" />
                  <span>{totalVotes.toLocaleString()} total votes</span>
                </span>
                <span>
                  Status:{' '}
                  {livePoll.isExpired
                    ? 'Expired'
                    : livePoll.status === 'closed'
                      ? 'Closed'
                      : 'Published'}
                </span>
              </div>

              {hasVotedLive ? (
                <span
                  role="status"
                  className="inline-flex items-center gap-1.5 rounded-full bg-[#EAF7E5] px-4 py-2 text-xs font-bold text-[#16A34A]"
                >
                  <CheckCircle2 className="h-4 w-4" aria-hidden="true" />
                  <span>{voteNotice ?? 'Vote recorded for this browser'}</span>
                </span>
              ) : isPollClosedOrExpired ? (
                <span
                  role="status"
                  className="inline-flex items-center gap-1.5 rounded-full bg-[#F3F4F6] px-4 py-2 text-xs font-bold text-[#5F5A56]"
                >
                  <span>Voting is closed for this poll</span>
                </span>
              ) : (
                <button
                  type="button"
                  disabled={isSubmitting}
                  onClick={() => void handleLiveVoteSubmit()}
                  className="inline-flex min-h-[44px] items-center justify-center gap-2 rounded-full bg-gradient-to-r from-[#FF6A1A] to-[#F04400] px-6 text-sm font-bold text-white cursor-pointer shadow-[0_10px_22px_-6px_rgba(240,68,0,0.48)] hover:brightness-105 disabled:opacity-65 disabled:cursor-not-allowed"
                >
                  {isSubmitting ? (
                    <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
                  ) : (
                    <Send className="h-4 w-4" aria-hidden="true" />
                  )}
                  <span>{isSubmitting ? 'Submitting...' : 'Submit Vote'}</span>
                </button>
              )}
            </div>
          </div>

          <aside className="lg:col-span-4 rounded-[20px] border border-[#FFE3D0] bg-gradient-to-br from-[#FFF9F4] to-[#FFE8D8] p-5 space-y-4">
            <div className="flex items-center justify-center py-2">
              <PollTopicIllustration kind="laptop" />
            </div>

            <div className="rounded-2xl bg-white/85 p-4 border border-white">
              <p className="text-[11px] font-bold uppercase tracking-wider text-[#77716D]">
                Real-Time Stream
              </p>
              <p className="mt-1 text-sm font-extrabold text-[#171717] capitalize">
                {wsStatus}
              </p>
              <p className="text-xs font-medium text-[#5F5A56]">
                {totalVotes === 0
                  ? 'No votes yet — be the first to vote!'
                  : 'Results update automatically as votes arrive.'}
              </p>
            </div>

            <div className="rounded-2xl bg-white/85 p-4 border border-white">
              <p className="text-[11px] font-bold uppercase tracking-wider text-[#77716D]">
                Public Share Link
              </p>
              <p className="mt-1 truncate text-xs font-semibold text-[#171717]">
                {shareUrl}
              </p>
            </div>
          </aside>
        </div>
      </section>
    );
  }

  // --- Curated Explore Demo Mode Fallback (when opened from ExplorePollsPage) ---
  if (!demoPoll) return null;

  const demoHasVoted = Boolean(demoVotedOptionId);
  const demoOptionShares = computePublicOptionShares(demoPoll.options);

  const handleDemoVoteSubmit = () => {
    if (demoHasVoted || demoPoll.status === 'Closed') return;
    if (!demoSelectedId) {
      setValidationError('Please select an answer option before submitting your vote.');
      return;
    }
    setValidationError(null);
    onDemoSubmitVote?.(demoPoll.id, demoSelectedId);
  };

  return (
    <section
      aria-label="Public poll voting detail"
      className="rounded-[24px] border border-[#EDE3DC] bg-white p-5 sm:p-8 shadow-[0_14px_34px_-16px_rgba(23,23,23,0.08)]"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        {onBackToExplore ? (
          <button
            type="button"
            onClick={onBackToExplore}
            className="inline-flex min-h-[38px] items-center gap-1.5 rounded-full border border-[#EDE3DC] bg-[#FAF7F2] px-4 text-xs sm:text-sm font-semibold text-[#171717] hover:bg-[#FFF0E7] hover:text-[#F04400] transition-colors cursor-pointer"
          >
            <ArrowLeft className="h-4 w-4" aria-hidden="true" />
            <span>{backLabel}</span>
          </button>
        ) : null}

        <button
          type="button"
          onClick={handleCopyShareUrl}
          className="inline-flex min-h-[38px] items-center gap-1.5 rounded-full border border-[#EDE3DC] bg-white px-4 text-xs font-semibold text-[#171717] hover:border-[#FF5A0A] hover:text-[#FF5A0A] transition-colors cursor-pointer"
        >
          {copiedLink ? (
            <>
              <Check className="h-3.5 w-3.5 text-[#16A34A]" aria-hidden="true" />
              <span>Link Copied</span>
            </>
          ) : (
            <>
              <Copy className="h-3.5 w-3.5" aria-hidden="true" />
              <span>Copy Public Link</span>
            </>
          )}
        </button>
      </div>

      <div className="mt-5 grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
        <div className="lg:col-span-8">
          <div className="flex flex-wrap items-center gap-2.5">
            <CategoryBadge variant={demoPoll.badge} />
            <span className="rounded-full border border-[#EDE3DC] bg-[#FAF7F2] px-3 py-1 text-xs font-semibold text-[#5F5A56]">
              {demoPoll.category}
            </span>
            <span
              className={`inline-flex items-center gap-1 text-xs font-semibold ${
                demoPoll.isUrgentEnding ? 'text-[#DC2626]' : 'text-[#5F5A56]'
              }`}
            >
              <Clock className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{demoPoll.endsInLabel}</span>
            </span>
          </div>

          <h1 className="mt-3 text-2xl sm:text-[30px] font-extrabold leading-tight tracking-[-0.025em] text-[#171717]">
            {demoPoll.question}
          </h1>

          <p className="mt-2 text-sm sm:text-[15px] leading-relaxed text-[#5F5A56]">
            {demoPoll.description}
          </p>

          <div
            role="radiogroup"
            aria-label="Poll answer options"
            className="mt-6 space-y-3"
          >
            {demoOptionShares.map((option) => {
              const isSelected = demoSelectedId === option.id;
              const isVotedChoice = demoVotedOptionId === option.id;

              if (demoHasVoted || demoPoll.status === 'Closed') {
                return (
                  <div
                    key={option.id}
                    className={`relative overflow-hidden rounded-2xl border px-4 py-3.5 transition-all ${
                      isVotedChoice
                        ? 'border-[#FF5A0A] bg-[#FFF8F3]'
                        : 'border-[#EDE3DC] bg-[#FAF7F2]/60'
                    }`}
                  >
                    <div
                      className="pointer-events-none absolute inset-y-0 left-0 bg-[#FFE3D0]/55 transition-all duration-500"
                      style={{ width: `${option.percentage}%` }}
                      aria-hidden="true"
                    />
                    <div className="relative z-10 flex items-center justify-between gap-3">
                      <span className="inline-flex items-center gap-2 text-sm font-bold text-[#171717]">
                        {isVotedChoice ? (
                          <CheckCircle2
                            className="h-4.5 w-4.5 text-[#FF5A0A] shrink-0"
                            aria-hidden="true"
                          />
                        ) : null}
                        <span>{option.text}</span>
                      </span>
                      <span className="text-xs sm:text-sm font-extrabold text-[#171717] tabular-nums">
                        {option.percentage}%{' '}
                        <span className="font-medium text-[#5F5A56]">
                          ({option.votes.toLocaleString()})
                        </span>
                      </span>
                    </div>
                  </div>
                );
              }

              return (
                <button
                  key={option.id}
                  type="button"
                  role="radio"
                  aria-checked={isSelected}
                  onClick={() => {
                    setDemoSelectedId(option.id);
                    setValidationError(null);
                  }}
                  className={`flex w-full items-center justify-between gap-3 rounded-2xl border px-4 py-3.5 text-left transition-all cursor-pointer ${
                    isSelected
                      ? 'border-[#FF5A0A] bg-[#FFF4EC] ring-2 ring-[#FFE3D0]'
                      : 'border-[#EDE3DC] bg-[#FAF7F2]/70 hover:border-[#F5CBB5] hover:bg-white'
                  }`}
                >
                  <span className="flex items-center gap-3">
                    <span
                      className={`flex h-5 w-5 shrink-0 items-center justify-center rounded-full border-2 ${
                        isSelected ? 'border-[#FF5A0A]' : 'border-[#9CA3AF]'
                      }`}
                    >
                      {isSelected ? (
                        <span className="h-2.5 w-2.5 rounded-full bg-[#FF5A0A]" />
                      ) : null}
                    </span>
                    <span className="text-sm font-bold text-[#171717]">
                      {option.text}
                    </span>
                  </span>
                </button>
              );
            })}
          </div>

          {validationError ? (
            <p role="alert" className="mt-2.5 text-xs font-semibold text-[#DC2626]">
              {validationError}
            </p>
          ) : null}

          <div className="mt-6 flex flex-wrap items-center justify-between gap-3 border-t border-[#F2E5DC] pt-5">
            <div className="flex items-center gap-4 text-xs sm:text-sm font-semibold text-[#5F5A56]">
              <span className="inline-flex items-center gap-1.5 text-[#171717] font-bold tabular-nums">
                <Users className="h-4 w-4 text-[#FF5A0A]" aria-hidden="true" />
                <span>{demoPoll.votesCount.toLocaleString()} total votes</span>
              </span>
              <span>Status: {demoPoll.status}</span>
            </div>

            {demoHasVoted ? (
              <span
                role="status"
                className="inline-flex items-center gap-1.5 rounded-full bg-[#EAF7E5] px-4 py-2 text-xs font-bold text-[#16A34A]"
              >
                <CheckCircle2 className="h-4 w-4" aria-hidden="true" />
                <span>Vote recorded for this browser</span>
              </span>
            ) : (
              <button
                type="button"
                onClick={handleDemoVoteSubmit}
                className="inline-flex min-h-[44px] items-center justify-center gap-2 rounded-full bg-gradient-to-r from-[#FF6A1A] to-[#F04400] px-6 text-sm font-bold text-white cursor-pointer shadow-[0_10px_22px_-6px_rgba(240,68,0,0.48)] hover:brightness-105"
              >
                <Send className="h-4 w-4" aria-hidden="true" />
                <span>Submit Vote</span>
              </button>
            )}
          </div>
        </div>

        <aside className="lg:col-span-4 rounded-[20px] border border-[#FFE3D0] bg-gradient-to-br from-[#FFF9F4] to-[#FFE8D8] p-5 space-y-4">
          <div className="flex items-center justify-center py-2">
            <PollTopicIllustration kind={demoPoll.illustration} />
          </div>

          <div className="rounded-2xl bg-white/85 p-4 border border-white">
            <p className="text-[11px] font-bold uppercase tracking-wider text-[#77716D]">
              Sample Poll Creator
            </p>
            <p className="mt-1 text-sm font-extrabold text-[#171717]">
              {demoPoll.creatorName}
            </p>
            <p className="text-xs font-medium text-[#5F5A56]">{demoPoll.creatorRole}</p>
          </div>

          <div className="rounded-2xl bg-white/85 p-4 border border-white">
            <p className="text-[11px] font-bold uppercase tracking-wider text-[#77716D]">
              Public Share Link
            </p>
            <p className="mt-1 truncate text-xs font-semibold text-[#171717]">
              {shareUrl}
            </p>
          </div>
        </aside>
      </div>
    </section>
  );
}
