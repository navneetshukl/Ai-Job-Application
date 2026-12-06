package resume

import (
	"errors"
	"os"

	"github.com/ledongthuc/pdf"
)

// Loader handles PDF resume text extraction
type Loader struct {
	resumePath      string
	textCache       string
	loaded          bool
	experienceCache *ExperienceInfo
	expCalculated   bool
}

// ExperienceInfo holds calculated experience data
type ExperienceInfo struct {
	YearsOfExperience float64
	TotalMonths       int
}

// NewLoader creates a new resume loader
func NewLoader(resumePath string) *Loader {
	return &Loader{
		resumePath: resumePath,
	}
}

// Load extracts text from the resume PDF.
// The text is cached after first load.
func (l *Loader) Load() (string, error) {
	if l.loaded {
		return l.textCache, nil
	}

	// Check if file exists
	if _, err := os.Stat(l.resumePath); os.IsNotExist(err) {
		return "", ErrResumeNotFound
	}

	// Extract text using ledongthuc/pdf
	text, err := l.extractText()
	if err != nil {
		return "", err
	}

	if text == "" {
		return "", ErrEmptyResume
	}

	l.textCache = text
	l.loaded = true
	return text, nil
}

// GetExperience calculates and returns years of experience from the resume
func (l *Loader) GetExperience() (*ExperienceInfo, error) {
	if l.expCalculated {
		return l.experienceCache, nil
	}

	text, err := l.Load()
	if err != nil {
		return nil, err
	}

	calc := NewExperienceCalculator()
	years, err := calc.CalculateYearsOfExperience(text)
	if err != nil {
		return nil, err
	}

	totalMonths := int(years * 12)
	l.experienceCache = &ExperienceInfo{
		YearsOfExperience: years,
		TotalMonths:       totalMonths,
	}
	l.expCalculated = true

	return l.experienceCache, nil
}

// extractText extracts text content from the PDF file
func (l *Loader) extractText() (string, error) {
	f, r, err := pdf.Open(l.resumePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	var text string
	totalPages := r.NumPage()

	for pageNum := 1; pageNum <= totalPages; pageNum++ {
		page := r.Page(pageNum)
		if page.V.IsNull() {
			continue
		}
		content, err := page.GetPlainText(nil)
		if err != nil {
			continue
		}
		text += content + "\n"
	}

	return text, nil
}

// MustLoad loads the resume and panics on error (for startup initialization)
func (l *Loader) MustLoad() string {
	text, err := l.Load()
	if err != nil {
		panic("failed to load resume: " + err.Error())
	}
	return text
}

// Errors
var (
	ErrResumeNotFound = errors.New("resume file not found")
	ErrEmptyResume    = errors.New("resume PDF contains no extractable text")
)