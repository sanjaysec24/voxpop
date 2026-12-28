import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { AlertCircle, ArrowLeft, Loader2, RefreshCw } from 'lucide-react';
import { useAuth } from '../../contexts/AuthContext';
import { ApiError } from '../../services/apiClient';
import {
  fetchAllCreatorPolls,
  fetchEligiblePollsTotalVotes,
} from '../../services/analyticsService';
import {
  buildUpdateProfileRequest,
  fetchMyProfile,
  mapBackendProfileToCreatorProfile,
  updateMyProfile,
} from '../../services/profileService';
import type {
  CreatorBasicInfo,
  CreatorProfileData,
  CreatorStatsSummary,
} from '../../types/profile';
import { calculateProfileCompleteness } from '../../utils/profileHelpers';
import { AboutBioCard } from '../../components/profile/AboutBioCard';
import { BasicInformationCard } from '../../components/profile/BasicInformationCard';
import { CreatorStatsCard } from '../../components/profile/CreatorStatsCard';
import { EditBasicInfoModal } from '../../components/profile/EditBasicInfoModal';
import { EditProfileModal } from '../../components/profile/EditProfileModal';
import { ProfileCover } from '../../components/profile/ProfileCover';
import { ProfileIdentity } from '../../components/profile/ProfileIdentity';
import { PublicProfilePreviewModal } from '../../components/profile/PublicProfilePreviewModal';
import { SkillsInterestsCard } from '../../components/profile/SkillsInterestsCard';

export interface ProfilePageProps {
  onBack: () => void;
  onNotifyFeedback?: (message: string) => void;
}

export function ProfilePage({ onBack, onNotifyFeedback }: ProfilePageProps) {
  const { user, isAuthenticated } = useAuth();
  const [profile, setProfile] = useState<CreatorProfileData | null>(null);
  const [backendCompleteness, setBackendCompleteness] = useState<{
    completed: number;
    total: number;
    percentage: number;
  } | null>(null);
  const [stats, setStats] = useState<CreatorStatsSummary>({
    pollsCreated: 0,
    totalVotesLabel: '0',
    avgEngagementLabel: 'N/A',
  });
  const [isLoading, setIsLoading] = useState(true);
  const [isSaving, setIsSaving] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [saveError, setSaveError] = useState<string | null>(null);
  const [editProfileOpen, setEditProfileOpen] = useState(false);
  const [editBasicInfoOpen, setEditBasicInfoOpen] = useState(false);
  const [publicViewOpen, setPublicViewOpen] = useState(false);

  const mountedRef = useRef(true);
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const loadProfileAndStats = useCallback(async () => {
    if (!isAuthenticated || !user?.id) {
      setProfile(null);
      setIsLoading(false);
      return;
    }

    setIsLoading(true);
    setLoadError(null);

    try {
      const [backendProfile, pollsRes] = await Promise.all([
        fetchMyProfile(),
        fetchAllCreatorPolls(),
      ]);

      const votesSummary = await fetchEligiblePollsTotalVotes(pollsRes.polls);
      if (!mountedRef.current) return;

      const totalVotesLabel =
        votesSummary.eligibleCount === 0
          ? '0'
          : votesSummary.totalVotes === null
            ? 'N/A'
            : votesSummary.failedCount > 0 || pollsRes.pollsListIncomplete
              ? `${votesSummary.totalVotes.toLocaleString()}*`
              : votesSummary.totalVotes.toLocaleString();

      const nextStats: CreatorStatsSummary = {
        pollsCreated: pollsRes.totalBackendPolls,
        totalVotesLabel,
        avgEngagementLabel: 'N/A',
      };

      setStats(nextStats);
      setBackendCompleteness(backendProfile.completeness);
      setProfile(mapBackendProfileToCreatorProfile(backendProfile, nextStats));
    } catch (err) {
      if (!mountedRef.current) return;
      setLoadError(
        err instanceof ApiError
          ? err.message
          : 'Unable to load your creator profile.',
      );
    } finally {
      if (mountedRef.current) {
        setIsLoading(false);
      }
    }
  }, [isAuthenticated, user?.id]);

  useEffect(() => {
    void loadProfileAndStats();
  }, [loadProfileAndStats]);

  const completeness = useMemo(() => {
    if (!profile) {
      return { completed: 0, total: 8, percentage: 0, items: [] };
    }
    const base = calculateProfileCompleteness(profile);
    if (backendCompleteness) {
      return {
        ...base,
        completed: backendCompleteness.completed,
        total: backendCompleteness.total,
        percentage: backendCompleteness.percentage,
      };
    }
    return base;
  }, [profile, backendCompleteness]);

  const persistProfileUpdate = async (
    updater: (prev: CreatorProfileData) => CreatorProfileData,
    successMessage: string,
  ) => {
    if (!profile || isSaving) return;
    const candidate = updater(profile);
    setSaveError(null);
    setIsSaving(true);

    try {
      const updated = await updateMyProfile(buildUpdateProfileRequest(candidate));
      if (!mountedRef.current) return;
      setBackendCompleteness(updated.completeness);
      setProfile(mapBackendProfileToCreatorProfile(updated, stats));
      onNotifyFeedback?.(successMessage);
    } catch (err) {
      if (!mountedRef.current) return;
      setSaveError(
        err instanceof ApiError
          ? err.message
          : 'Unable to save profile changes. Please try again.',
      );
    } finally {
      if (mountedRef.current) {
        setIsSaving(false);
      }
    }
  };

  const handleUploadCover = (_dataUrl: string) => {
    setSaveError(
      'Direct image file upload is not supported yet. Use Edit Profile to set an http:// or https:// cover URL.',
    );
  };

  const handleResetCover = () => {
    void persistProfileUpdate(
      (prev) => ({ ...prev, coverUrl: null }),
      'Profile cover banner cleared.',
    );
  };

  const handleUploadAvatar = (_dataUrl: string) => {
    setSaveError(
      'Direct image file upload is not supported yet. Use Edit Profile to set an http:// or https:// avatar URL.',
    );
  };

  const handleRemoveAvatar = () => {
    void persistProfileUpdate(
      (prev) => ({ ...prev, avatarUrl: null }),
      'Profile photo removed.',
    );
  };

  const handleRestoreDefaultAvatar = () => {
    void persistProfileUpdate(
      (prev) => ({ ...prev, avatarUrl: null }),
      'Default initials avatar restored.',
    );
  };

  const handleSaveBio = (nextBio: string) => {
    void persistProfileUpdate(
      (prev) => ({ ...prev, bio: nextBio }),
      nextBio ? 'Creator bio saved.' : 'Creator bio cleared.',
    );
  };

  const handleChangeSkills = (nextSkills: string[]) => {
    void persistProfileUpdate(
      (prev) => ({ ...prev, skills: nextSkills }),
      'Skills & interests updated.',
    );
  };

  const handleSaveBasicInfo = (nextBasicInfo: CreatorBasicInfo) => {
    void persistProfileUpdate(
      (prev) => ({ ...prev, basicInfo: nextBasicInfo }),
      'Basic information updated.',
    );
  };

  const handleSaveIdentity = (updates: {
    fullName: string;
    role: string;
    headline: string;
    avatarUrl: string;
    coverUrl: string;
  }) => {
    void persistProfileUpdate(
      (prev) => ({
        ...prev,
        fullName: updates.fullName,
        role: updates.role,
        headline: updates.headline,
        avatarUrl: updates.avatarUrl || null,
        coverUrl: updates.coverUrl || null,
      }),
      'Creator profile updated.',
    );
  };

  if (isLoading) {
    return (
      <div className="flex items-center justify-center gap-2.5 rounded-[24px] border border-[#EDE3DC] bg-white py-20 text-sm font-semibold text-[#5F5A56]">
        <Loader2 className="h-5 w-5 animate-spin text-[#F15A24]" aria-hidden="true" />
        <span>Loading creator profile...</span>
      </div>
    );
  }

  if (loadError || !profile) {
    return (
      <div
        role="alert"
        className="flex flex-col items-center justify-center rounded-[24px] border border-[#FECACA] bg-white px-6 py-14 text-center"
      >
        <AlertCircle className="h-7 w-7 text-[#DC2626]" aria-hidden="true" />
        <h2 className="mt-3 text-base font-bold text-[#171717]">
          Unable to Load Profile
        </h2>
        <p className="mt-1 text-sm text-[#5F5A56]">
          {loadError ?? 'Profile is unavailable.'}
        </p>
        <button
          type="button"
          onClick={() => void loadProfileAndStats()}
          className="mt-4 inline-flex items-center gap-2 rounded-full bg-gradient-to-r from-[#FF6A1A] to-[#F15A24] px-5 py-2 text-xs font-semibold text-white cursor-pointer"
        >
          <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
          <span>Retry</span>
        </button>
      </div>
    );
  }

  return (
    <div className="space-y-3.5">
      {/* Compact Back Button + Refresh */}
      <div className="flex items-center justify-between gap-2">
        <button
          type="button"
          onClick={onBack}
          className="inline-flex items-center gap-1.5 rounded-full border border-[#EDE3DC] bg-white px-4 py-1.5 text-xs font-semibold text-[#171717] shadow-[0_4px_12px_-6px_rgba(23,23,23,0.12)] transition-colors hover:bg-[#FFF0E7] hover:text-[#F15A24] cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#F15A24]"
        >
          <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
          <span>Back</span>
        </button>

        {isSaving ? (
          <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-[#F15A24]">
            <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
            <span>Saving changes...</span>
          </span>
        ) : null}
      </div>

      {saveError ? (
        <div
          role="alert"
          className="flex items-center justify-between gap-3 rounded-2xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-2.5 text-xs font-semibold text-[#B91C1C]"
        >
          <span className="inline-flex items-center gap-2">
            <AlertCircle className="h-4 w-4 shrink-0" aria-hidden="true" />
            <span>{saveError}</span>
          </span>
          <button
            type="button"
            onClick={() => setSaveError(null)}
            className="text-xs font-bold underline cursor-pointer"
          >
            Dismiss
          </button>
        </div>
      ) : null}

      {/* Profile Cover & Identity Card */}
      <section
        aria-label="Creator profile header"
        className="overflow-hidden rounded-[24px] border border-[#EDE3DC] bg-white shadow-[0_14px_34px_-16px_rgba(23,23,23,0.08)]"
      >
        <ProfileCover
          coverUrl={profile.coverUrl}
          onUploadCover={handleUploadCover}
          onResetCover={handleResetCover}
        />

        <ProfileIdentity
          profile={profile}
          completeness={completeness}
          onUploadAvatar={handleUploadAvatar}
          onRemoveAvatar={handleRemoveAvatar}
          onRestoreDefaultAvatar={handleRestoreDefaultAvatar}
          onOpenPublicView={() => setPublicViewOpen(true)}
          onOpenEditProfile={() => setEditProfileOpen(true)}
        />
      </section>

      {/* Main Two-Column Details Grid */}
      <div className="grid grid-cols-1 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.06fr)] gap-4 items-stretch">
        <div>
          <BasicInformationCard
            basicInfo={profile.basicInfo}
            onEdit={() => setEditBasicInfoOpen(true)}
          />
        </div>

        <div className="flex flex-col gap-4">
          <AboutBioCard bio={profile.bio} onSaveBio={handleSaveBio} />
          <SkillsInterestsCard
            skills={profile.skills}
            onChangeSkills={handleChangeSkills}
          />
          <CreatorStatsCard stats={profile.stats} />
        </div>
      </div>

      {/* Profile Editing & Public Preview Modals */}
      <EditProfileModal
        isOpen={editProfileOpen}
        profile={profile}
        onClose={() => setEditProfileOpen(false)}
        onSave={handleSaveIdentity}
      />

      <EditBasicInfoModal
        isOpen={editBasicInfoOpen}
        basicInfo={profile.basicInfo}
        onClose={() => setEditBasicInfoOpen(false)}
        onSave={handleSaveBasicInfo}
      />

      <PublicProfilePreviewModal
        isOpen={publicViewOpen}
        profile={profile}
        onClose={() => setPublicViewOpen(false)}
      />
    </div>
  );
}
