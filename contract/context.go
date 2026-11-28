package main

import (
	"okinoko_offergate/sdk"
	"strconv"
)

// cachedEnv/cachedTransfers are scoped to the currently executing transaction.
// Whenever the tx.id changes we refresh sdk.GetEnv() and drop any memoized data to keep reads consistent.
var (
	cachedEnv             sdk.Env
	cachedEnvLoaded       bool
	cachedTransfers       []TransferAllow
	cachedTransfersLoaded bool
)

// currentEnv caches the env per tx.id so we dont poke the host api every few lines and ensures
// subsequent helper calls (intents, sender, timestamps) always see the same snapshot.
func currentEnv() *sdk.Env {
	var currentTx string
	if txPtr := sdk.GetEnvKey("tx.id"); txPtr != nil {
		currentTx = *txPtr
	}
	if !cachedEnvLoaded || cachedEnv.TxId != currentTx {
		cachedEnv = sdk.GetEnv()
		cachedEnvLoaded = true
		cachedTransfers = nil
		cachedTransfersLoaded = false
	}
	return &cachedEnv
}

// currentIntents is just a tiny helper to access intents already pulled above.
func currentIntents() []sdk.Intent {
	return currentEnv().Intents
}

// TransferAllow represents arguments extracted from a transfer.allow intent.
// It specifies the allowed transfer amount (`Limit`) and the asset (`Token`).
type TransferAllow struct {
	Limit float64
	Token sdk.Asset
}

// validAssets lists the supported native asset types. Custom tokens use the
// "token:<contractId>" form (see tokens.go).
var validAssets = []string{sdk.AssetHbd.String(), sdk.AssetHive.String()}

// isValidAsset checks if a given token string is one of the native assets.
func isValidAsset(token string) bool {
	for _, a := range validAssets {
		if token == a {
			return true
		}
	}
	return false
}

// isIntentAsset reports whether a transfer.allow intent token is one this
// contract reads: a native asset or a "token:<contractId>" asset.
func isIntentAsset(token string) bool {
	return isValidAsset(token) || isTokenAsset(token)
}

// getAllTransferAllows scans the provided intents and returns all valid
// transfer.allow intents. Only one intent per asset is allowed; duplicates cause an abort.
// The cached result is cleared automatically whenever currentEnv() detects a new transaction
// so tests do not leak state between calls.
func getAllTransferAllows() []TransferAllow {
	if cachedTransfersLoaded {
		return cachedTransfers
	}
	var results []TransferAllow
	seen := map[string]bool{}
	for _, intent := range currentIntents() {
		if intent.Type == "transfer.allow" {
			token := intent.Args["token"]
			if !isIntentAsset(token) {
				continue
			}
			if seen[token] {
				sdk.Abort("duplicate transfer.allow intent for asset: " + token)
			}
			seen[token] = true
			limitStr := intent.Args["limit"]
			limit, err := strconv.ParseFloat(limitStr, 64)
			if err != nil {
				continue
			}
			results = append(results, TransferAllow{
				Limit: limit,
				Token: sdk.Asset(token),
			})
		}
	}
	cachedTransfers = results
	cachedTransfersLoaded = true
	return results
}

// getTransferAllowForAsset returns the first transfer.allow intent matching the given asset.
func getTransferAllowForAsset(asset sdk.Asset) *TransferAllow {
	for _, ta := range getAllTransferAllows() {
		if ta.Token.String() == asset.String() {
			return &TransferAllow{Limit: ta.Limit, Token: ta.Token}
		}
	}
	return nil
}

// getSenderAddress returns the address of the current transaction sender.
func getSenderAddress() sdk.Address {
	return currentEnv().Sender.Address
}

// nowUnix returns the current Unix timestamp from the chain's block timestamp.
// On-chain contracts always have a timestamp available via the environment.
func nowUnix() int64 {
	if ts := currentEnv().Timestamp; ts != "" {
		if v, ok := parseTimestamp(ts); ok {
			return v
		}
	}
	if tsPtr := sdk.GetEnvKey("block.timestamp"); tsPtr != nil && *tsPtr != "" {
		if v, ok := parseTimestamp(*tsPtr); ok {
			return v
		}
	}
	sdk.Abort("no block timestamp available")
	return 0
}

// parseTimestamp accepts unix seconds or ISO-ish date strings (YYYY-MM-DDTHH:MM:SS).
func parseTimestamp(val string) (int64, bool) {
	// Try unix seconds first
	if v, err := strconv.ParseInt(val, 10, 64); err == nil {
		return v, true
	}
	// Try ISO 8601 format: 2006-01-02T15:04:05 (with or without trailing Z)
	return parseISO8601(val)
}

// parseISO8601 parses a date string like "2006-01-02T15:04:05" into unix seconds (UTC).
func parseISO8601(s string) (int64, bool) {
	// Strip trailing Z if present
	if len(s) > 0 && s[len(s)-1] == 'Z' {
		s = s[:len(s)-1]
	}
	// Expected format: YYYY-MM-DDTHH:MM:SS (length 19)
	if len(s) != 19 || s[4] != '-' || s[7] != '-' || s[10] != 'T' || s[13] != ':' || s[16] != ':' {
		return 0, false
	}
	year, err := strconv.Atoi(s[0:4])
	if err != nil {
		return 0, false
	}
	month, err := strconv.Atoi(s[5:7])
	if err != nil || month < 1 || month > 12 {
		return 0, false
	}
	day, err := strconv.Atoi(s[8:10])
	if err != nil || day < 1 || day > 31 {
		return 0, false
	}
	hour, err := strconv.Atoi(s[11:13])
	if err != nil || hour > 23 {
		return 0, false
	}
	min, err := strconv.Atoi(s[14:16])
	if err != nil || min > 59 {
		return 0, false
	}
	sec, err := strconv.Atoi(s[17:19])
	if err != nil || sec > 59 {
		return 0, false
	}

	// Days before each month (non-leap year, 1-indexed)
	monthDays := [13]int{0, 0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334}
	dayOfYear := monthDays[month] + day - 1
	// Add leap day if applicable
	if month > 2 && isLeapYear(year) {
		dayOfYear++
	}

	// Days from epoch (1970-01-01) to start of year
	y := year - 1
	daysSinceEpoch := int64(365*year-365*1970) +
		int64(y/4-1970/4) -
		int64(y/100-1970/100) +
		int64(y/400-1970/400) +
		int64(dayOfYear)

	return daysSinceEpoch*86400 + int64(hour)*3600 + int64(min)*60 + int64(sec), true
}

func isLeapYear(y int) bool {
	return y%4 == 0 && (y%100 != 0 || y%400 == 0)
}
