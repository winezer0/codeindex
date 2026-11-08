package textsearch

// Search reasons identify the budget that bounded matching work.
const (
	ReasonMaxFiles             = "max_files"
	ReasonMaxTotalBytes        = "max_total_bytes"
	ReasonMaxMatches           = "max_matches"
	ReasonMaxPatternChecks     = "max_pattern_checks"
	ReasonMaxMatchesPerPattern = "max_matches_per_pattern"
	ReasonMaxMatchesPerFile    = "max_matches_per_file"
)

// Issue codes identify incomplete file work independently of display messages.
const (
	IssueReadFailed    = "read_failed"
	IssueFileTooLarge  = "file_too_large"
	IssueMatchLimit    = "match_limit"
	IssueSourceChanged = "source_changed"
)
