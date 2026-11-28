package contract_test

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"testing"

	"vsc-node/lib/test_utils"
	"vsc-node/modules/db/vsc/contracts"
	ledgerDb "vsc-node/modules/db/vsc/ledger"
	stateEngine "vsc-node/modules/state-processing"

	"github.com/stretchr/testify/assert"
)

var _ = embed.FS{} // just so "embed" can be imported

// Real mainnet ids, so the token's address checks (sdk.VerifyAddress) accept
// "contract:<id>" exactly as they will on mainnet.
const ContractID = "vsc1BpkPNtC1pBLhxtNn4uE3QkLhudoyzAiXUi"
const ownerAddress = "hive:tibfox"
const defaultTimestamp = "2025-09-03T00:00:00"

//go:embed artifacts/main.wasm
var ContractWasm []byte

// TestMain makes the libp2p test config bind a random port. The upstream
// default (10720) collides with anything already listening on the host.
func TestMain(m *testing.M) {
	if err := os.MkdirAll("data/config", 0755); err != nil {
		panic(fmt.Sprintf("failed to create data/config: %v", err))
	}
	cfg := []byte(`{"Port":0,"ServerMode":false,"AllowPrivate":false,"Bootnodes":[],"AnnounceAddrs":[]}`)
	if err := os.WriteFile("data/config/p2pConfig.json", cfg, 0644); err != nil {
		panic(fmt.Sprintf("failed to write p2pConfig.json: %v", err))
	}
	os.Exit(m.Run())
}

// CallResult is the subset of a call result the tests look at. On failure
// Ret carries the error message, like the older test_utils did.
type CallResult struct {
	Success bool
	Ret     string
	RcUsed  int64
	GasUsed uint
}

// Setup an Instance of a test
func SetupContractTest() *test_utils.ContractTest {
	CleanBadgerDB()
	ct := test_utils.NewContractTest()
	ct.RegisterContract(ContractID, ownerAddress, ContractWasm)
	ct.Deposit("hive:alice", 200000, ledgerDb.AssetHive)
	ct.Deposit("hive:bob", 200000, ledgerDb.AssetHive)
	ct.Deposit("hive:charlie", 200000, ledgerDb.AssetHive)
	ct.Deposit("hive:dave", 200000, ledgerDb.AssetHive)
	ct.Deposit("hive:eve", 200000, ledgerDb.AssetHive)
	ct.Deposit("hive:creator", 200000, ledgerDb.AssetHive)
	ct.Deposit("hive:alice", 200000, ledgerDb.AssetHbd)
	ct.Deposit("hive:bob", 200000, ledgerDb.AssetHbd)
	ct.Deposit("hive:charlie", 200000, ledgerDb.AssetHbd)
	ct.Deposit("hive:creator", 200000, ledgerDb.AssetHbd)
	return &ct
}

// SetupContractTestLargeScale sets up a test with 1000 users with balance
func SetupContractTestLargeScale() *test_utils.ContractTest {
	CleanBadgerDB()
	ct := test_utils.NewContractTest()
	ct.RegisterContract(ContractID, ownerAddress, ContractWasm)
	ct.Deposit("hive:creator", 200000, ledgerDb.AssetHive)

	// Create 1000 users with balance
	for i := 0; i < 1000; i++ {
		userName := "hive:user" + strconv.Itoa(i)
		ct.Deposit(userName, 200000, ledgerDb.AssetHive)
	}

	return &ct
}

// clean the db for multiple (sequential) tests
func CleanBadgerDB() {
	err := os.RemoveAll("data/badger")
	if err != nil {
		panic("failed to remove data/badger")
	}
}

// CallContract executes a contract action and asserts basic success
func CallContract(t *testing.T, ct *test_utils.ContractTest, action string, payload json.RawMessage, intents []contracts.Intent, authUser string, expectedResult bool, maxGas uint) (CallResult, uint, map[string][]string) {
	return callContractWithTimestamp(t, ct, action, payload, intents, authUser, expectedResult, maxGas, defaultTimestamp)
}

// CallContractAt executes a call but lets tests override the timestamp for expiry checks.
func CallContractAt(t *testing.T, ct *test_utils.ContractTest, action string, payload json.RawMessage, intents []contracts.Intent, authUser string, expectedResult bool, maxGas uint, timestamp string) (CallResult, uint, map[string][]string) {
	if timestamp == "" {
		timestamp = defaultTimestamp
	}
	return callContractWithTimestamp(t, ct, action, payload, intents, authUser, expectedResult, maxGas, timestamp)
}

// callContractWithTimestamp performs the real invocation, logging gas usage and asserting outcome.
func callContractWithTimestamp(t *testing.T, ct *test_utils.ContractTest, action string, payload json.RawMessage, intents []contracts.Intent, authUser string, expectedResult bool, maxGas uint, timestamp string) (CallResult, uint, map[string][]string) {
	return callRaw(t, ct, CallSpec{
		ContractId: ContractID,
		Action:     action,
		Payload:    payload,
		Intents:    intents,
		ActiveAuth: authUser,
		Timestamp:  timestamp,
	}, expectedResult, maxGas)
}

// CallSpec describes one top-level contract call.
type CallSpec struct {
	ContractId  string
	Action      string
	Payload     json.RawMessage
	Intents     []contracts.Intent
	ActiveAuth  string // signer with the active key (required_auths)
	PostingAuth string // signer with the posting key only (required_posting_auths)
	Timestamp   string
}

var txCounter int

// callRaw runs a call as either an active-key or a posting-key signer.
func callRaw(t *testing.T, ct *test_utils.ContractTest, spec CallSpec, expectedResult bool, maxGas uint) (CallResult, uint, map[string][]string) {
	if spec.Timestamp == "" {
		spec.Timestamp = defaultTimestamp
	}
	if spec.ContractId == "" {
		spec.ContractId = ContractID
	}
	required := []string{}
	posting := []string{}
	caller := spec.ActiveAuth
	if spec.ActiveAuth != "" {
		required = []string{spec.ActiveAuth}
	} else {
		posting = []string{spec.PostingAuth}
		caller = spec.PostingAuth
	}
	txCounter++
	fmt.Println(spec.Action)
	res := ct.Call(stateEngine.TxVscCallContract{
		Caller: caller,
		Self: stateEngine.TxSelf{
			TxId:                 fmt.Sprintf("%s-tx-%d", spec.Action, txCounter),
			BlockId:              "block1",
			Index:                0,
			OpIndex:              0,
			Timestamp:            spec.Timestamp,
			RequiredAuths:        required,
			RequiredPostingAuths: posting,
		},
		ContractId: spec.ContractId,
		Action:     spec.Action,
		Payload:    spec.Payload,
		RcLimit:    100000,
		Intents:    spec.Intents,
	})

	logs := map[string][]string{}
	for k, v := range res.Logs {
		logs[k] = append(logs[k], v.Logs...)
	}
	out := CallResult{Success: res.Success, Ret: res.Ret, RcUsed: res.RcUsed, GasUsed: res.GasUsed}
	if !res.Success {
		out.Ret = res.ErrMsg
		fmt.Println(res.Err, res.ErrMsg)
	}

	PrintLogs(logs)
	fmt.Printf("return msg: %s\n", out.Ret)
	fmt.Printf("gas used: %d\n", res.GasUsed)
	fmt.Printf("gas max : %d\n", maxGas)
	fmt.Printf("RC used : %d\n", res.RcUsed)

	assert.LessOrEqual(t, res.GasUsed, maxGas, fmt.Sprintf("Gas %d exceeded limit %d", res.GasUsed, maxGas))

	if expectedResult {
		assert.True(t, res.Success, "Contract action "+spec.Action+" failed with "+out.Ret)
	} else {
		assert.False(t, res.Success, "Contract action "+spec.Action+" did not fail (as expected)")
	}
	return out, res.GasUsed, logs
}

// PrintLogs prints all logs from a contract call
func PrintLogs(logs map[string][]string) {
	for key, values := range logs {
		for _, v := range values {
			fmt.Printf("[%s] %s\n", key, v)
		}
	}
}

// PayloadString wraps a Go string into JSON the contract expects.
func PayloadString(val string) json.RawMessage {
	return json.RawMessage([]byte(strconv.Quote(val)))
}

// PayloadUint64 converts an id to its ASCII digits for wasm call payloads.
func PayloadUint64(val uint64) json.RawMessage {
	return json.RawMessage([]byte(strconv.FormatUint(val, 10)))
}

// transferIntent creates a transfer.allow intent
func transferIntent(amount string) []contracts.Intent {
	return []contracts.Intent{
		{
			Type: "transfer.allow",
			Args: map[string]string{
				"limit": amount,
				"token": "hive",
			},
		},
	}
}
