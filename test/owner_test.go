package contract_test

import (
	"testing"

	"vsc-node/lib/test_utils"
	ledgerDb "vsc-node/modules/db/vsc/ledger"

	"github.com/stretchr/testify/assert"
)

// The REAL mainnet owner of vsc1BpkPNtC1pBLhxtNn4uE3QkLhudoyzAiXUi, which is
// an account_auths-delegated account, not the plain "hive:tibfox" the rest of
// the suite uses. Proves add_token/remove_token gate on contract.owner exactly.
const mainnetOwner = "hive:tibfox.vsc"

func TestAddTokenWithRealMainnetOwner(t *testing.T) {
	CleanBadgerDB()
	c := test_utils.NewContractTest()
	ct := &c
	ct.RegisterContract(ContractID, mainnetOwner, ContractWasm)
	for _, u := range []string{"hive:tibfox.vsc", "hive:tibfox", tokenOwner, "hive:alice", "hive:creator"} {
		ct.Deposit(u, 200000, ledgerDb.AssetHbd)
		ct.Deposit(u, 200000, ledgerDb.AssetHive)
	}
	ct.RegisterContract(TokenID, tokenOwner, TokenWasm)
	tokenCall(t, ct, "init", `{"name":"3Speak Points","symbol":"3SP","decimals":0,"maxSupply":"1000000000"}`, tokenOwner, true)
	tokenCall(t, ct, "mint", `{"amount":"1000000"}`, tokenOwner, true)
	tokenCall(t, ct, "transfer", `{"to":"hive:alice","amount":"10000"}`, tokenOwner, true)

	// hive:tibfox is NOT the owner on mainnet -- must be refused.
	res, _ := call(t, ct, "add_token", TokenID, "hive:tibfox", false)
	assert.Contains(t, res.Ret, "only the contract owner can manage tokens")

	// Posting key as the owner is refused.
	res, _, _ = callRaw(t, ct, CallSpec{Action: "add_token", Payload: PayloadString(TokenID), PostingAuth: mainnetOwner}, false, gasMax)
	assert.Contains(t, res.Ret, "needs the owner's active key")

	// required_auths[0] = hive:tibfox.vsc works.
	_, logs := call(t, ct, "add_token", TokenID, mainnetOwner, true)
	assert.True(t, hasLogContaining(logs, "ta|id:"+TokenID+"|asset:"+tokenAsset+"|decimals:0"))
	res, _ = call(t, ct, "get_tokens", "", "hive:alice", true)
	assert.Equal(t, tokenAsset+"=0", res.Ret)

	// And a real 3SP offer + payment end to end under that owner.
	call(t, ct, "create_offer", "Channel members|subscription|monthly=500|"+tokenAsset+"|members", "hive:creator", true)
	approve(t, ct, "hive:alice", 500)
	call(t, ct, "pay_offer", "1|monthly", "hive:alice", true)
	assert.Equal(t, int64(500), tokenBalance(t, ct, "hive:creator"))

	call(t, ct, "remove_token", TokenID, "hive:tibfox", false)
	call(t, ct, "remove_token", TokenID, mainnetOwner, true)
}
