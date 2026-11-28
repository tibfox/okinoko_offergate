#!/usr/bin/env bash
# Broadcast the vsc.update_contract for Okinoko Offergate on Magi MAINNET.
#
# Usage:
#   ./update-mainnet.sh --dry-run                     # keyless: proof + exact tx, no broadcast
#   OFFERGATE_ACTIVE_WIF=5xxx ./update-mainnet.sh     # broadcast
#   FEE_FROM=tibfox.vsc OFFERGATE_ACTIVE_WIF=5xxx ./update-mainnet.sh
#
# Sign with **tibfox's ACTIVE key**. The contract owner is `tibfox.vsc`, and
# tibfox.vsc.active has account_auths [[tibfox,1]] at threshold 1, so one
# signature from tibfox covers both operations. Verified with
# condenser_api.get_potential_signatures.
#
# Who pays the 10 HBD fee
# -----------------------
# contract-deployer hardcodes BOTH the custom_json required_auths and the fee
# transfer's `from` to HiveUsername, and `tibfox.vsc` holds no HBD. The node
# does NOT require the fee to come from the owner: hasFeePaymentOp
# (go-vsc-node modules/state-processing/utils.go:95) checks only that ops[1] is
# a transfer of >= the fee in HBD to params.GATEWAY_WALLET -- `from` is used
# only to attribute the ledger entry -- and the sole auth check is
# `RequiredAuths[0] == contract.Owner` on the custom_json (system_txs.go).
# So FEE_FROM can name any funded account. It defaults to `tibfox.vsc`, which
# was funded with exactly 10.000 HBD on 2026-11-28 and gives the stock deployer
# tx shape. Set FEE_FROM=tibfox (or any other funded account) to pay from there
# instead without hopping HBD into the owner first.
#
# If the update is REJECTED the fee is not burned: it is credited to the
# payer's own L2 balance rather than the gateway's (state_engine.go ~L1328).
#
# After broadcast the update QUEUES behind the 48h mainnet timelock
# (CONTRACT_UPDATE_TIMELOCK_BLOCKS = 57600). The OLD code keeps serving until
# the activation height:
#   findPendingContractUpdates(filterOptions:{limit:20}){ id name creation_height activation_height }
#
# Once ACTIVE, the token whitelist starts empty (new state key). The owner must
# then run, as tibfox.vsc with an active key:
#   add_token "vsc1BjSH1ed6mATyc9gCeJSuHW9PERd2x1Bv7p"
set -euo pipefail
cd "$(dirname "$0")"

CONTRACT=vsc1BpkPNtC1pBLhxtNn4uE3QkLhudoyzAiXUi
NAME="Okinoko Offergate"          # MUST be resent: an update blanks name/description
DESCRIPTION=""                    # live value is already empty
WASM=artifacts/main-striped.wasm  # stripped, matching how the live code was deployed
EXPECT_CID=bafkreibt64ijxp74xyalrri7tro75jkcu4w5gdmo2zxzml2dxiknz2kz7i
GQL=https://api.okinoko.io/api/v1/graphql
DEPLOYER=/home/dockeruser/magi/testnet/gqlurl-fix/go-vsc-node/build/contract-deployer
BROADCAST=/home/dockeruser/_scripts/offergate-broadcast/offergate-broadcast
DATA=/home/dockeruser/_scripts/offergate-broadcast/deployer-data
FEE_FROM="${FEE_FROM:-tibfox.vsc}"

DRY=0; [ "${1:-}" = "--dry-run" ] && DRY=1

for f in "$DEPLOYER" "$BROADCAST"; do
  [ -x "$f" ] || { echo "ABORT: missing $f"; exit 1; }
done

# 1. the artifact must be exactly the reviewed bytes
CID=$(python3 -I -c "
import hashlib,sys
raw=bytes([1,0x55,0x12,0x20])+hashlib.sha256(open(sys.argv[1],'rb').read()).digest()
A='abcdefghijklmnopqrstuvwxyz234567'; bits=val=0; out=''
for b in raw:
    val=(val<<8)|b; bits+=8
    while bits>=5: out+=A[(val>>(bits-5))&31]; bits-=5
if bits: out+=A[(val<<(5-bits))&31]
print('b'+out)" "$WASM")
[ "$CID" = "$EXPECT_CID" ] || {
  echo "ABORT: $WASM is $CID, expected $EXPECT_CID"
  echo "       rebuild: ./build.sh && wasm-strip -o $WASM artifacts/main.wasm"; exit 1; }
echo "wasm CID ok: $CID"

# 2. fresh signing bundle. Needs no key, and fetches the committee storage
#    proof over libp2p -- a bundle is perishable, so always rebuild it here.
#    The deployer exits 0 even when the proof fails, hence the explicit check.
mkdir -p "$DATA"
if [ ! -f "$DATA/config/identityConfig.json" ]; then
  "$DEPLOYER" -init -data-dir "$DATA" >/dev/null 2>&1 || true
  python3 -I -c "
import json,sys
d=sys.argv[1]
p=json.load(open(d+'/config/p2pConfig.json')); p['Port']=10726   # 10720/10721/10724 are taken
json.dump(p,open(d+'/config/p2pConfig.json','w'),indent=2)
i=json.load(open(d+'/config/identityConfig.json'))
i['HiveUsername']='tibfox.vsc'; i['HiveActiveKey']=''            # key never stored here
json.dump(i,open(d+'/config/identityConfig.json','w'),indent=2)" "$DATA"
  echo "initialised deployer data dir at $DATA (p2p port 10726)"
fi
rm -f "$DATA/update-bundle.json"
echo "requesting storage proof..."
"$DEPLOYER" -network mainnet -data-dir "$DATA" -gqlUrl "$GQL" \
  -contractId "$CONTRACT" -wasmPath "$WASM" -name "$NAME" -description "$DESCRIPTION" \
  -no-broadcast -out "$DATA/update-bundle.json" >"$DATA/preflight.log" 2>&1 || true
[ -s "$DATA/update-bundle.json" ] || {
  echo "ABORT: no signing bundle produced -- the storage proof failed. Tail of the log:"
  tail -20 "$DATA/preflight.log"; exit 1; }
echo "signing bundle ok"

# 3. patch the fee payer, re-check authority, broadcast
if [ "$DRY" = "1" ]; then
  exec "$BROADCAST" -bundle "$DATA/update-bundle.json" -fee-from "$FEE_FROM" -dry-run
fi
if [ -z "${OFFERGATE_ACTIVE_WIF:-}" ]; then
  echo "ABORT: set OFFERGATE_ACTIVE_WIF to the ACTIVE key of tibfox (not posting, not owner)" >&2
  exit 1
fi
exec "$BROADCAST" -bundle "$DATA/update-bundle.json" -fee-from "$FEE_FROM" -yes
