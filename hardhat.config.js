const fs = require("fs");
const path = require("path");
require("@nomiclabs/hardhat-waffle");

/**
 * Load key=value pairs from a local .env file without extra dependencies.
 */
function loadDotEnv() {
  const envPath = path.join(__dirname, ".env");
  if (!fs.existsSync(envPath)) {
    return;
  }
  const lines = fs.readFileSync(envPath, "utf8").split(/\r?\n/);
  for (const rawLine of lines) {
    const line = rawLine.trim();
    if (!line || line.startsWith("#")) {
      continue;
    }
    const idx = line.indexOf("=");
    if (idx === -1) {
      continue;
    }
    const key = line.slice(0, idx).trim();
    const val = line.slice(idx + 1).trim().replace(/^["']|["']$/g, "");
    if (key && !(key in process.env)) {
      process.env[key] = val;
    }
  }
}

/**
 * Fallback to config.json so users only have to configure RPC URL and private key once.
 */
function loadConfigJSON() {
  const configPath = path.join(__dirname, "config.json");
  if (!fs.existsSync(configPath)) {
    return {};
  }
  try {
    return JSON.parse(fs.readFileSync(configPath, "utf8"));
  } catch {
    return {};
  }
}

function normalizePrivateKey(pk) {
  if (!pk || pk.startsWith("REPLACE_WITH_")) {
    return null;
  }
  const trimmed = pk.trim();
  if (!trimmed) {
    return null;
  }
  return trimmed.startsWith("0x") || trimmed.startsWith("0X")
    ? trimmed
    : `0x${trimmed}`;
}

loadDotEnv();
const fileCfg = loadConfigJSON();

const privateKey = normalizePrivateKey(
  process.env.PRIVATE_KEY || process.env.EASYGO_PRIVATE_KEY || fileCfg.privateKey
);
const ganacheURL =
  process.env.RPC_URL || process.env.EASYGO_RPC_URL || fileCfg.rpcURL || "http://127.0.0.1:7545";

const accounts = privateKey ? [privateKey] : [];

module.exports = {
  solidity: {
    version: "0.8.0",
    settings: {
      optimizer: {
        enabled: true,
        runs: 200,
      },
    },
  },
  networks: {
    hardhat: {},
    localhost: {
      url: "http://127.0.0.1:8545",
      ...(accounts.length > 0 ? { accounts } : {}),
    },
    ganache: {
      url: ganacheURL,
      ...(accounts.length > 0 ? { accounts } : {}),
    },
  },
};
