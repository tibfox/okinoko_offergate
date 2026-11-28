package contract_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"vsc-node/modules/db/vsc/contracts"
	ledgerDb "vsc-node/modules/db/vsc/ledger"
)

const baseTimestamp = "2025-09-03T00:00:00"

func hasLogContaining(logs map[string][]string, needle string) bool {
	for _, values := range logs {
		for _, log := range values {
			if strings.Contains(log, needle) {
				return true
			}
		}
	}
	return false
}

func findLogsWithPrefix(logs map[string][]string, prefix string) []string {
	matches := []string{}
	for _, values := range logs {
		for _, log := range values {
			if strings.HasPrefix(log, prefix) {
				matches = append(matches, log)
			}
		}
	}
	return matches
}

func addDaysTimestamp(days int) string {
	base, err := time.Parse("2006-01-02T15:04:05", baseTimestamp)
	if err != nil {
		panic(err)
	}
	return base.Add(time.Duration(days) * 24 * time.Hour).Format("2006-01-02T15:04:05")
}

func hbdTransferIntent(amount string) []contracts.Intent {
	return []contracts.Intent{
		{
			Type: "transfer.allow",
			Args: map[string]string{
				"limit": amount,
				"token": "hbd",
			},
		},
	}
}

// ============================================================================
// CREATE OFFER - positive
// ============================================================================

func TestCreateOfferOneTime(t *testing.T) {
	ct := SetupContractTest()
	result, _, logs := CallContract(t, ct, "create_offer",
		PayloadString("Setup Help|one_time|25.000|hive|One-time onboarding session"),
		nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer created with ID: 1")
	assert.True(t, hasLogContaining(logs, "oc|id:1|provider:hive:creator"))
	assert.True(t, hasLogContaining(logs, "od|id:1|description:One-time onboarding session"))
}

func TestCreateOfferSubscriptionMultipleIntervals(t *testing.T) {
	ct := SetupContractTest()
	result, _, logs := CallContract(t, ct, "create_offer",
		PayloadString("Pro Plan|subscription|monthly=5.000,quarterly=12.000,yearly=40.000|hive|Full access"),
		nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer created with ID: 1")
	assert.True(t, hasLogContaining(logs, "type:subscription"))
	assert.True(t, hasLogContaining(logs, "monthly=5.000"))
	assert.True(t, hasLogContaining(logs, "quarterly=12.000"))
	assert.True(t, hasLogContaining(logs, "yearly=40.000"))
}

func TestCreateOfferHBD(t *testing.T) {
	ct := SetupContractTest()
	result, _, logs := CallContract(t, ct, "create_offer",
		PayloadString("HBD Offer|one_time|10.000|hbd|Paid in HBD"),
		nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer created with ID: 1")
	assert.True(t, hasLogContaining(logs, "asset:hbd"))
}

func TestCreateOfferMultipleSequential(t *testing.T) {
	ct := SetupContractTest()
	r1, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("First|one_time|1.000|hive|First offer"),
		nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, r1.Ret, "ID: 1")
	r2, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("Second|one_time|2.000|hive|Second offer"),
		nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, r2.Ret, "ID: 2")
	r3, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("Third|subscription|monthly=3.000|hive|Third offer"),
		nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, r3.Ret, "ID: 3")
}

func TestCreateOfferMinPrice(t *testing.T) {
	ct := SetupContractTest()
	result, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("Min Price|one_time|0.001|hive|Minimum price"),
		nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer created")
}

func TestCreateOfferAssetCaseInsensitive(t *testing.T) {
	ct := SetupContractTest()
	result, _, logs := CallContract(t, ct, "create_offer",
		PayloadString("Upper Asset|one_time|5.000|HIVE|Case test"),
		nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer created")
	assert.True(t, hasLogContaining(logs, "asset:hive"))
}

func TestCreateOfferTypeAliases(t *testing.T) {
	ct := SetupContractTest()
	r1, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("A|onetime|5.000|hive|Alias 1"),
		nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, r1.Ret, "offer created")
	r2, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("B|one-time|5.000|hive|Alias 2"),
		nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, r2.Ret, "offer created")
	r3, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("C|sub|monthly=5.000|hive|Alias 3"),
		nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, r3.Ret, "offer created")
}

// ============================================================================
// CREATE OFFER - negative
// ============================================================================

func TestCreateOfferEmptyPayload(t *testing.T) {
	ct := SetupContractTest()
	result, _, _ := CallContract(t, ct, "create_offer",
		PayloadString(""),
		nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "invalid create_offer payload format")
}

func TestCreateOfferMissingFields(t *testing.T) {
	ct := SetupContractTest()
	result, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("Only Name|one_time"),
		nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "invalid create_offer payload format")
}

func TestCreateOfferEmptyName(t *testing.T) {
	ct := SetupContractTest()
	result, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("|one_time|5.000|hive|Test"),
		nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer name is required")
}

func TestCreateOfferNameTooLong(t *testing.T) {
	ct := SetupContractTest()
	longName := strings.Repeat("a", 101)
	result, _, _ := CallContract(t, ct, "create_offer",
		PayloadString(longName+"|one_time|5.000|hive|Test"),
		nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer name must be 100 characters or less")
}

func TestCreateOfferDescriptionTooLong(t *testing.T) {
	ct := SetupContractTest()
	longDesc := strings.Repeat("b", 501)
	result, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("Name|one_time|5.000|hive|"+longDesc),
		nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "description must be 500 characters or less")
}

func TestCreateOfferInvalidType(t *testing.T) {
	ct := SetupContractTest()
	result, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("Bad|invalid_type|5.000|hive|Test"),
		nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer type must be one_time or subscription")
}

func TestCreateOfferInvalidAsset(t *testing.T) {
	ct := SetupContractTest()
	result, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("Bad|one_time|5.000|bitcoin|Test"),
		nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "invalid asset")
}

func TestCreateOfferPriceBelowMin(t *testing.T) {
	ct := SetupContractTest()
	result, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("Cheap|one_time|0.0001|hive|Test"),
		nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "one-time price must be at least 0.001")
}

func TestCreateOfferSubscriptionNoPricing(t *testing.T) {
	ct := SetupContractTest()
	result, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("Bad Sub|subscription| |hive|Test"),
		nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "pricing is required")
}

func TestCreateOfferDuplicateInterval(t *testing.T) {
	ct := SetupContractTest()
	result, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("Dup|subscription|monthly=5.000,monthly=10.000|hive|Test"),
		nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "duplicate interval type")
}

func TestCreateOfferInvalidInterval(t *testing.T) {
	ct := SetupContractTest()
	result, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("Bad|subscription|weekly=5.000|hive|Test"),
		nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "invalid interval type")
}

func TestCreateOfferInvalidPrice(t *testing.T) {
	ct := SetupContractTest()
	result, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("Bad|one_time|notanumber|hive|Test"),
		nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "invalid one-time price")
}

func TestCreateOfferEmptyDescription(t *testing.T) {
	ct := SetupContractTest()
	result, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("Name|one_time|5.000|hive| "),
		nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "description is required")
}

func TestCreateOfferIntervalPriceBelowMin(t *testing.T) {
	ct := SetupContractTest()
	result, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("Cheap|subscription|monthly=0.0001|hive|Test"),
		nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "interval price must be at least 0.001")
}

// ============================================================================
// CHANGE OFFER DESCRIPTION
// ============================================================================

func TestChangeOfferDescriptionSuccess(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Test|one_time|5.000|hive|Original"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, logs := CallContract(t, ct, "change_offer_description",
		PayloadString("1|Updated description"),
		nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer description updated")
	assert.True(t, hasLogContaining(logs, "od|id:1|description:Updated description"))
}

func TestChangeOfferDescriptionWrongProvider(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Test|one_time|5.000|hive|Original"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "change_offer_description",
		PayloadString("1|Hacked"),
		nil, "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "only offer provider can change description")
}

func TestChangeOfferDescriptionNotFound(t *testing.T) {
	ct := SetupContractTest()
	result, _, _ := CallContract(t, ct, "change_offer_description",
		PayloadString("999|Update"),
		nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer not found")
}

func TestChangeOfferDescriptionTooLong(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Test|one_time|5.000|hive|Original"),
		nil, "hive:creator", true, uint(700_000_000))
	longDesc := strings.Repeat("x", 501)
	result, _, _ := CallContract(t, ct, "change_offer_description",
		PayloadString("1|"+longDesc),
		nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "description must be 500 characters or less")
}

// ============================================================================
// CLOSE / REOPEN OFFER
// ============================================================================

func TestCloseOfferSuccess(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Closable|one_time|5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, logs := CallContract(t, ct, "close_offer",
		PayloadString("1"), nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer closed")
	assert.True(t, hasLogContaining(logs, "ol|id:1|state:closed"))
}

func TestCloseOfferAlreadyClosed(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Closable|one_time|5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "close_offer", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "close_offer", PayloadString("1"), nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer already closed")
}

func TestCloseOfferWrongProvider(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Closable|one_time|5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "close_offer", PayloadString("1"), nil, "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "only offer provider can close offer")
}

func TestCloseOfferNotFound(t *testing.T) {
	ct := SetupContractTest()
	result, _, _ := CallContract(t, ct, "close_offer", PayloadString("999"), nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer not found")
}

func TestReopenOfferSuccess(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Reopen|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "close_offer", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000))
	result, _, logs := CallContract(t, ct, "reopen_offer", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer reopened")
	assert.True(t, hasLogContaining(logs, "oo|id:1|state:active"))
}

func TestReopenOfferAlreadyActive(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Active|one_time|5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "reopen_offer", PayloadString("1"), nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer is already active")
}

func TestReopenOfferWrongProvider(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Reopen|one_time|5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "close_offer", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "reopen_offer", PayloadString("1"), nil, "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "only offer provider can reopen offer")
}

// ============================================================================
// PAY OFFER - one-time positive
// ============================================================================

func TestPayOneTimeSuccess(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Pay Test|one_time|25.000|hive|One-time"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, logs := CallContract(t, ct, "pay_offer",
		PayloadString("1"), transferIntent("25.000"), "hive:alice", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer paid")
	assert.True(t, hasLogContaining(logs, "op|id:1|buyer:hive:alice|provider:hive:creator|amount:25.000"))
}

func TestPayOneTimeMultipleBuyersSameOffer(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Multi Buy|one_time|5.000|hive|Multi"),
		nil, "hive:creator", true, uint(700_000_000))
	r1, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	assert.Contains(t, r1.Ret, "offer paid")
	r2, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1"), transferIntent("5.000"), "hive:bob", true, uint(700_000_000))
	assert.Contains(t, r2.Ret, "offer paid")
}

// ============================================================================
// PAY OFFER - one-time negative
// ============================================================================

func TestPayOneTimeExactPriceRequired(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Exact|one_time|10.000|hbd|Exact test"),
		nil, "hive:creator", true, uint(700_000_000))

	rLow, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1"),
		hbdTransferIntent("9.000"), "hive:alice", false, uint(700_000_000))
	assert.Contains(t, rLow.Ret, "one-time payment must match offer price exactly")

	rHigh, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1"),
		hbdTransferIntent("11.000"), "hive:alice", false, uint(700_000_000))
	assert.Contains(t, rHigh.Ret, "one-time payment must match offer price exactly")
}

func TestPayOneTimeZeroAmount(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Zero|one_time|5.000|hive|Zero"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1"),
		transferIntent("0.000"), "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "payment amount must be greater than 0")
}

func TestPayOfferNotFound(t *testing.T) {
	ct := SetupContractTest()
	result, _, _ := CallContract(t, ct, "pay_offer", PayloadString("999"),
		transferIntent("5.000"), "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer not found")
}

func TestPayOfferClosedOneTime(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Closed|one_time|5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "close_offer", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1"),
		transferIntent("5.000"), "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer is not active")
}

func TestPayOfferNoIntent(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("NoIntent|one_time|5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1"),
		nil, "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "transfer.allow intent required")
}

func TestPayOfferWrongAssetIntent(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("WrongAsset|one_time|5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1"),
		hbdTransferIntent("5.000"), "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "transfer.allow intent required for offer asset")
}

func TestPayOfferProviderSelfPay(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Self|one_time|5.000|hive|Self pay"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1"),
		transferIntent("5.000"), "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "provider cannot pay for own offer")
}

func TestPayOfferDuplicateIntentFails(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Dup|one_time|5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1"),
		[]contracts.Intent{
			{Type: "transfer.allow", Args: map[string]string{"limit": "5.000", "token": "hive"}},
			{Type: "transfer.allow", Args: map[string]string{"limit": "5.000", "token": "hive"}},
		}, "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "duplicate transfer.allow intent for asset")
}

// ============================================================================
// PAY OFFER - subscription positive
// ============================================================================

func TestSubscriptionStartExactPrice(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Exact Sub|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, logs := CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription started")
	assert.True(t, hasLogContaining(logs, "os|id:1|subscriber:hive:alice|index:1|interval:monthly"))
	assert.True(t, hasLogContaining(logs, "balance:0.000"))
}

func TestSubscriptionStartWithPrepay(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Prepay|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, logs := CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("12.000"), "hive:alice", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription started")
	assert.True(t, hasLogContaining(logs, "balance:7.000"))
}

func TestSubscriptionTopUp(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("TopUp|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	result, _, logs := CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("2.500"), "hive:alice", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription topped up")
	assert.True(t, hasLogContaining(logs, "ost|id:1|subscriber:hive:alice"))
	assert.True(t, hasLogContaining(logs, "balance:2.500"))
}

func TestSubscriptionTopUpSmallAmount(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("SmallTop|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("0.001"), "hive:alice", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription topped up")
}

// ============================================================================
// PAY OFFER - subscription negative
// ============================================================================

func TestSubscriptionMissingInterval(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("NoInt|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer",
		PayloadString("1"), transferIntent("5.000"), "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "interval is required for subscriptions")
}

func TestSubscriptionInvalidInterval(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("BadInt|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer",
		PayloadString("1|weekly"), transferIntent("5.000"), "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "invalid interval type")
}

func TestSubscriptionUnavailableInterval(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("MonthOnly|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer",
		PayloadString("1|yearly"), transferIntent("50.000"), "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "interval not available for offer")
}

func TestSubscriptionBelowMinPrice(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Below|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("4.999"), "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription payment must be at least the interval price")
}

func TestSubscriptionCannotChangeIntervalWhileActive(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Multi|subscription|monthly=5.000,yearly=50.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer",
		PayloadString("1|yearly"), transferIntent("50.000"), "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "cannot change interval while subscription is active")
}

func TestSubscriptionZeroPayment(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Zero|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("0.000"), "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "payment amount must be greater than 0")
}

func TestSubscriptionClosedOfferBlocksNewSub(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Closed|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "close_offer", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("5.000"), "hive:bob", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer is not active")
}

func TestSubscriptionClosedOfferBlocksTopUp(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("ClosedTop|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("10.000"), "hive:alice", true, uint(700_000_000))
	CallContract(t, ct, "close_offer", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer is not active")
}

func TestSubscriptionClosedOfferBlocksReactivation(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("ClosedReact|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	CallContract(t, ct, "cancel_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	CallContract(t, ct, "close_offer", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer is not active")
}

func TestSubscriptionProviderSelfSubscribe(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Self Sub|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("5.000"), "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "provider cannot pay for own offer")
}

// ============================================================================
// CANCEL SUBSCRIPTION
// ============================================================================

func TestCancelSubscriptionRefundsBalance(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Cancel|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("12.000"), "hive:alice", true, uint(700_000_000))
	result, _, logs := CallContract(t, ct, "cancel_subscription",
		PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription canceled")
	assert.True(t, hasLogContaining(logs, "ox|id:1|subscriber:hive:alice|refund:7.000"))
}

func TestCancelSubscriptionZeroBalance(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("CancelZero|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	result, _, logs := CallContract(t, ct, "cancel_subscription",
		PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription canceled")
	assert.True(t, hasLogContaining(logs, "refund:0.000"))
}

func TestCancelAlreadyInactiveFails(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("CancelTwice|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	CallContract(t, ct, "cancel_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "cancel_subscription", PayloadString("1"), nil, "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription is already inactive")
}

func TestCancelSubscriptionNotFound(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("NoSub|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "cancel_subscription", PayloadString("1"), nil, "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription not found")
}

func TestCancelOneTimeOfferFails(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("OneTime|one_time|5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "cancel_subscription", PayloadString("1"), nil, "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer is not subscription-based")
}

// ============================================================================
// COLLECT SUBSCRIPTIONS
// ============================================================================

func TestCollectSubscriptionsBasic(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Collect|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("15.000"), "hive:alice", true, uint(700_000_000))
	result, _, logs := CallContractAt(t, ct, "collect_subscriptions",
		PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(31))
	assert.Contains(t, result.Ret, "subscriptions collected: 1")
	assert.True(t, hasLogContaining(logs, "ocb|id:1|subscriber:hive:alice|amount:5.000"))
	assert.True(t, hasLogContaining(logs, "ocs|id:1|collected:1"))
}

func TestCollectNothingDue(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("NoDue|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("10.000"), "hive:alice", true, uint(700_000_000))
	result, _, logs := CallContractAt(t, ct, "collect_subscriptions",
		PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(10))
	assert.Contains(t, result.Ret, "subscriptions collected: 0")
	assert.True(t, hasLogContaining(logs, "ocs|id:1|collected:0"))
}

func TestCollectInactivatesInsufficientBalance(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Inactivate|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("5.000"), "hive:bob", true, uint(700_000_000))
	_, _, logs := CallContractAt(t, ct, "collect_subscriptions",
		PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(31))
	assert.True(t, hasLogContaining(logs, "oi|id:1|subscriber:hive:bob|balance:0.000|asset:hive|state:inactive"))
}

func TestCollectCatchUpMultipleIntervals(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("CatchUp|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("20.000"), "hive:alice", true, uint(700_000_000))
	// 95 days = 3 monthly intervals overdue
	_, _, logs := CallContractAt(t, ct, "collect_subscriptions",
		PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(95))
	collectLogs := findLogsWithPrefix(logs, "ocb|")
	assert.GreaterOrEqual(t, len(collectLogs), 3)
}

func TestCollectCatchUpPartialThenInactive(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Partial|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	// Pay for 2.5 months: first month charged immediately, 7.500 prepaid covers 1 more
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("12.500"), "hive:alice", true, uint(700_000_000))
	// 95 days = 3 overdue, but only 1 can be paid from 7.500 balance
	_, _, logs := CallContractAt(t, ct, "collect_subscriptions",
		PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(95))
	collectLogs := findLogsWithPrefix(logs, "ocb|")
	assert.Equal(t, 1, len(collectLogs))
	assert.True(t, hasLogContaining(logs, "oi|id:1|subscriber:hive:alice"))
}

// collect_subscriptions is open to anyone (a keeper collects for creators);
// the payout still only goes to the provider.
func TestCollectByThirdPartyPaysProvider(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Auth|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("10.000"), "hive:alice", true, uint(700_000_000))
	creatorBefore := ct.GetBalance("hive:creator", ledgerDb.AssetHive)
	bobBefore := ct.GetBalance("hive:bob", ledgerDb.AssetHive)
	_, _, logs := CallContractAt(t, ct, "collect_subscriptions",
		PayloadString("1"), nil, "hive:bob", true, uint(700_000_000), addDaysTimestamp(31))
	assert.True(t, hasLogContaining(logs, "ocb|id:1|subscriber:hive:alice|amount:5.000"))
	assert.Equal(t, creatorBefore+5000, ct.GetBalance("hive:creator", ledgerDb.AssetHive))
	assert.Equal(t, bobBefore, ct.GetBalance("hive:bob", ledgerDb.AssetHive))
}

func TestCollectOneTimeOfferFails(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("OneTime|one_time|5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "collect_subscriptions",
		PayloadString("1"), nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer is not subscription-based")
}

func TestCollectWithPaging(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Paging|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("10.000"), "hive:alice", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("10.000"), "hive:bob", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("10.000"), "hive:charlie", true, uint(700_000_000))

	// Collect only first 2
	r1, _, logs1 := CallContractAt(t, ct, "collect_subscriptions",
		PayloadString("1|1|2"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(31))
	assert.Contains(t, r1.Ret, "subscriptions collected: 2")
	assert.Equal(t, 2, len(findLogsWithPrefix(logs1, "ocb|")))

	// Collect remaining (subscriber 3)
	r2, _, logs2 := CallContractAt(t, ct, "collect_subscriptions",
		PayloadString("1|3|10"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(31))
	assert.Contains(t, r2.Ret, "subscriptions collected: 1")
	assert.Equal(t, 1, len(findLogsWithPrefix(logs2, "ocb|")))
}

func TestCollectNoSubscribers(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Empty|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, logs := CallContractAt(t, ct, "collect_subscriptions",
		PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(31))
	assert.Contains(t, result.Ret, "subscriptions collected: 0")
	assert.True(t, hasLogContaining(logs, "ocs|id:1|collected:0|processed:0|deactivated:0"))
}

// ============================================================================
// ADMIN DISABLE / REFUND
// ============================================================================

func TestAdminDisableSuccess(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Admin|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("9.000"), "hive:alice", true, uint(700_000_000))
	result, _, logs := CallContract(t, ct, "admin_disable_subscription",
		PayloadString("1|hive:alice"), nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription disabled")
	assert.True(t, hasLogContaining(logs, "oad|id:1|provider:hive:creator|subscriber:hive:alice|balance:4.000"))
}

func TestAdminDisableAlreadyInactiveFails(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("DisInactive|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	CallContract(t, ct, "admin_disable_subscription", PayloadString("1|hive:alice"), nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "admin_disable_subscription", PayloadString("1|hive:alice"), nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription is already inactive")
}

func TestAdminDisableWrongProviderFails(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("DisAuth|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "admin_disable_subscription",
		PayloadString("1|hive:alice"), nil, "hive:bob", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "only offer provider can disable subscriptions")
}

func TestAdminRefundSuccess(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Refund|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("12.000"), "hive:alice", true, uint(700_000_000))
	result, _, logs := CallContract(t, ct, "admin_refund_subscription",
		PayloadString("1|hive:alice"), nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription refunded")
	assert.True(t, hasLogContaining(logs, "or|id:1|provider:hive:creator|subscriber:hive:alice|was_active:true|refund:7.000"))
}

func TestAdminRefundAlreadyInactiveZeroFails(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("RefundZero|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	CallContract(t, ct, "admin_refund_subscription", PayloadString("1|hive:alice"), nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "admin_refund_subscription", PayloadString("1|hive:alice"), nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription is already inactive with zero balance")
}

func TestAdminRefundWrongProviderFails(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("RefAuth|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer",
		PayloadString("1|monthly"), transferIntent("10.000"), "hive:alice", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "admin_refund_subscription",
		PayloadString("1|hive:alice"), nil, "hive:bob", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "only offer provider can refund subscriptions")
}

func TestAdminRefundNotFound(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("RefNotFound|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "admin_refund_subscription",
		PayloadString("1|hive:alice"), nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription not found")
}

// ============================================================================
// GETTERS
// ============================================================================

func TestGetOfferOneTime(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Query OT|one_time|25.000|hive|One-time query"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "get_offer", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "id:1")
	assert.Contains(t, result.Ret, "provider:hive:creator")
	assert.Contains(t, result.Ret, "name:Query OT")
	assert.Contains(t, result.Ret, "type:one_time")
	assert.Contains(t, result.Ret, "state:active")
	assert.Contains(t, result.Ret, "one_time:25.000")
	assert.Contains(t, result.Ret, "|subscribers:0|")
}

func TestGetOfferSubscription(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Query Sub|subscription|monthly=5.000,yearly=50.000|hive|Sub query"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("10.000"), "hive:alice", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "get_offer", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "type:subscription")
	assert.Contains(t, result.Ret, "monthly=5.000")
	assert.Contains(t, result.Ret, "yearly=50.000")
	assert.Contains(t, result.Ret, "|subscribers:1|")
}

func TestGetOfferNotFound(t *testing.T) {
	ct := SetupContractTest()
	result, _, _ := CallContract(t, ct, "get_offer", PayloadString("999"), nil, "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer not found")
}

func TestGetSubscriptionOwn(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("GetSub|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("8.000"), "hive:alice", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscriber:hive:alice")
	assert.Contains(t, result.Ret, "interval:monthly")
	assert.Contains(t, result.Ret, "balance:3.000")
	assert.Contains(t, result.Ret, "active:true")
}

func TestGetSubscriptionByAddress(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("GetSubAddr|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1|hive:alice"), nil, "hive:bob", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscriber:hive:alice")
}

func TestGetSubscriptionNotFound(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("NoSubGet|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1"), nil, "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription not found")
}

func TestGetOfferCount(t *testing.T) {
	ct := SetupContractTest()
	r0, _, _ := CallContract(t, ct, "get_offer_count", PayloadString(""), nil, "hive:alice", true, uint(700_000_000))
	assert.Equal(t, "0", r0.Ret)
	CallContract(t, ct, "create_offer", PayloadString("A|one_time|1.000|hive|First"), nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "create_offer", PayloadString("B|one_time|2.000|hive|Second"), nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "create_offer", PayloadString("C|subscription|monthly=3.000|hive|Third"), nil, "hive:alice", true, uint(700_000_000))
	r3, _, _ := CallContract(t, ct, "get_offer_count", PayloadString(""), nil, "hive:bob", true, uint(700_000_000))
	assert.Equal(t, "3", r3.Ret)
}

// ============================================================================
// REACTIVATION
// ============================================================================

func TestReactivationSuccess(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("React|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("7.000"), "hive:alice", true, uint(700_000_000))
	// Go inactive after collection
	CallContractAt(t, ct, "collect_subscriptions", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(31))
	// Reactivate
	result, _, logs := CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("3.000"), "hive:alice", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription reactivated")
	assert.True(t, hasLogContaining(logs, "osr|id:1|subscriber:hive:alice"))
}

func TestReactivationUsesExistingBalance(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("ReactBal|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("8.000"), "hive:alice", true, uint(700_000_000))
	// balance = 3.000 after first month
	CallContractAt(t, ct, "collect_subscriptions", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(31))
	// balance = 3.000, inactive. Pay 2.000 more -> 5.000 total, enough for reactivation
	result, _, logs := CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("2.000"), "hive:alice", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription reactivated")
	assert.True(t, hasLogContaining(logs, "balance:0.000"))
}

func TestReactivationInsufficientFails(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("ReactFail|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	CallContract(t, ct, "cancel_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("4.000"), "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription payment must be at least the interval price")
}

func TestReactivationCanChangeInterval(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("ChangeInt|subscription|monthly=5.000,yearly=50.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	CallContract(t, ct, "cancel_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	result, _, logs := CallContract(t, ct, "pay_offer", PayloadString("1|yearly"), transferIntent("50.000"), "hive:alice", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "subscription reactivated")
	assert.True(t, hasLogContaining(logs, "interval:yearly"))
}

// ============================================================================
// FULL LIFECYCLE TESTS (10)
// ============================================================================

func TestLifecycle01_OneTimeBasic(t *testing.T) {
	// Provider creates offer -> user pays -> done
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Workshop|one_time|50.000|hive|Live workshop access"),
		nil, "hive:creator", true, uint(700_000_000))
	r, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1"), transferIntent("50.000"), "hive:alice", true, uint(700_000_000))
	assert.Contains(t, r.Ret, "offer paid")
	// Verify via getter
	gr, _, _ := CallContract(t, ct, "get_offer", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, gr.Ret, "one_time:50.000")
}

func TestLifecycle02_SubscriptionMonthlyFlow(t *testing.T) {
	// Create -> subscribe -> collect x2 -> cancel
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Monthly Club|subscription|monthly=10.000|hive|Monthly membership"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("30.000"), "hive:alice", true, uint(700_000_000))
	// balance = 20.000

	// Collect month 2
	CallContractAt(t, ct, "collect_subscriptions", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(31))
	// balance = 10.000

	// Collect month 3
	CallContractAt(t, ct, "collect_subscriptions", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(62))
	// balance = 0.000

	// Cancel (refund = 0)
	r, _, logs := CallContract(t, ct, "cancel_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, r.Ret, "subscription canceled")
	assert.True(t, hasLogContaining(logs, "refund:0.000"))
}

func TestLifecycle03_SubscriptionTopUpAndCollect(t *testing.T) {
	// Create -> subscribe -> top up -> collect -> verify balance
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("TopUpFlow|subscription|monthly=5.000|hive|Monthly"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	// balance = 0
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("8.000"), "hive:alice", true, uint(700_000_000))
	// balance = 8.000
	CallContractAt(t, ct, "collect_subscriptions", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(31))
	// balance = 3.000
	gs, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, gs.Ret, "balance:3.000")
	assert.Contains(t, gs.Ret, "active:true")
}

func TestLifecycle04_CancelAndResubscribe(t *testing.T) {
	// Create -> subscribe -> cancel -> resubscribe
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Resub|subscription|monthly=5.000|hive|Resub test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("8.000"), "hive:alice", true, uint(700_000_000))
	CallContract(t, ct, "cancel_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	gs1, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, gs1.Ret, "active:false")
	assert.Contains(t, gs1.Ret, "balance:0.000")

	r, _, logs := CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	assert.Contains(t, r.Ret, "subscription reactivated")
	assert.True(t, hasLogContaining(logs, "osr|"))

	gs2, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, gs2.Ret, "active:true")
}

func TestLifecycle05_AdminDisableThenRefund(t *testing.T) {
	// Create -> subscribe -> admin disable -> admin refund
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("AdminFlow|subscription|monthly=5.000|hive|Admin lifecycle"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("15.000"), "hive:alice", true, uint(700_000_000))
	// balance = 10.000

	CallContract(t, ct, "admin_disable_subscription", PayloadString("1|hive:alice"), nil, "hive:creator", true, uint(700_000_000))
	gs1, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1|hive:alice"), nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, gs1.Ret, "active:false")
	assert.Contains(t, gs1.Ret, "balance:10.000")

	r, _, logs := CallContract(t, ct, "admin_refund_subscription", PayloadString("1|hive:alice"), nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, r.Ret, "subscription refunded")
	assert.True(t, hasLogContaining(logs, "refund:10.000"))
}

func TestLifecycle06_CloseReopenSubscribe(t *testing.T) {
	// Create -> close -> fail subscribe -> reopen -> subscribe
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("CloseReopen|subscription|monthly=5.000|hive|Close reopen flow"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "close_offer", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000))
	rFail, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", false, uint(700_000_000))
	assert.Contains(t, rFail.Ret, "offer is not active")
	CallContract(t, ct, "reopen_offer", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000))
	r, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	assert.Contains(t, r.Ret, "subscription started")
}

func TestLifecycle07_MultipleSubscribersCollectPaged(t *testing.T) {
	// Create -> 5 subscribers -> paged collect
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Paged|subscription|monthly=5.000|hive|Paged lifecycle"),
		nil, "hive:creator", true, uint(700_000_000))
	users := []string{"hive:alice", "hive:bob", "hive:charlie", "hive:dave", "hive:eve"}
	for _, u := range users {
		CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("10.000"), u, true, uint(700_000_000))
	}

	// Page 1: subscribers 1-3
	r1, _, l1 := CallContractAt(t, ct, "collect_subscriptions", PayloadString("1|1|3"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(31))
	assert.Contains(t, r1.Ret, "subscriptions collected: 3")
	assert.Equal(t, 3, len(findLogsWithPrefix(l1, "ocb|")))

	// Page 2: subscribers 4-5
	r2, _, l2 := CallContractAt(t, ct, "collect_subscriptions", PayloadString("1|4|10"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(31))
	assert.Contains(t, r2.Ret, "subscriptions collected: 2")
	assert.Equal(t, 2, len(findLogsWithPrefix(l2, "ocb|")))
}

func TestLifecycle08_YearlySubscription(t *testing.T) {
	// Create yearly -> subscribe -> collect after 366 days
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Yearly|subscription|yearly=100.000|hive|Annual plan"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|yearly"), transferIntent("200.000"), "hive:alice", true, uint(700_000_000))
	// balance = 100.000

	r, _, logs := CallContractAt(t, ct, "collect_subscriptions", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(366))
	assert.Contains(t, r.Ret, "subscriptions collected: 1")
	assert.True(t, hasLogContaining(logs, "amount:100.000"))

	gs, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, gs.Ret, "balance:0.000")
	assert.Contains(t, gs.Ret, "active:true")
}

func TestLifecycle09_QuarterlyAutoInactive(t *testing.T) {
	// Create quarterly -> subscribe exact -> collect after 91 days -> inactive
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Quarterly|subscription|quarterly=25.000|hive|Quarterly plan"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|quarterly"), transferIntent("25.000"), "hive:alice", true, uint(700_000_000))
	// balance = 0

	_, _, logs := CallContractAt(t, ct, "collect_subscriptions", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(91))
	assert.True(t, hasLogContaining(logs, "oi|id:1|subscriber:hive:alice|balance:0.000|asset:hive|state:inactive"))

	gs, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, gs.Ret, "active:false")
}

func TestLifecycle10_DescriptionUpdateCloseReopenFullFlow(t *testing.T) {
	// Full lifecycle: create -> update description -> subscribe alice+bob -> collect ->
	// close -> fail new sub -> reopen -> subscribe charlie -> admin disable alice ->
	// admin refund bob -> cancel charlie -> get_offer to verify state
	ct := SetupContractTest()

	// Create
	CallContract(t, ct, "create_offer",
		PayloadString("Full Flow|subscription|monthly=5.000|hive|Original desc"),
		nil, "hive:creator", true, uint(700_000_000))

	// Update description
	CallContract(t, ct, "change_offer_description", PayloadString("1|Updated full flow desc"), nil, "hive:creator", true, uint(700_000_000))

	// Subscribe alice and bob
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("20.000"), "hive:alice", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("10.000"), "hive:bob", true, uint(700_000_000))

	// Collect after 31 days
	CallContractAt(t, ct, "collect_subscriptions", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(31))

	// Close
	CallContract(t, ct, "close_offer", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000))

	// New sub fails
	rFail, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("5.000"), "hive:charlie", false, uint(700_000_000))
	assert.Contains(t, rFail.Ret, "offer is not active")

	// Reopen
	CallContract(t, ct, "reopen_offer", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000))

	// Charlie subscribes
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("5.000"), "hive:charlie", true, uint(700_000_000))

	// Admin disable alice
	CallContract(t, ct, "admin_disable_subscription", PayloadString("1|hive:alice"), nil, "hive:creator", true, uint(700_000_000))

	// Admin refund bob
	CallContract(t, ct, "admin_refund_subscription", PayloadString("1|hive:bob"), nil, "hive:creator", true, uint(700_000_000))

	// Charlie cancels
	CallContract(t, ct, "cancel_subscription", PayloadString("1"), nil, "hive:charlie", true, uint(700_000_000))

	// Verify final state
	go1, _, _ := CallContract(t, ct, "get_offer", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, go1.Ret, "state:active")
	assert.Contains(t, go1.Ret, "|subscribers:3|")
	assert.Contains(t, go1.Ret, "description:Updated full flow desc")

	gsA, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1|hive:alice"), nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, gsA.Ret, "active:false")

	gsB, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1|hive:bob"), nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, gsB.Ret, "active:false")
	assert.Contains(t, gsB.Ret, "balance:0.000")

	gsC, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1|hive:charlie"), nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, gsC.Ret, "active:false")

	gc, _, _ := CallContract(t, ct, "get_offer_count", PayloadString(""), nil, "hive:alice", true, uint(700_000_000))
	assert.Equal(t, "1", gc.Ret)
}

// ============================================================================
// HBD PAYMENT TESTS
// ============================================================================

func TestHBDOneTimePaySuccess(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("HBD Service|one_time|10.000|hbd|Paid in HBD"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, logs := CallContract(t, ct, "pay_offer", PayloadString("1"),
		hbdTransferIntent("10.000"), "hive:alice", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer paid")
	assert.True(t, hasLogContaining(logs, "op|id:1|buyer:hive:alice|provider:hive:creator|amount:10.000|asset:hbd"))
}

func TestHBDSubscriptionFullLifecycle(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("HBD Sub|subscription|monthly=5.000|hbd|HBD subscription"),
		nil, "hive:creator", true, uint(700_000_000))

	// Subscribe with HBD
	r1, _, logs1 := CallContract(t, ct, "pay_offer", PayloadString("1|monthly"),
		hbdTransferIntent("15.000"), "hive:alice", true, uint(700_000_000))
	assert.Contains(t, r1.Ret, "subscription started")
	assert.True(t, hasLogContaining(logs1, "asset:hbd"))

	// Collect
	r2, _, logs2 := CallContractAt(t, ct, "collect_subscriptions", PayloadString("1"),
		nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(31))
	assert.Contains(t, r2.Ret, "subscriptions collected: 1")
	assert.True(t, hasLogContaining(logs2, "asset:hbd"))

	// Cancel and refund in HBD
	r3, _, logs3 := CallContract(t, ct, "cancel_subscription", PayloadString("1"),
		nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, r3.Ret, "subscription canceled")
	assert.True(t, hasLogContaining(logs3, "refund:5.000|asset:hbd"))
}

func TestHBDOfferRejectsHiveIntent(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("HBD Only|one_time|5.000|hbd|HBD only"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1"),
		transferIntent("5.000"), "hive:alice", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "transfer.allow intent required for offer asset")
}

// ============================================================================
// CLOSED OFFER COLLECTION TEST
// ============================================================================

func TestCollectOnClosedOffer(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("ClosedCollect|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"),
		transferIntent("15.000"), "hive:alice", true, uint(700_000_000))

	// Close offer
	CallContract(t, ct, "close_offer", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000))

	// Collection still works on closed offer (prepaid balance)
	result, _, logs := CallContractAt(t, ct, "collect_subscriptions", PayloadString("1"),
		nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(31))
	assert.Contains(t, result.Ret, "subscriptions collected: 1")
	assert.True(t, hasLogContaining(logs, "ocb|id:1|subscriber:hive:alice|amount:5.000"))
}

// ============================================================================
// CHANGE DESCRIPTION ON CLOSED OFFER
// ============================================================================

func TestChangeDescriptionClosedOfferFails(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("ClosedDesc|one_time|5.000|hive|Original"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "close_offer", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "change_offer_description",
		PayloadString("1|Updated"), nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "cannot change description of a closed offer")
}

func TestChangeDescriptionAfterReopenWorks(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("ReopenDesc|one_time|5.000|hive|Original"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "close_offer", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "reopen_offer", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "change_offer_description",
		PayloadString("1|Updated after reopen"), nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer description updated")
}

// ============================================================================
// ACTIVE SUBSCRIBER COUNT TESTS
// ============================================================================

func TestActiveSubscriberCount(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("ActiveCount|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))

	// 0 active initially
	g0, _, _ := CallContract(t, ct, "get_offer", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, g0.Ret, "|subscribers:0|")
	assert.Contains(t, g0.Ret, "active_subscribers:0")

	// Subscribe alice and bob -> 2 active
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("10.000"), "hive:alice", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("10.000"), "hive:bob", true, uint(700_000_000))
	g1, _, _ := CallContract(t, ct, "get_offer", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, g1.Ret, "|subscribers:2|")
	assert.Contains(t, g1.Ret, "active_subscribers:2")

	// Cancel alice -> 1 active
	CallContract(t, ct, "cancel_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	g2, _, _ := CallContract(t, ct, "get_offer", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, g2.Ret, "|subscribers:2|")
	assert.Contains(t, g2.Ret, "active_subscribers:1")

	// Reactivate alice -> 2 active
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	g3, _, _ := CallContract(t, ct, "get_offer", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, g3.Ret, "active_subscribers:2")

	// Admin disable bob -> 1 active
	CallContract(t, ct, "admin_disable_subscription", PayloadString("1|hive:bob"), nil, "hive:creator", true, uint(700_000_000))
	g4, _, _ := CallContract(t, ct, "get_offer", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, g4.Ret, "active_subscribers:1")

	// Admin refund alice (active -> inactive) -> 0 active
	CallContract(t, ct, "admin_refund_subscription", PayloadString("1|hive:alice"), nil, "hive:creator", true, uint(700_000_000))
	g5, _, _ := CallContract(t, ct, "get_offer", PayloadString("1"), nil, "hive:bob", true, uint(700_000_000))
	assert.Contains(t, g5.Ret, "active_subscribers:0")
	assert.Contains(t, g5.Ret, "|subscribers:2|")
}

func TestActiveCountDecrementOnCollectInactive(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("CollectActive|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	// Subscribe 3 users with just enough for first month (balance=0)
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("5.000"), "hive:bob", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("10.000"), "hive:charlie", true, uint(700_000_000))

	g0, _, _ := CallContract(t, ct, "get_offer", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, g0.Ret, "active_subscribers:3")

	// Collect: alice and bob go inactive, charlie survives
	CallContractAt(t, ct, "collect_subscriptions", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(31))

	g1, _, _ := CallContract(t, ct, "get_offer", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, g1.Ret, "active_subscribers:1")
	assert.Contains(t, g1.Ret, "|subscribers:3|")
}

// ============================================================================
// PIPE IN DESCRIPTION
// ============================================================================

func TestCreateOfferDescriptionWithPipeFails(t *testing.T) {
	ct := SetupContractTest()
	result, _, _ := CallContract(t, ct, "create_offer",
		PayloadString("Name|one_time|5.000|hive|Has a | pipe"),
		nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "description cannot contain pipe character")
}

func TestChangeDescriptionWithPipeFails(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Test|one_time|5.000|hive|Clean desc"),
		nil, "hive:creator", true, uint(700_000_000))
	result, _, _ := CallContract(t, ct, "change_offer_description",
		PayloadString("1|New desc | with pipe"),
		nil, "hive:creator", false, uint(700_000_000))
	assert.Contains(t, result.Ret, "description cannot contain pipe character")
}

// ============================================================================
// COLLECT SUMMARY DEACTIVATED COUNT
// ============================================================================

func TestCollectSummaryDeactivatedCount(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Deact|subscription|monthly=5.000|hive|Test"),
		nil, "hive:creator", true, uint(700_000_000))
	// alice: balance 0 after first month -> will go inactive
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	// bob: balance 0 after first month -> will go inactive
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("5.000"), "hive:bob", true, uint(700_000_000))
	// charlie: balance 5.000 -> will survive one collection
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), transferIntent("10.000"), "hive:charlie", true, uint(700_000_000))

	_, _, logs := CallContractAt(t, ct, "collect_subscriptions", PayloadString("1"),
		nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(31))
	assert.True(t, hasLogContaining(logs, "ocs|id:1|collected:1|processed:3|deactivated:2"))
}

// ============================================================================
// DAILY INTERVAL TESTS
// ============================================================================

func TestCreateOfferDaily(t *testing.T) {
	ct := SetupContractTest()
	result, _, logs := CallContract(t, ct, "create_offer",
		PayloadString("Daily Access|subscription|daily=1.000|hive|Daily access pass"),
		nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer created with ID: 1")
	assert.True(t, hasLogContaining(logs, "daily=1.000"))
}

func TestDailySubscription(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Daily|subscription|daily=1.000|hive|Daily plan"),
		nil, "hive:creator", true, uint(700_000_000))
	_, _, logs := CallContract(t, ct, "pay_offer", PayloadString("1|daily"), transferIntent("5.000"), "hive:alice", true, uint(700_000_000))
	assert.True(t, hasLogContaining(logs, "interval:daily"))
	assert.True(t, hasLogContaining(logs, "balance:4.000"))

	gs, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, gs.Ret, "interval:daily")
	assert.Contains(t, gs.Ret, "balance:4.000")
	assert.Contains(t, gs.Ret, "active:true")
}

func TestDailyCollectAfterTwoDays(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Daily|subscription|daily=1.000|hive|Daily plan"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|daily"), transferIntent("3.000"), "hive:alice", true, uint(700_000_000))
	// balance = 2.000 after first day charged

	// Collect after 2 days (2 intervals overdue, catches up both)
	r, _, logs := CallContractAt(t, ct, "collect_subscriptions", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(2))
	assert.Contains(t, r.Ret, "subscriptions collected: 2")
	assert.Equal(t, 2, len(findLogsWithPrefix(logs, "ocb|")))

	gs, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, gs.Ret, "balance:0.000")
	assert.Contains(t, gs.Ret, "active:true")
}

func TestDailyCatchUpMultipleDays(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Daily|subscription|daily=2.000|hive|Daily plan"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|daily"), transferIntent("10.000"), "hive:alice", true, uint(700_000_000))
	// balance = 8.000 (first day charged on subscribe)

	// Collect after 5 days: 4 intervals overdue, but balance only covers 4 x 2.000 = 8.000 exactly, then goes inactive
	r, _, logs := CallContractAt(t, ct, "collect_subscriptions", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(5))
	assert.Contains(t, r.Ret, "subscriptions collected: 4")
	assert.Equal(t, 4, len(findLogsWithPrefix(logs, "ocb|")))

	gs, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, gs.Ret, "balance:0.000")
	// After 4 catches + 0 balance, subscriber goes inactive
	assert.Contains(t, gs.Ret, "active:false")
}

func TestDailyAutoInactive(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Daily|subscription|daily=1.000|hive|Daily plan"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|daily"), transferIntent("1.000"), "hive:alice", true, uint(700_000_000))
	// balance = 0 after first day charged

	_, _, logs := CallContractAt(t, ct, "collect_subscriptions", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(2))
	assert.True(t, hasLogContaining(logs, "oi|id:1|subscriber:hive:alice|balance:0.000|asset:hive|state:inactive"))

	gs, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, gs.Ret, "active:false")
}

// ============================================================================
// SEMI-ANNUAL INTERVAL TESTS
// ============================================================================

func TestCreateOfferSemiAnnual(t *testing.T) {
	ct := SetupContractTest()
	result, _, logs := CallContract(t, ct, "create_offer",
		PayloadString("Semi Plan|subscription|semi_annual=50.000|hive|Six month plan"),
		nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer created with ID: 1")
	assert.True(t, hasLogContaining(logs, "semi_annual=50.000"))
}

func TestSemiAnnualSubscription(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Semi|subscription|semi_annual=50.000|hive|Six month plan"),
		nil, "hive:creator", true, uint(700_000_000))
	_, _, logs := CallContract(t, ct, "pay_offer", PayloadString("1|semi_annual"), transferIntent("100.000"), "hive:alice", true, uint(700_000_000))
	assert.True(t, hasLogContaining(logs, "interval:semi_annual"))
	assert.True(t, hasLogContaining(logs, "balance:50.000"))

	gs, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, gs.Ret, "interval:semi_annual")
	assert.Contains(t, gs.Ret, "balance:50.000")
	assert.Contains(t, gs.Ret, "active:true")
}

func TestSemiAnnualCollect(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Semi|subscription|semi_annual=50.000|hive|Six month plan"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|semi_annual"), transferIntent("150.000"), "hive:alice", true, uint(700_000_000))
	// balance = 100.000

	// Collect after 181 days (1 semi-annual interval)
	r, _, logs := CallContractAt(t, ct, "collect_subscriptions", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(181))
	assert.Contains(t, r.Ret, "subscriptions collected: 1")
	assert.True(t, hasLogContaining(logs, "amount:50.000"))

	gs, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, gs.Ret, "balance:50.000")
	assert.Contains(t, gs.Ret, "active:true")
}

func TestSemiAnnualAutoInactive(t *testing.T) {
	ct := SetupContractTest()
	CallContract(t, ct, "create_offer",
		PayloadString("Semi|subscription|semi_annual=50.000|hive|Six month plan"),
		nil, "hive:creator", true, uint(700_000_000))
	CallContract(t, ct, "pay_offer", PayloadString("1|semi_annual"), transferIntent("50.000"), "hive:alice", true, uint(700_000_000))
	// balance = 0

	_, _, logs := CallContractAt(t, ct, "collect_subscriptions", PayloadString("1"), nil, "hive:creator", true, uint(700_000_000), addDaysTimestamp(181))
	assert.True(t, hasLogContaining(logs, "oi|id:1|subscriber:hive:alice|balance:0.000|asset:hive|state:inactive"))

	gs, _, _ := CallContract(t, ct, "get_subscription", PayloadString("1"), nil, "hive:alice", true, uint(700_000_000))
	assert.Contains(t, gs.Ret, "active:false")
}

// ============================================================================
// ALL INTERVALS COMBINED TEST
// ============================================================================

func TestCreateOfferAllIntervals(t *testing.T) {
	ct := SetupContractTest()
	result, _, logs := CallContract(t, ct, "create_offer",
		PayloadString("All Plan|subscription|daily=0.500,monthly=5.000,quarterly=12.000,semi_annual=22.000,yearly=40.000|hive|All intervals"),
		nil, "hive:creator", true, uint(700_000_000))
	assert.Contains(t, result.Ret, "offer created with ID: 1")
	assert.True(t, hasLogContaining(logs, "daily=0.500"))
	assert.True(t, hasLogContaining(logs, "monthly=5.000"))
	assert.True(t, hasLogContaining(logs, "quarterly=12.000"))
	assert.True(t, hasLogContaining(logs, "semi_annual=22.000"))
	assert.True(t, hasLogContaining(logs, "yearly=40.000"))
}
