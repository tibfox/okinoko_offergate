package main

import (
	"math"
	"okinoko_subs/sdk"
	"strings"
)

const AmountScale = 1000

type Amount int64

// FloatToAmount scales human floats by AmountScale and rounds to int64 so storage stays precise.
func FloatToAmount(v float64) Amount {
	return Amount(math.Round(v * AmountScale))
}

// AmountToFloat converts back to float64 for reporting or events.
func AmountToFloat(v Amount) float64 {
	return float64(v) / AmountScale
}

// AmountToInt64 exposes the raw scaled int64 for Hive transfer functions.
func AmountToInt64(v Amount) int64 {
	return int64(v)
}

// OfferType describes whether an offer is one-time or subscription-based.
type OfferType uint8

const (
	OfferTypeOneTime      OfferType = 0
	OfferTypeSubscription OfferType = 1
)

// OfferState tracks the visibility of the offer.
type OfferState uint8

const (
	OfferStateActive OfferState = 0
	OfferStateClosed OfferState = 1
)

// IntervalType is a supported subscription cadence.
type IntervalType uint8

const (
	IntervalMonthly IntervalType = 0
	IntervalQuarter IntervalType = 1
	IntervalYearly  IntervalType = 2
	IntervalUnknown IntervalType = 255
)

const (
	monthlySeconds  int64 = 30 * 24 * 60 * 60
	quarterSeconds  int64 = 90 * 24 * 60 * 60
	yearlySeconds   int64 = 365 * 24 * 60 * 60
)

// OfferInterval links an interval with a price.
type OfferInterval struct {
	Interval IntervalType
	Price    Amount
}

// SubscriptionEntry tracks a user's subscription state for an offer.
type SubscriptionEntry struct {
	Address       string
	Interval      IntervalType
	NextBillingAt int64
	Balance       Amount
	Active        bool
}

// CreateOfferArgs represents arguments for creating an offer.
type CreateOfferArgs struct {
	Name         string
	Description  string
	OfferType    OfferType
	Asset        sdk.Asset
	OneTimePrice Amount
	Intervals    []OfferInterval
}

// ChangeOfferDescriptionArgs updates an offer description.
type ChangeOfferDescriptionArgs struct {
	OfferID     uint64
	Description string
}

// CloseOfferArgs closes an offer.
type CloseOfferArgs struct {
	OfferID uint64
}

// PayOfferArgs handles offer payments.
type PayOfferArgs struct {
	OfferID  uint64
	Interval IntervalType
}

// CancelSubscriptionArgs cancels a subscription.
type CancelSubscriptionArgs struct {
	OfferID uint64
}

// AdminSubscriptionArgs targets a subscriber for admin actions.
type AdminSubscriptionArgs struct {
	OfferID    uint64
	Subscriber sdk.Address
}

// CollectSubscriptionsArgs collects a new billing period with optional paging.
type CollectSubscriptionsArgs struct {
	OfferID uint64
	Offset  uint64
	Limit   uint64
}

// intervalString returns the string for an interval.
func intervalString(interval IntervalType) string {
	switch interval {
	case IntervalMonthly:
		return "monthly"
	case IntervalQuarter:
		return "quarterly"
	case IntervalYearly:
		return "yearly"
	default:
		return "unknown"
	}
}

// parseInterval parses a string into an interval type.
func parseInterval(value string) (IntervalType, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "monthly":
		return IntervalMonthly, true
	case "quarterly":
		return IntervalQuarter, true
	case "yearly":
		return IntervalYearly, true
	default:
		return IntervalUnknown, false
	}
}

// offerTypeString returns the string for an offer type.
func offerTypeString(offerType OfferType) string {
	switch offerType {
	case OfferTypeOneTime:
		return "one_time"
	case OfferTypeSubscription:
		return "subscription"
	default:
		return "unknown"
	}
}

// intervalDuration returns the interval duration in seconds.
func intervalDuration(interval IntervalType) int64 {
	switch interval {
	case IntervalMonthly:
		return monthlySeconds
	case IntervalQuarter:
		return quarterSeconds
	case IntervalYearly:
		return yearlySeconds
	default:
		sdk.Abort("unknown interval type")
		return 0
	}
}

// AddressFromString converts a human string to the platform-specific address wrapper.
func AddressFromString(s string) sdk.Address { return sdk.Address(s) }

// AssetFromString wraps a ticker string so type checking keeps us honest.
func AssetFromString(s string) sdk.Asset { return sdk.Asset(s) }
