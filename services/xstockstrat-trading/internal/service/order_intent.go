package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/broker"
	"github.com/xstockstrat/trading/internal/config"
	"github.com/xstockstrat/trading/internal/repository"
	"github.com/xstockstrat/trading/internal/telemetry"
)

// computeRequestHash marshals msg deterministically and returns its sha256 digest —
// the content-identity check for order-intent dedup.
func computeRequestHash(msg proto.Message) ([]byte, error) {
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("compute request hash: %w", err)
	}
	sum := sha256.Sum256(b)
	return sum[:], nil
}

// placeOrderRequestHash hashes a PlaceOrderRequest with ClientOrderId cleared — the nonce is the
// intent ID, not hashed content, so the hash tracks logical order content independent of the nonce.
func placeOrderRequestHash(req *tradingv1.PlaceOrderRequest) ([]byte, error) {
	clone, ok := proto.Clone(req).(*tradingv1.PlaceOrderRequest)
	if !ok {
		return nil, fmt.Errorf("placeOrderRequestHash: unexpected clone type")
	}
	clone.ClientOrderId = ""
	return computeRequestHash(clone)
}

// deriveReplaceCancelIntentID derives a server-side, content-hashed intent ID for Replace/Cancel —
// no client nonce needed, since a content-identical replace/cancel on the same order safely collapses.
func deriveReplaceCancelIntentID(msg proto.Message) (intentID string, hashHex string, err error) {
	sum, err := computeRequestHash(msg)
	if err != nil {
		return "", "", err
	}
	intentID = uuid.NewSHA1(uuid.NameSpaceOID, sum).String()
	hashHex = hex.EncodeToString(sum)
	return intentID, hashHex, nil
}

// brokerRejectedError marks submitOrder's definitive, synchronous broker rejection (intent finalized
// REJECTED) apart from uncertain/timeout and intent-gate failures, which must keep the same intent id.
type brokerRejectedError struct{ err error }

func (e *brokerRejectedError) Error() string { return "broker submission failed: " + e.err.Error() }
func (e *brokerRejectedError) Unwrap() error { return e.err }

// intentAction is classifyIntentLookup's decision output.
type intentAction int

const (
	intentActionProceedNew intentAction = iota
	intentActionReturnStored
	intentActionRetryRejected
	intentActionRejectHashMismatch
	intentActionRejectUnknown
	intentActionRejectPending
)

// classifyIntentLookup decides what to do with an existing order_intents row (reactive dedup path).
// isStale is meaningful only for intentActionRejectPending (whether to attempt reclaim first).
func classifyIntentLookup(existing *repository.OrderIntentRecord, requestHashHex string, now time.Time, staleThreshold time.Duration) (action intentAction, isStale bool) {
	if existing.RequestHash != requestHashHex {
		return intentActionRejectHashMismatch, false
	}
	switch existing.State {
	case repository.IntentStateCompleted:
		return intentActionReturnStored, false
	case repository.IntentStateRejected:
		return intentActionRetryRejected, false
	case repository.IntentStateUnknown:
		return intentActionRejectUnknown, false
	default: // IntentStatePending
		isStale = now.Sub(existing.UpdatedAt) >= staleThreshold
		return intentActionRejectPending, isStale
	}
}

// trackedOrder returns the order as it is now. It never returns nil without an error.
func (s *TradingService) trackedOrder(ctx context.Context, orderID string) (*tradingv1.Order, error) {
	s.mu.Lock()
	order, ok := s.orders[orderID]
	s.mu.Unlock()
	if ok {
		return order, nil
	}
	order, err := s.repo.GetOrder(ctx, orderID)
	if err != nil || order == nil {
		return nil, grpcstatus.Errorf(codes.Internal, "load order %s: %v", orderID, err)
	}
	return order, nil
}

// storedOrder answers a repeated request from its finished intent; an intent completed by
// reconciliation has no saved response, so the current order stands in.
func (s *TradingService) storedOrder(ctx context.Context, rec *repository.OrderIntentRecord) (*tradingv1.Order, error) {
	if len(rec.LatestResponse) == 0 {
		return s.trackedOrder(ctx, rec.OrderID)
	}
	var stored tradingv1.Order
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(rec.LatestResponse, &stored); err != nil {
		return nil, grpcstatus.Errorf(codes.Internal, "unmarshal stored intent response: %v", err)
	}
	return &stored, nil
}

// editStillStands reports whether current is what the completed edit left behind. A state other than
// COMPLETED means a later edit was refused or its outcome was lost, so the broker may hold other values.
func editStillStands(stored, current *tradingv1.Order) bool {
	return current.IntentState == tradingv1.IntentState_INTENT_STATE_COMPLETED &&
		stored.BrokerOrderId == current.BrokerOrderId && stored.Qty == current.Qty &&
		stored.LimitPrice == current.LimitPrice && stored.StopPrice == current.StopPrice &&
		stored.TimeInForce == current.TimeInForce
}

// reopenIntent claims a finished intent for one more broker call; only one of several callers gets it.
func (s *TradingService) reopenIntent(ctx context.Context, seen *repository.OrderIntentRecord, orderID string) error {
	reopened, err := s.orderIntentRepo.ReopenFinishedIntent(ctx, seen, orderID)
	if err != nil {
		return grpcstatus.Errorf(codes.Internal, "reopen order intent: %v", err)
	}
	if !reopened {
		return grpcstatus.Errorf(codes.FailedPrecondition, "order intent %q is still pending", seen.IntentID)
	}
	return nil
}

// computeStaleThreshold applies the floor-clamped multiplier formula (pure, unit-testable).
func computeStaleThreshold(floorMs int64, multiplier float64) time.Duration {
	if multiplier < 1.5 {
		multiplier = 1.5
	}
	return time.Duration(float64(floorMs)*multiplier) * time.Millisecond
}

// rateLimitBudget bounds one Alpaca call's 429 retries: 0 (off) when disabled, else max(t, stale-2t), so a
// retried mutation plus one more timeout still ends before the sweeper can reclaim its PENDING intent.
func rateLimitBudget(enabled bool, t, stale time.Duration) time.Duration {
	if !enabled {
		return 0
	}
	return max(t, stale-2*t)
}

// staleThreshold derives the PENDING-intent staleness threshold live: floor = max(live
// trading.broker.timeout_ms, IBKRDefaultHandshakeTimeout), multiplier clamped >=1.5 (never below the floor).
func staleThreshold(cfgW *config.Watcher) time.Duration {
	brokerMs := brokerCallTimeout(cfgW).Milliseconds()
	floorMs := brokerMs
	if ibkrMs := int64(broker.IBKRDefaultHandshakeTimeout / time.Millisecond); ibkrMs > floorMs {
		floorMs = ibkrMs
	}
	multiplier := cfgW.GetFloat("order_intent.stale_multiplier", 3.0)
	return computeStaleThreshold(floorMs, multiplier)
}

// StartOrderIntentSweeper proactively reclaims orphaned PENDING intents — closing the
// unattended-crash gap the reactive (retry-driven) reclaim cannot (no resubmit, no reclaim).
func (s *TradingService) StartOrderIntentSweeper(ctx context.Context) {
	const defaultIntervalMs = 5000.0
	currentInterval := time.Duration(defaultIntervalMs) * time.Millisecond
	ticker := time.NewTicker(currentInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.sweepOrderIntents(ctx)
			intervalMs := s.cfgW.GetFloat("order_intent.sweep_interval_ms", defaultIntervalMs)
			if intervalMs > 0 {
				newInterval := time.Duration(intervalMs) * time.Millisecond
				if newInterval != currentInterval {
					currentInterval = newInterval
					ticker.Reset(currentInterval)
				}
			}
		}
	}
}

const reclaimedUnknownEventType = "order_intent.reclaimed_unknown"

// reclaimedUnknownPayload must stay structpb-safe: emitLedgerEvent drops a NewStruct error, nil-ing the payload.
func reclaimedUnknownPayload(trigger string, out *repository.OrderIntentRecord, pendingSince time.Time) map[string]interface{} {
	return map[string]interface{}{
		"trigger": trigger, "order_id": out.OrderID, "intent_id": out.IntentID,
		"was_pending_since": pendingSince.UTC().Format(time.RFC3339Nano),
	}
}

// Mirrors sweepOrderIntents' reclaim handling — change both together. Keep WithoutCancel(ctx):
// Background() drops x-trace-id and a client cancel must not abort the CAS.
func (s *TradingService) reclaimStaleIntent(ctx context.Context, intentID string, pendingSince, staleBefore time.Time, trigger, ownerID string) {
	bg := context.WithoutCancel(ctx)
	reclaimed, out, err := s.orderIntentRepo.ReclaimOrphanIntent(bg, intentID, staleBefore)
	if err != nil {
		slog.WarnContext(ctx, "order intent reclaim failed", "intent_id", intentID, "trigger", trigger, "error", err)
		return
	}
	if !reclaimed {
		return
	}
	go s.emitLedgerEvent(bg, reclaimedUnknownEventType, "order:"+out.OrderID, ownerID,
		reclaimedUnknownPayload(trigger, out, pendingSince))
}

// sweepOrderIntents runs one sweep tick: select up to 100 stale PENDING intents, then call the
// identical CAS the reactive path uses — a row that changed state before its UPDATE is a safe no-op.
func (s *TradingService) sweepOrderIntents(ctx context.Context) {
	start := s.clock()
	staleBefore := time.Now().Add(-staleThreshold(s.cfgW))
	stale, err := s.orderIntentRepo.SweepStalePending(ctx, staleBefore, 100)
	if err != nil {
		slog.WarnContext(ctx, "order intent sweep: select failed", "error", err)
		return
	}
	failed := 0
	for _, rec := range stale {
		reclaimed, out, err := s.orderIntentRepo.ReclaimOrphanIntent(ctx, rec.IntentID, staleBefore)
		if err != nil {
			slog.WarnContext(ctx, "order intent sweep: reclaim failed", "intent_id", rec.IntentID, "error", err)
			failed++
			continue
		}
		if !reclaimed {
			continue
		}
		s.emitLedgerEvent(ctx, reclaimedUnknownEventType, fmt.Sprintf("order:%s", out.OrderID), "", reclaimedUnknownPayload("sweep", out, rec.UpdatedAt))
	}
	s.logTick(ctx, telemetry.LoopOrderIntentSweeper, start, len(stale), len(stale), failed)
}
