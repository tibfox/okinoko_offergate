package main

import (
	"okinoko_offergate/sdk"
	"strconv"
)

//export init
func init_contract(payload *string) *string {
	payloadStr := unwrapPayload(payload, "init payload missing")

	existingPtr := sdk.StateGetObject("initialized")
	if existingPtr != nil && *existingPtr == "1" {
		sdk.Abort("contract already initialized")
	}

	name := payloadStr
	if name == "" {
		sdk.Abort("name is required")
	}
	if len(name) > 100 {
		sdk.Abort("name must be 100 characters or less")
	}
	if containsControlChars(name) {
		sdk.Abort("name cannot contain control characters")
	}

	sdk.StateSetObject("initialized", "1")
	sdk.StateSetObject("init_name", name)

	event := "okinoko_sub_init|name:" + name
	sdk.Log(event)

	ret := "initialized: " + name
	return &ret
}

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

	if meta.State == OfferStateClosed {
		sdk.Abort("cannot change description of a closed offer")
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

//export reopen_offer
func reopen_offer(payload *string) *string {
	payloadStr := unwrapPayload(payload, "reopen_offer payload missing")
	// same format as close_offer: just offerID
	args := parseCloseOffer(payloadStr)

	meta := loadOfferMetadata(args.OfferID)
	if meta == nil {
		sdk.Abort("offer not found")
	}

	sender := getSenderAddress()
	if meta.Provider.String() != sender.String() {
		sdk.Abort("only offer provider can reopen offer")
	}

	if meta.State == OfferStateActive {
		sdk.Abort("offer is already active")
	}

	meta.State = OfferStateActive
	saveOfferMetadata(meta)
	emitOfferReopened(args.OfferID)

	ret := "offer reopened"
	return &ret
}

//export pay_offer
func pay_offer(payload *string) *string {
	payloadStr := unwrapPayload(payload, "pay_offer payload missing")
	args := parsePayOffer(payloadStr)

	meta := loadOfferMetadata(args.OfferID)
	if meta == nil {
		sdk.Abort("offer not found")
	}

	if meta.State != OfferStateActive {
		sdk.Abort("offer is not active")
	}

	if isTokenAsset(meta.Asset.String()) {
		return pay_offer_token(args, meta)
	}

	transfer := getTransferAllowForAsset(meta.Asset)
	if transfer == nil {
		sdk.Abort("transfer.allow intent required for offer asset")
	}

	sender := getSenderAddress()
	senderStr := sender.String()

	if senderStr == meta.Provider.String() {
		sdk.Abort("provider cannot pay for own offer")
	}

	now := nowUnix()

	if meta.OfferType == OfferTypeOneTime {
		totalAmount := FloatToAmount(transfer.Limit)
		if totalAmount <= 0 {
			sdk.Abort("payment amount must be greater than 0")
		}
		if totalAmount != meta.OneTimePrice {
			sdk.Abort("one-time payment must match offer price exactly")
		}
		sdk.HiveDraw(AmountToInt64(totalAmount), meta.Asset)
		sdk.HiveTransfer(meta.Provider, AmountToInt64(totalAmount), meta.Asset)
		emitOfferPaid(meta.ID, sender, meta.Provider, totalAmount, meta.Asset)
		ret := "offer paid"
		return &ret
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

	subscriberIndex := loadSubscriberIndex(args.OfferID, senderStr)

	if subscriberIndex == 0 {
		if totalAmount < price {
			sdk.Abort("subscription payment must be at least the interval price")
		}
		sdk.HiveDraw(AmountToInt64(totalAmount), meta.Asset)
		entry, idx := startSubscription(meta, senderStr, args.Interval, totalAmount, price, now)
		sdk.HiveTransfer(meta.Provider, AmountToInt64(price), meta.Asset)
		emitSubscriptionStarted(meta.ID, sender, idx, args.Interval, totalAmount, entry.Balance, entry.NextBillingAt, meta.Asset)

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
		emitSubscriptionToppedUp(meta.ID, sender, entry.Interval, totalAmount, entry.Balance, entry.NextBillingAt, meta.Asset)
		ret := "subscription topped up"
		return &ret
	}

	available := entry.Balance + totalAmount
	if available < price {
		sdk.Abort("subscription payment must be at least the interval price")
	}
	sdk.HiveDraw(AmountToInt64(totalAmount), meta.Asset)

	reactivateSubscription(meta, subscriberIndex, entry, args.Interval, available, price, now)

	sdk.HiveTransfer(meta.Provider, AmountToInt64(price), meta.Asset)
	emitSubscriptionReactivated(meta.ID, sender, subscriberIndex, entry.Interval, totalAmount, entry.Balance, entry.NextBillingAt, meta.Asset)

	ret := "subscription reactivated"
	return &ret
}

// pay_offer_token handles pay_offer for "token:<contractId>" offers.
// The payer approves this contract on the token first; the amount paid is the
// offer price (one interval for subscriptions), or the limit of an optional
// transfer.allow intent with token "token:<contractId>" to prepay more.
// All state is written before any token call, and any failing token call
// aborts the whole transaction.
func pay_offer_token(args *PayOfferArgs, meta *OfferMetadata) *string {
	rec := requireEnabledToken(meta.Asset)

	payer := getCallerAddress()
	payerStr := payer.String()
	if payerStr == meta.Provider.String() {
		sdk.Abort("provider cannot pay for own offer")
	}

	var intentAmount Amount
	hasIntent := false
	if ta := getTransferAllowForAsset(meta.Asset); ta != nil {
		intentAmount = FloatToAmount(ta.Limit)
		if intentAmount <= 0 {
			sdk.Abort("payment amount must be greater than 0")
		}
		assertAmountFitsDecimals(intentAmount, rec.Decimals, "payment amount")
		hasIntent = true
	}

	now := nowUnix()

	if meta.OfferType == OfferTypeOneTime {
		totalAmount := meta.OneTimePrice
		if hasIntent && intentAmount != totalAmount {
			sdk.Abort("one-time payment must match offer price exactly")
		}
		settleTokenPayment(meta, rec, payerStr, totalAmount, totalAmount)
		emitOfferPaid(meta.ID, payer, meta.Provider, totalAmount, meta.Asset)
		ret := "offer paid"
		return &ret
	}

	if args.Interval == IntervalUnknown {
		sdk.Abort("interval is required for subscriptions")
	}

	intervals := loadOfferIntervals(args.OfferID)
	price, ok := lookupIntervalPrice(intervals, args.Interval)
	if !ok {
		sdk.Abort("interval not available for offer")
	}

	totalAmount := price
	if hasIntent {
		totalAmount = intentAmount
	}

	subscriberIndex := loadSubscriberIndex(args.OfferID, payerStr)

	if subscriberIndex == 0 {
		if totalAmount < price {
			sdk.Abort("subscription payment must be at least the interval price")
		}
		entry, idx := startSubscription(meta, payerStr, args.Interval, totalAmount, price, now)
		settleTokenPayment(meta, rec, payerStr, totalAmount, price)
		emitSubscriptionStarted(meta.ID, payer, idx, args.Interval, totalAmount, entry.Balance, entry.NextBillingAt, meta.Asset)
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
		entry.Balance += totalAmount
		saveSubscriberEntry(args.OfferID, subscriberIndex, entry)
		settleTokenPayment(meta, rec, payerStr, totalAmount, 0)
		emitSubscriptionToppedUp(meta.ID, payer, entry.Interval, totalAmount, entry.Balance, entry.NextBillingAt, meta.Asset)
		ret := "subscription topped up"
		return &ret
	}

	available := entry.Balance + totalAmount
	if available < price {
		sdk.Abort("subscription payment must be at least the interval price")
	}
	reactivateSubscription(meta, subscriberIndex, entry, args.Interval, available, price, now)
	settleTokenPayment(meta, rec, payerStr, totalAmount, price)
	emitSubscriptionReactivated(meta.ID, payer, subscriberIndex, entry.Interval, totalAmount, entry.Balance, entry.NextBillingAt, meta.Asset)

	ret := "subscription reactivated"
	return &ret
}

// startSubscription stores a new subscriber whose first interval is charged now.
func startSubscription(meta *OfferMetadata, subscriber string, interval IntervalType, paid Amount, price Amount, now int64) (*SubscriptionEntry, uint64) {
	stats := loadOfferStats(meta.ID)
	stats.SubscriberCount++
	stats.ActiveCount++
	subscriberIndex := stats.SubscriberCount
	saveOfferStats(meta.ID, stats)

	entry := &SubscriptionEntry{
		Address:       subscriber,
		Interval:      interval,
		NextBillingAt: now + intervalDuration(interval),
		Balance:       paid - price,
		Active:        true,
	}
	saveSubscriberEntry(meta.ID, subscriberIndex, entry)
	saveSubscriberIndex(meta.ID, subscriber, subscriberIndex)
	return entry, subscriberIndex
}

// reactivateSubscription turns an inactive subscriber active again with the
// first interval charged now from `available` (old balance plus new payment).
func reactivateSubscription(meta *OfferMetadata, subscriberIndex uint64, entry *SubscriptionEntry, interval IntervalType, available Amount, price Amount, now int64) {
	entry.Active = true
	entry.Interval = interval
	entry.NextBillingAt = now + intervalDuration(interval)
	entry.Balance = available - price
	saveSubscriberEntry(meta.ID, subscriberIndex, entry)

	stats := loadOfferStats(meta.ID)
	stats.ActiveCount++
	saveOfferStats(meta.ID, stats)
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

	sender := payerAddress(meta)
	subscriberIndex := loadSubscriberIndex(args.OfferID, sender.String())
	if subscriberIndex == 0 {
		sdk.Abort("subscription not found")
	}

	entry := loadSubscriberEntry(args.OfferID, subscriberIndex)
	if entry == nil {
		sdk.Abort("subscription entry missing")
	}

	if !entry.Active {
		sdk.Abort("subscription is already inactive")
	}

	refund := entry.Balance
	entry.Balance = 0
	entry.Active = false
	saveSubscriberEntry(args.OfferID, subscriberIndex, entry)

	stats := loadOfferStats(args.OfferID)
	if stats.ActiveCount > 0 {
		stats.ActiveCount--
	}
	saveOfferStats(args.OfferID, stats)

	if refund > 0 {
		payOut(meta, sender, refund)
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

	// Anyone may run a collection: payouts only ever go to the provider and
	// only for intervals that are due, so a keeper can collect for creators.
	isToken := isTokenAsset(meta.Asset.String())
	var tokenRec *tokenRecord
	if isToken {
		// A removed token still collects for existing subscribers.
		tokenRec = requireTokenRecord(meta.Asset)
	}
	var tokenTotal Amount

	intervals := loadOfferIntervals(args.OfferID)
	stats := loadOfferStats(args.OfferID)
	now := nowUnix()

	start := uint64(1)
	if args.Offset > 0 {
		start = args.Offset
	}
	end := stats.SubscriberCount
	if args.Limit > 0 {
		maxEnd := start + args.Limit - 1
		if maxEnd < start {
			// uint64 overflow: clamp to subscriber count
			maxEnd = end
		}
		if maxEnd < end {
			end = maxEnd
		}
	}

	collected := 0
	processed := uint64(0)
	deactivated := uint64(0)

	for i := start; i <= end; i++ {
		entry := loadSubscriberEntry(args.OfferID, i)
		if entry == nil || !entry.Active {
			continue
		}
		if now < entry.NextBillingAt {
			continue
		}
		processed++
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
			if isToken {
				// Paid out in one token transfer after all state is saved.
				tokenTotal += price
			} else {
				sdk.HiveTransfer(meta.Provider, AmountToInt64(price), meta.Asset)
			}
			emitSubscriptionCollected(args.OfferID, AddressFromString(entry.Address), price, entry.Balance, entry.NextBillingAt, meta.Asset)
			collected++
		}
		if inactive {
			entry.Active = false
			saveSubscriberEntry(args.OfferID, i, entry)
			emitSubscriptionInactive(args.OfferID, AddressFromString(entry.Address), entry.Balance, meta.Asset)
			deactivated++
			continue
		}
		saveSubscriberEntry(args.OfferID, i, entry)
	}

	if deactivated > 0 {
		if stats.ActiveCount >= deactivated {
			stats.ActiveCount -= deactivated
		} else {
			stats.ActiveCount = 0
		}
		saveOfferStats(args.OfferID, stats)
	}

	if isToken && tokenTotal > 0 {
		tokenTransfer(meta.Asset, tokenRec, meta.Provider.String(), tokenTotal)
	}

	emitCollectSummary(args.OfferID, collected, processed, deactivated)

	ret := "subscriptions collected: " + strconv.Itoa(collected)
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

	if !entry.Active {
		sdk.Abort("subscription is already inactive")
	}

	entry.Active = false
	saveSubscriberEntry(args.OfferID, subscriberIndex, entry)

	stats := loadOfferStats(args.OfferID)
	if stats.ActiveCount > 0 {
		stats.ActiveCount--
	}
	saveOfferStats(args.OfferID, stats)

	emitSubscriptionAdminDisabled(args.OfferID, sender, args.Subscriber, entry.Balance, meta.Asset)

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

	if !entry.Active && entry.Balance == 0 {
		sdk.Abort("subscription is already inactive with zero balance")
	}

	wasActive := entry.Active
	refund := entry.Balance
	entry.Balance = 0
	entry.Active = false
	saveSubscriberEntry(args.OfferID, subscriberIndex, entry)

	if wasActive {
		stats := loadOfferStats(args.OfferID)
		if stats.ActiveCount > 0 {
			stats.ActiveCount--
		}
		saveOfferStats(args.OfferID, stats)
	}

	if refund > 0 {
		payOut(meta, args.Subscriber, refund)
	}
	emitSubscriptionAdminRefund(args.OfferID, sender, args.Subscriber, wasActive, refund, meta.Asset)

	ret := "subscription refunded"
	return &ret
}

// payOut sends amount of the offer asset from this contract to an address
// (refunds). Token offers keep working after their token was removed.
func payOut(meta *OfferMetadata, to sdk.Address, amount Amount) {
	if isTokenAsset(meta.Asset.String()) {
		tokenTransfer(meta.Asset, requireTokenRecord(meta.Asset), to.String(), amount)
		return
	}
	sdk.HiveTransfer(to, AmountToInt64(amount), meta.Asset)
}

func lookupIntervalPrice(intervals []OfferInterval, interval IntervalType) (Amount, bool) {
	for _, entry := range intervals {
		if entry.Interval == interval {
			return entry.Price, true
		}
	}
	return 0, false
}
