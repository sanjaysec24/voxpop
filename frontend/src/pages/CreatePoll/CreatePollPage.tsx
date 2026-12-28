import { useEffect, useRef, useState } from 'react';
import { AlertCircle } from 'lucide-react';
import { createInitialPollFormState, POLL_DESCRIPTION_MAX_LENGTH } from '../../data/pollDefaults';
import { ApiError } from '../../services/apiClient';
import { createPoll, publishPoll, updatePoll } from '../../services/pollApiService';
import { buildCreatePollApiRequest } from '../../services/pollService';
import { settingsService } from '../../services/settingsService';
import type {
  BackendPoll,
  CreatePollFormState,
  CreatePollPayload,
  CreatePollValidationErrors,
} from '../../types/poll';
import {
  canAddPollOption,
  hasValidationErrors,
  validatePollDraft,
  validatePollPublish,
} from '../../utils/createPollHelpers';
import { CreatePollActions } from '../../components/create-poll/CreatePollActions';
import { CreatePollHeader } from '../../components/create-poll/CreatePollHeader';
import { LivePreviewPanel } from '../../components/create-poll/LivePreviewPanel';
import { PollOptionsEditor } from '../../components/create-poll/PollOptionsEditor';
import { PollQuestionInput } from '../../components/create-poll/PollQuestionInput';
import { PollSettings } from '../../components/create-poll/PollSettings';
import { PollSuccessDialog } from '../../components/create-poll/PollSuccessDialog';

export interface CreatePollPageProps {
  editingPoll?: BackendPoll | null;
  onPollSaved: () => void;
  onViewMyPolls: () => void;
  onNotifyFeedback?: (message: string) => void;
}

export function CreatePollPage({
  editingPoll = null,
  onPollSaved,
  onViewMyPolls,
  onNotifyFeedback,
}: CreatePollPageProps) {
  const initialSavedDefaults = settingsService.loadSettings().pollDefaults;
  const nextOptionSeqRef = useRef(
    Math.max(3, Math.min(4, initialSavedDefaults.defaultMaxOptions) + 1),
  );

  const [formState, setFormState] = useState<CreatePollFormState>(() =>
    createInitialPollFormState(initialSavedDefaults),
  );
  const [errors, setErrors] = useState<CreatePollValidationErrors>({});
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [draftPollId, setDraftPollId] = useState<string | null>(null);
  const [submittedPayload, setSubmittedPayload] =
    useState<CreatePollPayload | null>(null);

  const mountedRef = useRef(true);
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  useEffect(() => {
    if (!editingPoll) {
      setDraftPollId(null);
      return;
    }
    const base = createInitialPollFormState(settingsService.loadSettings().pollDefaults);
    nextOptionSeqRef.current = editingPoll.options.length + 1;
    setDraftPollId(editingPoll.id);
    setFormState({
      question: editingPoll.question,
      description: editingPoll.description ?? '',
      options: editingPoll.options.map((opt, idx) => ({
        id: opt.id || `opt-${idx + 1}`,
        text: opt.text,
      })),
      settings: {
        ...base.settings,
        duration: editingPoll.expiresAt ? '24 Hours' : 'No Expiry',
        allowMultipleSelections: editingPoll.allowMultipleSelections,
      },
    });
    setErrors({});
    setSubmitError(null);
  }, [editingPoll]);

  const handleQuestionChange = (nextQuestion: string) => {
    setFormState((prev) => ({ ...prev, question: nextQuestion }));
    if (errors.question) {
      setErrors((prev) => ({ ...prev, question: undefined }));
    }
  };

  const handleAddOption = () => {
    setFormState((prev) => {
      if (!canAddPollOption(prev.options.length)) return prev;
      const nextId = `opt-${nextOptionSeqRef.current}`;
      nextOptionSeqRef.current += 1;
      return {
        ...prev,
        options: [...prev.options, { id: nextId, text: '' }],
      };
    });
    if (errors.options) {
      setErrors((prev) => ({
        ...prev,
        options: undefined,
        optionIdsWithError: undefined,
      }));
    }
  };

  const handleSubmit = async (status: 'Live' | 'Draft') => {
    if (isSubmitting) return;

    const validationErrors =
      status === 'Live'
        ? validatePollPublish(formState)
        : validatePollDraft(formState);

    if (hasValidationErrors(validationErrors)) {
      setErrors(validationErrors);
      return;
    }

    setErrors({});
    setSubmitError(null);
    setIsSubmitting(true);

    const apiRequest = buildCreatePollApiRequest(formState);
    const origin =
      typeof window !== 'undefined' ? window.location.origin : 'http://localhost:3000';

    let savedPoll: BackendPoll | null = null;
    try {
      if (draftPollId) {
        savedPoll = await updatePoll(draftPollId, apiRequest);
      } else {
        savedPoll = await createPoll(apiRequest);
        if (mountedRef.current) {
          setDraftPollId(savedPoll.id);
        }
      }

      if (status === 'Draft') {
        onPollSaved();
        if (!mountedRef.current) return;
        const shareUrl = `${origin.replace(/\/+$/, '')}/p/${savedPoll.slug}`;
        setSubmittedPayload({
          id: savedPoll.id,
          question: savedPoll.question,
          options: savedPoll.options.map((o) => o.text),
          settings: { ...formState.settings },
          status: 'Draft',
          shareUrl,
          createdAtIso: savedPoll.createdAt,
        });
        onNotifyFeedback?.(`Saved "${savedPoll.question}" as a draft`);
        return;
      }

      try {
        const published = await publishPoll(savedPoll.id);
        onPollSaved();
        if (!mountedRef.current) return;
        const shareUrl = `${origin.replace(/\/+$/, '')}/p/${published.slug}`;
        setDraftPollId(null);
        setSubmittedPayload({
          id: savedPoll.id,
          question: savedPoll.question,
          options: savedPoll.options.map((o) => o.text),
          settings: { ...formState.settings },
          status: 'Live',
          shareUrl,
          createdAtIso: savedPoll.createdAt,
        });
        onNotifyFeedback?.(`Published live poll "${savedPoll.question}"`);
      } catch (publishErr) {
        onPollSaved();
        if (!mountedRef.current) return;
        const reason =
          publishErr instanceof ApiError
            ? publishErr.message
            : 'Failed to publish poll.';
        setSubmitError(
          `Your poll was saved as a draft, but publishing failed: ${reason}`,
        );
      }
    } catch (err) {
      if (!mountedRef.current) return;
      if (err instanceof ApiError) {
        setSubmitError(err.message);
      } else if (err instanceof Error) {
        setSubmitError(err.message);
      } else {
        setSubmitError('Unable to save poll. Please try again.');
      }
    } finally {
      if (mountedRef.current) {
        setIsSubmitting(false);
      }
    }
  };

  const handleResetAndCloseDialog = () => {
    setSubmittedPayload(null);
    if (submittedPayload?.status === 'Live') {
      const latestDefaults = settingsService.loadSettings().pollDefaults;
      nextOptionSeqRef.current =
        Math.max(3, Math.min(4, latestDefaults.defaultMaxOptions) + 1);
      setFormState(createInitialPollFormState(latestDefaults));
      setDraftPollId(null);
    }
    setErrors({});
    setSubmitError(null);
  };

  return (
    <section
      aria-label="Create New Poll workspace"
      className="rounded-[24px] border border-[#EDE3DC] bg-white px-5 py-5 sm:px-8 sm:py-6.5 shadow-[0_14px_34px_-16px_rgba(23,23,23,0.08)]"
    >
      <CreatePollHeader isEditing={Boolean(editingPoll || draftPollId)} />

      {submitError ? (
        <div
          role="alert"
          className="mt-4 flex items-start gap-2.5 rounded-2xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-xs sm:text-sm font-semibold text-[#B91C1C]"
        >
          <AlertCircle className="h-4 w-4 shrink-0 mt-0.5" aria-hidden="true" />
          <span>{submitError}</span>
        </div>
      ) : null}

      <div className="mt-5 grid grid-cols-1 lg:grid-cols-12 gap-6 xl:gap-7 items-stretch">
        <form
          className="lg:col-span-7 flex flex-col justify-between gap-4.5"
          onSubmit={(e) => {
            e.preventDefault();
            void handleSubmit('Live');
          }}
          noValidate
        >
          <div className="space-y-4.5">
            <PollQuestionInput
              value={formState.question}
              onChange={handleQuestionChange}
              error={errors.question}
            />

            <div>
              <div className="flex items-center justify-between mb-1.5">
                <label
                  htmlFor="poll-description-input"
                  className="text-[13px] font-bold text-[#171717]"
                >
                  Description{' '}
                  <span className="font-medium text-[#5F5A56]">(optional)</span>
                </label>
                <span className="text-[11px] font-medium text-[#77716D] tabular-nums">
                  {(formState.description ?? '').length}/{POLL_DESCRIPTION_MAX_LENGTH}
                </span>
              </div>
              <textarea
                id="poll-description-input"
                rows={2}
                maxLength={POLL_DESCRIPTION_MAX_LENGTH}
                value={formState.description ?? ''}
                onChange={(e) =>
                  setFormState((prev) => ({ ...prev, description: e.target.value }))
                }
                placeholder="Add context or instructions for your audience..."
                className="w-full rounded-2xl border border-[#EDE3DC] bg-[#FAF7F2] px-4 py-2.5 text-sm text-[#171717] placeholder:text-[#9CA3AF] focus:border-[#F15A24] focus:bg-white focus:outline-none resize-none"
              />
            </div>

            <PollOptionsEditor
              options={formState.options}
              onChangeOptions={(options) => {
                setFormState((prev) => ({ ...prev, options }));
                if (errors.options || errors.optionIdsWithError) {
                  setErrors((prev) => ({
                    ...prev,
                    options: undefined,
                    optionIdsWithError: undefined,
                  }));
                }
              }}
              onAddOption={handleAddOption}
              error={errors.options}
              errorOptionIds={errors.optionIdsWithError}
            />

            <PollSettings
              settings={formState.settings}
              onChange={(settings) =>
                setFormState((prev) => ({ ...prev, settings }))
              }
            />
          </div>

          <CreatePollActions
            isEditing={Boolean(editingPoll || draftPollId)}
            isSubmitting={isSubmitting}
            onCreatePoll={() => void handleSubmit('Live')}
            onSaveDraft={() => void handleSubmit('Draft')}
          />
        </form>

        <div className="lg:col-span-5 flex flex-col">
          <LivePreviewPanel
            question={formState.question}
            options={formState.options}
          />
        </div>
      </div>

      <PollSuccessDialog
        submission={submittedPayload}
        onClose={() => setSubmittedPayload(null)}
        onCreateAnother={handleResetAndCloseDialog}
        onViewMyPolls={() => {
          setSubmittedPayload(null);
          onViewMyPolls();
        }}
      />
    </section>
  );
}
