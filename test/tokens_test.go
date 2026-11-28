package contract_test

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"testing"

	"vsc-node/lib/test_utils"
	"vsc-node/modules/db/vsc/contracts"
	ledgerDb "vsc-node/modules/db/vsc/ledger"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The REAL 3Speak Points (3SP) token wasm, built from the points contract
// repo by scripts/build-test-wasms.sh, registered under its mainnet id.
//
//go:embed artifacts/token.wasm
var TokenWasm []byte

const TokenID = "vsc1BjSH1ed6mATyc9gCeJSuHW9PERd2x1Bv7p"
const tokenAsset = "token:" + TokenID
const tokenOwner = "hive:threespeak"
const subsAddr = "contract:" + ContractID

const gasMax = uint(700_000_000)

// SetupTokenTest registers the subs contract plus the 3SP token (decimals 0),
// mints 3SP to the test users and whitelists the token on the subs contract.
func SetupTokenTest(t *testing.T) *test_utils.ContractTest {
	ct := SetupContractTest()
	ct.Deposit(tokenOwner, 200000, ledgerDb.AssetHbd)
	ct.Deposit("hive:tibfox", 200000, ledgerDb.AssetHbd)
	ct.Deposit("hive:keeper", 200000, ledgerDb.AssetHbd)
	ct.RegisterContract(TokenID, tokenOwner, TokenWasm)
	tokenCall(t, ct, "init", `{"name":"3Speak Points","symbol":"3SP","decimals":0,"maxSupply":"1000000000"}`, tokenOwner, true)
	tokenCall(t, ct, "mint", `{"amount":"1000000"}`, tokenOwner, true)
	for _, u := range []string{"hive:alice", "hive:bob", "hive:charlie"} {
		tokenCall(t, ct, "transfer", `{"to":"`+u+`","amount":"10000"}`, tokenOwner, true)
	}
	CallContract(t, ct, "add_token", PayloadString(TokenID), nil, ownerAddress, true, gasMax)
	return ct
}

func tokenCall(t *testing.T, ct *test_utils.ContractTest, action string, payload string, signer string, expect bool) CallResult {
	res, _, _ := callRaw(t, ct, CallSpec{ContractId: TokenID, Action: action, Payload: json.RawMessage(payload), ActiveAuth: signer}, expect, gasMax)
	return res
}

func tokenCallPosting(t *testing.T, ct *test_utils.ContractTest, action string, payload string, signer string, expect bool) CallResult {
	res, _, _ := callRaw(t, ct, CallSpec{ContractId: TokenID, Action: action, Payload: json.RawMessage(payload), PostingAuth: signer}, expect, gasMax)
	return res
}

var balanceRe = regexp.MustCompile(`"balance":"?([0-9]+)"?`)

func tokenBalance(t *testing.T, ct *test_utils.ContractTest, account string) int64 {
	res := tokenCall(t, ct, "balanceOf", `{"account":"`+account+`"}`, tokenOwner, true)
	m := balanceRe.FindStringSubmatch(res.Ret)
	require.NotNil(t, m, "balanceOf returned "+res.Ret)
	v, err := strconv.ParseInt(m[1], 10, 64)
	require.NoError(t, err)
	return v
}

func approve(t *testing.T, ct *test_utils.ContractTest, owner string, amount int64) {
	tokenCall(t, ct, "approve", `{"spender":"`+subsAddr+`","amount":"`+strconv.FormatInt(amount, 10)+`"}`, owner, true)
}

func tokenIntent(limit string) []contracts.Intent {
	return []contracts.Intent{{Type: "transfer.allow", Args: map[string]string{"limit": limit, "token": tokenAsset}}}
}

func call(t *testing.T, ct *test_utils.ContractTest, action string, payload string, signer string, expect bool) (CallResult, map[string][]string) {
	res, _, logs := CallContract(t, ct, action, PayloadString(payload), nil, signer, expect, gasMax)
	return res, logs
}

func callAt(t *testing.T, ct *test_utils.ContractTest, action string, payload string, signer string, expect bool, ts string) (CallResult, map[string][]string) {
	res, _, logs := CallContractAt(t, ct, action, PayloadString(payload), nil, signer, expect, gasMax, ts)
	return res, logs
}

// balances snapshots 3SP balances of the given accounts.
func balances(t *testing.T, ct *test_utils.ContractTest, accounts ...string) map[string]int64 {
	out := map[string]int64{}
	for _, a := range accounts {
		out[a] = tokenBalance(t, ct, a)
	}
	return out
}

// ============================================================================
// Whitelist management
// ============================================================================

func TestTokenWhitelistManagement(t *testing.T) {
	ct := SetupTokenTest(t)

	res, _ := call(t, ct, "get_tokens", "", "hive:alice", true)
	assert.Equal(t, tokenAsset+"=0", res.Ret)

	// Only the contract owner, and only with the active key.
	res, _ = call(t, ct, "remove_token", TokenID, "hive:alice", false)
	assert.Contains(t, res.Ret, "only the contract owner can manage tokens")
	res, _, _ = callRaw(t, ct, CallSpec{Action: "remove_token", Payload: PayloadString(TokenID), PostingAuth: ownerAddress}, false, gasMax)
	assert.Contains(t, res.Ret, "needs the owner's active key")

	res, _ = call(t, ct, "add_token", TokenID, ownerAddress, false)
	assert.Contains(t, res.Ret, "token already whitelisted")

	// A contract id that is not a token contract cannot be added.
	call(t, ct, "add_token", "vsc1BpQYDaMwcfdsh9T7DSEHZvdma1XaSXMPPj", ownerAddress, false)

	_, logs := call(t, ct, "remove_token", tokenAsset, ownerAddress, true)
	assert.True(t, hasLogContaining(logs, "tr|id:"+TokenID))
	res, _ = call(t, ct, "get_tokens", "", "hive:alice", true)
	assert.Equal(t, "", res.Ret)
	call(t, ct, "remove_token", TokenID, ownerAddress, false)

	_, logs = call(t, ct, "add_token", TokenID, ownerAddress, true)
	assert.True(t, hasLogContaining(logs, "ta|id:"+TokenID+"|asset:"+tokenAsset+"|decimals:0"))
	res, _ = call(t, ct, "get_tokens", "", "hive:alice", true)
	assert.Equal(t, tokenAsset+"=0", res.Ret)
}

// ============================================================================
// One-time and subscription payments
// ============================================================================

func TestTokenOneTimePayGoesStraightToProvider(t *testing.T) {
	ct := SetupTokenTest(t)
	_, logs := call(t, ct, "create_offer", "Paid playlist|one_time|500|"+tokenAsset+"|Lifetime playlist access", "hive:creator", true)
	assert.True(t, hasLogContaining(logs, "asset:"+tokenAsset))
	res, _ := call(t, ct, "get_offer", "1", "hive:alice", true)
	assert.Contains(t, res.Ret, "|asset:"+tokenAsset+"|one_time:500.000|")

	approve(t, ct, "hive:alice", 500)
	_, logs = call(t, ct, "pay_offer", "1", "hive:alice", true)
	assert.True(t, hasLogContaining(logs, "op|id:1|buyer:hive:alice|provider:hive:creator|amount:500.000|asset:"+tokenAsset))

	b := balances(t, ct, "hive:alice", "hive:creator", subsAddr)
	assert.Equal(t, int64(9500), b["hive:alice"])
	assert.Equal(t, int64(500), b["hive:creator"])
	assert.Equal(t, int64(0), b[subsAddr])

	// Allowance used up: a second pay aborts.
	call(t, ct, "pay_offer", "1", "hive:alice", false)
}

func TestTokenOneTimeIntentMustMatchPrice(t *testing.T) {
	ct := SetupTokenTest(t)
	call(t, ct, "create_offer", "P|one_time|500|"+tokenAsset+"|d", "hive:creator", true)
	approve(t, ct, "hive:alice", 1000)
	res, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1"), tokenIntent("600"), "hive:alice", false, gasMax)
	assert.Contains(t, res.Ret, "one-time payment must match offer price exactly")
	CallContract(t, ct, "pay_offer", PayloadString("1"), tokenIntent("500"), "hive:alice", true, gasMax)
	assert.Equal(t, int64(500), tokenBalance(t, ct, "hive:creator"))
}

func TestTokenSubscriptionPrepaidAndCollectedByThirdParty(t *testing.T) {
	ct := SetupTokenTest(t)
	call(t, ct, "create_offer", "Members|subscription|monthly=500,yearly=5000|"+tokenAsset+"|Channel membership", "hive:creator", true)

	// alice prepays 3 months (intent), charlie pays exactly one month (no intent).
	approve(t, ct, "hive:alice", 1500)
	_, _, logs := CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), tokenIntent("1500"), "hive:alice", true, gasMax)
	assert.True(t, hasLogContaining(logs, "os|id:1|subscriber:hive:alice|index:1|interval:monthly|paid:1500.000|balance:1000.000"))
	approve(t, ct, "hive:charlie", 500)
	_, logs = call(t, ct, "pay_offer", "1|monthly", "hive:charlie", true)
	assert.True(t, hasLogContaining(logs, "os|id:1|subscriber:hive:charlie|index:2|interval:monthly|paid:500.000|balance:0.000"))

	b := balances(t, ct, "hive:alice", "hive:charlie", "hive:creator", subsAddr)
	assert.Equal(t, int64(8500), b["hive:alice"])
	assert.Equal(t, int64(9500), b["hive:charlie"])
	assert.Equal(t, int64(1000), b["hive:creator"])
	assert.Equal(t, int64(1000), b[subsAddr], "prepaid balance is held by the subs contract")

	// Too early: nothing due.
	_, logs = call(t, ct, "collect_subscriptions", "1", "hive:keeper", true)
	assert.Equal(t, 0, len(findLogsWithPrefix(logs, "ocb|")))

	// A third party (keeper) collects; the payout goes to the provider.
	_, logs = callAt(t, ct, "collect_subscriptions", "1", "hive:keeper", true, addDaysTimestamp(31))
	assert.True(t, hasLogContaining(logs, "ocb|id:1|subscriber:hive:alice|amount:500.000|balance:500.000"))
	assert.True(t, hasLogContaining(logs, "oi|id:1|subscriber:hive:charlie|balance:0.000|asset:"+tokenAsset+"|state:inactive"))
	assert.True(t, hasLogContaining(logs, "ocs|id:1|collected:1|processed:2|deactivated:1"))

	b = balances(t, ct, "hive:creator", subsAddr, "hive:keeper")
	assert.Equal(t, int64(1500), b["hive:creator"])
	assert.Equal(t, int64(500), b[subsAddr])
	assert.Equal(t, int64(0), b["hive:keeper"])

	res, _ := call(t, ct, "get_subscription", "1|hive:alice", "hive:keeper", true)
	assert.Contains(t, res.Ret, "balance:500.000|active:true")
	res, _ = call(t, ct, "get_offer", "1", "hive:keeper", true)
	assert.Contains(t, res.Ret, "subscribers:2|active_subscribers:1")
}

func TestTokenTopUpAndReactivate(t *testing.T) {
	ct := SetupTokenTest(t)
	call(t, ct, "create_offer", "Members|subscription|monthly=500|"+tokenAsset+"|m", "hive:creator", true)
	approve(t, ct, "hive:alice", 5000)
	call(t, ct, "pay_offer", "1|monthly", "hive:alice", true)

	// Top-up without intent adds one interval to the prepaid balance.
	_, logs := call(t, ct, "pay_offer", "1|monthly", "hive:alice", true)
	assert.True(t, hasLogContaining(logs, "ost|id:1|subscriber:hive:alice|interval:monthly|paid:500.000|balance:500.000"))
	assert.Equal(t, int64(500), tokenBalance(t, ct, subsAddr))

	// Day 31 collects the prepaid month, day 61 deactivates (balance 0).
	callAt(t, ct, "collect_subscriptions", "1", "hive:creator", true, addDaysTimestamp(31))
	_, logs = callAt(t, ct, "collect_subscriptions", "1", "hive:creator", true, addDaysTimestamp(61))
	assert.True(t, hasLogContaining(logs, "oi|id:1|subscriber:hive:alice"))
	assert.Equal(t, int64(1000), tokenBalance(t, ct, "hive:creator"))
	assert.Equal(t, int64(0), tokenBalance(t, ct, subsAddr))

	// Paying again reactivates and charges the first interval straight to the provider.
	_, logs = callAt(t, ct, "pay_offer", "1|monthly", "hive:alice", true, addDaysTimestamp(62))
	assert.True(t, hasLogContaining(logs, "osr|id:1|subscriber:hive:alice|index:1|interval:monthly|paid:500.000|balance:0.000"))
	assert.Equal(t, int64(1500), tokenBalance(t, ct, "hive:creator"))
	assert.Equal(t, int64(8500), tokenBalance(t, ct, "hive:alice"))
}

// Reactivation with an old balance plus a smaller new payment: part of the
// first interval comes out of the contract's prepaid balance.
func TestTokenReactivateUsesOldBalance(t *testing.T) {
	ct := SetupTokenTest(t)
	call(t, ct, "create_offer", "Members|subscription|monthly=500|"+tokenAsset+"|m", "hive:creator", true)
	approve(t, ct, "hive:alice", 5000)
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), tokenIntent("800"), "hive:alice", true, gasMax)
	// balance 300 < 500: deactivated at day 31, 300 stays prepaid.
	callAt(t, ct, "collect_subscriptions", "1", "hive:creator", true, addDaysTimestamp(31))
	assert.Equal(t, int64(300), tokenBalance(t, ct, subsAddr))

	_, _, logs := CallContractAt(t, ct, "pay_offer", PayloadString("1|monthly"), tokenIntent("200"), "hive:alice", true, gasMax, addDaysTimestamp(32))
	assert.True(t, hasLogContaining(logs, "osr|id:1|subscriber:hive:alice|index:1|interval:monthly|paid:200.000|balance:0.000"))
	b := balances(t, ct, "hive:alice", "hive:creator", subsAddr)
	assert.Equal(t, int64(9000), b["hive:alice"])
	assert.Equal(t, int64(1000), b["hive:creator"])
	assert.Equal(t, int64(0), b[subsAddr])
}

func TestTokenCancelRefundsPrepaidBalance(t *testing.T) {
	ct := SetupTokenTest(t)
	call(t, ct, "create_offer", "Members|subscription|monthly=500|"+tokenAsset+"|m", "hive:creator", true)
	approve(t, ct, "hive:alice", 2000)
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), tokenIntent("2000"), "hive:alice", true, gasMax)
	assert.Equal(t, int64(1500), tokenBalance(t, ct, subsAddr))

	_, logs := call(t, ct, "cancel_subscription", "1", "hive:alice", true)
	assert.True(t, hasLogContaining(logs, "ox|id:1|subscriber:hive:alice|refund:1500.000|asset:"+tokenAsset))
	b := balances(t, ct, "hive:alice", "hive:creator", subsAddr)
	assert.Equal(t, int64(9500), b["hive:alice"])
	assert.Equal(t, int64(500), b["hive:creator"])
	assert.Equal(t, int64(0), b[subsAddr])
	call(t, ct, "cancel_subscription", "1", "hive:alice", false)
}

func TestTokenAdminRefund(t *testing.T) {
	ct := SetupTokenTest(t)
	call(t, ct, "create_offer", "Members|subscription|monthly=500|"+tokenAsset+"|m", "hive:creator", true)
	approve(t, ct, "hive:alice", 1500)
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), tokenIntent("1500"), "hive:alice", true, gasMax)

	call(t, ct, "admin_refund_subscription", "1|hive:alice", "hive:bob", false)
	_, logs := call(t, ct, "admin_refund_subscription", "1|hive:alice", "hive:creator", true)
	assert.True(t, hasLogContaining(logs, "or|id:1|provider:hive:creator|subscriber:hive:alice|was_active:true|refund:1000.000|asset:"+tokenAsset))
	b := balances(t, ct, "hive:alice", subsAddr)
	assert.Equal(t, int64(9500), b["hive:alice"])
	assert.Equal(t, int64(0), b[subsAddr])
}

// ============================================================================
// Failure paths: the whole transaction reverts
// ============================================================================

func TestTokenMissingOrInsufficientAllowanceAborts(t *testing.T) {
	ct := SetupTokenTest(t)
	call(t, ct, "create_offer", "Members|subscription|monthly=500|"+tokenAsset+"|m", "hive:creator", true)
	call(t, ct, "create_offer", "P|one_time|500|"+tokenAsset+"|d", "hive:creator", true)

	// No approve at all.
	res, _ := call(t, ct, "pay_offer", "1|monthly", "hive:alice", false)
	assert.Contains(t, res.Ret, "Insufficient allowance")
	call(t, ct, "pay_offer", "2", "hive:alice", false)

	// Approve less than the price.
	approve(t, ct, "hive:alice", 499)
	res, _ = call(t, ct, "pay_offer", "1|monthly", "hive:alice", false)
	assert.Contains(t, res.Ret, "Insufficient allowance")

	// Enough allowance for the first interval but not the prepaid remainder:
	// the provider's share was already pulled inside the tx, and is reverted too.
	approve(t, ct, "hive:alice", 700)
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), tokenIntent("1000"), "hive:alice", false, gasMax)

	// Allowance but no balance.
	approve(t, ct, "hive:dave", 500)
	call(t, ct, "pay_offer", "1|monthly", "hive:dave", false)

	// Nothing moved and no subscription state was kept.
	res, _ = call(t, ct, "get_offer", "1", "hive:alice", true)
	assert.Contains(t, res.Ret, "subscribers:0|active_subscribers:0")
	call(t, ct, "get_subscription", "1|hive:alice", "hive:alice", false)
	b := balances(t, ct, "hive:alice", "hive:creator", subsAddr)
	assert.Equal(t, int64(10000), b["hive:alice"])
	assert.Equal(t, int64(0), b["hive:creator"])
	assert.Equal(t, int64(0), b[subsAddr])
}

func TestTokenFailingTokenRevertsCollect(t *testing.T) {
	ct := SetupTokenTest(t)
	call(t, ct, "create_offer", "Members|subscription|monthly=500|"+tokenAsset+"|m", "hive:creator", true)
	approve(t, ct, "hive:alice", 1000)
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), tokenIntent("1000"), "hive:alice", true, gasMax)

	// The token is paused: its transfer aborts, so the collect reverts as a whole.
	tokenCall(t, ct, "pause", `{}`, tokenOwner, true)
	callAt(t, ct, "collect_subscriptions", "1", "hive:keeper", false, addDaysTimestamp(31))
	call(t, ct, "cancel_subscription", "1", "hive:alice", false)
	res, _ := call(t, ct, "get_subscription", "1|hive:alice", "hive:alice", true)
	assert.Contains(t, res.Ret, "balance:500.000|active:true")

	tokenCall(t, ct, "unpause", `{}`, tokenOwner, true)
	_, logs := callAt(t, ct, "collect_subscriptions", "1", "hive:keeper", true, addDaysTimestamp(31))
	assert.True(t, hasLogContaining(logs, "ocb|id:1|subscriber:hive:alice|amount:500.000|balance:0.000"))
	assert.Equal(t, int64(1000), tokenBalance(t, ct, "hive:creator"))
}

func TestTokenNotWhitelistedAborts(t *testing.T) {
	ct := SetupContractTest()
	ct.Deposit(tokenOwner, 200000, ledgerDb.AssetHbd)
	ct.RegisterContract(TokenID, tokenOwner, TokenWasm)
	res, _ := call(t, ct, "create_offer", "P|one_time|500|"+tokenAsset+"|d", "hive:creator", false)
	assert.Contains(t, res.Ret, "token not whitelisted")
	res, _ = call(t, ct, "create_offer", "P|subscription|monthly=500|token:vsc1SomethingElse|d", "hive:creator", false)
	assert.Contains(t, res.Ret, "token not whitelisted")
	res, _ = call(t, ct, "create_offer", "P|one_time|500|token:|d", "hive:creator", false)
	assert.Contains(t, res.Ret, "invalid asset")
}

// A removed token: no new offers or payments, but existing subscribers can
// still be collected, canceled and refunded.
func TestTokenRemovedKeepsExistingSubscriptionsWorking(t *testing.T) {
	ct := SetupTokenTest(t)
	call(t, ct, "create_offer", "Members|subscription|monthly=500|"+tokenAsset+"|m", "hive:creator", true)
	call(t, ct, "create_offer", "P|one_time|500|"+tokenAsset+"|d", "hive:creator", true)
	approve(t, ct, "hive:alice", 5000)
	approve(t, ct, "hive:bob", 5000)
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), tokenIntent("1500"), "hive:alice", true, gasMax)
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), tokenIntent("1500"), "hive:bob", true, gasMax)

	call(t, ct, "remove_token", TokenID, ownerAddress, true)

	res, _ := call(t, ct, "pay_offer", "1|monthly", "hive:alice", false)
	assert.Contains(t, res.Ret, "token is no longer accepted")
	res, _ = call(t, ct, "pay_offer", "2", "hive:alice", false)
	assert.Contains(t, res.Ret, "token is no longer accepted")
	res, _ = call(t, ct, "create_offer", "New|one_time|5|"+tokenAsset+"|d", "hive:creator", false)
	assert.Contains(t, res.Ret, "token is no longer accepted")

	_, logs := callAt(t, ct, "collect_subscriptions", "1", "hive:keeper", true, addDaysTimestamp(31))
	assert.Equal(t, 2, len(findLogsWithPrefix(logs, "ocb|")))
	call(t, ct, "cancel_subscription", "1", "hive:alice", true)
	call(t, ct, "admin_refund_subscription", "1|hive:bob", "hive:creator", true)

	b := balances(t, ct, "hive:alice", "hive:bob", "hive:creator", subsAddr)
	assert.Equal(t, int64(9000), b["hive:alice"])
	assert.Equal(t, int64(9000), b["hive:bob"])
	assert.Equal(t, int64(2000), b["hive:creator"])
	assert.Equal(t, int64(0), b[subsAddr])
}

func TestTokenFractionalPriceAborts(t *testing.T) {
	ct := SetupTokenTest(t)
	res, _ := call(t, ct, "create_offer", "P|one_time|500.5|"+tokenAsset+"|d", "hive:creator", false)
	assert.Contains(t, res.Ret, "one-time price must be a whole number of tokens")
	res, _ = call(t, ct, "create_offer", "P|subscription|monthly=500,yearly=4999.999|"+tokenAsset+"|d", "hive:creator", false)
	assert.Contains(t, res.Ret, "interval price must be a whole number of tokens")
	res, _ = call(t, ct, "create_offer", "P|subscription|monthly=0.001|"+tokenAsset+"|d", "hive:creator", false)
	assert.Contains(t, res.Ret, "interval price must be a whole number of tokens")

	// Whole numbers with a ".000" tail are fine.
	call(t, ct, "create_offer", "P|subscription|monthly=500.000|"+tokenAsset+"|d", "hive:creator", true)
	approve(t, ct, "hive:alice", 5000)
	res, _, _ = CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), tokenIntent("1000.5"), "hive:alice", false, gasMax)
	assert.Contains(t, res.Ret, "payment amount must be a whole number of tokens")
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), tokenIntent("1000"), "hive:alice", true, gasMax)
}

func TestTokenAssetKeepsContractIdCase(t *testing.T) {
	ct := SetupTokenTest(t)
	_, logs := call(t, ct, "create_offer", "P|one_time|5|TOKEN:"+TokenID+"|d", "hive:creator", true)
	assert.True(t, hasLogContaining(logs, "asset:"+tokenAsset+"|"))
	res, _ := call(t, ct, "create_offer", "P|one_time|5|token:vsc1bjsh1ed6matyc9gcejsuhw9perd2x1bv7p|d", "hive:creator", false)
	assert.Contains(t, res.Ret, "token not whitelisted")
}

// ============================================================================
// Posting authority (e.g. @threespeak signing for a user with posting auth)
// ============================================================================

func TestTokenPayWithPostingAuthority(t *testing.T) {
	ct := SetupTokenTest(t)
	call(t, ct, "create_offer", "Members|subscription|monthly=500,yearly=5000|"+tokenAsset+"|m", "hive:creator", true)
	call(t, ct, "create_offer", "P|one_time|300|"+tokenAsset+"|d", "hive:creator", true)

	tokenCallPosting(t, ct, "approve", `{"spender":"`+subsAddr+`","amount":"5800"}`, "hive:alice", true)
	posting := func(action, payload string, expect bool) (CallResult, map[string][]string) {
		res, _, logs := callRaw(t, ct, CallSpec{Action: action, Payload: PayloadString(payload), PostingAuth: "hive:alice"}, expect, gasMax)
		return res, logs
	}
	_, logs := posting("pay_offer", "1|yearly", true)
	assert.True(t, hasLogContaining(logs, "os|id:1|subscriber:hive:alice|index:1|interval:yearly|paid:5000.000"))
	posting("pay_offer", "2", true)
	_, logs = posting("pay_offer", "1|yearly", false) // allowance left: 500 < 5000
	_ = logs
	res, _ := posting("get_subscription", "1", true)
	assert.Contains(t, res.Ret, "subscriber:hive:alice|interval:yearly")

	b := balances(t, ct, "hive:alice", "hive:creator")
	assert.Equal(t, int64(4700), b["hive:alice"])
	assert.Equal(t, int64(5300), b["hive:creator"])

	// Native assets still need the active key (transfer.allow + draw).
	call(t, ct, "create_offer", "N|one_time|1.000|hive|native", "hive:creator", true)
	callRaw(t, ct, CallSpec{Action: "pay_offer", Payload: PayloadString("3"), Intents: transferIntent("1.000"), PostingAuth: "hive:alice"}, false, gasMax)
}

// ============================================================================
// Native assets next to tokens
// ============================================================================

func TestNativeAndTokenOffersSideBySide(t *testing.T) {
	ct := SetupTokenTest(t)
	call(t, ct, "create_offer", "HBD|subscription|monthly=3.000,yearly=30.000|hbd|native", "hive:creator", true)
	call(t, ct, "create_offer", "3SP|subscription|monthly=500,yearly=5000|"+tokenAsset+"|points", "hive:creator", true)

	creatorHbd := ct.GetBalance("hive:creator", ledgerDb.AssetHbd)
	CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), hbdTransferIntent("6.000"), "hive:alice", true, gasMax)
	approve(t, ct, "hive:alice", 1000)
	CallContract(t, ct, "pay_offer", PayloadString("2|monthly"), tokenIntent("1000"), "hive:alice", true, gasMax)
	assert.Equal(t, creatorHbd+3000, ct.GetBalance("hive:creator", ledgerDb.AssetHbd))
	assert.Equal(t, int64(3000), ct.GetBalance(subsAddr, ledgerDb.AssetHbd))

	// A token intent does not count for an HBD offer and vice versa.
	res, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1|monthly"), tokenIntent("3"), "hive:bob", false, gasMax)
	assert.Contains(t, res.Ret, "transfer.allow intent required for offer asset")

	callAt(t, ct, "collect_subscriptions", "1", "hive:keeper", true, addDaysTimestamp(31))
	callAt(t, ct, "collect_subscriptions", "2", "hive:keeper", true, addDaysTimestamp(31))
	assert.Equal(t, creatorHbd+6000, ct.GetBalance("hive:creator", ledgerDb.AssetHbd))
	assert.Equal(t, int64(1000), tokenBalance(t, ct, "hive:creator"))
	assert.Equal(t, int64(0), ct.GetBalance(subsAddr, ledgerDb.AssetHbd))
	assert.Equal(t, int64(0), tokenBalance(t, ct, subsAddr))
}

// ============================================================================
// RC / gas: token paths vs native paths
// ============================================================================

func TestReportRcTokenVsNative(t *testing.T) {
	ct := SetupTokenTest(t)
	call(t, ct, "create_offer", "HBD1|one_time|5.000|hbd|n", "hive:creator", true)
	call(t, ct, "create_offer", "TK1|one_time|500|"+tokenAsset+"|t", "hive:creator", true)
	call(t, ct, "create_offer", "HBDS|subscription|monthly=3.000|hbd|n", "hive:creator", true)
	call(t, ct, "create_offer", "TKS|subscription|monthly=500|"+tokenAsset+"|t", "hive:creator", true)

	type row struct {
		name string
		rc   int64
		gas  uint
	}
	rows := []row{}
	add := func(name string, r CallResult) {
		rows = append(rows, row{name, r.RcUsed, r.GasUsed})
	}

	r, _, _ := CallContract(t, ct, "pay_offer", PayloadString("1"), hbdTransferIntent("5.000"), "hive:alice", true, gasMax)
	add("native one_time pay_offer (HBD)", r)
	add("token approve (3SP)", tokenCall(t, ct, "approve", `{"spender":"`+subsAddr+`","amount":"100000"}`, "hive:alice", true))
	r, _ = call(t, ct, "pay_offer", "2", "hive:alice", true)
	add("token one_time pay_offer (3SP, 1 transferFrom)", r)

	r, _, _ = CallContract(t, ct, "pay_offer", PayloadString("3|monthly"), hbdTransferIntent("6.000"), "hive:alice", true, gasMax)
	add("native subscription start, 2 intervals (HBD)", r)
	r, _ = call(t, ct, "pay_offer", "4|monthly", "hive:alice", true)
	add("token subscription start, 1 interval (3SP, 1 transferFrom)", r)
	r, _ = call(t, ct, "pay_offer", "4|monthly", "hive:alice", true)
	add("token subscription top-up (3SP, 1 transferFrom)", r)

	for _, u := range []string{"hive:bob", "hive:charlie"} {
		CallContract(t, ct, "pay_offer", PayloadString("3|monthly"), hbdTransferIntent("6.000"), u, true, gasMax)
		tokenCall(t, ct, "approve", `{"spender":"`+subsAddr+`","amount":"100000"}`, u, true)
		CallContract(t, ct, "pay_offer", PayloadString("4|monthly"), tokenIntent("1000"), u, true, gasMax)
	}
	r, _ = callAt(t, ct, "collect_subscriptions", "3", "hive:keeper", true, addDaysTimestamp(31))
	add("native collect, 3 due subscribers (3 transfers)", r)
	r, _ = callAt(t, ct, "collect_subscriptions", "4", "hive:keeper", true, addDaysTimestamp(31))
	add("token collect, 3 due subscribers (1 token transfer)", r)
	r, _ = callAt(t, ct, "cancel_subscription", "3", "hive:bob", true, addDaysTimestamp(32))
	add("native cancel (nothing to refund)", r)
	CallContractAt(t, ct, "pay_offer", PayloadString("4|monthly"), tokenIntent("500"), "hive:bob", true, gasMax, addDaysTimestamp(32))
	r, _ = callAt(t, ct, "cancel_subscription", "4", "hive:bob", true, addDaysTimestamp(32))
	add("token cancel with refund (1 token transfer)", r)

	fmt.Println("RC REPORT | call | RC used | gas")
	for _, x := range rows {
		fmt.Printf("RC REPORT | %s | %d | %d\n", x.name, x.rc, x.gas)
		t.Logf("%-60s RC %6d  gas %d", x.name, x.rc, x.gas)
	}
}
