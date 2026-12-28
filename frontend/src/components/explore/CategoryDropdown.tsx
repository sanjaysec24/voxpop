import { ChevronDown, LayoutGrid } from 'lucide-react';
import { EXPLORE_CATEGORIES } from '../../data/explorePollsData';
import type { ExploreCategory } from '../../types/explore';

export interface CategoryDropdownProps {
  value: ExploreCategory;
  onChange: (nextCategory: ExploreCategory) => void;
}

export function CategoryDropdown({ value, onChange }: CategoryDropdownProps) {
  return (
    <div className="relative inline-flex w-full sm:w-auto items-center min-w-0">
      <LayoutGrid
        className="pointer-events-none absolute left-3 h-4 w-4 text-[#5F5A56]"
        aria-hidden="true"
      />
      <select
        aria-label="Filter by category (unavailable)"
        value={value}
        disabled
        title="Category filtering is not supported by the backend yet"
        onChange={(e) => onChange(e.target.value as ExploreCategory)}
        className="h-10 w-full sm:w-auto sm:min-w-[162px] appearance-none rounded-full border border-[#E8DCD4] bg-[#FAF7F2] pl-8.5 pr-8 text-[12.5px] sm:text-[13px] font-semibold text-[#9CA3AF] cursor-not-allowed truncate"
      >
        {EXPLORE_CATEGORIES.map((category) => (
          <option key={category} value={category}>
            {category}
          </option>
        ))}
      </select>
      <ChevronDown
        className="pointer-events-none absolute right-3 h-4 w-4 text-[#5F5A56]"
        aria-hidden="true"
      />
    </div>
  );
}
