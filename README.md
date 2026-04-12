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
collect_subscriptions "1"         # provider runs this after each interval
cancel_subscription "1"           # refunds unused prepaid balance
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

Payments support both **HIVE** and **HBD**.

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
| **asset** | `hive` or `hbd` (case-insensitive). |
| **description** | 1-500 characters. No control characters. |

Each offer gets an auto-incrementing ID starting at 1. The creating address becomes the **provider** and is the only address authorized for management actions.

After creation, providers may:
- Change the description (only while the offer is **active** — closed offers are immutable)
- Close the offer (blocks new payments)
- Reopen a closed offer
- Create additional offers

### Paying for an Offer

Users call `pay_offer` with a `transfer.allow` intent matching the offer's asset.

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

Providers call `collect_subscriptions` periodically to charge subscribers:

```
collect_subscriptions "offerID"               # collect all
collect_subscriptions "offerID|offset|limit"  # paged collection
```

**How collection works:**

1. Iterates over subscribers (or a page of them).
2. Skips inactive subscribers and those whose next billing date hasn't arrived.
3. For each due subscriber:
   - Charges as many overdue intervals as the prepaid balance allows (catch-up).
   - Each charge triggers a `HiveTransfer` to the provider and emits an `ocb` event.
   - If the balance is insufficient for the next interval, the subscriber is marked **inactive** and an `oi` event is emitted.
4. A summary `ocs` event is always emitted with the total collected count.

**Paging:**
- `offset` is 1-based (subscriber index). Must be >= 1.
- `limit` must be >= 1.
- Without paging, all subscribers are processed.
- For offers with many subscribers, use paging to stay within gas limits.

**Authorization:** Only the offer provider can call `collect_subscriptions`.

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

**`get_offer "offerID"`** — Returns full offer details:
```
id:1|provider:hive:creator|name:Pro Plan|type:subscription|state:active|asset:hive|one_time:0.000|intervals:monthly=5.000,yearly=50.000|description:Full access|subscribers:3|active_subscribers:2|created_at:1725321600
```

**`get_subscription "offerID"` or `"offerID|subscriber"`** — Returns subscription status:
```
subscriber:hive:alice|interval:monthly|next:1727913600|balance:7.000|active:true
```
Omitting the subscriber address queries the caller's own subscription.

**`get_offer_count`** — Returns the total number of offers created (as a plain number).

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

When an offer is closed, **all** payment actions are rejected — including top-ups and reactivations from existing subscribers. This gives providers a clean way to fully sunset an offer. The provider can still collect from remaining prepaid balances via `collect_subscriptions`.

If the provider changes their mind, they can `reopen_offer` to accept payments again.

### One Intent Per Asset

Each transaction can include at most **one** `transfer.allow` intent per asset type. Sending two intents for the same asset (e.g., two `hive` intents) causes an abort. This eliminates ambiguity about which limit applies.

### Subscriber Indices Are 1-Based

Subscriber slots are numbered starting at 1. When using paged collection, `offset` must be >= 1. A subscriber's slot is permanent — canceling and re-subscribing reuses the same slot.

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
or|id:<id>|provider:<address>|subscriber:<address>|refund:<amount>|asset:<asset>
```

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

**Pricing rules:**
- One-time: `pricing` is a single value (e.g., `5.000`). Minimum `0.001`.
- Subscription: `pricing` is `interval=price` CSV (e.g., `daily=0.500,monthly=5.000,quarterly=12.000,semi_annual=22.000,yearly=40.000`). Minimum `0.001` per interval.
- Pricing is **immutable** after offer creation to protect subscribers from unexpected changes.

**Asset rules:**
- `asset` must be `hive` or `hbd` (case-insensitive, stored lowercase).

**Intent requirement:**
- `pay_offer` requires a `transfer.allow` intent with the matching asset. Only one intent per asset allowed per transaction.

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
