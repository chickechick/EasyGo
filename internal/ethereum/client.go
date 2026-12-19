package ethereum

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"

	"easygo/internal/config"
)

// Domain sentinel errors used for HTTP error mapping.
var (
	ErrInvalidKey        = errors.New("invalid key")
	ErrInvalidTxHash     = errors.New("invalid transaction hash")
	ErrTxNotFound        = errors.New("transaction not found")
	ErrContractMismatch  = errors.New("transaction target does not match configured contract")
	ErrUnsupportedMethod = errors.New("unsupported contract method")
)

// KeyValue represents a stored value read from the smart contract.
type KeyValue struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Exists bool   `json:"exists"`
}

// TxResult describes a submitted (and optionally mined) state-changing transaction.
type TxResult struct {
	TxHash      string `json:"txHash"`
	Key         string `json:"key"`
	Value       string `json:"value,omitempty"`
	Confirmed   bool   `json:"confirmed"`
	BlockNumber uint64 `json:"blockNumber,omitempty"`
	Status      string `json:"status"`
}

// TxLookupResult combines decoded transaction calldata, receipt status, and current on-chain value.
type TxLookupResult struct {
	TxHash       string `json:"txHash"`
	Method       string `json:"method"`
	Contract     string `json:"contract"`
	Status       string `json:"status"`
	BlockNumber  uint64 `json:"blockNumber,omitempty"`
	Key          string `json:"key"`
	TxValue      string `json:"txValue,omitempty"`
	CurrentValue string `json:"currentValue"`
	Exists       bool   `json:"exists"`
}

// HealthStatus summarizes live connectivity to the Ethereum RPC node and contract.
type HealthStatus struct {
	Status          string `json:"status"`
	ChainID         string `json:"chainId"`
	BlockNumber     uint64 `json:"blockNumber"`
	ContractAddress string `json:"contractAddress"`
	Account         string `json:"account"`
}

// StorageService defines the contract operations exposed to the HTTP layer.
type StorageService interface {
	Set(ctx context.Context, key *big.Int, value string, wait bool) (*TxResult, error)
	Get(ctx context.Context, key *big.Int) (*KeyValue, error)
	Remove(ctx context.Context, key *big.Int, wait bool) (*TxResult, error)
	GetByTxHash(ctx context.Context, txHash common.Hash) (*TxLookupResult, error)
	Health(ctx context.Context) (*HealthStatus, error)
	Close()
}

// Client interacts with the deployed SimpleStorage contract via JSON-RPC.
type Client struct {
	ethClient       *ethclient.Client
	contract        *bind.BoundContract
	parsedABI       abi.ABI
	contractAddress common.Address
	privateKey      *ecdsa.PrivateKey
	fromAddress     common.Address
	chainID         *big.Int
	txTimeout       time.Duration
	logger          *slog.Logger

	txMu sync.Mutex
}

// NewClient dials the configured Ethereum RPC endpoint, loads the ABI,
// validates the signing key, and verifies chain connectivity.
func NewClient(ctx context.Context, cfg *config.Config, logger *slog.Logger) (*Client, error) {
	if logger == nil {
		logger = slog.Default()
	}

	parsedABI, err := LoadABI(cfg.ABIPath)
	if err != nil {
		return nil, err
	}

	privateKey, err := crypto.HexToECDSA(cfg.PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}
	fromAddress := crypto.PubkeyToAddress(privateKey.PublicKey)

	ethClient, err := ethclient.DialContext(ctx, cfg.RPCURL)
	if err != nil {
		return nil, fmt.Errorf("dial ethereum RPC %q: %w", cfg.RPCURL, err)
	}

	chainID, err := ethClient.ChainID(ctx)
	if err != nil {
		ethClient.Close()
		return nil, fmt.Errorf("fetch chain ID: %w", err)
	}

	contractAddr := common.HexToAddress(cfg.ContractAddress)

	// Warn early if no bytecode is deployed at the configured address.
	if code, err := ethClient.CodeAt(ctx, contractAddr, nil); err != nil {
		logger.Warn("unable to verify contract bytecode on startup", "address", contractAddr.Hex(), "error", err)
	} else if len(code) == 0 {
		logger.Warn("no bytecode found at configured contract address; make sure the contract is deployed", "address", contractAddr.Hex())
	}

	bound := bind.NewBoundContract(contractAddr, parsedABI, ethClient, ethClient, ethClient)

	return &Client{
		ethClient:       ethClient,
		contract:        bound,
		parsedABI:       parsedABI,
		contractAddress: contractAddr,
		privateKey:      privateKey,
		fromAddress:     fromAddress,
		chainID:         chainID,
		txTimeout:       cfg.TxTimeout(),
		logger:          logger,
	}, nil
}

// Close closes the underlying RPC client connection.
func (c *Client) Close() {
	if c.ethClient != nil {
		c.ethClient.Close()
	}
}

// Set writes a key-value pair to the SimpleStorage contract.
func (c *Client) Set(ctx context.Context, key *big.Int, value string, wait bool) (*TxResult, error) {
	tx, err := c.sendTx(ctx, "set", key, value)
	if err != nil {
		return nil, err
	}

	res := &TxResult{
		TxHash: tx.Hash().Hex(),
		Key:    key.String(),
		Value:  value,
		Status: "pending",
	}

	if wait {
		if err := c.waitForReceipt(ctx, tx, res); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// Remove deletes a key from the SimpleStorage contract.
func (c *Client) Remove(ctx context.Context, key *big.Int, wait bool) (*TxResult, error) {
	tx, err := c.sendTx(ctx, "remove", key)
	if err != nil {
		return nil, err
	}

	res := &TxResult{
		TxHash: tx.Hash().Hex(),
		Key:    key.String(),
		Status: "pending",
	}

	if wait {
		if err := c.waitForReceipt(ctx, tx, res); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// Get reads the stored value and existence flag for the given key.
func (c *Client) Get(ctx context.Context, key *big.Int) (*KeyValue, error) {
	callCtx, cancel := context.WithTimeout(ctx, c.txTimeout)
	defer cancel()

	opts := &bind.CallOpts{Context: callCtx}

	var valueOut []interface{}
	if err := c.contract.Call(opts, &valueOut, "get", key); err != nil {
		return nil, fmt.Errorf("call get(%s): %w", key.String(), err)
	}
	if len(valueOut) == 0 {
		return nil, errors.New("contract returned empty result for get")
	}
	val, ok := valueOut[0].(string)
	if !ok {
		return nil, fmt.Errorf("unexpected get return type %T", valueOut[0])
	}

	exists := val != ""
	if _, hasMethod := c.parsedABI.Methods["exists"]; hasMethod {
		var existsOut []interface{}
		if err := c.contract.Call(opts, &existsOut, "exists", key); err == nil && len(existsOut) > 0 {
			if b, ok := existsOut[0].(bool); ok {
				exists = b
			}
		}
	}

	return &KeyValue{
		Key:    key.String(),
		Value:  val,
		Exists: exists,
	}, nil
}

// GetByTxHash looks up a SimpleStorage transaction by hash, validates its target contract,
// decodes its calldata, inspects its receipt status, and returns the current on-chain value.
func (c *Client) GetByTxHash(ctx context.Context, txHash common.Hash) (*TxLookupResult, error) {
	callCtx, cancel := context.WithTimeout(ctx, c.txTimeout)
	defer cancel()

	tx, isPending, err := c.ethClient.TransactionByHash(callCtx, txHash)
	if err != nil {
		if errors.Is(err, ethereum.NotFound) {
			return nil, fmt.Errorf("%w: %s", ErrTxNotFound, txHash.Hex())
		}
		return nil, fmt.Errorf("fetch transaction %s: %w", txHash.Hex(), err)
	}

	if tx.To() == nil || *tx.To() != c.contractAddress {
		return nil, fmt.Errorf("%w: expected %s", ErrContractMismatch, c.contractAddress.Hex())
	}

	decoded, err := DecodeContractInput(c.parsedABI, tx.Data())
	if err != nil {
		return nil, err
	}

	result := &TxLookupResult{
		TxHash:   txHash.Hex(),
		Method:   decoded.Method,
		Contract: c.contractAddress.Hex(),
		Status:   "pending",
		Key:      decoded.Key.String(),
		TxValue:  decoded.Value,
	}

	if !isPending {
		receipt, err := c.ethClient.TransactionReceipt(callCtx, txHash)
		if err != nil && !errors.Is(err, ethereum.NotFound) {
			return nil, fmt.Errorf("fetch transaction receipt %s: %w", txHash.Hex(), err)
		}
		if receipt != nil {
			result.BlockNumber = receipt.BlockNumber.Uint64()
			if receipt.Status == types.ReceiptStatusSuccessful {
				result.Status = "confirmed"
			} else {
				result.Status = "reverted"
			}
		}
	}

	kv, err := c.Get(callCtx, decoded.Key)
	if err != nil {
		return nil, err
	}
	result.CurrentValue = kv.Value
	result.Exists = kv.Exists

	return result, nil
}

// Health verifies live RPC connectivity and returns node/contract metadata.
func (c *Client) Health(ctx context.Context) (*HealthStatus, error) {
	callCtx, cancel := context.WithTimeout(ctx, c.txTimeout)
	defer cancel()

	blockNum, err := c.ethClient.BlockNumber(callCtx)
	if err != nil {
		return nil, fmt.Errorf("query block number: %w", err)
	}

	return &HealthStatus{
		Status:          "ok",
		ChainID:         c.chainID.String(),
		BlockNumber:     blockNum,
		ContractAddress: c.contractAddress.Hex(),
		Account:         c.fromAddress.Hex(),
	}, nil
}

func (c *Client) sendTx(ctx context.Context, method string, args ...interface{}) (*types.Transaction, error) {
	c.txMu.Lock()
	defer c.txMu.Unlock()

	callCtx, cancel := context.WithTimeout(ctx, c.txTimeout)
	defer cancel()

	auth, err := bind.NewKeyedTransactorWithChainID(c.privateKey, c.chainID)
	if err != nil {
		return nil, fmt.Errorf("create transactor: %w", err)
	}
	auth.Context = callCtx

	nonce, err := c.ethClient.PendingNonceAt(callCtx, c.fromAddress)
	if err != nil {
		return nil, fmt.Errorf("fetch pending nonce: %w", err)
	}
	auth.Nonce = new(big.Int).SetUint64(nonce)

	tx, err := c.contract.Transact(auth, method, args...)
	if err != nil {
		return nil, fmt.Errorf("send %s transaction: %w", method, err)
	}
	return tx, nil
}

func (c *Client) waitForReceipt(ctx context.Context, tx *types.Transaction, res *TxResult) error {
	waitCtx, cancel := context.WithTimeout(ctx, c.txTimeout)
	defer cancel()

	receipt, err := bind.WaitMined(waitCtx, c.ethClient, tx)
	if err != nil {
		return fmt.Errorf("wait for transaction %s: %w", tx.Hash().Hex(), err)
	}

	res.BlockNumber = receipt.BlockNumber.Uint64()
	if receipt.Status == types.ReceiptStatusSuccessful {
		res.Confirmed = true
		res.Status = "confirmed"
	} else {
		res.Confirmed = false
		res.Status = "reverted"
	}
	return nil
}
