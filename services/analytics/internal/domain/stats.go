package domain

import "time"

// HoldKind is the stored event_type of a hold lifecycle event.
type HoldKind string

const (
	HoldRequested HoldKind = "HOLD_REQUESTED"
	HoldConfirmed HoldKind = "HOLD_CONFIRMED"
	HoldCollected HoldKind = "HOLD_COLLECTED"
	HoldExpired   HoldKind = "HOLD_EXPIRED"
)

// Valid reports whether k is one of the hold events Analytics counts.
func (k HoldKind) Valid() bool {
	switch k {
	case HoldRequested, HoldConfirmed, HoldCollected, HoldExpired:
		return true
	}
	return false
}

// HoldEvent is one hold.requested, hold.confirmed, hold.collected or
// hold.expired event. No user ID is kept.
type HoldEvent struct {
	EventID    string
	Kind       HoldKind
	HoldID     string
	PharmacyID string
	ProductID  string
	OccurredAt time.Time
}

// MaxRating is the best rating a patient can give. 0 means none was given.
const MaxRating = 5

// FeedbackSubmitted is one feedback.submitted event.
type FeedbackSubmitted struct {
	EventID    string
	HoldID     string
	PharmacyID string
	ProductID  string
	WasInStock bool
	// Rating is 1 to 5, or 0 if the patient gave none.
	Rating     int
	OccurredAt time.Time
}

// StatsQuery asks for one pharmacy's counts in [From, To).
type StatsQuery struct {
	PharmacyID string
	From, To   time.Time
}

func (q StatsQuery) Validate() error {
	if q.PharmacyID == "" {
		return ErrMissingPharmacy
	}
	if q.From.IsZero() || q.To.IsZero() || !q.From.Before(q.To) {
		return ErrInvalidRange
	}
	return nil
}

// PharmacyStats are the counts of one pharmacy's events in a time range.
type PharmacyStats struct {
	HoldsRequested, HoldsConfirmed, HoldsUnavailable int32
	HoldsCollected, HoldsExpired                     int32
	FeedbackCount, FeedbackInStockCount              int32
	// AverageRating is the mean of the ratings given, 0 when there are none.
	AverageRating float64
}
