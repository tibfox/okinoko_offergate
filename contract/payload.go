package main

import (
	"okinoko_offergate/sdk"
	"strconv"
	"strings"
)

// parseCreateOffer parses the payload for create_offer.
// Format: name|type|pricing|asset|description
// For one_time: pricing = price
// For subscription: pricing = interval=price,interval=price
func parseCreateOffer(payload string) *CreateOfferArgs {
	parts := strings.SplitN(payload, "|", 5)
	if len(parts) != 5 {
		sdk.Abort("invalid create_offer payload format: expected name|type|pricing|asset|description")
	}

	name := strings.TrimSpace(parts[0])
	if name == "" {
		sdk.Abort("offer name is required")
	}
	if len(name) > 100 {
		sdk.Abort("offer name must be 100 characters or less")
	}
	if containsControlChars(name) {
		sdk.Abort("offer name cannot contain control characters")
	}

	offerTypeRaw := strings.TrimSpace(parts[1])
	var offerType OfferType
	switch strings.ToLower(offerTypeRaw) {
	case "one_time", "onetime", "one-time":
		offerType = OfferTypeOneTime
	case "subscription", "sub":
		offerType = OfferTypeSubscription
	default:
		sdk.Abort("offer type must be one_time or subscription")
	}

	pricing := strings.TrimSpace(parts[2])
	if pricing == "" {
		sdk.Abort("pricing is required")
	}

	assetRaw := strings.TrimSpace(parts[3])
	if assetRaw == "" {
		sdk.Abort("asset is required")
	}
	asset := normalizeAsset(assetRaw)
	tokenDecimals := -1
	if isTokenAsset(asset) {
		// Only whitelisted, currently accepted tokens can price new offers.
		tokenDecimals = requireEnabledToken(sdk.Asset(asset)).Decimals
	} else if !isValidAsset(asset) {
		sdk.Abort("invalid asset")
	}

	description := strings.TrimSpace(parts[4])
	if description == "" {
		sdk.Abort("description is required")
	}
	if len(description) > 500 {
		sdk.Abort("description must be 500 characters or less")
	}
	if containsControlChars(description) {
		sdk.Abort("description cannot contain control characters")
	}
	if strings.Contains(description, "|") {
		sdk.Abort("description cannot contain pipe character")
	}

	args := &CreateOfferArgs{
		Name:        name,
		Description: description,
		OfferType:   offerType,
		Asset:       sdk.Asset(asset),
	}

	if offerType == OfferTypeOneTime {
		price, err := strconv.ParseFloat(pricing, 64)
		if err != nil {
			sdk.Abort("invalid one-time price")
		}
		if price < 0.001 {
			sdk.Abort("one-time price must be at least 0.001")
		}
		args.OneTimePrice = FloatToAmount(price)
		if tokenDecimals >= 0 {
			assertAmountFitsDecimals(args.OneTimePrice, tokenDecimals, "one-time price")
		}
		return args
	}

	intervalParts := strings.Split(pricing, ",")
	if len(intervalParts) == 0 {
		sdk.Abort("at least one interval is required")
	}

	intervals := make([]OfferInterval, 0, len(intervalParts))
	seen := map[IntervalType]bool{}
	for _, part := range intervalParts {
		segment := strings.TrimSpace(part)
		if segment == "" {
			continue
		}
		keyValue := strings.SplitN(segment, "=", 2)
		if len(keyValue) != 2 {
			sdk.Abort("invalid interval pricing entry")
		}
		interval, ok := parseInterval(keyValue[0])
		if !ok {
			sdk.Abort("invalid interval type")
		}
		if seen[interval] {
			sdk.Abort("duplicate interval type")
		}
		price, err := strconv.ParseFloat(strings.TrimSpace(keyValue[1]), 64)
		if err != nil {
			sdk.Abort("invalid interval price")
		}
		if price < 0.001 {
			sdk.Abort("interval price must be at least 0.001")
		}
		amount := FloatToAmount(price)
		if tokenDecimals >= 0 {
			assertAmountFitsDecimals(amount, tokenDecimals, "interval price")
		}
		intervals = append(intervals, OfferInterval{
			Interval: interval,
			Price:    amount,
		})
		seen[interval] = true
	}
	if len(intervals) == 0 {
		sdk.Abort("at least one interval is required")
	}

	args.Intervals = intervals
	return args
}

// parseChangeOfferDescription parses the payload for change_offer_description.
// Format: offerID|description
func parseChangeOfferDescription(payload string) *ChangeOfferDescriptionArgs {
	parts := strings.SplitN(payload, "|", 2)
	if len(parts) != 2 {
		sdk.Abort("invalid change_offer_description payload format: expected offerID|description")
	}

	offerID, err := strconv.ParseUint(strings.TrimSpace(parts[0]), 10, 64)
	if err != nil || offerID == 0 {
		sdk.Abort("invalid offer ID")
	}

	description := strings.TrimSpace(parts[1])
	if description == "" {
		sdk.Abort("description is required")
	}
	if len(description) > 500 {
		sdk.Abort("description must be 500 characters or less")
	}
	if containsControlChars(description) {
		sdk.Abort("description cannot contain control characters")
	}
	if strings.Contains(description, "|") {
		sdk.Abort("description cannot contain pipe character")
	}

	return &ChangeOfferDescriptionArgs{
		OfferID:     offerID,
		Description: description,
	}
}

// parseCloseOffer parses the payload for close_offer.
// Format: offerID
func parseCloseOffer(payload string) *CloseOfferArgs {
	offerID, err := strconv.ParseUint(strings.TrimSpace(payload), 10, 64)
	if err != nil || offerID == 0 {
		sdk.Abort("invalid offer ID")
	}
	return &CloseOfferArgs{OfferID: offerID}
}

// parsePayOffer parses the payload for pay_offer.
// Format: offerID[|interval]
func parsePayOffer(payload string) *PayOfferArgs {
	parts := strings.Split(payload, "|")
	if len(parts) < 1 || len(parts) > 2 {
		sdk.Abort("invalid pay_offer payload format: expected offerID or offerID|interval")
	}

	offerID, err := strconv.ParseUint(strings.TrimSpace(parts[0]), 10, 64)
	if err != nil || offerID == 0 {
		sdk.Abort("invalid offer ID")
	}

	args := &PayOfferArgs{OfferID: offerID}
	if len(parts) == 2 {
		interval, ok := parseInterval(parts[1])
		if !ok {
			sdk.Abort("invalid interval type")
		}
		args.Interval = interval
	} else {
		args.Interval = IntervalUnknown
	}
	return args
}

// parseCancelSubscription parses the payload for cancel_subscription.
// Format: offerID
func parseCancelSubscription(payload string) *CancelSubscriptionArgs {
	offerID, err := strconv.ParseUint(strings.TrimSpace(payload), 10, 64)
	if err != nil || offerID == 0 {
		sdk.Abort("invalid offer ID")
	}
	return &CancelSubscriptionArgs{OfferID: offerID}
}

// parseCollectSubscriptions parses the payload for collect_subscriptions.
// Format: offerID or offerID|offset|limit
func parseCollectSubscriptions(payload string) *CollectSubscriptionsArgs {
	parts := strings.Split(payload, "|")
	if len(parts) < 1 || len(parts) > 3 {
		sdk.Abort("invalid collect_subscriptions payload format: expected offerID or offerID|offset|limit")
	}

	offerID, err := strconv.ParseUint(strings.TrimSpace(parts[0]), 10, 64)
	if err != nil || offerID == 0 {
		sdk.Abort("invalid offer ID")
	}

	args := &CollectSubscriptionsArgs{OfferID: offerID}

	if len(parts) >= 2 {
		offset, err := strconv.ParseUint(strings.TrimSpace(parts[1]), 10, 64)
		if err != nil || offset == 0 {
			sdk.Abort("invalid offset: must be >= 1 (subscriber indices are 1-based)")
		}
		args.Offset = offset
	}
	if len(parts) == 3 {
		limit, err := strconv.ParseUint(strings.TrimSpace(parts[2]), 10, 64)
		if err != nil || limit == 0 {
			sdk.Abort("invalid limit: must be >= 1")
		}
		args.Limit = limit
	}

	return args
}

// parseAdminSubscription parses payload for admin subscription actions.
// Format: offerID|subscriber
func parseAdminSubscription(payload string) *AdminSubscriptionArgs {
	parts := strings.SplitN(payload, "|", 2)
	if len(parts) != 2 {
		sdk.Abort("invalid admin payload format: expected offerID|subscriber")
	}

	offerID, err := strconv.ParseUint(strings.TrimSpace(parts[0]), 10, 64)
	if err != nil || offerID == 0 {
		sdk.Abort("invalid offer ID")
	}

	subscriber := strings.TrimSpace(parts[1])
	if subscriber == "" {
		sdk.Abort("subscriber is required")
	}

	return &AdminSubscriptionArgs{
		OfferID:    offerID,
		Subscriber: AddressFromString(subscriber),
	}
}
