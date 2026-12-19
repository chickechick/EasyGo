const fs = require("fs");
const path = require("path");
const hre = require("hardhat");

async function main() {
  const [deployer] = await hre.ethers.getSigners();
  const network = await hre.ethers.provider.getNetwork();

  console.log(`Network:  ${hre.network.name} (chainId: ${network.chainId})`);
  console.log(`Deployer: ${deployer.address}`);

  const SimpleStorage = await hre.ethers.getContractFactory("SimpleStorage");
  const simpleStorage = await SimpleStorage.deploy();
  await simpleStorage.deployed();

  const deployment = {
    contractName: "SimpleStorage",
    address: simpleStorage.address,
    network: hre.network.name,
    chainId: Number(network.chainId),
    deployer: deployer.address,
    deployedAt: new Date().toISOString(),
  };

  const deploymentPath = path.join(__dirname, "..", "deployment.json");
  fs.writeFileSync(deploymentPath, `${JSON.stringify(deployment, null, 2)}\n`, "utf8");
  console.log(`SimpleStorage deployed to: ${simpleStorage.address}`);
  console.log(`Deployment metadata saved to: ${deploymentPath}`);

  // Keep contracts/SimpleStorage.abi.json in sync with the compiled artifact.
  const artifact = await hre.artifacts.readArtifact("SimpleStorage");
  const abiOutputPath = path.join(__dirname, "..", "contracts", "SimpleStorage.abi.json");
  fs.writeFileSync(abiOutputPath, `${JSON.stringify(artifact.abi, null, 2)}\n`, "utf8");
  console.log(`ABI synced to: ${abiOutputPath}`);
}

main()
  .then(() => process.exit(0))
  .catch((error) => {
    console.error("Deployment failed:", error);
    process.exit(1);
  });
