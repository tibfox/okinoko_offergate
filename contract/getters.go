package main

import (
	"okinoko_offergate/sdk"
	"strconv"
	"strings"
)

//export get_offer
func get_offer(payload *string) *string {
	payloadStr := unwrapPayload(payload, "get_offer payload missing")
	offerID, err := strconv.ParseUint(strings.TrimSpace(payloadStr), 10, 64)
	if err != nil || offerID == 0 {
		sdk.Abort("invalid offer ID")
	}

	meta := loadOfferMetadata(offerID)
	if meta == nil {
		sdk.Abort("offer not found")
	}

	description := loadOfferDescription(offerID)
	stats := loadOfferStats(offerID)

	var intervalCSV strings.Builder
	if meta.OfferType == OfferTypeSubscription {
		intervals := loadOfferIntervals(offerID)
		for i, interval := range intervals {
			if i > 0 {
				intervalCSV.WriteString(",")
			}
			intervalCSV.WriteString(intervalString(interval.Interval))
			intervalCSV.WriteString("=")
			intervalCSV.WriteString(strconv.FormatFloat(AmountToFloat(interval.Price), 'f', 3, 64))
		}
	}

	var state string
	if meta.State == OfferStateActive {
		state = "active"
	} else {
		state = "closed"
	}

	ret := "id:" + strconv.FormatUint(meta.ID, 10) +
		"|provider:" + meta.Provider.String() +
		"|name:" + meta.Name +
		"|type:" + offerTypeString(meta.OfferType) +
		"|state:" + state +
		"|asset:" + meta.Asset.String() +
		"|one_time:" + strconv.FormatFloat(AmountToFloat(meta.OneTimePrice), 'f', 3, 64) +
		"|intervals:" + intervalCSV.String() +
		"|description:" + description +
		"|subscribers:" + strconv.FormatUint(stats.SubscriberCount, 10) +
		"|active_subscribers:" + strconv.FormatUint(stats.ActiveCount, 10) +
		"|created_at:" + strconv.FormatInt(meta.CreatedAt, 10)
	return &ret
}

//export get_subscription
func get_subscription(payload *string) *string {
	payloadStr := unwrapPayload(payload, "get_subscription payload missing")
	parts := strings.SplitN(payloadStr, "|", 2)

	offerID, err := strconv.ParseUint(strings.TrimSpace(parts[0]), 10, 64)
	if err != nil || offerID == 0 {
		sdk.Abort("invalid offer ID")
	}

	meta := loadOfferMetadata(offerID)
	if meta == nil {
		sdk.Abort("offer not found")
	}
	if meta.OfferType != OfferTypeSubscription {
		sdk.Abort("offer is not subscription-based")
	}

	var subscriberAddr string
	if len(parts) == 2 {
		subscriberAddr = strings.TrimSpace(parts[1])
		if subscriberAddr == "" {
			sdk.Abort("subscriber address is required")
		}
	} else {
		subscriberAddr = getSenderAddress().String()
	}

	subscriberIndex := loadSubscriberIndex(offerID, subscriberAddr)
	if subscriberIndex == 0 {
		sdk.Abort("subscription not found")
	}

	entry := loadSubscriberEntry(offerID, subscriberIndex)
	if entry == nil {
		sdk.Abort("subscription entry missing")
	}

	var activeStr string
	if entry.Active {
		activeStr = "true"
	} else {
		activeStr = "false"
	}

	ret := "subscriber:" + entry.Address +
		"|interval:" + intervalString(entry.Interval) +
		"|next:" + strconv.FormatInt(entry.NextBillingAt, 10) +
		"|balance:" + strconv.FormatFloat(AmountToFloat(entry.Balance), 'f', 3, 64) +
		"|active:" + activeStr
	return &ret
}

//export get_offer_count
func get_offer_count(payload *string) *string {
	// payload is intentionally ignored — this function takes no arguments
	key := getOfferCounterKey()
	counterPtr := sdk.StateGetObject(key)
	var counter uint64
	if counterPtr != nil && *counterPtr != "" {
		var err error
		counter, err = strconv.ParseUint(*counterPtr, 10, 64)
		if err != nil {
			sdk.Abort("invalid offer counter state")
		}
	}
	ret := strconv.FormatUint(counter, 10)
	return &ret
}
