import { readFileSync } from "node:fs";
import { expect, test } from "vitest";
import { maskSecretShapes } from "./secret-mask";

function syntheticPem(label: string, newline: string): string {
    return ["-----BEGIN " + label + "-----", "FAKE", "-----END " + label + "-----"].join(newline);
}

test.each<[string, string, string, string]>([
    ["stripe", "Key: ", "sk_live_" + "aB0123456789cDEF", "."],
    ["stripe", "Key: ", "sk_test_" + "aB0123456789cDEF", "."],
    ["stripe", "Key: ", "rk_live_" + "aB0123456789cDEF", "."],
    ["stripe", "Key: ", "rk_test_" + "aB0123456789cDEF", "."],
    ["stripe", "Key: ", "whsec_" + "aB0123456789cDEF", "."],
    ["pem", "Key:\n", syntheticPem("PRIVATE KEY", "\n"), "\nNext"],
    ["pem", "Key:\n", syntheticPem("RSA PRIVATE KEY", "\r\n"), "\r\nNext"],
    ["provider", "Key: ", "sk-" + "abcD12_-", "."],
    ["provider", "Key: ", "sk-ant-" + "abcdEF01", "."],
    ["github", "Key: ", "ghp_" + "0123456789ab", "."],
    ["github", "Key: ", "gho_" + "0123456789ab", "."],
    ["github", "Key: ", "ghs_" + "0123456789ab", "."],
    ["github", "Key: ", "ghu_" + "0123456789ab", "."],
    ["github", "Key: ", "github_pat_" + "01234_56789ab", "."],
    ["slack", "Key: ", "xoxb-" + "1234-abcDEF", "."],
    ["aws", "Key: ", "AKIA" + "ABCD01234567EFGH", "."],
    ["aws", "Key: ", "ASIA" + "ABCD01234567EFGH", "."],
    ["jwt", "Key: ", "eyJabc.ZGVm.signature", "."],
    ["bearer", "Authorization: Bearer ", "xY123_+/-" + "abcdefgh=", "; next"],
    ["bearer", "Bearer ", "mixedCaseLettersOnly", "; next"],
    ["bearer", "Bearer ", "lowercasevalue123", "; next"],
    ["basic", "authorization: BASIC ", Buffer.from("demo:example").toString("base64"), "; next"],
    ["gitlab", "Key: ", "glpat-" + "AbCdEfGhIjK12_4567890", "."],
    ["password", "password" + "=", "fake!value", " next"],
    ["password", "--password" + "=", "fake!value", " next"],
    ["password", "--password" + " \t", "fake!value", " next"],
    ["assignment", "API_KEY" + "=", "aZ08xB7Q6dR5fS4gT3hU2jV1kW0lX9mY", " next"],
    ["assignment", "TOKEN" + "=", "fake!value", " next"],
    ["assignment", "APP_SECRET" + "=", "fake!value", " next"],
    ["assignment", "APP_PASSWORD" + "=", "fake!value", " next"],
    ["assignment", "APP_PASSWD" + "=", "fake!value", " next"],
    ["url-password", "https://user:", "fake%21value", "@example.test/path"],
    ["entropy", "Key: ", "aZ08xB7Q6dR5fS4gT3hU2jV1kW0lX9mY", "."],
    ["password", "😀 漢字 password" + "=", "秘密🔒", " next"],
])("masks %s and preserves its surrounding text (%#)", (shape, before, secret, after) => {
    const input = before + secret + after;
    const result = maskSecretShapes(input);

    expect(result.text).toBe(before + " ".repeat(secret.length) + after);
    expect(result.text).toHaveLength(input.length);
    expect(result.ranges).toEqual([{ start: before.length, end: before.length + secret.length, shape }]);
});

test("sorts ranges and keeps the first shape when matches overlap", () => {
    const prefix = "Bearer ";
    const providerKey = "sk-" + "abcD12_-abcdefgh";
    const separator = ", then ";
    const awsKey = "AKIA" + "ABCD01234567EFGH";
    const secondStart = prefix.length + providerKey.length + separator.length;

    expect(maskSecretShapes(prefix + providerKey + separator + awsKey)).toEqual({
        text: prefix + " ".repeat(providerKey.length) + separator + " ".repeat(awsKey.length),
        ranges: [
            { start: prefix.length, end: prefix.length + providerKey.length, shape: "bearer" },
            { start: secondStart, end: secondStart + awsKey.length, shape: "aws" },
        ],
    });
});

test.each([
    "Commit 8ab954a3a4e40708e705ee0a3c0f79cf6c72764b fixes the bug.",
    "Commit " + "0123456789abcdefABCD" + "EF0123456789abcdefAB" + " fixes the bug.",
    "The UUID is 550e8400-e29b-41d4-a716-446655440000.",
    "Open https://example.test/path?q=1 for the guide.",
    "Use sk-learn for this example.",
    "The bearer of bad news arrived early.",
    "Bearer of bad news arrived early.",
    "Bearer counterrevolutionaries arrived early.",
    "The string bearer mixedCaseLettersOnly is an example.",
    "An incomplete token is " + "glpat-" + "abcDE01234567890123" + ".",
    "Say Basic dXNlcjpwYXNz in this example.",
    "Read the file at /usr/local/share/project-v2/readme.md.",
    "const apiKey = getKey()",
    'const headers = { "authorization": "not a bearer value" }',
    `const marker = "${["-----BEGIN", "PRIVATE KEY-----"].join(" ")}"`,
    "The marker is a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1.",
    "The alphabet is abcdefghijklmnopqrstuvwxyzABCDEF.",
    "The number is 01234567890123456789012345678901.",
])("keeps technical prose: %s", (text) => {
    expect(maskSecretShapes(text)).toEqual({ text, ranges: [] });
});

const goldenRows = readFileSync(new URL("../../../eval/golden.jsonl", import.meta.url), "utf8")
    .trimEnd().split("\n").map((line) => JSON.parse(line) as { input: string; golden: string });
const cleanRows = readFileSync(new URL("../../../eval/clean_corpus.jsonl", import.meta.url), "utf8")
    .trimEnd().split("\n").map((line) => JSON.parse(line) as { text: string });

test.each([
    ...goldenRows.flatMap(({ input, golden }) => [input, golden]),
    ...cleanRows.map(({ text }) => text),
])("keeps corpus sentence %#", (text) => {
    expect(maskSecretShapes(text).ranges).toHaveLength(0);
});
