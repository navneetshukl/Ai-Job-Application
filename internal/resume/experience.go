package resume

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// dateRange represents a start-end date range
type dateRange struct {
	start time.Time
	end   time.Time
}

// ExperienceCalculator calculates years of experience from resume text
type ExperienceCalculator struct{}

// NewExperienceCalculator creates a new calculator
func NewExperienceCalculator() *ExperienceCalculator {
	return &ExperienceCalculator{}
}

// CalculateYearsOfExperience extracts employment dates and calculates total years of experience
func (c *ExperienceCalculator) CalculateYearsOfExperience(resumeText string) (float64, error) {
	// Common date patterns in resumes (handles both spaced and non-spaced formats)
	patterns := []*regexp.Regexp{
		// "May 2024 - May 2025" or "May2024-Present" or "May 2024–May 2025" or "May2025-Present"
		regexp.MustCompile(`(?i)(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\s*(\d{4})\s*[-–—]\s*(?:present|current|now|(?:jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\s*\d{4})`),
		// "2024 - 2025" or "2024 - Present" or "2024-Present"
		regexp.MustCompile(`(?i)(\d{4})\s*[-–—]\s*(?:present|current|now|\d{4})`),
		// "May 2024 to May 2025" or "May2024toMay2025"
		regexp.MustCompile(`(?i)(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\s*(\d{4})\s*to\s*(?:present|current|now|(?:jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\s*\d{4})`),
	}

	var ranges []dateRange
	now := time.Now()

	for _, pattern := range patterns {
		matches := pattern.FindAllStringSubmatch(resumeText, -1)
		for _, match := range matches {
			start, end := c.parseDateRange(match)
			if !start.IsZero() && !end.IsZero() && start.Before(end) {
				ranges = append(ranges, dateRange{start: start, end: end})
			}
		}
	}

	if len(ranges) == 0 {
		return 0, nil
	}

	// Merge overlapping ranges to avoid double-counting
	merged := c.mergeRanges(ranges)

	// Calculate total months
	totalMonths := 0
	for _, r := range merged {
		// Cap end date at now for "Present" ranges
		endDate := r.end
		if endDate.After(now) {
			endDate = now
		}
		months := (endDate.Year()-r.start.Year())*12 + int(endDate.Month()-r.start.Month())
		if months > 0 {
			totalMonths += months
		}
	}

	years := float64(totalMonths) / 12.0
	// Round to 1 decimal place
	return float64(int(years*10)) / 10, nil
}

func (c *ExperienceCalculator) parseDateRange(match []string) (time.Time, time.Time) {
	if len(match) < 3 {
		return time.Time{}, time.Time{}
	}

	monthStr := strings.ToLower(match[1])
	yearStr := match[2]

	month := c.monthToInt(monthStr)
	if month == 0 {
		// Try parsing as just year
		year, err := strconv.Atoi(yearStr)
		if err != nil {
			return time.Time{}, time.Time{}
		}
		start := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
		
		// Parse end - could be "present" or another year
		endStr := strings.ToLower(match[0])
		if strings.Contains(endStr, "present") || strings.Contains(endStr, "current") || strings.Contains(endStr, "now") {
			return start, time.Now()
		}
		// Try to extract end year
		endYearMatch := regexp.MustCompile(`(\d{4})`).FindAllStringSubmatch(match[0], -1)
		if len(endYearMatch) >= 2 {
			endYear, _ := strconv.Atoi(endYearMatch[1][1])
			return start, time.Date(endYear, 12, 31, 0, 0, 0, 0, time.UTC)
		}
		return start, time.Now()
	}

	year, err := strconv.Atoi(yearStr)
	if err != nil {
		return time.Time{}, time.Time{}
	}

	start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)

	// Parse end date from the full match
	fullMatch := strings.ToLower(match[0])
	if strings.Contains(fullMatch, "present") || strings.Contains(fullMatch, "current") || strings.Contains(fullMatch, "now") {
		return start, time.Now()
	}

	// Try to find end month and year (handle both spaced and non-spaced)
	endMonthRegex := regexp.MustCompile(`(?i)(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\s*(\d{4})`)
	endMatches := endMonthRegex.FindAllStringSubmatch(fullMatch, -1)
	if len(endMatches) >= 2 {
		endMonth := c.monthToInt(strings.ToLower(endMatches[1][1]))
		endYear, _ := strconv.Atoi(endMatches[1][2])
		if endMonth > 0 {
			return start, time.Date(endYear, time.Month(endMonth), 1, 0, 0, 0, 0, time.UTC)
		}
	}

	// Try just year
	endYearRegex := regexp.MustCompile(`(\d{4})`)
	endYears := endYearRegex.FindAllStringSubmatch(fullMatch, -1)
	if len(endYears) >= 2 {
		endYear, _ := strconv.Atoi(endYears[1][1])
		return start, time.Date(endYear, 12, 31, 0, 0, 0, 0, time.UTC)
	}

	return start, time.Now()
}

func (c *ExperienceCalculator) monthToInt(monthStr string) int {
	months := map[string]int{
		"jan": 1, "feb": 2, "mar": 3, "apr": 4,
		"may": 5, "jun": 6, "jul": 7, "aug": 8,
		"sep": 9, "oct": 10, "nov": 11, "dec": 12,
	}
	for k, v := range months {
		if strings.HasPrefix(monthStr, k) {
			return v
		}
	}
	return 0
}

func (c *ExperienceCalculator) mergeRanges(ranges []dateRange) []dateRange {
	if len(ranges) <= 1 {
		return ranges
	}

	// Sort by start date
	for i := 0; i < len(ranges)-1; i++ {
		for j := i + 1; j < len(ranges); j++ {
			if ranges[i].start.After(ranges[j].start) {
				ranges[i], ranges[j] = ranges[j], ranges[i]
			}
		}
	}

	merged := []dateRange{ranges[0]}
	for i := 1; i < len(ranges); i++ {
		last := &merged[len(merged)-1]
		if ranges[i].start.Before(last.end) || ranges[i].start.Equal(last.end) {
			// Overlapping or adjacent - merge
			if ranges[i].end.After(last.end) {
				last.end = ranges[i].end
			}
		} else {
			merged = append(merged, ranges[i])
		}
	}

	return merged
}