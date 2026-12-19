package ethereum

import (
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"testing"

	"easygo/contracts"
)

func TestLoadABIEmbeddedAndArtifact(t *testing.T) {
	parsed, err := LoadABI("")
	if err != nil {
		t.Fatalf("LoadABI embedded failed: %v", err)
	}

	for _, method := range []string{"set", "get", "exists", "remove"} {
		if _, ok := parsed.Methods[method]; !ok {
			t.Errorf("embedded ABI missing method %q", method)
		}
	}
	for _, ev := range []string{"ValueSet", "ValueRemoved"} {
		if _, ok := parsed.Events[ev]; !ok {
			t.Errorf("embedded ABI missing event %q", ev)
		}
	}

	// Test loading from Hardhat-style artifact JSON wrapper.
	dir := t.TempDir()
	artifactPath := filepath.Join(dir, "SimpleStorage.json")
	artifactContent := append([]byte(`{"contractName":"SimpleStorage","abi":`), contracts.SimpleStorageABI...)
	artifactContent = append(artifactContent, '}')
	if err := os.WriteFile(artifactPath, artifactContent, 0o600); err != nil {
		t.Fatalf("write artifact file: %v", err)
	}

	fromArtifact, err := LoadABI(artifactPath)
	if err != nil {
		t.Fatalf("LoadABI artifact failed: %v", err)
	}
	if _, ok := fromArtifact.Methods["set"]; !ok {
		t.Errorf("artifact ABI missing set method")
	}
}

func TestParseUint256(t *testing.T) {
	maxUint256 := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 256), big.NewInt(1))
	overflowUint256 := new(big.Int).Lsh(big.NewInt(1), 256)

	valid := []string{"0", "1", "42", maxUint256.String()}
	for _, in := range valid {
		got, err := ParseUint256(in)
		if err != nil {
			t.Errorf("ParseUint256(%q) unexpected error: %v", in, err)
			continue
		}
		if got.String() != in {
			t.Errorf("ParseUint256(%q) = %s, want %s", in, got.String(), in)
		}
	}

	invalid := []string{"", " ", "-1", "abc", "1.5", overflowUint256.String()}
	for _, in := range invalid {
		if _, err := ParseUint256(in); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("ParseUint256(%q) error = %v, want ErrInvalidKey", in, err)
		}
	}
}

func TestDecodeContractInput(t *testing.T) {
	parsed, err := LoadABI("")
	if err != nil {
		t.Fatalf("LoadABI failed: %v", err)
	}

	// 1. Valid set(key, value)
	setData, err := parsed.Pack("set", big.NewInt(12345), "HelloEasyGo")
	if err != nil {
		t.Fatalf("pack set: %v", err)
	}
	decoded, err := DecodeContractInput(parsed, setData)
	if err != nil {
		t.Fatalf("DecodeContractInput(set) failed: %v", err)
	}
	if decoded.Method != "set" || decoded.Key.String() != "12345" || decoded.Value != "HelloEasyGo" || !decoded.HasValue {
		t.Errorf("unexpected decoded set input: %+v", decoded)
	}

	// 2. Valid remove(key)
	removeData, err := parsed.Pack("remove", big.NewInt(99))
	if err != nil {
		t.Fatalf("pack remove: %v", err)
	}
	decodedRemove, err := DecodeContractInput(parsed, removeData)
	if err != nil {
		t.Fatalf("DecodeContractInput(remove) failed: %v", err)
	}
	if decodedRemove.Method != "remove" || decodedRemove.Key.String() != "99" || decodedRemove.HasValue {
		t.Errorf("unexpected decoded remove input: %+v", decodedRemove)
	}

	// 3. Short input (< 4 bytes) must return error without panicking
	if _, err := DecodeContractInput(parsed, []byte{0x01, 0x02}); !errors.Is(err, ErrUnsupportedMethod) {
		t.Errorf("short input error = %v, want ErrUnsupportedMethod", err)
	}

	// 4. Unknown method selector
	if _, err := DecodeContractInput(parsed, []byte{0xde, 0xad, 0xbe, 0xef}); !errors.Is(err, ErrUnsupportedMethod) {
		t.Errorf("unknown selector error = %v, want ErrUnsupportedMethod", err)
	}
}
