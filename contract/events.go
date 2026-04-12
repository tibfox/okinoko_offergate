package main

import (
	"okinoko_offergate/sdk"
	"strconv"
	"strings"
)

// u64 is a shorthand for strconv.FormatUint.
func u64(v uint64) string {
	return strconv.FormatUint(v, 10)
}

// i64 is a shorthand for strconv.FormatInt.
func i64(v int64) string {
	return strconv.FormatInt(v, 10)
}

// f3 formats a float64 with 3 decimal places.
func f3(v float64) string {
	return strconv.FormatFloat(v, 'f', 3, 64)
}

// emitOfferCreated logs an offer creation event.
func emitOfferCreated(meta *OfferMetadata, intervals []OfferInterval) {
	// Format: oc|id:<id>|provider:<provider>|name:<name>|type:<type>|asset:<asset>|one_time:<price>|intervals:<csv>|created_at:<unix>
	var intervalCSV strings.Builder
	for i, interval := range intervals {
		if i > 0 {
			intervalCSV.WriteString(",")
		}
		intervalCSV.WriteString(intervalString(interval.Interval))
		intervalCSV.WriteString("=")
		intervalCSV.WriteString(strconv.FormatFloat(AmountToFloat(interval.Price), 'f', 3, 64))
	}

	event := "oc|id:" + u64(meta.ID) +
		"|provider:" + meta.Provider.String() +
		"|name:" + meta.Name +
		"|type:" + offerTypeString(meta.OfferType) +
		"|asset:" + meta.Asset.String() +
		"|one_time:" + f3(AmountToFloat(meta.OneTimePrice)) +
		"|intervals:" + intervalCSV.String() +
		"|created_at:" + i64(meta.CreatedAt)

	sdk.Log(event)
}

// emitOfferDescriptionChanged logs an offer description change.
func emitOfferDescriptionChanged(offerID uint64, description string) {
	event := "od|id:" + u64(offerID) + "|description:" + description
	sdk.Log(event)
}

// emitOfferClosed logs an offer closure event.
func emitOfferClosed(offerID uint64) {
	event := "ol|id:" + u64(offerID) + "|state:closed"
	sdk.Log(event)
}

// emitOfferReopened logs an offer reopen event.
func emitOfferReopened(offerID uint64) {
	event := "oo|id:" + u64(offerID) + "|state:active"
	sdk.Log(event)
}

// emitOfferPaid logs a one-time payment event.
func emitOfferPaid(offerID uint64, buyer sdk.Address, provider sdk.Address, amount Amount, asset sdk.Asset) {
	event := "op|id:" + u64(offerID) +
		"|buyer:" + buyer.String() +
		"|provider:" + provider.String() +
		"|amount:" + f3(AmountToFloat(amount)) +
		"|asset:" + asset.String()
	sdk.Log(event)
}

// emitSubscriptionStarted logs a new subscription start event.
func emitSubscriptionStarted(offerID uint64, subscriber sdk.Address, subscriberIndex uint64, interval IntervalType, paid Amount, balance Amount, nextBillingAt int64, asset sdk.Asset) {
	event := "os|id:" + u64(offerID) +
		"|subscriber:" + subscriber.String() +
		"|index:" + u64(subscriberIndex) +
		"|interval:" + intervalString(interval) +
		"|paid:" + f3(AmountToFloat(paid)) +
		"|balance:" + f3(AmountToFloat(balance)) +
		"|next:" + i64(nextBillingAt) +
		"|asset:" + asset.String()
	sdk.Log(event)
}

// emitSubscriptionToppedUp logs a subscription top-up event.
func emitSubscriptionToppedUp(offerID uint64, subscriber sdk.Address, interval IntervalType, paid Amount, balance Amount, nextBillingAt int64, asset sdk.Asset) {
	event := "ost|id:" + u64(offerID) +
		"|subscriber:" + subscriber.String() +
		"|interval:" + intervalString(interval) +
		"|paid:" + f3(AmountToFloat(paid)) +
		"|balance:" + f3(AmountToFloat(balance)) +
		"|next:" + i64(nextBillingAt) +
		"|asset:" + asset.String()
	sdk.Log(event)
}

// emitSubscriptionReactivated logs a subscription reactivation event.
func emitSubscriptionReactivated(offerID uint64, subscriber sdk.Address, subscriberIndex uint64, interval IntervalType, paid Amount, balance Amount, nextBillingAt int64, asset sdk.Asset) {
	event := "osr|id:" + u64(offerID) +
		"|subscriber:" + subscriber.String() +
		"|index:" + u64(subscriberIndex) +
		"|interval:" + intervalString(interval) +
		"|paid:" + f3(AmountToFloat(paid)) +
		"|balance:" + f3(AmountToFloat(balance)) +
		"|next:" + i64(nextBillingAt) +
		"|asset:" + asset.String()
	sdk.Log(event)
}

// emitSubscriptionCanceled logs a subscription cancellation event.
func emitSubscriptionCanceled(offerID uint64, subscriber sdk.Address, refund Amount, asset sdk.Asset) {
	event := "ox|id:" + u64(offerID) +
		"|subscriber:" + subscriber.String() +
		"|refund:" + f3(AmountToFloat(refund)) +
		"|asset:" + asset.String()
	sdk.Log(event)
}

// emitSubscriptionCollected logs a subscription collection event.
func emitSubscriptionCollected(offerID uint64, subscriber sdk.Address, amount Amount, balance Amount, nextBillingAt int64, asset sdk.Asset) {
	event := "ocb|id:" + u64(offerID) +
		"|subscriber:" + subscriber.String() +
		"|amount:" + f3(AmountToFloat(amount)) +
		"|balance:" + f3(AmountToFloat(balance)) +
		"|next:" + i64(nextBillingAt) +
		"|asset:" + asset.String()
	sdk.Log(event)
}

// emitSubscriptionInactive logs when a subscriber is marked inactive.
func emitSubscriptionInactive(offerID uint64, subscriber sdk.Address, balance Amount, asset sdk.Asset) {
	event := "oi|id:" + u64(offerID) +
		"|subscriber:" + subscriber.String() +
		"|balance:" + f3(AmountToFloat(balance)) +
		"|asset:" + asset.String() +
		"|state:inactive"
	sdk.Log(event)
}

// emitSubscriptionAdminRefund logs an admin refund event.
func emitSubscriptionAdminRefund(offerID uint64, provider sdk.Address, subscriber sdk.Address, wasActive bool, refund Amount, asset sdk.Asset) {
	var wasActiveStr string
	if wasActive {
		wasActiveStr = "true"
	} else {
		wasActiveStr = "false"
	}
	event := "or|id:" + u64(offerID) +
		"|provider:" + provider.String() +
		"|subscriber:" + subscriber.String() +
		"|was_active:" + wasActiveStr +
		"|refund:" + f3(AmountToFloat(refund)) +
		"|asset:" + asset.String()
	sdk.Log(event)
}

// emitSubscriptionAdminDisabled logs an admin disable event.
func emitSubscriptionAdminDisabled(offerID uint64, provider sdk.Address, subscriber sdk.Address, balance Amount, asset sdk.Asset) {
	event := "oad|id:" + u64(offerID) +
		"|provider:" + provider.String() +
		"|subscriber:" + subscriber.String() +
		"|balance:" + f3(AmountToFloat(balance)) +
		"|asset:" + asset.String() +
		"|state:inactive"
	sdk.Log(event)
}

// emitCollectSummary logs a collection run summary.
func emitCollectSummary(offerID uint64, collected int, processed uint64, deactivated uint64) {
	event := "ocs|id:" + u64(offerID) +
		"|collected:" + strconv.Itoa(collected) +
		"|processed:" + u64(processed) +
		"|deactivated:" + u64(deactivated)
	sdk.Log(event)
}
