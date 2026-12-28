import { CheckSquare, Settings } from 'lucide-react';
import type { CreatePollSettings } from '../../types/poll';
import { PollDurationSelect } from './PollDurationSelect';
import { PollSettingRow } from './PollSettingRow';
import { ResultVisibilitySelect } from './ResultVisibilitySelect';
import { ShareSettingsSelect } from './ShareSettingsSelect';

export interface PollSettingsProps {
  settings: CreatePollSettings;
  onChange: (nextSettings: CreatePollSettings) => void;
}

export function PollSettings({ settings, onChange }: PollSettingsProps) {
  return (
    <div>
      <div className="flex items-center gap-2">
        <Settings className="h-4.5 w-4.5 text-[#F15A24]" aria-hidden="true" />
        <h2 className="text-[15px] font-bold text-[#171717]">Poll Settings</h2>
      </div>

      <div className="mt-2.5 divide-y divide-[#EDE3DC] rounded-2xl border border-[#EDE3DC] bg-[#FCFAF8]">
        <PollDurationSelect
          value={settings.duration}
          onChange={(duration) => onChange({ ...settings, duration })}
        />
        <PollSettingRow
          icon={CheckSquare}
          title="Multiple Selections"
          description="Allow voters to select more than one option"
          htmlFor="poll-allow-multiple"
          control={
            <label className="inline-flex items-center gap-2 cursor-pointer">
              <input
                id="poll-allow-multiple"
                type="checkbox"
                checked={Boolean(settings.allowMultipleSelections)}
                onChange={(e) =>
                  onChange({
                    ...settings,
                    allowMultipleSelections: e.target.checked,
                  })
                }
                className="h-4.5 w-4.5 rounded border-[#D9C9BD] accent-[#F15A24] cursor-pointer"
              />
              <span className="text-xs font-semibold text-[#171717]">
                {settings.allowMultipleSelections ? 'Enabled' : 'Single choice'}
              </span>
            </label>
          }
        />
        <ResultVisibilitySelect
          value={settings.resultVisibility}
          onChange={(resultVisibility) =>
            onChange({ ...settings, resultVisibility })
          }
        />
        <ShareSettingsSelect
          value={settings.shareAudience}
          onChange={(shareAudience) => onChange({ ...settings, shareAudience })}
        />
      </div>
    </div>
  );
}
