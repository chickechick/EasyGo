package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

const (
	DefaultListenAddr       = ":8080"
	DefaultRPCURL           = "http://127.0.0.1:7545"
	DefaultDeploymentFile   = "deployment.json"
	DefaultTxTimeoutSeconds = 30
)

// Config holds runtime settings for the EasyGo HTTP server and Ethereum client.
type Config struct {
	ListenAddr       string `json:"listenAddr"`
	RPCURL           string `json:"rpcURL"`
	PrivateKey       string `json:"privateKey"`
	ContractAddress  string `json:"contractAddress"`
	DeploymentFile   string `json:"deploymentFile"`
	ABIPath          string `json:"abiPath"`
	TxTimeoutSeconds int    `json:"txTimeoutSeconds"`
}

// DeploymentMetadata matches the JSON written by scripts/deploy.js.
type DeploymentMetadata struct {
	ContractName string `json:"contractName"`
	Address      string `json:"address"`
	Network      string `json:"network"`
	ChainID      int64  `json:"chainId"`
	Deployer     string `json:"deployer"`
	DeployedAt   string `json:"deployedAt"`
}

// Load reads configuration with the following precedence (lowest to highest):
//  1. Built-in defaults
//  2. JSON config file (required if explicitFile is true; optional otherwise)
//  3. Environment variables (EASYGO_* and RPC_URL / PRIVATE_KEY fallbacks)
//  4. Contract address auto-discovery from DeploymentFile when ContractAddress is empty
func Load(configPath string, explicitFile bool) (*Config, error) {
	cfg := &Config{
		ListenAddr:       DefaultListenAddr,
		RPCURL:           DefaultRPCURL,
		DeploymentFile:   DefaultDeploymentFile,
		TxTimeoutSeconds: DefaultTxTimeoutSeconds,
	}

	if configPath != "" {
		if err := mergeJSONFile(cfg, configPath, explicitFile); err != nil {
			return nil, err
		}
	}

	applyEnv(cfg)
	cfg.normalize()

	if cfg.ContractAddress == "" && cfg.DeploymentFile != "" {
		if addr, err := readContractAddressFromDeployment(cfg.DeploymentFile); err == nil && addr != "" {
			cfg.ContractAddress = addr
		}
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// TxTimeout returns the configured transaction/RPC timeout as a time.Duration.
func (c *Config) TxTimeout() time.Duration {
	if c.TxTimeoutSeconds <= 0 {
		return DefaultTxTimeoutSeconds * time.Second
	}
	return time.Duration(c.TxTimeoutSeconds) * time.Second
}

// Validate checks that all required settings are present and well-formed.
func (c *Config) Validate() error {
	if strings.TrimSpace(c.ListenAddr) == "" {
		return errors.New("listenAddr must not be empty")
	}
	if strings.TrimSpace(c.RPCURL) == "" {
		return errors.New("rpcURL must not be empty")
	}
	if c.PrivateKey == "" || strings.HasPrefix(c.PrivateKey, "REPLACE_WITH_") {
		return errors.New("privateKey is required (set in config.json or EASYGO_PRIVATE_KEY)")
	}
	if _, err := crypto.HexToECDSA(c.PrivateKey); err != nil {
		return fmt.Errorf("invalid privateKey: %w", err)
	}
	if c.ContractAddress == "" {
		return fmt.Errorf("contractAddress is required (set in config.json, EASYGO_CONTRACT_ADDRESS, or deploy to generate %s)", c.DeploymentFile)
	}
	if !common.IsHexAddress(c.ContractAddress) {
		return fmt.Errorf("invalid contractAddress %q: must be a 0x-prefixed 20-byte hex address", c.ContractAddress)
	}
	if c.TxTimeoutSeconds <= 0 {
		return errors.New("txTimeoutSeconds must be greater than 0")
	}
	return nil
}

func (c *Config) normalize() {
	c.ListenAddr = strings.TrimSpace(c.ListenAddr)
	c.RPCURL = strings.TrimSpace(c.RPCURL)
	c.PrivateKey = NormalizeHexKey(c.PrivateKey)
	c.ContractAddress = strings.TrimSpace(c.ContractAddress)
	c.DeploymentFile = strings.TrimSpace(c.DeploymentFile)
	c.ABIPath = strings.TrimSpace(c.ABIPath)
}

// NormalizeHexKey trims whitespace and any leading 0x/0X prefix from a hex private key.
func NormalizeHexKey(key string) string {
	key = strings.TrimSpace(key)
	key = strings.TrimPrefix(key, "0x")
	key = strings.TrimPrefix(key, "0X")
	return key
}

func mergeJSONFile(cfg *Config, path string, required bool) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && !required {
			return nil
		}
		return fmt.Errorf("read config file %q: %w", path, err)
	}
	if err := json.Unmarshal(data, cfg); err != nil {
		return fmt.Errorf("parse config file %q: %w", path, err)
	}
	return nil
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("EASYGO_LISTEN_ADDR"); v != "" {
		cfg.ListenAddr = v
	}
	if v := firstNonEmpty(os.Getenv("EASYGO_RPC_URL"), os.Getenv("RPC_URL")); v != "" {
		cfg.RPCURL = v
	}
	if v := firstNonEmpty(os.Getenv("EASYGO_PRIVATE_KEY"), os.Getenv("PRIVATE_KEY")); v != "" {
		cfg.PrivateKey = v
	}
	if v := os.Getenv("EASYGO_CONTRACT_ADDRESS"); v != "" {
		cfg.ContractAddress = v
	}
	if v := os.Getenv("EASYGO_DEPLOYMENT_FILE"); v != "" {
		cfg.DeploymentFile = v
	}
	if v := os.Getenv("EASYGO_ABI_PATH"); v != "" {
		cfg.ABIPath = v
	}
	if v := os.Getenv("EASYGO_TX_TIMEOUT_SECONDS"); v != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			cfg.TxTimeoutSeconds = n
		}
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func readContractAddressFromDeployment(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return "", nil
	}

	// Primary format: JSON object written by scripts/deploy.js.
	var meta DeploymentMetadata
	if err := json.Unmarshal([]byte(trimmed), &meta); err == nil && meta.Address != "" {
		return strings.TrimSpace(meta.Address), nil
	}

	// Legacy fallback: plain text file containing only the hex address.
	if common.IsHexAddress(trimmed) {
		return trimmed, nil
	}
	return "", fmt.Errorf("unrecognized deployment file format in %q", path)
}
