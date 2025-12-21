package contract_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"vsc-node/modules/db/vsc/contracts"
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

func TestCreateOfferOneTimeAndPay(t *testing.T) {
	ct := SetupContractTest()

	createPayload := "Setup Help|one_time|25.000|hive|One-time onboarding session"
	result, _, logs := CallContract(
		t, ct,
		"create_offer",
		PayloadString(createPayload),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
	)

	assert.True(t, result.Success)
	assert.Contains(t, result.Ret, "offer created with ID: 1")
	assert.True(t, hasLogContaining(logs, "oc|id:1"))
	assert.True(t, hasLogContaining(logs, "od|id:1"))

	payResult, _, payLogs := CallContract(
		t, ct,
		"pay_offer",
		PayloadString("1"),
		transferIntent("25.000"),
		"hive:alice",
		true,
		uint(700_000_000),
	)

	assert.True(t, payResult.Success)
	assert.Contains(t, payResult.Ret, "offer paid")
	assert.True(t, hasLogContaining(payLogs, "op|id:1|buyer:hive:alice"))
}

func TestOneTimePayRequiresExact(t *testing.T) {
	ct := SetupContractTest()

	CallContract(
		t, ct,
		"create_offer",
		PayloadString("Audit|one_time|10.000|hbd|One-time audit"),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
	)

	result, _, _ := CallContract(
		t, ct,
		"pay_offer",
		PayloadString("1"),
		[]contracts.Intent{
			{
				Type: "transfer.allow",
				Args: map[string]string{
					"limit": "9.000",
					"token": "hbd",
				},
			},
		},
		"hive:alice",
		false,
		uint(700_000_000),
	)

	assert.Contains(t, result.Ret, "one-time payment must match offer price exactly")
}

func TestSubscriptionCollectsAndInactivates(t *testing.T) {
	ct := SetupContractTest()

	CallContract(
		t, ct,
		"create_offer",
		PayloadString("Creator Club|subscription|monthly=5.000|hive|Monthly membership"),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
	)

	CallContract(
		t, ct,
		"pay_offer",
		PayloadString("1|monthly"),
		transferIntent("15.000"),
		"hive:alice",
		true,
		uint(700_000_000),
	)

	CallContract(
		t, ct,
		"pay_offer",
		PayloadString("1|monthly"),
		transferIntent("5.000"),
		"hive:bob",
		true,
		uint(700_000_000),
	)

	earlyResult, _, _ := CallContractAt(
		t, ct,
		"collect_subscriptions",
		PayloadString("1"),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
		addDaysTimestamp(10),
	)
	assert.Contains(t, earlyResult.Ret, "subscriptions collected")

	lateResult, _, logs := CallContractAt(
		t, ct,
		"collect_subscriptions",
		PayloadString("1"),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
		addDaysTimestamp(31),
	)

	assert.Contains(t, lateResult.Ret, "subscriptions collected")

	collectLogs := findLogsWithPrefix(logs, "ocb|")
	assert.True(t, len(collectLogs) > 0, "expected subscription collected event")
	assert.True(t, hasLogContaining(logs, "oi|id:1|subscriber:hive:bob"))
}

func TestCancelSubscriptionRefundsBalance(t *testing.T) {
	ct := SetupContractTest()

	CallContract(
		t, ct,
		"create_offer",
		PayloadString("Pro Tier|subscription|monthly=5.000|hive|Pro subscription"),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
	)

	CallContract(
		t, ct,
		"pay_offer",
		PayloadString("1|monthly"),
		transferIntent("12.000"),
		"hive:alice",
		true,
		uint(700_000_000),
	)

	result, _, logs := CallContract(
		t, ct,
		"cancel_subscription",
		PayloadString("1"),
		nil,
		"hive:alice",
		true,
		uint(700_000_000),
	)

	assert.Contains(t, result.Ret, "subscription canceled")
	assert.True(t, hasLogContaining(logs, "ox|id:1|subscriber:hive:alice|refund:7.000"))
}

func TestCloseOfferBlocksNewSubscriber(t *testing.T) {
	ct := SetupContractTest()

	CallContract(
		t, ct,
		"create_offer",
		PayloadString("Studio Access|subscription|monthly=8.000|hive|Membership"),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
	)

	CallContract(
		t, ct,
		"close_offer",
		PayloadString("1"),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
	)

	result, _, _ := CallContract(
		t, ct,
		"pay_offer",
		PayloadString("1|monthly"),
		transferIntent("8.000"),
		"hive:bob",
		false,
		uint(700_000_000),
	)

	assert.Contains(t, result.Ret, "offer is closed")
}

func TestChangeOfferDescriptionAuth(t *testing.T) {
	ct := SetupContractTest()

	CallContract(
		t, ct,
		"create_offer",
		PayloadString("Note Pack|one_time|3.000|hive|Downloadable pack"),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
	)

	failResult, _, _ := CallContract(
		t, ct,
		"change_offer_description",
		PayloadString("1|Updated"),
		nil,
		"hive:bob",
		false,
		uint(700_000_000),
	)
	assert.Contains(t, failResult.Ret, "only offer provider can change description")

	okResult, _, logs := CallContract(
		t, ct,
		"change_offer_description",
		PayloadString("1|Updated"),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
	)

	assert.Contains(t, okResult.Ret, "offer description updated")
	assert.True(t, hasLogContaining(logs, "od|id:1|description:Updated"))
}

func TestSubscriptionTopUpSmallAmount(t *testing.T) {
	ct := SetupContractTest()

	CallContract(
		t, ct,
		"create_offer",
		PayloadString("Tips|subscription|monthly=5.000|hive|Support"),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
	)

	CallContract(
		t, ct,
		"pay_offer",
		PayloadString("1|monthly"),
		transferIntent("5.000"),
		"hive:alice",
		true,
		uint(700_000_000),
	)

	result, _, logs := CallContract(
		t, ct,
		"pay_offer",
		PayloadString("1|monthly"),
		transferIntent("0.500"),
		"hive:alice",
		true,
		uint(700_000_000),
	)

	assert.Contains(t, result.Ret, "subscription topped up")
	assert.True(t, hasLogContaining(logs, "os|id:1|subscriber:hive:alice"))
}

func TestCollectSubscriptionsCatchUp(t *testing.T) {
	ct := SetupContractTest()

	CallContract(
		t, ct,
		"create_offer",
		PayloadString("Catch Up|subscription|monthly=5.000|hive|Monthly"),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
	)

	CallContract(
		t, ct,
		"pay_offer",
		PayloadString("1|monthly"),
		transferIntent("20.000"),
		"hive:alice",
		true,
		uint(700_000_000),
	)

	_, _, logs := CallContractAt(
		t, ct,
		"collect_subscriptions",
		PayloadString("1"),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
		addDaysTimestamp(95),
	)

	collectLogs := findLogsWithPrefix(logs, "ocb|")
	assert.GreaterOrEqual(t, len(collectLogs), 3)
}

func TestReactivationUsesExistingBalance(t *testing.T) {
	ct := SetupContractTest()

	CallContract(
		t, ct,
		"create_offer",
		PayloadString("Reactivation|subscription|monthly=5.000|hive|Membership"),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
	)

	CallContract(
		t, ct,
		"pay_offer",
		PayloadString("1|monthly"),
		transferIntent("7.000"),
		"hive:alice",
		true,
		uint(700_000_000),
	)

	CallContractAt(
		t, ct,
		"collect_subscriptions",
		PayloadString("1"),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
		addDaysTimestamp(31),
	)

	result, _, _ := CallContract(
		t, ct,
		"pay_offer",
		PayloadString("1|monthly"),
		transferIntent("3.000"),
		"hive:alice",
		true,
		uint(700_000_000),
	)

	assert.Contains(t, result.Ret, "subscription reactivated")
}

func TestPayOfferZeroAmountFails(t *testing.T) {
	ct := SetupContractTest()

	CallContract(
		t, ct,
		"create_offer",
		PayloadString("Zero|subscription|monthly=5.000|hive|Zero check"),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
	)

	result, _, _ := CallContract(
		t, ct,
		"pay_offer",
		PayloadString("1|monthly"),
		transferIntent("0.000"),
		"hive:alice",
		false,
		uint(700_000_000),
	)

	assert.Contains(t, result.Ret, "payment amount must be greater than 0")
}

func TestAdminDisableAndRefund(t *testing.T) {
	ct := SetupContractTest()

	CallContract(
		t, ct,
		"create_offer",
		PayloadString("Admin|subscription|monthly=5.000|hive|Admin"),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
	)

	CallContract(
		t, ct,
		"pay_offer",
		PayloadString("1|monthly"),
		transferIntent("9.000"),
		"hive:alice",
		true,
		uint(700_000_000),
	)

	disableResult, _, disableLogs := CallContract(
		t, ct,
		"admin_disable_subscription",
		PayloadString("1|hive:alice"),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
	)

	assert.Contains(t, disableResult.Ret, "subscription disabled")
	assert.True(t, hasLogContaining(disableLogs, "oad|id:1|provider:hive:creator|subscriber:hive:alice"))

	refundResult, _, refundLogs := CallContract(
		t, ct,
		"admin_refund_subscription",
		PayloadString("1|hive:alice"),
		nil,
		"hive:creator",
		true,
		uint(700_000_000),
	)

	assert.Contains(t, refundResult.Ret, "subscription refunded")
	assert.True(t, hasLogContaining(refundLogs, "or|id:1|provider:hive:creator|subscriber:hive:alice"))
}
