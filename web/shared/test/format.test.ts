import { expect, test } from "vitest";
import { formatAmount, parseAmount } from "../src/format.ts";

test("amounts are exact in both languages", () => {
  expect(formatAmount(1_234_567_890_123n, "en")).toBe("1,234,567.890123");
  expect(formatAmount(1n, "en")).toBe("0.000001");
  expect(formatAmount(-1_500_000n, "en")).toBe("-1.5");
  expect(formatAmount(1_500_000n, "fa")).toBe("۱٫۵");
  expect(formatAmount(10n ** 24n, "en")).toBe("1,000,000,000,000,000,000");
});

test("input", () => {
  for (const [text, want] of Object.entries({ "1.5": 1_500_000n, "۱٫۵": 1_500_000n, "٢": 2_000_000n, " 0.000001 ": 1n })) expect(parseAmount(text)).toBe(want);
  for (const text of ["", "1,5", "1.0000001", "-1", "1e5", "abc", "1.", ".5", "0x10"]) expect(parseAmount(text)).toBeUndefined();
});
