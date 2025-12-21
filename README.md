# Okinoko Subs

Subscription management contract for the VSC network. Service providers can publish one-time or recurring offers, users can prepay subscription balances, and providers can collect interval charges on schedule.

**Decentralized and transparent**: all offer terms, payments, and subscription state changes are recorded on-chain and can be verified or indexed by anyone.

### Quick Usability Examples

**One-time service**
- Create: `create_offer "Setup Help|one_time|25.000|hbd|One-time onboarding session"`
- Pay: `pay_offer "1"` with a `transfer.allow` intent for `hbd`

**Subscription membership**
- Create: `create_offer "Creator Club|subscription|monthly=3.000,yearly=30.000|hive|Monthly supporter membership"`
- Subscribe: `pay_offer "1|monthly"` with a `transfer.allow` intent for `hive`
- Collect: `collect_subscriptions "1"` (provider runs this after each interval)
- Cancel: `cancel_subscription "1"` (refunds unused prepaid balance)

---

## What Is Okinoko Subs?

Okinoko Subs lets service providers manage paid offers on-chain:

- **One-time offers** with an exact fixed price.
- **Subscription offers** with one or more intervals: monthly, quarterly, yearly.
- **Prepaid balances** for subscriptions, charged per interval when due.

Payments support both HIVE and HBD.

---

## How It Works

### Creating an Offer

Providers define:

1. **Name** (1-100 characters)
2. **Type**: `one_time` or `subscription`
3. **Pricing**
   - One-time: single price
   - Subscription: one or more `interval=price` entries
4. **Asset**: `hive` or `hbd`
5. **Description** (1-500 characters)

Providers may later:
- Change only the description
- Close an offer (removes it from availability)
- Add new offers

### Paying for an Offer

**One-time**
- User must pay exactly the offer price.
- Funds are transferred to the provider immediately.

**Subscription**
- User specifies which interval to subscribe to.
- User must pay at least the interval price.
- First interval is charged immediately to the provider.
- Any remainder is stored as a prepaid balance.
- Active subscribers can top up any amount, even below an interval price.

### Canceling a Subscription

Users can cancel at any time:
- The current interval is not refunded.
- Any remaining prepaid balance is refunded.
- Subscription becomes inactive (user can re-subscribe later).

### Collecting Subscriptions

Providers call `collect_subscriptions` periodically:
- Each active subscriber is charged once per interval.
- Collection is allowed only after the next interval starts.
- Subscribers without enough prepaid balance become inactive.
- Results are emitted via events for indexers.
 - If multiple intervals are overdue, the contract will collect as many as the prepaid balance allows.

Closed offers cannot accept new subscribers or reactivations, but existing active subscribers can top up.

---

## Subscription Intervals

- `monthly` (30 days)
- `quarterly` (90 days)
- `yearly` (365 days)

---

## Events

All actions emit log events that can be indexed off-chain.

### Offer Created (`oc`)
Format:
```
oc|id:<id>|provider:<provider>|name:<name>|type:<type>|asset:<asset>|one_time:<price>|intervals:<csv>|created_at:<unix>
```

### Offer Description Changed (`od`)
Format:
```
od|id:<id>|description:<description>
```

### Offer Closed (`ol`)
Format:
```
ol|id:<id>|state:closed
```

### One-Time Offer Paid (`op`)
Format:
```
op|id:<id>|buyer:<address>|amount:<amount>|asset:<asset>
```

### Subscription Started / Topped Up (`os`)
Format:
```
os|id:<id>|subscriber:<address>|interval:<interval>|paid:<amount>|balance:<amount>|next:<unix>|asset:<asset>
```

### Subscription Canceled (`ox`)
Format:
```
ox|id:<id>|subscriber:<address>|refund:<amount>|asset:<asset>
```

### Subscription Collected (`ocb`)
Format:
```
ocb|id:<id>|subscriber:<address>|amount:<amount>|balance:<amount>|next:<unix>|asset:<asset>
```

### Subscription Inactive (`oi`)
Format:
```
oi|id:<id>|subscriber:<address>|state:inactive
```

### Admin Disabled (`oad`)
Format:
```
oad|id:<id>|provider:<address>|subscriber:<address>|state:inactive
```

### Admin Refunded (`or`)
Format:
```
or|id:<id>|provider:<address>|subscriber:<address>|refund:<amount>|asset:<asset>
```

---

## Contract Parameters Quick Reference

| Action | Function | Format | Example |
|-|-|-|-|
| Create Offer | `create_offer` | `name\|type\|pricing\|asset\|description` | `Pro Plan\|subscription\|monthly=5.000,yearly=50.000\|hive\|Access to pro features` |
| Change Description | `change_offer_description` | `offerID\|description` | `1\|Updated offer details` |
| Close Offer | `close_offer` | `offerID` | `1` |
| Pay Offer | `pay_offer` | `offerID` or `offerID\|interval` | `1\|monthly` |
| Cancel Subscription | `cancel_subscription` | `offerID` | `1` |
| Admin Disable Subscription | `admin_disable_subscription` | `offerID\|subscriber` | `1\|hive:alice` |
| Admin Refund Subscription | `admin_refund_subscription` | `offerID\|subscriber` | `1\|hive:alice` |
| Collect Subscriptions | `collect_subscriptions` | `offerID` | `1` |

**Pricing rules:**
- One-time: `pricing` is a single value (e.g., `5.000`)
- Subscription: `pricing` is `interval=price` CSV (e.g., `monthly=5.000,quarterly=12.000`)
**Asset rules:**
- `asset` must be `hive` or `hbd`

**Intent requirement:**
- `pay_offer` requires a `transfer.allow` intent with a HIVE or HBD limit covering the payment.

---

## Examples

### One-Time Offer
Create an offer:
```
create_offer "Setup Help|one_time|25.000|hbd|One-time onboarding session"
```

Pay:
```
pay_offer "1"
```

### Subscription Offer
Create an offer:
```
create_offer "Creator Club|subscription|monthly=3.000,yearly=30.000|hive|Monthly supporter membership"
```

Start subscription:
```
pay_offer "1|monthly"
```

Cancel and refund unused balance:
```
cancel_subscription "1"
```

Collect subscriptions:
```
collect_subscriptions "1"
```
