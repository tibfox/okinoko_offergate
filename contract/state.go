package main

import (
	"okinoko_offergate/sdk"
	"strconv"
)

// Gas-optimized state key builders
// Using compact string concatenation for minimal allocations

// getOfferMetadataKey returns the storage key for offer metadata by ID.
func getOfferMetadataKey(id uint64) string {
	return "om:" + strconv.FormatUint(id, 10)
}

// getOfferDescriptionKey returns the storage key for offer descriptions.
func getOfferDescriptionKey(id uint64) string {
	return "od:" + strconv.FormatUint(id, 10)
}

// getOfferIntervalsKey returns the storage key for subscription intervals.
func getOfferIntervalsKey(id uint64) string {
	return "oi:" + strconv.FormatUint(id, 10)
}

// getOfferStatsKey returns the storage key for offer stats.
func getOfferStatsKey(id uint64) string {
	return "os:" + strconv.FormatUint(id, 10)
}

// getSubscriberIndexKey returns the storage key for a subscriber by index.
func getSubscriberIndexKey(offerID uint64, index uint64) string {
	return "si:" + strconv.FormatUint(offerID, 10) + ":" + strconv.FormatUint(index, 10)
}

// getSubscriberLookupKey returns the storage key for looking up a subscriber index.
func getSubscriberLookupKey(offerID uint64, address string) string {
	return "sl:" + strconv.FormatUint(offerID, 10) + ":" + address
}

// getOfferCounterKey returns the storage key for the offer counter.
func getOfferCounterKey() string {
	return "offer_counter"
}

// loadOfferMetadata retrieves offer metadata.
func loadOfferMetadata(id uint64) *OfferMetadata {
	key := getOfferMetadataKey(id)
	dataPtr := sdk.StateGetObject(key)
	if dataPtr == nil || *dataPtr == "" {
		return nil
	}
	return decodeOfferMetadata(*dataPtr)
}

// saveOfferMetadata stores offer metadata.
func saveOfferMetadata(m *OfferMetadata) {
	key := getOfferMetadataKey(m.ID)
	data := encodeOfferMetadata(m)
	sdk.StateSetObject(key, data)
}

// loadOfferDescription retrieves the offer description.
func loadOfferDescription(id uint64) string {
	key := getOfferDescriptionKey(id)
	dataPtr := sdk.StateGetObject(key)
	if dataPtr == nil {
		return ""
	}
	return *dataPtr
}

// saveOfferDescription stores the offer description.
func saveOfferDescription(id uint64, value string) {
	key := getOfferDescriptionKey(id)
	sdk.StateSetObject(key, value)
}

// loadOfferIntervals retrieves subscription intervals.
func loadOfferIntervals(id uint64) []OfferInterval {
	key := getOfferIntervalsKey(id)
	dataPtr := sdk.StateGetObject(key)
	if dataPtr == nil || *dataPtr == "" {
		return []OfferInterval{}
	}
	return decodeOfferIntervals(*dataPtr)
}

// saveOfferIntervals stores subscription intervals.
func saveOfferIntervals(id uint64, intervals []OfferInterval) {
	key := getOfferIntervalsKey(id)
	data := encodeOfferIntervals(intervals)
	sdk.StateSetObject(key, data)
}

// loadOfferStats retrieves offer stats.
func loadOfferStats(id uint64) *OfferStats {
	key := getOfferStatsKey(id)
	dataPtr := sdk.StateGetObject(key)
	if dataPtr == nil || *dataPtr == "" {
		return &OfferStats{SubscriberCount: 0}
	}
	return decodeOfferStats(*dataPtr)
}

// saveOfferStats stores offer stats.
func saveOfferStats(id uint64, s *OfferStats) {
	key := getOfferStatsKey(id)
	data := encodeOfferStats(s)
	sdk.StateSetObject(key, data)
}

// loadSubscriberIndex retrieves a subscriber's index, returns 0 if not found.
func loadSubscriberIndex(offerID uint64, address string) uint64 {
	key := getSubscriberLookupKey(offerID, address)
	dataPtr := sdk.StateGetObject(key)
	if dataPtr == nil || *dataPtr == "" {
		return 0
	}
	index, err := strconv.ParseUint(*dataPtr, 10, 64)
	if err != nil {
		sdk.Abort("invalid subscriber index")
	}
	return index
}

// saveSubscriberIndex stores a subscriber's index.
func saveSubscriberIndex(offerID uint64, address string, index uint64) {
	key := getSubscriberLookupKey(offerID, address)
	sdk.StateSetObject(key, strconv.FormatUint(index, 10))
}

// loadSubscriberEntry retrieves a subscriber entry by index.
func loadSubscriberEntry(offerID uint64, index uint64) *SubscriptionEntry {
	key := getSubscriberIndexKey(offerID, index)
	dataPtr := sdk.StateGetObject(key)
	if dataPtr == nil || *dataPtr == "" {
		return nil
	}
	return decodeSubscriptionEntry(*dataPtr)
}

// saveSubscriberEntry stores a subscriber entry at the given index.
func saveSubscriberEntry(offerID uint64, index uint64, entry *SubscriptionEntry) {
	key := getSubscriberIndexKey(offerID, index)
	data := encodeSubscriptionEntry(entry)
	sdk.StateSetObject(key, data)
}

// getNextOfferID returns the next available offer ID and increments the counter.
func getNextOfferID() uint64 {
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
	counter++
	sdk.StateSetObject(key, strconv.FormatUint(counter, 10))
	return counter
}
