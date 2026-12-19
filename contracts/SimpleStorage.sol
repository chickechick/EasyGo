// SPDX-License-Identifier: MIT
pragma solidity ^0.8.0;

/**
 * @title SimpleStorage
 * @notice Minimal on-chain uint256 -> string key-value store with existence checks, deletion, and events.
 */
contract SimpleStorage {
    mapping(uint256 => string) private _values;
    mapping(uint256 => bool) private _exists;

    event ValueSet(uint256 indexed key, string value, address indexed updatedBy);
    event ValueRemoved(uint256 indexed key, address indexed removedBy);

    /**
     * @notice Store or update a string value for the given uint256 key.
     */
    function set(uint256 key, string calldata value) external {
        _values[key] = value;
        _exists[key] = true;
        emit ValueSet(key, value, msg.sender);
    }

    /**
     * @notice Read the string value stored at the given key (empty string if unset).
     */
    function get(uint256 key) external view returns (string memory) {
        return _values[key];
    }

    /**
     * @notice Check whether a value has been explicitly set for the given key.
     */
    function exists(uint256 key) external view returns (bool) {
        return _exists[key];
    }

    /**
     * @notice Remove the value stored at the given key.
     */
    function remove(uint256 key) external {
        delete _values[key];
        delete _exists[key];
        emit ValueRemoved(key, msg.sender);
    }
}
