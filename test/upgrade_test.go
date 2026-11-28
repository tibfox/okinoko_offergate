package contract_test

import (
	_ "embed"
	"testing"

	"vsc-node/lib/test_utils"
	ledgerDb "vsc-node/modules/db/vsc/ledger"

	"github.com/stretchr/testify/assert"
)

// The contract as it was before custom tokens (commit in artifacts/old.commit),
// built by scripts/build-test-wasms.sh.
//
//go:embed artifacts/old.wasm
var OldContractWasm []byte

const proProvider = "hive:threespeak-pro"

// TestUpgradeFromOldCodeKeepsState registers the OLD wasm, builds state like
// the live 3Speak Pro offers (offer 4 one_time, offer 5 subscription with
// monthly + yearly, live subscribers, one already lapsed), then replaces the
// code under the SAME contract id with the new wasm and proves the old state
// decodes unchanged and collect / cancel / pay keep working, and that tokens
// can be added afterwards.
func TestUpgradeFromOldCodeKeepsState(t *testing.T) {
	CleanBadgerDB()
	c := test_utils.NewContractTest()
	ct := &c
	ct.RegisterContract(ContractID, ownerAddress, OldContractWasm)
	for _, u := range []string{"hive:alice", "hive:bob", "hive:charlie", "hive:dave", "hive:eve", proProvider, "hive:keeper", "hive:tibfox", "hive:other"} {
		ct.Deposit(u, 200000, ledgerDb.AssetHive)
		ct.Deposit(u, 200000, ledgerDb.AssetHbd)
	}

	// ---- old code ----
	call(t, ct, "init", "Okinoko Subs", ownerAddress, true)
	call(t, ct, "create_offer", "Old 1|one_time|1.000|hive|filler", "hive:other", true)
	call(t, ct, "create_offer", "Old 2|subscription|monthly=1.000|hbd|filler", "hive:other", true)
	call(t, ct, "create_offer", "Old 3|one_time|2.000|hbd|filler", "hive:other", true)
	res, _ := call(t, ct, "create_offer", "3Speak Pro Lifetime|one_time|50.000|hive|3Speak Pro one time", proProvider, true)
	assert.Contains(t, res.Ret, "ID: 4")
	res, _ = call(t, ct, "create_offer", "3Speak Pro|subscription|monthly=3.000,yearly=30.000|hbd|3Speak Pro membership", proProvider, true)
	assert.Contains(t, res.Ret, "ID: 5")

	CallContract(t, ct, "pay_offer", PayloadString("5|monthly"), hbdTransferIntent("9.000"), "hive:alice", true, gasMax)
	CallContract(t, ct, "pay_offer", PayloadString("5|yearly"), hbdTransferIntent("45.000"), "hive:bob", true, gasMax)
	CallContract(t, ct, "pay_offer", PayloadString("5|monthly"), hbdTransferIntent("3.000"), "hive:charlie", true, gasMax)
	CallContract(t, ct, "pay_offer", PayloadString("4"), transferIntent("50.000"), "hive:dave", true, gasMax)
	// Production collects offer 5 signed by the provider with POSTING authority.
	callRaw(t, ct, CallSpec{Action: "collect_subscriptions", Payload: PayloadString("5"), PostingAuth: proProvider, Timestamp: addDaysTimestamp(31)}, true, gasMax)
	// Old code: only the provider may collect.
	callAt(t, ct, "collect_subscriptions", "5", "hive:keeper", false, addDaysTimestamp(31))

	reads := []string{"4", "5"}
	subs := []string{"5|hive:alice", "5|hive:bob", "5|hive:charlie"}
	before := map[string]string{}
	for _, id := range reads {
		r, _ := call(t, ct, "get_offer", id, "hive:keeper", true)
		before["o"+id] = r.Ret
	}
	for _, s := range subs {
		r, _ := call(t, ct, "get_subscription", s, "hive:keeper", true)
		before["s"+s] = r.Ret
	}
	r, _ := call(t, ct, "get_offer_count", "x", "hive:keeper", true)
	before["count"] = r.Ret
	rawKeys := []string{"om:4", "om:5", "oi:5", "os:5", "si:5:1", "si:5:2", "si:5:3", "sl:5:hive:alice", "offer_counter", "initialized", "init_name"}
	rawBefore := map[string]string{}
	for _, k := range rawKeys {
		rawBefore[k] = ct.StateGet(ContractID, k)
		assert.NotEmpty(t, rawBefore[k], "old state key "+k)
	}
	assert.Contains(t, before["s5|hive:alice"], "balance:3.000|active:true")
	assert.Contains(t, before["s5|hive:charlie"], "active:false")
	contractHbd := ct.GetBalance(subsAddr, ledgerDb.AssetHbd)
	assert.Equal(t, int64(3000+15000), contractHbd)

	// ---- code replace under the same contract id ----
	ct.RegisterContract(ContractID, ownerAddress, ContractWasm)

	for _, k := range rawKeys {
		assert.Equal(t, rawBefore[k], ct.StateGet(ContractID, k), "state key "+k+" untouched by the code replace")
	}
	for _, id := range reads {
		r, _ := call(t, ct, "get_offer", id, "hive:keeper", true)
		assert.Equal(t, before["o"+id], r.Ret, "get_offer "+id+" decodes the same")
	}
	for _, s := range subs {
		r, _ := call(t, ct, "get_subscription", s, "hive:keeper", true)
		assert.Equal(t, before["s"+s], r.Ret, "get_subscription "+s+" decodes the same")
	}
	r, _ = call(t, ct, "get_offer_count", "x", "hive:keeper", true)
	assert.Equal(t, before["count"], r.Ret)
	r, _ = call(t, ct, "get_tokens", "", "hive:keeper", true)
	assert.Equal(t, "", r.Ret)

	// collect by a third party now works and pays the provider.
	proHbd := ct.GetBalance(proProvider, ledgerDb.AssetHbd)
	_, logs := callAt(t, ct, "collect_subscriptions", "5", "hive:keeper", true, addDaysTimestamp(61))
	assert.True(t, hasLogContaining(logs, "ocb|id:5|subscriber:hive:alice|amount:3.000|balance:0.000"))
	assert.True(t, hasLogContaining(logs, "ocs|id:5|collected:1|processed:1|deactivated:0"))
	assert.Equal(t, proHbd+3000, ct.GetBalance(proProvider, ledgerDb.AssetHbd))
	// The provider's own posting-auth collect keeps working too.
	callRaw(t, ct, CallSpec{Action: "collect_subscriptions", Payload: PayloadString("5"), PostingAuth: proProvider, Timestamp: addDaysTimestamp(61)}, true, gasMax)

	// cancel refunds the old prepaid balance.
	bobHbd := ct.GetBalance("hive:bob", ledgerDb.AssetHbd)
	_, logs = callAt(t, ct, "cancel_subscription", "5", "hive:bob", true, addDaysTimestamp(62))
	assert.True(t, hasLogContaining(logs, "ox|id:5|subscriber:hive:bob|refund:15.000|asset:hbd"))
	assert.Equal(t, bobHbd+15000, ct.GetBalance("hive:bob", ledgerDb.AssetHbd))

	// A subscriber who lapsed under the old code reactivates under the new one.
	_, _, logs = CallContractAt(t, ct, "pay_offer", PayloadString("5|yearly"), hbdTransferIntent("30.000"), "hive:charlie", true, gasMax, addDaysTimestamp(62))
	assert.True(t, hasLogContaining(logs, "osr|id:5|subscriber:hive:charlie|index:3|interval:yearly"))
	// New subscribers and one-time buyers on the old offers.
	_, _, logs = CallContractAt(t, ct, "pay_offer", PayloadString("5|monthly"), hbdTransferIntent("3.000"), "hive:eve", true, gasMax, addDaysTimestamp(62))
	assert.True(t, hasLogContaining(logs, "os|id:5|subscriber:hive:eve|index:4"))
	CallContract(t, ct, "pay_offer", PayloadString("4"), transferIntent("50.000"), "hive:eve", true, gasMax)
	r, _ = call(t, ct, "get_offer", "5", "hive:keeper", true)
	assert.Contains(t, r.Ret, "subscribers:4|active_subscribers:3")
	assert.Equal(t, int64(0), ct.GetBalance(subsAddr, ledgerDb.AssetHbd), "everything prepaid has been paid out or refunded")

	// Tokens can be whitelisted after the upgrade; new offer ids continue.
	ct.Deposit(tokenOwner, 200000, ledgerDb.AssetHbd)
	ct.RegisterContract(TokenID, tokenOwner, TokenWasm)
	tokenCall(t, ct, "init", `{"name":"3Speak Points","symbol":"3SP","decimals":0,"maxSupply":"1000000000"}`, tokenOwner, true)
	tokenCall(t, ct, "mint", `{"amount":"1000000"}`, tokenOwner, true)
	tokenCall(t, ct, "transfer", `{"to":"hive:alice","amount":"10000"}`, tokenOwner, true)
	call(t, ct, "add_token", TokenID, ownerAddress, true)
	res, _ = call(t, ct, "create_offer", "Channel members|subscription|monthly=500|"+tokenAsset+"|members", "hive:creator", true)
	assert.Contains(t, res.Ret, "ID: 6")
	approve(t, ct, "hive:alice", 500)
	call(t, ct, "pay_offer", "6|monthly", "hive:alice", true)
	assert.Equal(t, int64(500), tokenBalance(t, ct, "hive:creator"))
}
