package contracts

import _ "embed"

// SimpleStorageABI holds the canonical ABI JSON for the SimpleStorage contract.
//
//go:embed SimpleStorage.abi.json
var SimpleStorageABI []byte
