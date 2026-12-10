// SPDX-License-Identifier: GPL-3.0-or-later

import { describe, expect, it } from "vitest";
import { stripPem, joinKeyPath, keyFileBaseName } from "./keyPairUtils";

describe("stripPem", () => {
  it("strips a full PEM to its base64 payload", () => {
    const pem = [
      "-----BEGIN PUBLIC KEY-----",
      "MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8A",
      "MIIBCgKCAQEArandombase64content",
      "-----END PUBLIC KEY-----",
    ].join("\n");
    expect(stripPem(pem)).toBe(
      "MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEArandombase64content",
    );
  });

  it("leaves an already-stripped single-line key unchanged", () => {
    expect(stripPem("MIIBIjANBgkq")).toBe("MIIBIjANBgkq");
  });

  it("removes interior whitespace and blank lines", () => {
    expect(stripPem("MIIB IjAN\n\n  Bgkq \t hkiG\n")).toBe("MIIBIjANBgkqhkiG");
  });

  it("handles CRLF line endings", () => {
    const pem = "-----BEGIN PUBLIC KEY-----\r\nMIIBIjAN\r\n-----END PUBLIC KEY-----\r\n";
    expect(stripPem(pem)).toBe("MIIBIjAN");
  });

  it("drops header/footer lines even with surrounding whitespace", () => {
    const pem = "  -----BEGIN PUBLIC KEY-----  \nMIIBIjAN\n  -----END PUBLIC KEY-----";
    expect(stripPem(pem)).toBe("MIIBIjAN");
  });

  it("returns an empty string for empty or whitespace-only input", () => {
    expect(stripPem("")).toBe("");
    expect(stripPem("   \n\t  ")).toBe("");
  });

  it("preserves trailing base64 padding", () => {
    expect(stripPem("MIIBIjAN==\n")).toBe("MIIBIjAN==");
  });
});

describe("joinKeyPath", () => {
  it("uses backslash for Windows directory paths", () => {
    expect(joinKeyPath("C:\\Users\\alice\\.snowflake\\keys")).toBe(
      "C:\\Users\\alice\\.snowflake\\keys\\rsa_key.p8",
    );
  });

  it("handles Windows paths with trailing backslash or drive root", () => {
    expect(joinKeyPath("C:\\Users\\alice\\keys\\")).toBe("C:\\Users\\alice\\keys\\rsa_key.p8");
    expect(joinKeyPath("C:\\")).toBe("C:\\rsa_key.p8");
    expect(joinKeyPath("\\\\server\\share\\keys")).toBe("\\\\server\\share\\keys\\rsa_key.p8");
  });

  it("uses forward slash for POSIX directory paths", () => {
    expect(joinKeyPath("/Users/alice/.snowflake/keys")).toBe(
      "/Users/alice/.snowflake/keys/rsa_key.p8",
    );
    expect(joinKeyPath("/Users/alice/.snowflake/keys/")).toBe(
      "/Users/alice/.snowflake/keys/rsa_key.p8",
    );
    expect(joinKeyPath("/")).toBe("/rsa_key.p8");
  });
});

describe("keyFileBaseName", () => {
  it("extracts filename from Windows and POSIX paths", () => {
    expect(keyFileBaseName("C:\\Users\\alice\\.snowflake\\keys\\rsa_key.p8")).toBe("rsa_key.p8");
    expect(keyFileBaseName("/Users/alice/.snowflake/keys/rsa_key.p8")).toBe("rsa_key.p8");
    expect(keyFileBaseName("rsa_key.p8")).toBe("rsa_key.p8");
  });
});
