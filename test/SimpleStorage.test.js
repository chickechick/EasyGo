const { expect } = require("chai");
const { ethers } = require("hardhat");

describe("SimpleStorage", function () {
  let storage;
  let owner;

  beforeEach(async function () {
    [owner] = await ethers.getSigners();
    const SimpleStorage = await ethers.getContractFactory("SimpleStorage");
    storage = await SimpleStorage.deploy();
    await storage.deployed();
  });

  it("returns empty string and exists=false for unset keys", async function () {
    expect(await storage.get(1)).to.equal("");
    expect(await storage.exists(1)).to.equal(false);
  });

  it("stores and retrieves values and emits ValueSet", async function () {
    await expect(storage.set(42, "HelloWorld"))
      .to.emit(storage, "ValueSet")
      .withArgs(42, "HelloWorld", owner.address);

    expect(await storage.get(42)).to.equal("HelloWorld");
    expect(await storage.exists(42)).to.equal(true);
  });

  it("overwrites an existing key", async function () {
    await storage.set(1, "v1");
    await storage.set(1, "v2");

    expect(await storage.get(1)).to.equal("v2");
    expect(await storage.exists(1)).to.equal(true);
  });

  it("removes a key and emits ValueRemoved", async function () {
    await storage.set(7, "temporary");
    expect(await storage.exists(7)).to.equal(true);

    await expect(storage.remove(7))
      .to.emit(storage, "ValueRemoved")
      .withArgs(7, owner.address);

    expect(await storage.get(7)).to.equal("");
    expect(await storage.exists(7)).to.equal(false);
  });
});
