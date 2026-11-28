# Okinoko Offergate

Subscription management contract for the VSC network. Service providers can publish one-time or recurring offers, users can prepay subscription balances, and providers can collect interval charges on schedule.

**Decentralized and transparent**: all offer terms, payments, and subscription state changes are recorded on-chain and can be verified or indexed by anyone.

---

## Table of Contents

- [Quick Usability Examples](#quick-usability-examples)
- [What Is Okinoko Offergate?](#what-is-okinoko-offergate)
- [How It Works](#how-it-works)
  - [Creating an Offer](#creating-an-offer)
  - [Paying for an Offer](#paying-for-an-offer)
  - [Topping Up a Subscription](#topping-up-a-subscription)
  - [Canceling a Subscription](#canceling-a-subscription)
  - [Collecting Subscriptions](#collecting-subscriptions)
  - [Paying with Custom Tokens (3SP)](#paying-with-custom-tokens-3sp)
  - [Token Whitelist (Owner)](#token-whitelist-owner)
  - [Closing and Reopening Offers](#closing-and-reopening-offers)
  - [Admin Actions](#admin-actions)
  - [Querying State](#querying-state)
- [Subscription Intervals](#subscription-intervals)
- [Design Decisions](#design-decisions)
- [Events Reference](#events-reference)
- [Contract Parameters Quick Reference](#contract-parameters-quick-reference)
- [Full Examples](#full-examples)

---

## Quick Usability Examples

**One-time service**
```
create_offer "Setup Help|one_time|25.000|hbd|One-time onboarding session"
pay_offer "1"                     # with a transfer.allow intent for 25.000 hbd
```

**Subscription membership**
```
create_offer "Creator Club|subscription|monthly=3.000,yearly=30.000|hive|Monthly supporter membership"
pay_offer "1|monthly"             # with a transfer.allow intent for 3.000+ hive
collect_subscriptions "1"         # anyone can run this after each interval (pays the provider)
cancel_subscription "1"           # refunds unused prepaid balance
```

**Paid in a custom token (3SP, decimals 0)**
```
create_offer "Channel Members|subscription|monthly=500,yearly=5000|token:vsc1BjSH1ed6mATyc9gCeJSuHW9PERd2x1Bv7p|Members of my channel"
# on the TOKEN contract first:
approve {"spender":"contract:<subsContractId>","amount":"500"}
# then on this contract, same payload as for HBD/HIVE, no intent needed:
pay_offer "1|monthly"
```

**Query state**
```
get_offer "1"
get_subscription "1"              # own subscription
get_subscription "1|hive:alice"   # any subscriber
get_offer_count                   # total offers created
```

---

## What Is Okinoko Offergate?

Okinoko Offergate lets service providers manage paid offers on-chain:

- **One-time offers** with an exact fixed price.
- **Subscription offers** with one or more intervals: daily, monthly, quarterly, semi-annual, yearly.
- **Prepaid balances** for subscriptions, charged per interval when due.

Payments support **HIVE**, **HBD** and whitelisted **custom tokens** (`token:<contractId>`, 3SP first).

---

## How It Works

### Creating an Offer

Providers call `create_offer` with a pipe-delimited payload:

```
create_offer "name|type|pricing|asset|description"
```

**Fields:**

| Field | Rules |
|-------|-------|
| **name** | 1-100 characters. No control characters (newlines, tabs, etc.). |
| **type** | `one_time` (aliases: `onetime`, `one-time`) or `subscription` (alias: `sub`). |
| **pricing** | One-time: single price (e.g., `25.000`). Subscription: comma-separated `interval=price` entries (e.g., `monthly=5.000,yearly=50.000`). Minimum price is `0.001`. |
| **asset** | `hive` or `hbd` (case-insensitive), or `token:<contractId>` for a whitelisted token (the contract id is case sensitive). Token prices must fit the token's decimals: a decimals-0 token like 3SP takes whole units only (`500`, not `500.5`). |
| **description** | 1-500 characters. No control characters. |

Each offer gets an auto-incrementing ID starting at 1. The creating address becomes the **provider** and is the only address authorized for management actions.

After creation, providers may:
- Change the description (only while the offer is **active**; closed offers are immutable)
- Close the offer (blocks new payments)
- Reopen a closed offer
- Create additional offers

### Paying for an Offer

Users call `pay_offer` with a `transfer.allow` intent matching the offer's asset (HIVE/HBD). Token offers work differently, see [Paying with Custom Tokens](#paying-with-custom-tokens-3sp).

**One-time offers:**
- Payment must match the offer price **exactly** (no overpay, no underpay).
- Funds transfer to the provider immediately.
- Multiple users can pay for the same one-time offer (each is a separate purchase).

**Subscription offers:**
- User specifies the interval: `pay_offer "offerID|monthly"`.
- Payment must be **at least** the interval price.
- The first interval is charged immediately to the provider.
- Any remainder is stored as a **prepaid balance**.
- The subscriber index is recorded; re-subscribing later uses the same slot.

**Restrictions:**
- The offer must be **active** (not closed). All payments on closed offers are rejected.
- The provider **cannot** pay for their own offer (prevents metric gaming).
- Only **one** `transfer.allow` intent per asset is allowed per transaction. Duplicates cause an abort.
- The intent asset must match the offer's asset.

### Topping Up a Subscription

Active subscribers can add more prepaid balance by calling `pay_offer` again with the same interval. Any amount above 0 is accepted (even below the interval price). The `ost` (topped up) event is emitted.

**Cannot change interval while active.** To switch intervals, first cancel, then re-subscribe with the new interval.

### Canceling a Subscription

Users call `cancel_subscription` at any time:

- Only **active** subscriptions can be canceled. Already-inactive subscriptions are rejected.
- The current interval is **not** refunded (already paid to provider).
- Any remaining **prepaid balance** is refunded to the subscriber.
- The subscription becomes inactive but can be reactivated later via `pay_offer`.

### Reactivating a Subscription

When an inactive subscriber calls `pay_offer`:

- Their existing prepaid balance (if any, e.g., from partial collection) is combined with the new payment.
- The total must be at least the interval price.
- The first interval is charged, and the subscription is reactivated.
- The interval can be changed during reactivation.
- The `osr` (reactivated) event is emitted.

### Collecting Subscriptions

Anyone can call `collect_subscriptions` periodically to charge subscribers (for example a keeper service collecting for many creators). Payouts only ever go to the offer's provider and only for intervals that are due:

```
collect_subscriptions "offerID"               # collect all
collect_subscriptions "offerID|offset|limit"  # paged collection
```

**How collection works:**

1. Iterates over subscribers (or a page of them).
2. Skips inactive subscribers and those whose next billing date hasn't arrived.
3. For each due subscriber:
   - Charges as many overdue intervals as the prepaid balance allows (catch-up).
   - Each charge emits an `ocb` event. HIVE/HBD: each charge is a `HiveTransfer` to the provider. Tokens: all charges of the call are paid to the provider in ONE token `transfer` at the end, after all state is saved.
   - If the balance is insufficient for the next interval, the subscriber is marked **inactive** and an `oi` event is emitted.
4. A summary `ocs` event is always emitted with the total collected count.

**Paging:**
- `offset` is 1-based (subscriber index). Must be >= 1.
- `limit` must be >= 1.
- Without paging, all subscribers are processed.
- For offers with many subscribers, use paging to stay within gas limits.

**Authorization:** None. Any account can call `collect_subscriptions`; the caller never receives anything.

### Paying with Custom Tokens (3SP)

An offer whose asset is `token:<contractId>` is paid in that token. The token must be on the owner-managed whitelist (see below). The flow uses the token's allowance, not intents:

1. The payer calls the **token** contract: `approve {"spender":"contract:<subsContractId>","amount":"<n>"}` (base units; for 3SP `500` is 500 points).
2. The payer calls `pay_offer` on this contract with the usual payload (`offerID` or `offerID|interval`).
3. This contract pulls the payment with the token's `transferFrom`.

**What is paid:**
- One-time: the offer price, pulled straight from the payer to the provider.
- Subscription start or reactivation: one interval price, charged straight to the provider.
- Top-up of an active subscription: one interval price, pulled into this contract as prepaid balance.
- To prepay more than one interval, add a `transfer.allow` intent with `"token":"token:<contractId>"` and the amount as `limit` (same rules as for HIVE/HBD: one-time must match exactly, subscriptions at least one interval). Everything above the first interval is held by this contract as prepaid balance. Note: a `transfer.allow` intent makes the transaction need the active key; without it a token payment can be signed with the **posting** key.

**Where the tokens go:**
- Prepaid balances are held by this contract (`contract:<subsContractId>`) and paid out with the token's `transfer`: to the provider on `collect_subscriptions`, back to the subscriber on `cancel_subscription` and `admin_refund_subscription`.
- Nothing is burned.

**Who pays:** token payments are pulled from, and refunds are sent to, the address that called this contract directly (`msg.caller`). For a normal transaction that is the signer. For a call coming from another contract it is that contract, so no contract can spend a user's allowance to this contract on the user's behalf. Token subscriptions are keyed by that address too.

**Posting authority:** the token's `approve`/`transferFrom` and this contract's `pay_offer` only look at the caller, so a token payment can be signed with the posting key (Magi uses the first `required_posting_auths` account as the caller). HIVE/HBD payments still need the active key (`transfer.allow` + draw).

**Safety:**
- All subscription state is written before any token call, and a failing token call (missing or too small allowance, empty balance, paused token) aborts and reverts the whole transaction, including any token movement that already happened in it.
- A paused token also blocks `collect_subscriptions`, `cancel_subscription` and refunds of that token's offers until it is unpaused; nothing is lost, the calls simply revert.
- Amounts are stored like HIVE/HBD amounts (3 decimals) and converted to the token's base units (`amount * 10^decimals / 1000`). Prices or intent limits the token cannot represent exactly abort.

### Token Whitelist (Owner)

Only the contract owner (`contract.owner`), signing with the **active** key, manages which tokens are accepted:

```
add_token "vsc1BjSH1ed6mATyc9gCeJSuHW9PERd2x1Bv7p"      # also accepts "token:<id>"
remove_token "vsc1BjSH1ed6mATyc9gCeJSuHW9PERd2x1Bv7p"
get_tokens                                              # -> token:vsc1BjSH1ed6mATyc9gCeJSuHW9PERd2x1Bv7p=0
```

- `add_token` calls the token's `getInfo` and stores its decimals (0 to 18). It aborts if the contract is not a token or is already whitelisted. Re-adding a removed token is allowed if its decimals did not change.
- `remove_token` stops **new** offers and **new** payments (including top-ups and reactivations) in that token. Existing subscriptions keep working: they can still be collected, canceled and refunded.
- `get_tokens` lists the currently accepted tokens as `token:<id>=<decimals>` CSV (empty when none).

### Closing and Reopening Offers

**Closing** (`close_offer`):
- Only the provider can close.
- Closed offers reject **all** new payments: new subscriptions, top-ups, and reactivations.
- Closed offers also reject description changes (fully immutable while closed).
- Existing active subscriptions remain collectible from their prepaid balance.
- Cannot close an already-closed offer.

**Reopening** (`reopen_offer`):
- Only the provider can reopen.
- Returns the offer to active state.
- New subscribers can subscribe again.
- Cannot reopen an already-active offer.

### Admin Actions

**Admin Disable** (`admin_disable_subscription`):
- Provider marks a subscriber as inactive.
- Only works on **active** subscriptions. Already-inactive subscriptions are rejected.
- The subscriber's prepaid balance is **preserved** (not refunded).
- Emits `oad` event with the remaining balance.

**Admin Refund** (`admin_refund_subscription`):
- Provider refunds a subscriber's entire prepaid balance and marks them inactive.
- Cannot be called on a subscriber that is already inactive **and** has zero balance (prevents duplicate events).
- Can be called on an active subscriber (disables + refunds in one step).
- Can be called on an inactive subscriber that still has balance (just refunds).
- Emits `or` event.

### Querying State

Three read-only getter functions are available:

**`get_offer "offerID"`**: Returns full offer details:
```
id:1|provider:hive:creator|name:Pro Plan|type:subscription|state:active|asset:hive|one_time:0.000|intervals:monthly=5.000,yearly=50.000|description:Full access|subscribers:3|active_subscribers:2|created_at:1725321600
```

**`get_subscription "offerID"` or `"offerID|subscriber"`**: Returns subscription status:
```
subscriber:hive:alice|interval:monthly|next:1727913600|balance:7.000|active:true
```
Omitting the subscriber address queries the caller's own subscription.

**`get_offer_count`**: Returns the total number of offers created (as a plain number).

---

## Build and Test

```
./build.sh                       # TinyGo 0.39.0 in Docker -> artifacts/main.wasm (+ test/artifacts/main.wasm)
./scripts/build-test-wasms.sh    # test-only wasm: the old contract (upgrade test) and the 3SP token
./test.sh                        # all of the above, then go test in the WasmEdge 0.13.4 image (3 CPUs)
```

The tests run on the Magi node's `test_utils` with the real 3SP token wasm registered as a second contract, including an upgrade test that replaces the old code under the same contract id and checks the old state still works. The token wasm is not in this repo: `scripts/build-test-wasms.sh` builds it from the 3SP token repo (`TOKEN_REPO`, `TOKEN_COMMIT`), which needs read access to that repo.

---

## Subscription Intervals

| Interval | Duration | Keyword |
|----------|----------|---------|
| Daily | 1 day (86,400 seconds) | `daily` |
| Monthly | 30 days (2,592,000 seconds) | `monthly` |
| Quarterly | 90 days (7,776,000 seconds) | `quarterly` |
| Semi-Annual | 180 days (15,552,000 seconds) | `semi_annual` |
| Yearly | 365 days (31,536,000 seconds) | `yearly` |

---

## Design Decisions

### Immutable Pricing

Offer pricing **cannot be changed** after creation. This is intentional to protect subscribers: a subscriber always pays the price they originally agreed to. Providers cannot retroactively increase prices on existing subscribers.

If a provider needs different pricing, they must create a new offer. Existing subscribers on the old offer are unaffected.

### Closed Offers Reject All Payments

When an offer is closed, **all** payment actions are rejected, including top-ups and reactivations from existing subscribers. This gives providers a clean way to fully sunset an offer. The provider can still collect from remaining prepaid balances via `collect_subscriptions`.

If the provider changes their mind, they can `reopen_offer` to accept payments again.

### One Intent Per Asset

Each transaction can include at most **one** `transfer.allow` intent per asset type. Sending two intents for the same asset (e.g., two `hive` intents) causes an abort. This eliminates ambiguity about which limit applies.

### Subscriber Indices Are 1-Based

Subscriber slots are numbered starting at 1. When using paged collection, `offset` must be >= 1. A subscriber's slot is permanent: canceling and re-subscribing reuses the same slot.

### Control Character Validation

Offer names and descriptions cannot contain control characters (bytes < 0x20 or 0x7F). This prevents event log injection since events are line-delimited and parsed by `key:value` pairs separated by `|`.

---

## Events Reference

All actions emit log events that can be indexed off-chain. Events use a `prefix|key:value|key:value` format.

### Offer Created (`oc`)
Emitted when a new offer is created.
```
oc|id:<id>|provider:<provider>|name:<name>|type:<type>|asset:<asset>|one_time:<price>|intervals:<csv>|created_at:<unix>
```

### Offer Description Changed (`od`)
Emitted on offer creation and when description is updated.
```
od|id:<id>|description:<description>
```

### Offer Closed (`ol`)
```
ol|id:<id>|state:closed
```

### Offer Reopened (`oo`)
```
oo|id:<id>|state:active
```

### One-Time Offer Paid (`op`)
Includes both buyer and provider for self-contained indexing.
```
op|id:<id>|buyer:<address>|provider:<address>|amount:<amount>|asset:<asset>
```

### Subscription Started (`os`)
Emitted only for **new** subscribers (first time subscribing to an offer).
- `paid`: the total payment sent by the user (includes the first interval charge)
- `balance`: remaining prepaid balance after the first interval was charged
```
os|id:<id>|subscriber:<address>|interval:<interval>|paid:<amount>|balance:<amount>|next:<unix>|asset:<asset>
```

### Subscription Topped Up (`ost`)
Emitted when an **active** subscriber adds more prepaid balance.
- `paid`: the top-up amount added to the balance (no interval charge occurs)
- `balance`: total prepaid balance after the top-up
```
ost|id:<id>|subscriber:<address>|interval:<interval>|paid:<amount>|balance:<amount>|next:<unix>|asset:<asset>
```

### Subscription Reactivated (`osr`)
Emitted when an **inactive** subscriber re-subscribes.
- `paid`: the new payment sent (does **not** include any leftover balance from before)
- `balance`: remaining prepaid balance after the reactivation interval was charged (may include leftover from prior inactivity)
```
osr|id:<id>|subscriber:<address>|interval:<interval>|paid:<amount>|balance:<amount>|next:<unix>|asset:<asset>
```

### Subscription Canceled (`ox`)
```
ox|id:<id>|subscriber:<address>|refund:<amount>|asset:<asset>
```

### Subscription Collected (`ocb`)
Emitted **per interval charged** during collection. If 3 overdue intervals are caught up, 3 events are emitted.
```
ocb|id:<id>|subscriber:<address>|amount:<amount>|balance:<amount>|next:<unix>|asset:<asset>
```

### Subscription Inactive (`oi`)
Emitted when a subscriber is marked inactive due to insufficient balance during collection. Includes remaining balance.
```
oi|id:<id>|subscriber:<address>|balance:<amount>|state:inactive
```

### Collect Summary (`ocs`)
Emitted after **every** `collect_subscriptions` call, even if nothing was collected. Useful for indexers to confirm the call executed.
```
ocs|id:<id>|collected:<count>|processed:<count>|deactivated:<count>
```
- `collected`: total number of interval charges made across all subscribers.
- `processed`: number of subscribers that had at least one overdue interval.
- `deactivated`: number of subscribers that went inactive due to insufficient balance.

### Admin Disabled (`oad`)
Includes remaining balance for indexer awareness.
```
oad|id:<id>|provider:<address>|subscriber:<address>|balance:<amount>|state:inactive
```

### Admin Refunded (`or`)
```
or|id:<id>|provider:<address>|subscriber:<address>|was_active:<bool>|refund:<amount>|asset:<asset>
```

### Token Added (`ta`) / Token Removed (`tr`)
Emitted by the owner's whitelist changes.
```
ta|id:<contractId>|asset:token:<contractId>|decimals:<n>
tr|id:<contractId>|asset:token:<contractId>
```

All other events keep their shape for token offers: `asset` carries `token:<contractId>` and amounts are written with 3 decimals like HIVE/HBD (`500.000` for 500 3SP).

---

## Contract Parameters Quick Reference

| Action | Function | Format | Example |
|--------|----------|--------|---------|
| Create Offer | `create_offer` | `name\|type\|pricing\|asset\|description` | `Pro Plan\|subscription\|monthly=5.000,yearly=50.000\|hive\|Access to pro features` |
| Change Description | `change_offer_description` | `offerID\|description` | `1\|Updated offer details` |
| Close Offer | `close_offer` | `offerID` | `1` |
| Reopen Offer | `reopen_offer` | `offerID` | `1` |
| Pay Offer | `pay_offer` | `offerID` or `offerID\|interval` | `1\|monthly` |
| Cancel Subscription | `cancel_subscription` | `offerID` | `1` |
| Admin Disable | `admin_disable_subscription` | `offerID\|subscriber` | `1\|hive:alice` |
| Admin Refund | `admin_refund_subscription` | `offerID\|subscriber` | `1\|hive:alice` |
| Collect Subscriptions | `collect_subscriptions` | `offerID` or `offerID\|offset\|limit` | `1` or `1\|1\|100` |
| Get Offer | `get_offer` | `offerID` | `1` |
| Get Subscription | `get_subscription` | `offerID` or `offerID\|subscriber` | `1` or `1\|hive:alice` |
| Get Offer Count | `get_offer_count` | *(none)* | *(none)* |
| Add Token (owner) | `add_token` | `contractId` | `vsc1BjSH1ed6mATyc9gCeJSuHW9PERd2x1Bv7p` |
| Remove Token (owner) | `remove_token` | `contractId` | `vsc1BjSH1ed6mATyc9gCeJSuHW9PERd2x1Bv7p` |
| Get Tokens | `get_tokens` | *(none)* | *(none)* |

**Pricing rules:**
- One-time: `pricing` is a single value (e.g., `5.000`). Minimum `0.001`.
- Subscription: `pricing` is `interval=price` CSV (e.g., `daily=0.500,monthly=5.000,quarterly=12.000,semi_annual=22.000,yearly=40.000`). Minimum `0.001` per interval.
- Pricing is **immutable** after offer creation to protect subscribers from unexpected changes.

**Asset rules:**
- `asset` must be `hive` or `hbd` (case-insensitive, stored lowercase), or `token:<contractId>` of a whitelisted token (prefix case-insensitive, contract id kept as written).
- Token prices must fit the token's decimals (whole numbers for decimals-0 tokens like 3SP).

**Intent requirement:**
- HIVE/HBD: `pay_offer` requires a `transfer.allow` intent with the matching asset. Only one intent per asset allowed per transaction.
- Tokens: no intent needed (pays one interval or the one-time price); an optional `transfer.allow` intent with `token:<contractId>` sets a larger prepay amount. The payer must `approve` this contract on the token first.

**Paging rules (collect_subscriptions):**
- `offset`: 1-based subscriber index, must be >= 1.
- `limit`: must be >= 1.
- Both are optional. Without them, all subscribers are processed.

---

## Full Examples

### One-Time Offer Lifecycle
```
# Provider creates offer
create_offer "Workshop Access|one_time|50.000|hive|Live workshop session"

# User pays (with transfer.allow intent for 50.000 hive)
pay_offer "1"

# Anyone can query the offer
get_offer "1"
```

### Subscription Lifecycle
```
# Provider creates multi-interval offer
create_offer "Creator Club|subscription|monthly=3.000,quarterly=8.000,yearly=30.000|hive|Supporter membership"

# User subscribes monthly with prepaid balance
pay_offer "1|monthly"    # intent for 12.000 hive -> 3.000 charged, 9.000 prepaid

# User tops up later
pay_offer "1|monthly"    # intent for 5.000 hive -> added to prepaid

# Provider collects after 31 days
collect_subscriptions "1"

# User checks their subscription
get_subscription "1"

# User cancels (refunds prepaid balance)
cancel_subscription "1"

# User re-subscribes with different interval
pay_offer "1|yearly"     # intent for 30.000 hive
```

### Paged Collection for Large Offers
```
# Collect subscribers 1-100
collect_subscriptions "1|1|100"

# Collect subscribers 101-200
collect_subscriptions "1|101|100"

# Collect subscribers 201+
collect_subscriptions "1|201|100"
```

### Provider Management
```
# Update description
change_offer_description "1|New and improved description"

# Close offer (no new subscribers)
close_offer "1"

# Reopen offer
reopen_offer "1"

# Disable a problematic subscriber (preserves their balance)
admin_disable_subscription "1|hive:baduser"

# Refund a subscriber (returns balance, marks inactive)
admin_refund_subscription "1|hive:leavinguser"
```

### Querying
```
# Get offer details
get_offer "1"
# -> id:1|provider:hive:creator|name:Creator Club|type:subscription|state:active|...

# Get own subscription
get_subscription "1"
# -> subscriber:hive:alice|interval:monthly|next:1727913600|balance:7.000|active:true

# Get any subscriber's status
get_subscription "1|hive:bob"

# Get total offers
get_offer_count
# -> 3
```
