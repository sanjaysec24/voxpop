import { INITIAL_WORKSPACE_SETTINGS } from '../data/settingsData';
import type {
  AppearanceSettingsData,
  NotificationPreferencesData,
  PasswordChangePayload,
  PollDefaultSettingsData,
  ProfilePreferencesData,
  SharingAudienceSettingsData,
  WorkspaceSettingsState,
} from '../types/settings';
import { apiGet, apiPost, apiPut } from './apiClient';

export interface BackendUserSettings {
  profilePreferences: ProfilePreferencesData;
  pollDefaults: PollDefaultSettingsData;
  notifications: NotificationPreferencesData;
  appearance: {
    density: AppearanceSettingsData['density'];
    animation: AppearanceSettingsData['animation'];
  };
  sharing: SharingAudienceSettingsData;
  updatedAt: string;
}

interface UpdateSettingsResponse {
  message: string;
  settings: BackendUserSettings;
}

export async function fetchMySettings(): Promise<BackendUserSettings> {
  return apiGet<BackendUserSettings>('/api/users/me/settings', { auth: true });
}

export async function updateMySettings(
  state: WorkspaceSettingsState,
): Promise<BackendUserSettings> {
  const payload = {
    profilePreferences: state.profilePreferences,
    pollDefaults: state.pollDefaults,
    notifications: state.notifications,
    appearance: {
      density: state.appearance.density,
      animation: state.appearance.animation,
    },
    sharing: state.sharing,
  };
  const res = await apiPut<UpdateSettingsResponse>(
    '/api/users/me/settings',
    payload,
    { auth: true },
  );
  return res.settings;
}

export function mergeBackendSettingsIntoWorkspace(
  backend: BackendUserSettings,
  account: WorkspaceSettingsState['account'],
): WorkspaceSettingsState {
  return {
    account,
    profilePreferences: backend.profilePreferences,
    pollDefaults: backend.pollDefaults,
    security: INITIAL_WORKSPACE_SETTINGS.security,
    notifications: backend.notifications,
    appearance: {
      theme: 'voxpop-light',
      accentColor: 'voxpop-orange',
      density: backend.appearance.density,
      animation: backend.appearance.animation,
    },
    sharing: backend.sharing,
  };
}

export const settingsService = {
  loadSettings(): WorkspaceSettingsState {
    return INITIAL_WORKSPACE_SETTINGS;
  },

  async saveSettings(
    nextSettings: WorkspaceSettingsState,
  ): Promise<WorkspaceSettingsState> {
    const updated = await updateMySettings(nextSettings);
    return mergeBackendSettingsIntoWorkspace(updated, nextSettings.account);
  },

  async changePassword(payload: PasswordChangePayload): Promise<void> {
    await apiPost<{ message: string }>(
      '/api/users/me/password',
      {
        currentPassword: payload.currentPassword,
        newPassword: payload.newPassword,
      },
      { auth: true },
    );
  },
};
