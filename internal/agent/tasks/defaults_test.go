package tasks

import (
	"encoding/json"
	"testing"
)

func TestDefaultConfigsValidateForEveryTaskAndChain(t *testing.T) {
	for _, task := range []string{"momentum", "liquidity_provision", "liquidation_hunting", "cross_chain_yield"} {
		for _, ch := range []string{"solana", "base"} {
			raw := DefaultConfigJSON(task, ch)
			var err error
			switch task {
			case "momentum":
				var c MomentumConfig
				_ = json.Unmarshal(raw, &c)
				c.applyDefaults()
				err = c.Validate()
			case "liquidity_provision":
				var c LiquidityProvisionConfig
				_ = json.Unmarshal(raw, &c)
				c.applyDefaults()
				err = c.Validate()
			case "liquidation_hunting":
				var c LiquidationHuntingConfig
				_ = json.Unmarshal(raw, &c)
				c.applyDefaults()
				err = c.Validate()
			case "cross_chain_yield":
				var c CrossChainYieldConfig
				_ = json.Unmarshal(raw, &c)
				c.applyDefaults()
				err = c.Validate()
			}
			if err != nil {
				t.Errorf("%s/%s default config invalid: %v", task, ch, err)
			}
		}
	}
}
