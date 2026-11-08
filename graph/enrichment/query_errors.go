package enrichment

import "github.com/winezer0/codeindex/tools/toolscontract"

// onlyDiscoveryLoss accepts bounded uncertainty only when no independent failure is joined.
func onlyDiscoveryLoss(err error) bool {
	return onlyErrorKind(err, func(value error) bool {
		_, ok := value.(*CandidateDiscoveryError)
		return ok
	})
}

// onlyUnavailable prevents optional capability errors from concealing backend failures.
func onlyUnavailable(err error) bool {
	return onlyErrorKind(err, func(value error) bool { return value == toolscontract.ErrCapabilityUnavailable })
}

// onlyErrorKind requires every branch of a wrapped or joined error to have the accepted kind.
func onlyErrorKind(err error, accepted func(error) bool) bool {
	if err == nil {
		return false
	}
	if accepted(err) {
		return true
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		causes := joined.Unwrap()
		if len(causes) == 0 {
			return false
		}
		for _, cause := range causes {
			if !onlyErrorKind(cause, accepted) {
				return false
			}
		}
		return true
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		return onlyErrorKind(wrapped.Unwrap(), accepted)
	}
	return false
}
