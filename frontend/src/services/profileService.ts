import { INITIAL_CREATOR_PROFILE } from '../data/profileData';
import type {
  BackendUserProfile,
  CreatorProfileData,
  CreatorStatsSummary,
  UpdateProfileApiRequest,
} from '../types/profile';
import { apiGet, apiPut } from './apiClient';

const PROFILE_STORAGE_KEY = 'voxpop_creator_profile_v1';

interface UpdateProfileResponse {
  message: string;
  profile: BackendUserProfile;
}

export async function fetchMyProfile(): Promise<BackendUserProfile> {
  return apiGet<BackendUserProfile>('/api/users/me', { auth: true });
}

export async function updateMyProfile(
  payload: UpdateProfileApiRequest,
): Promise<BackendUserProfile> {
  const res = await apiPut<UpdateProfileResponse>('/api/users/me', payload, {
    auth: true,
  });
  return res.profile;
}

export function mapBackendProfileToCreatorProfile(
  backend: BackendUserProfile,
  stats: CreatorStatsSummary,
): CreatorProfileData {
  return {
    id: backend.id,
    fullName: backend.name,
    role: backend.role || 'Poll Creator',
    headline: backend.headline ?? '',
    emailVerified: false,
    avatarUrl: backend.avatarUrl || null,
    coverUrl: backend.coverUrl || null,
    bio: backend.bio ?? '',
    skills: Array.isArray(backend.skills) ? backend.skills : [],
    basicInfo: {
      registrationNumber: backend.registrationNumber ?? '',
      department: backend.department ?? '',
      academicYear: backend.academicYear ?? '',
      residentialStatus: backend.residentialStatus || 'Not specified',
      gender: backend.gender ?? '',
      email: backend.email,
    },
    stats,
  };
}

export function buildUpdateProfileRequest(
  profile: CreatorProfileData,
): UpdateProfileApiRequest {
  return {
    name: profile.fullName.trim(),
    role: profile.role.trim() || 'Poll Creator',
    headline: profile.headline.trim(),
    registrationNumber: profile.basicInfo.registrationNumber.trim(),
    department: profile.basicInfo.department.trim(),
    academicYear: profile.basicInfo.academicYear.trim(),
    residentialStatus: profile.basicInfo.residentialStatus.trim(),
    gender: profile.basicInfo.gender.trim(),
    bio: profile.bio.trim(),
    skills: profile.skills,
    avatarUrl: (profile.avatarUrl ?? '').trim(),
    coverUrl: (profile.coverUrl ?? '').trim(),
  };
}

export const profileService = {
  loadProfile(): CreatorProfileData {
    if (typeof window === 'undefined') {
      return INITIAL_CREATOR_PROFILE;
    }
    try {
      const raw = window.localStorage.getItem(PROFILE_STORAGE_KEY);
      if (!raw) return INITIAL_CREATOR_PROFILE;
      const parsed = JSON.parse(raw) as Partial<CreatorProfileData>;
      return {
        ...INITIAL_CREATOR_PROFILE,
        ...parsed,
        basicInfo: {
          ...INITIAL_CREATOR_PROFILE.basicInfo,
          ...(parsed.basicInfo ?? {}),
          registrationNumber: INITIAL_CREATOR_PROFILE.basicInfo.registrationNumber,
        },
        stats: {
          ...INITIAL_CREATOR_PROFILE.stats,
          ...(parsed.stats ?? {}),
        },
        skills: Array.isArray(parsed.skills)
          ? parsed.skills
          : INITIAL_CREATOR_PROFILE.skills,
      };
    } catch {
      return INITIAL_CREATOR_PROFILE;
    }
  },

  saveProfile(nextProfile: CreatorProfileData): CreatorProfileData {
    return nextProfile;
  },
};
