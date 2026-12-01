package service

import (
	"context"
	"testing"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	"github.com/xstockstrat/trading/internal/config"
)

func paperEnvService(appEnv string, stored *bool) *TradingService {
	values := map[string]*configv1.ConfigValue{}
	if stored != nil {
		values["broker.paper"] = &configv1.ConfigValue{Value: &configv1.ConfigValue_BoolVal{BoolVal: *stored}}
	}
	return &TradingService{
		cfg:  &config.Config{ApplicationEnv: appEnv},
		cfgW: config.MustSnapshotWatcher("trading", values),
	}
}

func TestEnvironmentIsPaper_F321_AC4(t *testing.T) {
	yes, no := true, false
	const (
		paper = commonv1.TradingMode_TRADING_MODE_PAPER
		live  = commonv1.TradingMode_TRADING_MODE_LIVE
	)
	for _, tc := range []struct {
		name      string
		appEnv    string
		stored    *bool
		wantPaper bool
		wantMode  commonv1.TradingMode
	}{
		{"production, no row", "production", nil, false, live},
		{"development, no row", "development", nil, true, paper},
		{"staging, no row", "staging", nil, true, paper},
		{"APPLICATION_ENV unset, no row", "", nil, true, paper},
		{"production seed false", "production", &no, false, live},
		{"staging seed true", "development", &yes, true, paper},
		{"stored true wins over production", "production", &yes, true, paper},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := paperEnvService(tc.appEnv, tc.stored)
			if got := s.environmentIsPaper(); got != tc.wantPaper {
				t.Errorf("environmentIsPaper() = %v, want %v", got, tc.wantPaper)
			}
			if got := s.resolveTradingMode(commonv1.TradingMode_TRADING_MODE_UNSPECIFIED); got != tc.wantMode {
				t.Errorf("resolveTradingMode(UNSPECIFIED) = %v, want %v", got, tc.wantMode)
			}
			if got := s.GetTradingEnvironment(context.Background()).TradingMode; got != tc.wantMode {
				t.Errorf("GetTradingEnvironment().TradingMode = %v, want %v", got, tc.wantMode)
			}
		})
	}

	t.Run("explicit request mode wins", func(t *testing.T) {
		s := paperEnvService("development", nil)
		if got := s.resolveTradingMode(live); got != live {
			t.Errorf("resolveTradingMode(LIVE) = %v, want %v", got, live)
		}
	})
}
