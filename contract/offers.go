package main

import (
	"okinoko_subs/sdk"
	"strconv"
)

//export create_offer
func create_offer(payload *string) *string {
	payloadStr := unwrapPayload(payload, "create_offer payload missing")
	args := parseCreateOffer(payloadStr)

	sender := getSenderAddress()
	now := nowUnix()

	offerID := getNextOfferID()
	meta := &OfferMetadata{
		ID:           offerID,
		Provider:     sender,
		Name:         args.Name,
		CreatedAt:    now,
		OfferType:    args.OfferType,
		State:        OfferStateActive,
		Asset:        args.Asset,
		OneTimePrice: args.OneTimePrice,
	}

	saveOfferMetadata(meta)
	saveOfferDescription(offerID, args.Description)
	if args.OfferType == OfferTypeSubscription {
		saveOfferIntervals(offerID, args.Intervals)
	}

	emitOfferCreated(meta, args.Intervals)
	emitOfferDescriptionChanged(offerID, args.Description)

	ret := "offer created with ID: " + strconv.FormatUint(offerID, 10)
	return &ret
}

//export change_offer_description
func change_offer_description(payload *string) *string {
	payloadStr := unwrapPayload(payload, "change_offer_description payload missing")
	args := parseChangeOfferDescription(payloadStr)

	meta := loadOfferMetadata(args.OfferID)
	if meta == nil {
		sdk.Abort("offer not found")
	}

	sender := getSenderAddress()
	if meta.Provider.String() != sender.String() {
		sdk.Abort("only offer provider can change description")
	}

	saveOfferDescription(args.OfferID, args.Description)
	emitOfferDescriptionChanged(args.OfferID, args.Description)

	ret := "offer description updated"
	return &ret
}

//export close_offer
func close_offer(payload *string) *string {
	payloadStr := unwrapPayload(payload, "close_offer payload missing")
	args := parseCloseOffer(payloadStr)

	meta := loadOfferMetadata(args.OfferID)
	if meta == nil {
		sdk.Abort("offer not found")
	}

	sender := getSenderAddress()
	if meta.Provider.String() != sender.String() {
		sdk.Abort("only offer provider can close offer")
	}

	if meta.State == OfferStateClosed {
		sdk.Abort("offer already closed")
	}

	meta.State = OfferStateClosed
	saveOfferMetadata(meta)
	emitOfferClosed(args.OfferID)

	ret := "offer closed"
	return &ret
}

//export pay_offer
func pay_offer(payload *string) *string {
	payloadStr := unwrapPayload(payload, "pay_offer payload missing")
	args := parsePayOffer(payloadStr)

	transfer := getFirstTransferAllow()
	if transfer == nil {
		sdk.Abort("transfer.allow intent required")
	}

	meta := loadOfferMetadata(args.OfferID)
	if meta == nil {
		sdk.Abort("offer not found")
	}

	sender := getSenderAddress()
	senderStr := sender.String()
	now := nowUnix()

	if transfer.Token.String() != meta.Asset.String() {
		sdk.Abort("asset mismatch")
	}

	if meta.OfferType == OfferTypeOneTime {
		if meta.State != OfferStateActive {
			sdk.Abort("offer is not active")
		}
		totalAmount := FloatToAmount(transfer.Limit)
		if totalAmount <= 0 {
			sdk.Abort("payment amount must be greater than 0")
		}
		if totalAmount != meta.OneTimePrice {
			sdk.Abort("one-time payment must match offer price exactly")
		}
		sdk.HiveDraw(AmountToInt64(totalAmount), meta.Asset)
		sdk.HiveTransfer(meta.Provider, AmountToInt64(totalAmount), meta.Asset)
		emitOfferPaid(meta.ID, sender, totalAmount, meta.Asset)
		ret := "offer paid"
		return &ret
	}

	subscriberIndex := loadSubscriberIndex(args.OfferID, senderStr)
	if meta.State == OfferStateClosed && subscriberIndex == 0 {
		sdk.Abort("offer is closed")
	}

	if args.Interval == IntervalUnknown {
		sdk.Abort("interval is required for subscriptions")
	}

	intervals := loadOfferIntervals(args.OfferID)
	price, ok := lookupIntervalPrice(intervals, args.Interval)
	if !ok {
		sdk.Abort("interval not available for offer")
	}

	totalAmount := FloatToAmount(transfer.Limit)
	if totalAmount <= 0 {
		sdk.Abort("payment amount must be greater than 0")
	}

	if subscriberIndex == 0 {
		if totalAmount < price {
			sdk.Abort("subscription payment must be at least the interval price")
		}
		sdk.HiveDraw(AmountToInt64(totalAmount), meta.Asset)
		stats := loadOfferStats(args.OfferID)
		stats.SubscriberCount++
		subscriberIndex = stats.SubscriberCount
		saveOfferStats(args.OfferID, stats)

		entry := &SubscriptionEntry{
			Address:       senderStr,
			Interval:      args.Interval,
			NextBillingAt: now + intervalDuration(args.Interval),
			Balance:       totalAmount - price,
			Active:        true,
		}
		saveSubscriberEntry(args.OfferID, subscriberIndex, entry)
		saveSubscriberIndex(args.OfferID, senderStr, subscriberIndex)

		sdk.HiveTransfer(meta.Provider, AmountToInt64(price), meta.Asset)
		emitSubscriptionStarted(meta.ID, sender, args.Interval, totalAmount, entry.Balance, entry.NextBillingAt, meta.Asset)

		ret := "subscription started"
		return &ret
	}

	entry := loadSubscriberEntry(args.OfferID, subscriberIndex)
	if entry == nil {
		sdk.Abort("subscription entry missing")
	}

	if entry.Active {
		if entry.Interval != args.Interval {
			sdk.Abort("cannot change interval while subscription is active")
		}
		sdk.HiveDraw(AmountToInt64(totalAmount), meta.Asset)
		entry.Balance += totalAmount
		saveSubscriberEntry(args.OfferID, subscriberIndex, entry)
		emitSubscriptionStarted(meta.ID, sender, entry.Interval, totalAmount, entry.Balance, entry.NextBillingAt, meta.Asset)
		ret := "subscription topped up"
		return &ret
	}

	if meta.State == OfferStateClosed {
		sdk.Abort("offer is closed")
	}

	available := entry.Balance + totalAmount
	if available < price {
		sdk.Abort("subscription payment must be at least the interval price")
	}
	sdk.HiveDraw(AmountToInt64(totalAmount), meta.Asset)

	entry.Active = true
	entry.Interval = args.Interval
	entry.NextBillingAt = now + intervalDuration(args.Interval)
	entry.Balance = available - price
	saveSubscriberEntry(args.OfferID, subscriberIndex, entry)

	sdk.HiveTransfer(meta.Provider, AmountToInt64(price), meta.Asset)
	emitSubscriptionStarted(meta.ID, sender, entry.Interval, totalAmount, entry.Balance, entry.NextBillingAt, meta.Asset)

	ret := "subscription reactivated"
	return &ret
}

//export cancel_subscription
func cancel_subscription(payload *string) *string {
	payloadStr := unwrapPayload(payload, "cancel_subscription payload missing")
	args := parseCancelSubscription(payloadStr)

	meta := loadOfferMetadata(args.OfferID)
	if meta == nil {
		sdk.Abort("offer not found")
	}
	if meta.OfferType != OfferTypeSubscription {
		sdk.Abort("offer is not subscription-based")
	}

	sender := getSenderAddress()
	subscriberIndex := loadSubscriberIndex(args.OfferID, sender.String())
	if subscriberIndex == 0 {
		sdk.Abort("subscription not found")
	}

	entry := loadSubscriberEntry(args.OfferID, subscriberIndex)
	if entry == nil {
		sdk.Abort("subscription entry missing")
	}

	refund := entry.Balance
	entry.Balance = 0
	entry.Active = false
	saveSubscriberEntry(args.OfferID, subscriberIndex, entry)

	if refund > 0 {
		sdk.HiveTransfer(sender, AmountToInt64(refund), meta.Asset)
	}

	emitSubscriptionCanceled(args.OfferID, sender, refund, meta.Asset)

	ret := "subscription canceled"
	return &ret
}

//export collect_subscriptions
func collect_subscriptions(payload *string) *string {
	payloadStr := unwrapPayload(payload, "collect_subscriptions payload missing")
	args := parseCollectSubscriptions(payloadStr)

	meta := loadOfferMetadata(args.OfferID)
	if meta == nil {
		sdk.Abort("offer not found")
	}
	if meta.OfferType != OfferTypeSubscription {
		sdk.Abort("offer is not subscription-based")
	}

	sender := getSenderAddress()
	if meta.Provider.String() != sender.String() {
		sdk.Abort("only offer provider can collect subscriptions")
	}

	intervals := loadOfferIntervals(args.OfferID)
	stats := loadOfferStats(args.OfferID)
	now := nowUnix()

	for i := uint64(1); i <= stats.SubscriberCount; i++ {
		entry := loadSubscriberEntry(args.OfferID, i)
		if entry == nil || !entry.Active {
			continue
		}
		if now < entry.NextBillingAt {
			continue
		}
		price, ok := lookupIntervalPrice(intervals, entry.Interval)
		if !ok {
			sdk.Abort("interval pricing missing")
		}
		inactive := false
		for now >= entry.NextBillingAt {
			if entry.Balance < price {
				inactive = true
				break
			}
			entry.Balance -= price
			entry.NextBillingAt += intervalDuration(entry.Interval)
			sdk.HiveTransfer(meta.Provider, AmountToInt64(price), meta.Asset)
			emitSubscriptionCollected(args.OfferID, AddressFromString(entry.Address), price, entry.Balance, entry.NextBillingAt, meta.Asset)
		}
		if inactive {
			entry.Active = false
			saveSubscriberEntry(args.OfferID, i, entry)
			emitSubscriptionInactive(args.OfferID, AddressFromString(entry.Address))
			continue
		}
		saveSubscriberEntry(args.OfferID, i, entry)
	}

	ret := "subscriptions collected"
	return &ret
}

//export admin_disable_subscription
func admin_disable_subscription(payload *string) *string {
	payloadStr := unwrapPayload(payload, "admin_disable_subscription payload missing")
	args := parseAdminSubscription(payloadStr)

	meta := loadOfferMetadata(args.OfferID)
	if meta == nil {
		sdk.Abort("offer not found")
	}
	if meta.OfferType != OfferTypeSubscription {
		sdk.Abort("offer is not subscription-based")
	}

	sender := getSenderAddress()
	if meta.Provider.String() != sender.String() {
		sdk.Abort("only offer provider can disable subscriptions")
	}

	subscriberIndex := loadSubscriberIndex(args.OfferID, args.Subscriber.String())
	if subscriberIndex == 0 {
		sdk.Abort("subscription not found")
	}
	entry := loadSubscriberEntry(args.OfferID, subscriberIndex)
	if entry == nil {
		sdk.Abort("subscription entry missing")
	}

	entry.Active = false
	saveSubscriberEntry(args.OfferID, subscriberIndex, entry)
	emitSubscriptionAdminDisabled(args.OfferID, sender, args.Subscriber)

	ret := "subscription disabled"
	return &ret
}

//export admin_refund_subscription
func admin_refund_subscription(payload *string) *string {
	payloadStr := unwrapPayload(payload, "admin_refund_subscription payload missing")
	args := parseAdminSubscription(payloadStr)

	meta := loadOfferMetadata(args.OfferID)
	if meta == nil {
		sdk.Abort("offer not found")
	}
	if meta.OfferType != OfferTypeSubscription {
		sdk.Abort("offer is not subscription-based")
	}

	sender := getSenderAddress()
	if meta.Provider.String() != sender.String() {
		sdk.Abort("only offer provider can refund subscriptions")
	}

	subscriberIndex := loadSubscriberIndex(args.OfferID, args.Subscriber.String())
	if subscriberIndex == 0 {
		sdk.Abort("subscription not found")
	}
	entry := loadSubscriberEntry(args.OfferID, subscriberIndex)
	if entry == nil {
		sdk.Abort("subscription entry missing")
	}

	refund := entry.Balance
	entry.Balance = 0
	entry.Active = false
	saveSubscriberEntry(args.OfferID, subscriberIndex, entry)

	if refund > 0 {
		sdk.HiveTransfer(args.Subscriber, AmountToInt64(refund), meta.Asset)
	}
	emitSubscriptionAdminRefund(args.OfferID, sender, args.Subscriber, refund, meta.Asset)

	ret := "subscription refunded"
	return &ret
}

func lookupIntervalPrice(intervals []OfferInterval, interval IntervalType) (Amount, bool) {
	for _, entry := range intervals {
		if entry.Interval == interval {
			return entry.Price, true
		}
	}
	return 0, false
}
