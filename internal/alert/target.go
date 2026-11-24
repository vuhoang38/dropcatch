package alert

// Target applies the target price rule. It emails once when the current best
// price is at or under targetCents, then stays quiet until a check finds the
// price above the target again. alerted is whether the email for this dip
// went out already. complete says every listing was read this check. When
// some weren't, a price above the target doesn't end the dip, since a
// listing that failed might be the one still under it.
//
// It returns whether to email and the alerted value to store.
func Target(currentCents *int64, complete bool, targetCents int64, alerted bool) (send, nowAlerted bool) {
	switch {
	case currentCents == nil:
		return false, alerted
	case *currentCents <= targetCents:
		return !alerted, true
	case complete:
		return false, false
	}
	return false, alerted
}
