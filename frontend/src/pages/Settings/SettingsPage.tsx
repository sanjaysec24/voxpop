import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { AlertCircle, Loader2, RefreshCw } from 'lucide-react';
import { useAuth } from '../../contexts/AuthContext';
import { INITIAL_WORKSPACE_SETTINGS } from '../../data/settingsData';
import { ApiError } from '../../services/apiClient';
import { fetchMyProfile } from '../../services/profileService';
import {
  fetchMySettings,
  mergeBackendSettingsIntoWorkspace,
  updateMySettings,
} from '../../services/settingsService';
import type {
  SettingsCategoryId,
  WorkspaceSettingsState,
} from '../../types/settings';
import { areSettingsEqual } from '../../utils/settingsHelpers';
import { AccountSettings } from '../../components/settings/AccountSettings';
import { AppearanceSettings } from '../../components/settings/AppearanceSettings';
import { DangerZone } from '../../components/settings/DangerZone';
import { NotificationSettings } from '../../components/settings/NotificationSettings';
import { PollDefaults } from '../../components/settings/PollDefaults';
import { PrivacySecurity } from '../../components/settings/PrivacySecurity';
import { ProfilePreferences } from '../../components/settings/ProfilePreferences';
import { SettingsHeader } from '../../components/settings/SettingsHeader';
import { SettingsSaveBar } from '../../components/settings/SettingsSaveBar';
import { SettingsSidebar } from '../../components/settings/SettingsSidebar';
import { SharingSettings } from '../../components/settings/SharingSettings';

export interface SettingsPageProps {
  onSignOut: () => void;
  onNotifyFeedback?: (message: string) => void;
}

export function SettingsPage({
  onSignOut,
  onNotifyFeedback,
}: SettingsPageProps) {
  const { user, isAuthenticated } = useAuth();
  const [savedSettings, setSavedSettings] = useState<WorkspaceSettingsState | null>(
    null,
  );
  const [draftSettings, setDraftSettings] = useState<WorkspaceSettingsState | null>(
    null,
  );
  const [activeCategory, setActiveCategory] =
    useState<SettingsCategoryId>('account');
  const [isLoading, setIsLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [isSaving, setIsSaving] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);

  const mountedRef = useRef(true);
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const loadSettings = useCallback(async () => {
    if (!isAuthenticated || !user?.id) {
      setSavedSettings(null);
      setDraftSettings(null);
      setIsLoading(false);
      return;
    }

    setIsLoading(true);
    setLoadError(null);

    try {
      const [backendSettings, backendProfile] = await Promise.all([
        fetchMySettings(),
        fetchMyProfile(),
      ]);
      if (!mountedRef.current) return;

      const createdDate = Number.isNaN(Date.parse(backendProfile.createdAt))
        ? INITIAL_WORKSPACE_SETTINGS.account.accountCreated
        : new Date(backendProfile.createdAt).toLocaleDateString(undefined, {
            month: 'long',
            day: 'numeric',
            year: 'numeric',
          });

      const merged = mergeBackendSettingsIntoWorkspace(backendSettings, {
        fullName: backendProfile.name,
        email: backendProfile.email,
        emailVerified: false,
        registrationNumber: backendProfile.registrationNumber ?? '',
        role: backendProfile.role || 'Poll Creator',
        accountCreated: createdDate,
        accountStatus: 'active',
      });

      setSavedSettings(merged);
      setDraftSettings(merged);
    } catch (err) {
      if (!mountedRef.current) return;
      setLoadError(
        err instanceof ApiError
          ? err.message
          : 'Unable to load workspace settings.',
      );
    } finally {
      if (mountedRef.current) {
        setIsLoading(false);
      }
    }
  }, [isAuthenticated, user?.id]);

  useEffect(() => {
    void loadSettings();
  }, [loadSettings]);

  const hasUnsavedChanges = useMemo(() => {
    if (!savedSettings || !draftSettings) return false;
    return !areSettingsEqual(savedSettings, draftSettings);
  }, [savedSettings, draftSettings]);

  const handleSaveChanges = async () => {
    if (!draftSettings || !hasUnsavedChanges || isSaving) return;
    setSaveError(null);
    setIsSaving(true);
    try {
      const updated = await updateMySettings(draftSettings);
      if (!mountedRef.current) return;
      const synced = mergeBackendSettingsIntoWorkspace(
        updated,
        draftSettings.account,
      );
      setSavedSettings(synced);
      setDraftSettings(synced);
      onNotifyFeedback?.('Workspace settings saved to your account.');
    } catch (err) {
      if (!mountedRef.current) return;
      setSaveError(
        err instanceof ApiError
          ? err.message
          : 'Failed to save workspace settings. Please retry.',
      );
    } finally {
      if (mountedRef.current) {
        setIsSaving(false);
      }
    }
  };

  const handleResetChanges = () => {
    if (!savedSettings) return;
    setDraftSettings(savedSettings);
    setSaveError(null);
    onNotifyFeedback?.('Reverted unsaved settings changes.');
  };

  const handleToggleDeactivate = () => {
    onNotifyFeedback?.('Account deactivation is not available yet.');
  };

  const handleDeleteAccount = () => {
    onSignOut();
  };

  if (isLoading) {
    return (
      <div className="flex items-center justify-center gap-2.5 rounded-[24px] border border-[#EDE3DC] bg-white py-20 text-sm font-semibold text-[#5F5A56]">
        <Loader2 className="h-5 w-5 animate-spin text-[#F15A24]" aria-hidden="true" />
        <span>Loading workspace settings...</span>
      </div>
    );
  }

  if (loadError || !draftSettings) {
    return (
      <div
        role="alert"
        className="flex flex-col items-center justify-center rounded-[24px] border border-[#FECACA] bg-white px-6 py-14 text-center"
      >
        <AlertCircle className="h-7 w-7 text-[#DC2626]" aria-hidden="true" />
        <h2 className="mt-3 text-base font-bold text-[#171717]">
          Unable to Load Settings
        </h2>
        <p className="mt-1 text-sm text-[#5F5A56]">
          {loadError ?? 'Workspace settings are unavailable.'}
        </p>
        <button
          type="button"
          onClick={() => void loadSettings()}
          className="mt-4 inline-flex items-center gap-2 rounded-full bg-gradient-to-r from-[#FF6A1A] to-[#F15A24] px-5 py-2 text-xs font-semibold text-white cursor-pointer"
        >
          <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
          <span>Retry</span>
        </button>
      </div>
    );
  }

  return (
    <div className="space-y-5">
      <SettingsHeader accountStatus={draftSettings.account.accountStatus} />

      {saveError ? (
        <div
          role="alert"
          className="flex items-center justify-between gap-3 rounded-2xl border border-[#FECACA] bg-[#FEF2F2] px-4 py-3 text-xs sm:text-sm font-semibold text-[#B91C1C]"
        >
          <span className="inline-flex items-center gap-2">
            <AlertCircle className="h-4 w-4 shrink-0" aria-hidden="true" />
            <span>{saveError}</span>
          </span>
          <button
            type="button"
            onClick={() => setSaveError(null)}
            className="text-xs font-semibold underline cursor-pointer"
          >
            Dismiss
          </button>
        </div>
      ) : null}

      <div className="grid grid-cols-1 lg:grid-cols-[248px_minmax(0,1fr)] gap-5 items-start">
        <div className="lg:sticky lg:top-24 min-w-0">
          <SettingsSidebar
            activeCategory={activeCategory}
            onSelectCategory={setActiveCategory}
          />
        </div>

        <div className="min-w-0 space-y-5">
          {activeCategory === 'account' ? (
            <AccountSettings
              account={draftSettings.account}
              onUpdateAccount={(account) =>
                setDraftSettings((prev) => (prev ? { ...prev, account } : prev))
              }
              onNotify={onNotifyFeedback}
            />
          ) : activeCategory === 'profile-preferences' ? (
            <ProfilePreferences
              preferences={draftSettings.profilePreferences}
              onChange={(profilePreferences) =>
                setDraftSettings((prev) =>
                  prev ? { ...prev, profilePreferences } : prev,
                )
              }
            />
          ) : activeCategory === 'poll-defaults' ? (
            <PollDefaults
              defaults={draftSettings.pollDefaults}
              onChange={(pollDefaults) =>
                setDraftSettings((prev) => (prev ? { ...prev, pollDefaults } : prev))
              }
            />
          ) : activeCategory === 'privacy-security' ? (
            <PrivacySecurity
              security={draftSettings.security}
              onChange={(security) =>
                setDraftSettings((prev) => (prev ? { ...prev, security } : prev))
              }
              onNotify={onNotifyFeedback}
            />
          ) : activeCategory === 'notifications' ? (
            <NotificationSettings
              notifications={draftSettings.notifications}
              onChange={(notifications) =>
                setDraftSettings((prev) =>
                  prev ? { ...prev, notifications } : prev,
                )
              }
            />
          ) : activeCategory === 'appearance' ? (
            <AppearanceSettings
              appearance={draftSettings.appearance}
              onChange={(appearance) =>
                setDraftSettings((prev) => (prev ? { ...prev, appearance } : prev))
              }
            />
          ) : activeCategory === 'sharing' ? (
            <SharingSettings
              sharing={draftSettings.sharing}
              onChange={(sharing) =>
                setDraftSettings((prev) => (prev ? { ...prev, sharing } : prev))
              }
            />
          ) : (
            <DangerZone
              accountStatus={draftSettings.account.accountStatus}
              onSignOut={onSignOut}
              onToggleDeactivate={handleToggleDeactivate}
              onDeleteAccount={handleDeleteAccount}
            />
          )}

          {activeCategory !== 'danger-zone' ? (
            <SettingsSaveBar
              hasUnsavedChanges={hasUnsavedChanges}
              isSaving={isSaving}
              onSave={() => void handleSaveChanges()}
              onReset={handleResetChanges}
            />
          ) : null}
        </div>
      </div>
    </div>
  );
}
