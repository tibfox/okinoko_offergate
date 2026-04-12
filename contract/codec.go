package main

import (
	"encoding/binary"
	"okinoko_offergate/sdk"
)

// OfferMetadata contains the static offer data (excluding description/intervals).
type OfferMetadata struct {
	ID           uint64
	Provider     sdk.Address
	Name         string
	CreatedAt    int64
	OfferType    OfferType
	State        OfferState
	Asset        sdk.Asset
	OneTimePrice Amount
}

// OfferStats keeps lightweight counters for an offer.
type OfferStats struct {
	SubscriberCount uint64
	ActiveCount     uint64
}

// encodeOfferMetadata encodes offer metadata.
func encodeOfferMetadata(m *OfferMetadata) string {
	buf := make([]byte, 0, 128)

	buf = appendUint64(buf, m.ID)
	buf = appendString(buf, m.Provider.String())
	buf = appendString(buf, m.Name)
	buf = appendInt64(buf, m.CreatedAt)
	buf = append(buf, byte(m.OfferType))
	buf = append(buf, byte(m.State))
	buf = appendString(buf, m.Asset.String())
	buf = appendInt64(buf, int64(m.OneTimePrice))

	return string(buf)
}

// decodeOfferMetadata decodes offer metadata.
func decodeOfferMetadata(data string) *OfferMetadata {
	buf := []byte(data)
	offset := 0

	m := &OfferMetadata{}

	m.ID, offset = readUint64(buf, offset)
	providerStr, off := readString(buf, offset)
	m.Provider = AddressFromString(providerStr)
	offset = off
	m.Name, offset = readString(buf, offset)
	m.CreatedAt, offset = readInt64(buf, offset)
	if offset >= len(buf) {
		sdk.Abort("decode error: unexpected end of data")
	}
	m.OfferType = OfferType(buf[offset])
	offset++
	if offset >= len(buf) {
		sdk.Abort("decode error: unexpected end of data")
	}
	m.State = OfferState(buf[offset])
	offset++
	assetStr, off := readString(buf, offset)
	m.Asset = AssetFromString(assetStr)
	offset = off
	oneTimePrice, offset := readInt64(buf, offset)
	m.OneTimePrice = Amount(oneTimePrice)
	if offset != len(buf) {
		sdk.Abort("decode error: unexpected trailing data in offer metadata")
	}

	return m
}

// encodeOfferIntervals encodes subscription intervals for an offer.
func encodeOfferIntervals(intervals []OfferInterval) string {
	buf := make([]byte, 0, 64)
	buf = appendUint64(buf, uint64(len(intervals)))
	for _, interval := range intervals {
		buf = append(buf, byte(interval.Interval))
		buf = appendInt64(buf, int64(interval.Price))
	}
	return string(buf)
}

// decodeOfferIntervals decodes subscription intervals.
func decodeOfferIntervals(data string) []OfferInterval {
	buf := []byte(data)
	offset := 0

	count, off := readUint64(buf, offset)
	offset = off
	if count > 5 {
		sdk.Abort("decode error: interval count exceeds maximum (5)")
	}
	intervals := make([]OfferInterval, count)
	for i := uint64(0); i < count; i++ {
		if offset >= len(buf) {
			sdk.Abort("decode error: unexpected end of data")
		}
		interval := IntervalType(buf[offset])
		offset++
		price, off := readInt64(buf, offset)
		offset = off
		intervals[i] = OfferInterval{
			Interval: interval,
			Price:    Amount(price),
		}
	}
	if offset != len(buf) {
		sdk.Abort("decode error: unexpected trailing data in offer intervals")
	}
	return intervals
}

// encodeOfferStats encodes offer stats.
func encodeOfferStats(s *OfferStats) string {
	buf := make([]byte, 0, 16)
	buf = appendUint64(buf, s.SubscriberCount)
	buf = appendUint64(buf, s.ActiveCount)
	return string(buf)
}

// decodeOfferStats decodes offer stats.
func decodeOfferStats(data string) *OfferStats {
	buf := []byte(data)
	offset := 0

	s := &OfferStats{}
	s.SubscriberCount, offset = readUint64(buf, offset)
	// ActiveCount was added later; gracefully handle old 8-byte stats
	if offset < len(buf) {
		s.ActiveCount, offset = readUint64(buf, offset)
	}
	if offset != len(buf) {
		sdk.Abort("decode error: unexpected trailing data in offer stats")
	}

	return s
}

// encodeSubscriptionEntry encodes a subscription entry.
func encodeSubscriptionEntry(e *SubscriptionEntry) string {
	buf := make([]byte, 0, 64)
	buf = appendString(buf, e.Address)
	buf = append(buf, byte(e.Interval))
	buf = appendInt64(buf, e.NextBillingAt)
	buf = appendInt64(buf, int64(e.Balance))
	if e.Active {
		buf = append(buf, byte(1))
	} else {
		buf = append(buf, byte(0))
	}
	return string(buf)
}

// decodeSubscriptionEntry decodes a subscription entry.
func decodeSubscriptionEntry(data string) *SubscriptionEntry {
	buf := []byte(data)
	offset := 0

	entry := &SubscriptionEntry{}
	entry.Address, offset = readString(buf, offset)
	if offset >= len(buf) {
		sdk.Abort("decode error: unexpected end of data")
	}
	entry.Interval = IntervalType(buf[offset])
	offset++
	entry.NextBillingAt, offset = readInt64(buf, offset)
	balance, off := readInt64(buf, offset)
	entry.Balance = Amount(balance)
	offset = off
	if offset >= len(buf) {
		sdk.Abort("decode error: unexpected end of data")
	}
	entry.Active = buf[offset] == 1
	offset++
	if offset != len(buf) {
		sdk.Abort("decode error: unexpected trailing data in subscription entry")
	}

	return entry
}

// Binary encoding helpers

func appendUint64(buf []byte, v uint64) []byte {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint64(b, v)
	return append(buf, b...)
}

func appendInt64(buf []byte, v int64) []byte {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint64(b, uint64(v))
	return append(buf, b...)
}

func appendString(buf []byte, s string) []byte {
	// Length-prefixed string
	buf = appendUint64(buf, uint64(len(s)))
	return append(buf, []byte(s)...)
}

func readUint64(buf []byte, offset int) (uint64, int) {
	if offset+8 > len(buf) {
		sdk.Abort("decode error: insufficient data for uint64")
	}
	v := binary.LittleEndian.Uint64(buf[offset : offset+8])
	return v, offset + 8
}

func readInt64(buf []byte, offset int) (int64, int) {
	v, off := readUint64(buf, offset)
	return int64(v), off
}

func readString(buf []byte, offset int) (string, int) {
	length, off := readUint64(buf, offset)
	// Guard against uint64->int overflow on 32-bit WASM where int is 32 bits.
	// A corrupted length could wrap negative and bypass the bounds check.
	if length > uint64(len(buf)) {
		sdk.Abort("decode error: string length exceeds buffer size")
	}
	end := off + int(length)
	if end > len(buf) {
		sdk.Abort("decode error: insufficient data for string")
	}
	s := string(buf[off:end])
	return s, end
}
