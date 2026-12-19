package ethereum

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"

	"easygo/contracts"
)

// DecodedTxInput represents a decoded SimpleStorage write method call.
type DecodedTxInput struct {
	Method   string
	Key      *big.Int
	Value    string
	HasValue bool
}

// LoadABI parses the SimpleStorage ABI. If abiPath is empty, it uses the
// embedded canonical ABI; otherwise it reads abiPath, supporting both raw ABI
// JSON arrays and Hardhat compiled artifact objects ({"abi": [...]}).
func LoadABI(abiPath string) (abi.ABI, error) {
	var raw []byte
	var err error

	if strings.TrimSpace(abiPath) == "" {
		raw = contracts.SimpleStorageABI
	} else {
		raw, err = os.ReadFile(abiPath)
		if err != nil {
			return abi.ABI{}, fmt.Errorf("read ABI file %q: %w", abiPath, err)
		}
	}

	abiBytes, err := extractABIJSON(raw)
	if err != nil {
		return abi.ABI{}, err
	}

	parsed, err := abi.JSON(bytes.NewReader(abiBytes))
	if err != nil {
		return abi.ABI{}, fmt.Errorf("parse ABI JSON: %w", err)
	}
	return parsed, nil
}

func extractABIJSON(raw []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, errors.New("empty ABI content")
	}

	// Hardhat artifact format: {"abi": [...], "bytecode": "..."}
	if trimmed[0] == '{' {
		var artifact struct {
			ABI json.RawMessage `json:"abi"`
		}
		if err := json.Unmarshal(trimmed, &artifact); err != nil {
			return nil, fmt.Errorf("parse artifact JSON: %w", err)
		}
		if len(bytes.TrimSpace(artifact.ABI)) == 0 {
			return nil, errors.New("artifact JSON does not contain an abi field")
		}
		return artifact.ABI, nil
	}

	return trimmed, nil
}

// ParseUint256 parses a base-10 non-negative integer string fitting in Solidity uint256.
func ParseUint256(raw string) (*big.Int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, fmt.Errorf("%w: key is empty", ErrInvalidKey)
	}
	val, ok := new(big.Int).SetString(s, 10)
	if !ok {
		return nil, fmt.Errorf("%w: %q is not a valid base-10 integer", ErrInvalidKey, raw)
	}
	if val.Sign() < 0 {
		return nil, fmt.Errorf("%w: key must be non-negative", ErrInvalidKey)
	}
	if val.BitLen() > 256 {
		return nil, fmt.Errorf("%w: key exceeds uint256 range", ErrInvalidKey)
	}
	return val, nil
}

// DecodeContractInput decodes transaction calldata for SimpleStorage write methods.
func DecodeContractInput(parsedABI abi.ABI, input []byte) (*DecodedTxInput, error) {
	if len(input) < 4 {
		return nil, fmt.Errorf("%w: transaction has no method selector", ErrUnsupportedMethod)
	}

	method, err := parsedABI.MethodById(input[:4])
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnsupportedMethod, err)
	}

	args, err := method.Inputs.Unpack(input[4:])
	if err != nil {
		return nil, fmt.Errorf("unpack inputs for %q: %w", method.Name, err)
	}

	switch method.Name {
	case "set":
		if len(args) < 2 {
			return nil, fmt.Errorf("%w: set requires 2 arguments", ErrUnsupportedMethod)
		}
		key, ok := args[0].(*big.Int)
		if !ok {
			return nil, fmt.Errorf("unexpected key argument type %T", args[0])
		}
		val, ok := args[1].(string)
		if !ok {
			return nil, fmt.Errorf("unexpected value argument type %T", args[1])
		}
		return &DecodedTxInput{
			Method:   method.Name,
			Key:      key,
			Value:    val,
			HasValue: true,
		}, nil

	case "remove":
		if len(args) < 1 {
			return nil, fmt.Errorf("%w: remove requires 1 argument", ErrUnsupportedMethod)
		}
		key, ok := args[0].(*big.Int)
		if !ok {
			return nil, fmt.Errorf("unexpected key argument type %T", args[0])
		}
		return &DecodedTxInput{
			Method: method.Name,
			Key:    key,
		}, nil

	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedMethod, method.Name)
	}
}
