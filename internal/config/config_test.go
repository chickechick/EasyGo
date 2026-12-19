package config

import (
	"os"
	"path/filepath"
	"testing"
)

const (
	// Standard Hardhat account #0 test key (publicly known dev key, never use on mainnet).
	testPrivateKeyHex = "ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"
	testContractAddr  = "0x5FbDB2315678afecb367f032d93F642f64180aa3"
	testContractAddr2 = "0xe7f1725E7734CE288F8367e1Bb143E90bb3F0512"
)

func clearEasyGoEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"EASYGO_LISTEN_ADDR",
		"EASYGO_RPC_URL",
		"RPC_URL",
		"EASYGO_PRIVATE_KEY",
		"PRIVATE_KEY",
		"EASYGO_CONTRACT_ADDRESS",
		"EASYGO_DEPLOYMENT_FILE",
		"EASYGO_ABI_PATH",
		"EASYGO_TX_TIMEOUT_SECONDS",
	} {
		t.Setenv(key, "")
	}
}

func TestLoadFromFileAndDeploymentJSON(t *testing.T) {
	clearEasyGoEnv(t)

	dir := t.TempDir()
	deployPath := filepath.Join(dir, "deployment.json")
	if err := os.WriteFile(deployPath, []byte(`{
		"contractName": "SimpleStorage",
		"address": "`+testContractAddr+`"
	}`), 0o600); err != nil {
		t.Fatalf("write deployment file: %v", err)
	}

	cfgPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{
		"listenAddr": ":9090",
		"rpcURL": "http://127.0.0.1:8545",
		"privateKey": "0x`+testPrivateKeyHex+`",
		"deploymentFile": "`+filepath.ToSlash(deployPath)+`",
		"txTimeoutSeconds": 45
	}`), 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	cfg, err := Load(cfgPath, true)
	if err != nil {
		t.Fatalf("Load returned unexpected error: %v", err)
	}

	if cfg.ListenAddr != ":9090" {
		t.Errorf("ListenAddr = %q, want :9090", cfg.ListenAddr)
	}
	if cfg.RPCURL != "http://127.0.0.1:8545" {
		t.Errorf("RPCURL = %q, want http://127.0.0.1:8545", cfg.RPCURL)
	}
	if cfg.PrivateKey != testPrivateKeyHex {
		t.Errorf("PrivateKey = %q, want stripped key %q", cfg.PrivateKey, testPrivateKeyHex)
	}
	if cfg.ContractAddress != testContractAddr {
		t.Errorf("ContractAddress = %q, want %q", cfg.ContractAddress, testContractAddr)
	}
	if cfg.TxTimeoutSeconds != 45 {
		t.Errorf("TxTimeoutSeconds = %d, want 45", cfg.TxTimeoutSeconds)
	}
}

func TestLoadEnvOverridesAndPlainTextDeployment(t *testing.T) {
	clearEasyGoEnv(t)

	dir := t.TempDir()
	deployPath := filepath.Join(dir, "contract-address.json")
	if err := os.WriteFile(deployPath, []byte(testContractAddr2+"\n"), 0o600); err != nil {
		t.Fatalf("write legacy deployment file: %v", err)
	}

	t.Setenv("EASYGO_PRIVATE_KEY", "0X"+testPrivateKeyHex)
	t.Setenv("EASYGO_DEPLOYMENT_FILE", deployPath)
	t.Setenv("EASYGO_RPC_URL", "http://127.0.0.1:9545")

	// Non-existent default config path should succeed when explicitFile=false.
	cfg, err := Load(filepath.Join(dir, "missing.json"), false)
	if err != nil {
		t.Fatalf("Load returned unexpected error: %v", err)
	}

	if cfg.ContractAddress != testContractAddr2 {
		t.Errorf("ContractAddress = %q, want %q", cfg.ContractAddress, testContractAddr2)
	}
	if cfg.RPCURL != "http://127.0.0.1:9545" {
		t.Errorf("RPCURL = %q, want http://127.0.0.1:9545", cfg.RPCURL)
	}
	if cfg.PrivateKey != testPrivateKeyHex {
		t.Errorf("PrivateKey = %q, want %q", cfg.PrivateKey, testPrivateKeyHex)
	}
}

func TestLoadExplicitMissingFileFails(t *testing.T) {
	clearEasyGoEnv(t)

	_, err := Load(filepath.Join(t.TempDir(), "does-not-exist.json"), true)
	if err == nil {
		t.Fatal("expected error when explicit config file does not exist")
	}
}

func TestValidateErrors(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
	}{
		{
			name: "placeholder private key",
			cfg: Config{
				ListenAddr:       ":8080",
				RPCURL:           "http://127.0.0.1:7545",
				PrivateKey:       "REPLACE_WITH_YOUR_PRIVATE_KEY",
				ContractAddress:  testContractAddr,
				TxTimeoutSeconds: 30,
			},
		},
		{
			name: "invalid private key hex",
			cfg: Config{
				ListenAddr:       ":8080",
				RPCURL:           "http://127.0.0.1:7545",
				PrivateKey:       "not-hex",
				ContractAddress:  testContractAddr,
				TxTimeoutSeconds: 30,
			},
		},
		{
			name: "invalid contract address",
			cfg: Config{
				ListenAddr:       ":8080",
				RPCURL:           "http://127.0.0.1:7545",
				PrivateKey:       testPrivateKeyHex,
				ContractAddress:  "0x1234",
				TxTimeoutSeconds: 30,
			},
		},
		{
			name: "non-positive timeout",
			cfg: Config{
				ListenAddr:       ":8080",
				RPCURL:           "http://127.0.0.1:7545",
				PrivateKey:       testPrivateKeyHex,
				ContractAddress:  testContractAddr,
				TxTimeoutSeconds: 0,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.cfg.Validate(); err == nil {
				t.Errorf("expected validation error for %s", tc.name)
			}
		})
	}
}
