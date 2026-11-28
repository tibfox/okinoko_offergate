package main

import (
	"okinoko_offergate/sdk"
	"strconv"
	"strings"
)

// Custom token support.
//
// An offer asset is "hive", "hbd" or "token:<contractId>". Token contracts
// must be on the owner-managed whitelist (add_token / remove_token). A token
// is any contract with the usual Magi token interface:
//   - transferFrom {from,to,amount}: pulls from a payer who approved this contract
//   - transfer     {to,amount}:      pays out of this contract's own balance
//   - getInfo:                        returns {"decimals":"<n>",...}
//
// Prices are stored in the same 3-decimal Amount as native assets. On the
// token side they become whole base units: amount * 10^decimals / 1000. A
// price the token cannot represent exactly (for example 1.5 on a decimals-0
// token) is refused.
//
// A removed token keeps its record (and its decimals) so existing
// subscriptions can still be collected, canceled and refunded. Only new
// offers and new payments are refused.

const tokenAssetPrefix = "token:"

// maxTokenDecimals keeps base unit amounts (Amount * 10^(decimals-3)) inside
// what a token contract can parse and what we can build as a decimal string.
const maxTokenDecimals = 18

// tokenRecord is the whitelist entry of a token contract.
type tokenRecord struct {
	Decimals int
	Enabled  bool
}

func tokenKey(contractId string) string {
	return "tk:" + contractId
}

const tokenListKey = "tokens"

// isTokenAsset reports whether the asset string is a custom token.
func isTokenAsset(asset string) bool {
	return strings.HasPrefix(asset, tokenAssetPrefix) && len(asset) > len(tokenAssetPrefix)
}

// tokenContractId returns the contract id of a "token:<id>" asset.
func tokenContractId(asset string) string {
	return asset[len(tokenAssetPrefix):]
}

// normalizeAsset lower-cases native tickers but keeps contract ids as they are
// (Magi contract ids are case sensitive).
func normalizeAsset(raw string) string {
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, tokenAssetPrefix) {
		return tokenAssetPrefix + strings.TrimSpace(raw[len(tokenAssetPrefix):])
	}
	return lower
}

// validateContractId does a light shape check on a token contract id.
func validateContractId(id string) {
	if id == "" {
		sdk.Abort("token contract id is required")
	}
	if len(id) > 64 {
		sdk.Abort("token contract id too long")
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		isAlnum := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		if !isAlnum && c != '_' && c != '-' {
			sdk.Abort("invalid token contract id")
		}
	}
}

func loadTokenRecord(contractId string) *tokenRecord {
	ptr := sdk.StateGetObject(tokenKey(contractId))
	if ptr == nil || *ptr == "" {
		return nil
	}
	parts := strings.SplitN(*ptr, "|", 2)
	if len(parts) != 2 {
		sdk.Abort("invalid token record")
	}
	dec, err := strconv.Atoi(parts[0])
	if err != nil || dec < 0 || dec > maxTokenDecimals {
		sdk.Abort("invalid token record")
	}
	return &tokenRecord{Decimals: dec, Enabled: parts[1] == "1"}
}

func saveTokenRecord(contractId string, rec *tokenRecord) {
	flag := "0"
	if rec.Enabled {
		flag = "1"
	}
	sdk.StateSetObject(tokenKey(contractId), strconv.Itoa(rec.Decimals)+"|"+flag)
}

// loadTokenList returns every token id ever added (enabled or not), in order.
func loadTokenList() []string {
	ptr := sdk.StateGetObject(tokenListKey)
	if ptr == nil || *ptr == "" {
		return []string{}
	}
	return strings.Split(*ptr, ",")
}

func saveTokenList(ids []string) {
	sdk.StateSetObject(tokenListKey, strings.Join(ids, ","))
}

// requireTokenRecord returns the record of a token asset that was added at
// some point (it may be removed since). Used by collect, cancel and refunds.
func requireTokenRecord(asset sdk.Asset) *tokenRecord {
	rec := loadTokenRecord(tokenContractId(asset.String()))
	if rec == nil {
		sdk.Abort("token not whitelisted")
	}
	return rec
}

// requireEnabledToken returns the record of a token that is accepted for new
// offers and new payments right now.
func requireEnabledToken(asset sdk.Asset) *tokenRecord {
	rec := requireTokenRecord(asset)
	if !rec.Enabled {
		sdk.Abort("token is no longer accepted")
	}
	return rec
}

// assertAmountFitsDecimals aborts when an Amount has more decimals than the
// token supports (decimals-0 tokens take whole units only).
func assertAmountFitsDecimals(amount Amount, decimals int, what string) {
	if decimals >= 3 {
		return
	}
	div := int64(1)
	for i := decimals; i < 3; i++ {
		div *= 10
	}
	if int64(amount)%div != 0 {
		if decimals == 0 {
			sdk.Abort(what + " must be a whole number of tokens")
		}
		sdk.Abort(what + " has more decimals than the token supports")
	}
}

// amountToTokenUnits converts a 3-decimal Amount to the token's base units as
// a decimal string (the token contracts take amounts as strings).
func amountToTokenUnits(amount Amount, decimals int) string {
	if amount <= 0 {
		sdk.Abort("token amount must be greater than 0")
	}
	assertAmountFitsDecimals(amount, decimals, "token amount")
	v := int64(amount)
	if decimals >= 3 {
		return strconv.FormatInt(v, 10) + strings.Repeat("0", decimals-3)
	}
	for i := decimals; i < 3; i++ {
		v /= 10
	}
	return strconv.FormatInt(v, 10)
}

// selfAddress is this contract's own account address ("contract:<id>").
func selfAddress() string {
	id := currentEnv().ContractId
	if id == "" {
		sdk.Abort("contract id missing from env")
	}
	return "contract:" + id
}

// getCallerAddress is the address that called this contract directly. For a
// top-level transaction it is the signer; for a nested call it is the calling
// contract. Token payments are always pulled from (and refunded to) this
// address, so a contract a user interacts with can never spend that user's
// allowance to this contract on their behalf.
func getCallerAddress() sdk.Address {
	c := currentEnv().Caller
	if c == "" {
		return getSenderAddress()
	}
	return c
}

// payerAddress is the identity that pays for and owns subscriptions on an
// offer: the direct caller for token offers, the tx sender for native ones
// (unchanged behaviour).
func payerAddress(meta *OfferMetadata) sdk.Address {
	if isTokenAsset(meta.Asset.String()) {
		return getCallerAddress()
	}
	return getSenderAddress()
}

// jsonString quotes a value for a hand-built JSON payload. Addresses and
// amounts here never contain quotes or backslashes, but escape anyway.
func jsonString(s string) string {
	return strconv.Quote(s)
}

// tokenTransferFrom pulls amount from `from` to `to` using this contract's
// allowance on the token. Any failure inside the token aborts the whole tx.
func tokenTransferFrom(asset sdk.Asset, rec *tokenRecord, from string, to string, amount Amount) {
	payload := `{"from":` + jsonString(from) + `,"to":` + jsonString(to) +
		`,"amount":` + jsonString(amountToTokenUnits(amount, rec.Decimals)) + `}`
	if sdk.ContractCall(tokenContractId(asset.String()), "transferFrom", payload, nil) == nil {
		sdk.Abort("token transferFrom failed")
	}
}

// tokenTransfer pays amount out of this contract's own token balance.
func tokenTransfer(asset sdk.Asset, rec *tokenRecord, to string, amount Amount) {
	payload := `{"to":` + jsonString(to) +
		`,"amount":` + jsonString(amountToTokenUnits(amount, rec.Decimals)) + `}`
	if sdk.ContractCall(tokenContractId(asset.String()), "transfer", payload, nil) == nil {
		sdk.Abort("token transfer failed")
	}
}

// settleTokenPayment moves a token payment of `paid` from the payer, of which
// `chargeNow` goes to the provider right away and the rest stays in this
// contract as prepaid balance. It uses as few token calls as possible:
// the provider's share is pulled straight from the payer when it can be,
// only the prepaid remainder is pulled into the contract, and only a charge
// that the payer's new money does not cover (reactivation from an old
// balance) is paid out of the contract.
func settleTokenPayment(meta *OfferMetadata, rec *tokenRecord, payer string, paid Amount, chargeNow Amount) {
	direct := paid
	if chargeNow < direct {
		direct = chargeNow
	}
	provider := meta.Provider.String()
	if direct > 0 {
		tokenTransferFrom(meta.Asset, rec, payer, provider, direct)
	}
	if paid > direct {
		tokenTransferFrom(meta.Asset, rec, payer, selfAddress(), paid-direct)
	}
	if chargeNow > direct {
		tokenTransfer(meta.Asset, rec, provider, chargeNow-direct)
	}
}

// requireOwner allows only the contract owner, signing with the active key.
func requireOwner() sdk.Address {
	env := currentEnv()
	caller := getCallerAddress()
	if env.ContractOwner == "" || caller.String() != env.ContractOwner {
		sdk.Abort("only the contract owner can manage tokens")
	}
	for _, a := range env.Sender.RequiredAuths {
		if a.String() == env.ContractOwner {
			return caller
		}
	}
	sdk.Abort("token management needs the owner's active key")
	return caller
}

// readTokenDecimals asks the token contract for its decimals (getInfo).
func readTokenDecimals(contractId string) int {
	ret := sdk.ContractCall(contractId, "getInfo", "{}", nil)
	if ret == nil {
		sdk.Abort("token getInfo failed")
	}
	raw := *ret
	idx := strings.Index(raw, `"decimals":`)
	if idx < 0 {
		sdk.Abort("token getInfo has no decimals")
	}
	rest := strings.TrimSpace(raw[idx+len(`"decimals":`):])
	rest = strings.TrimPrefix(rest, `"`)
	end := 0
	for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
		end++
	}
	if end == 0 {
		sdk.Abort("token getInfo has invalid decimals")
	}
	dec, err := strconv.Atoi(rest[:end])
	if err != nil || dec < 0 || dec > maxTokenDecimals {
		sdk.Abort("token decimals not supported")
	}
	return dec
}

//export add_token
func add_token(payload *string) *string {
	id := strings.TrimSpace(unwrapPayload(payload, "add_token payload missing"))
	id = strings.TrimPrefix(id, tokenAssetPrefix)
	validateContractId(id)
	requireOwner()

	rec := loadTokenRecord(id)
	if rec != nil && rec.Enabled {
		sdk.Abort("token already whitelisted")
	}
	decimals := readTokenDecimals(id)
	if rec == nil {
		list := loadTokenList()
		if len(list) >= 50 {
			sdk.Abort("token whitelist is full")
		}
		saveTokenList(append(list, id))
	} else if rec.Decimals != decimals {
		// Existing offers were priced against the old decimals.
		sdk.Abort("token decimals changed since it was removed")
	}
	saveTokenRecord(id, &tokenRecord{Decimals: decimals, Enabled: true})
	sdk.Log("ta|id:" + id + "|asset:" + tokenAssetPrefix + id + "|decimals:" + strconv.Itoa(decimals))
	ret := "token added: " + tokenAssetPrefix + id
	return &ret
}

//export remove_token
func remove_token(payload *string) *string {
	id := strings.TrimSpace(unwrapPayload(payload, "remove_token payload missing"))
	id = strings.TrimPrefix(id, tokenAssetPrefix)
	validateContractId(id)
	requireOwner()

	rec := loadTokenRecord(id)
	if rec == nil || !rec.Enabled {
		sdk.Abort("token not whitelisted")
	}
	rec.Enabled = false
	saveTokenRecord(id, rec)
	sdk.Log("tr|id:" + id + "|asset:" + tokenAssetPrefix + id)
	ret := "token removed: " + tokenAssetPrefix + id
	return &ret
}

// get_tokens lists the tokens accepted right now as
// "token:<id>=<decimals>,token:<id>=<decimals>" (empty when none).
//
//export get_tokens
func get_tokens(payload *string) *string {
	var b strings.Builder
	n := 0
	for _, id := range loadTokenList() {
		rec := loadTokenRecord(id)
		if rec == nil || !rec.Enabled {
			continue
		}
		if n > 0 {
			b.WriteString(",")
		}
		b.WriteString(tokenAssetPrefix + id + "=" + strconv.Itoa(rec.Decimals))
		n++
	}
	ret := b.String()
	return &ret
}
