package tasks

import "encoding/json"

// StableToken and the per-chain asset symbols used in default pairs.
const StableToken = "USDC"

// ChainAsset is the volatile asset each chain's default pairs trade.
func ChainAsset(chainName string) string {
	if chainName == "base" {
		return "ETH"
	}
	return "SOL"
}

// ChainProtocols lists the lending protocols each chain's yield and
// liquidation tasks use by default.
func ChainProtocols(chainName string) []string {
	if chainName == "base" {
		return []string{"aave_v3", "morpho"}
	}
	return []string{"kamino", "marginfi"}
}

// DefaultConfig returns a complete, valid starting strategy_config for a
// task on a chain. Seeds and the simulator start from it; mutation then
// perturbs the numbers. An empty config fails Validate (chain and pair
// are required), so agents seeded with "{}" could never boot.
func DefaultConfig(taskType, chainName string) map[string]interface{} {
	pair := StableToken + "/" + ChainAsset(chainName)
	switch taskType {
	case "momentum":
		return map[string]interface{}{
			"chain":                   chainName,
			"token_pair":              pair,
			"lookback_minutes":        240,
			"entry_threshold_pct":     0.02,
			"exit_threshold_pct":      0.015,
			"check_interval_secs":     300,
			"max_position_size_pct":   0.5,
			"stop_loss_per_trade_pct": 0.05,
			"max_daily_trades":        6,
			"min_capital_to_operate":  10,
		}
	case "liquidity_provision":
		pool := "orca:USDC-SOL"
		if chainName == "base" {
			pool = "uniswap_v4:USDC-ETH"
		}
		return map[string]interface{}{
			"chain":                    chainName,
			"token_pair":               pair,
			"pool_address":             pool,
			"fee_tier":                 "0.30",
			"range_width_pct":          0.10,
			"rebalance_threshold_pct":  0.04,
			"check_interval_secs":      300,
			"min_capital_to_operate":   10,
			"estimated_daily_turnover": 0.10,
		}
	case "liquidation_hunting":
		return map[string]interface{}{
			"chain":                   chainName,
			"protocols":               ChainProtocols(chainName),
			"min_profit_usd":          1,
			"health_factor_threshold": 1.0,
			"check_interval_secs":     60,
			"max_position_size_usd":   2000,
			"max_daily_liquidations":  10,
			"min_capital_to_operate":  10,
		}
	case "cross_chain_yield":
		return map[string]interface{}{
			"primary_chain":           chainName,
			"allowed_protocols":       append(ChainProtocols("solana"), ChainProtocols("base")...),
			"min_yield_diff_bps":      75,
			"max_single_protocol_pct": 0.6,
			"rebalance_interval_secs": 21600,
			"bridge_cost_threshold":   5,
			"min_capital_to_operate":  10,
			"check_interval_secs":     900,
		}
	}
	return map[string]interface{}{}
}

// DefaultConfigJSON is DefaultConfig marshaled for a strategy_config
// column.
func DefaultConfigJSON(taskType, chainName string) json.RawMessage {
	b, _ := json.Marshal(DefaultConfig(taskType, chainName))
	return b
}
