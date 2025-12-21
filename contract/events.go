package main

import (
	"fmt"
	"okinoko_subs/sdk"
	"strconv"
	"strings"
)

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

	event := fmt.Sprintf(
		"oc|id:%d|provider:%s|name:%s|type:%s|asset:%s|one_time:%.3f|intervals:%s|created_at:%d",
		meta.ID,
		meta.Provider.String(),
		meta.Name,
		offerTypeString(meta.OfferType),
		meta.Asset.String(),
		AmountToFloat(meta.OneTimePrice),
		intervalCSV.String(),
		meta.CreatedAt,
	)

	sdk.Log(event)
}

// emitOfferDescriptionChanged logs an offer description change.
func emitOfferDescriptionChanged(offerID uint64, description string) {
	event := fmt.Sprintf("od|id:%d|description:%s", offerID, description)
	sdk.Log(event)
}

// emitOfferClosed logs an offer closure event.
func emitOfferClosed(offerID uint64) {
	event := fmt.Sprintf("ol|id:%d|state:closed", offerID)
	sdk.Log(event)
}

// emitOfferPaid logs a one-time payment event.
func emitOfferPaid(offerID uint64, buyer sdk.Address, amount Amount, asset sdk.Asset) {
	event := fmt.Sprintf(
		"op|id:%d|buyer:%s|amount:%.3f|asset:%s",
		offerID,
		buyer.String(),
		AmountToFloat(amount),
		asset.String(),
	)
	sdk.Log(event)
}

// emitSubscriptionStarted logs a subscription start/top-up event.
func emitSubscriptionStarted(offerID uint64, subscriber sdk.Address, interval IntervalType, paid Amount, balance Amount, nextBillingAt int64, asset sdk.Asset) {
	event := fmt.Sprintf(
		"os|id:%d|subscriber:%s|interval:%s|paid:%.3f|balance:%.3f|next:%d|asset:%s",
		offerID,
		subscriber.String(),
		intervalString(interval),
		AmountToFloat(paid),
		AmountToFloat(balance),
		nextBillingAt,
		asset.String(),
	)
	sdk.Log(event)
}

// emitSubscriptionCanceled logs a subscription cancellation event.
func emitSubscriptionCanceled(offerID uint64, subscriber sdk.Address, refund Amount, asset sdk.Asset) {
	event := fmt.Sprintf(
		"ox|id:%d|subscriber:%s|refund:%.3f|asset:%s",
		offerID,
		subscriber.String(),
		AmountToFloat(refund),
		asset.String(),
	)
	sdk.Log(event)
}

// emitSubscriptionCollected logs a subscription collection event.
func emitSubscriptionCollected(offerID uint64, subscriber sdk.Address, amount Amount, balance Amount, nextBillingAt int64, asset sdk.Asset) {
	event := fmt.Sprintf(
		"ocb|id:%d|subscriber:%s|amount:%.3f|balance:%.3f|next:%d|asset:%s",
		offerID,
		subscriber.String(),
		AmountToFloat(amount),
		AmountToFloat(balance),
		nextBillingAt,
		asset.String(),
	)
	sdk.Log(event)
}

// emitSubscriptionInactive logs when a subscriber is marked inactive.
func emitSubscriptionInactive(offerID uint64, subscriber sdk.Address) {
	event := fmt.Sprintf(
		"oi|id:%d|subscriber:%s|state:inactive",
		offerID,
		subscriber.String(),
	)
	sdk.Log(event)
}

// emitSubscriptionAdminRefund logs an admin refund event.
func emitSubscriptionAdminRefund(offerID uint64, provider sdk.Address, subscriber sdk.Address, refund Amount, asset sdk.Asset) {
	event := fmt.Sprintf(
		"or|id:%d|provider:%s|subscriber:%s|refund:%.3f|asset:%s",
		offerID,
		provider.String(),
		subscriber.String(),
		AmountToFloat(refund),
		asset.String(),
	)
	sdk.Log(event)
}

// emitSubscriptionAdminDisabled logs an admin disable event.
func emitSubscriptionAdminDisabled(offerID uint64, provider sdk.Address, subscriber sdk.Address) {
	event := fmt.Sprintf(
		"oad|id:%d|provider:%s|subscriber:%s|state:inactive",
		offerID,
		provider.String(),
		subscriber.String(),
	)
	sdk.Log(event)
}
