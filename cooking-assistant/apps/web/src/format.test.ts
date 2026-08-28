import { describe, expect, it } from "vitest";

import { formatClock } from "./lib/format";

describe("formatClock", () => {
  it("formats remaining milliseconds", () => {
    expect(formatClock(0)).toBe("00:00");
    expect(formatClock(90_000)).toBe("01:30");
    expect(formatClock(7 * 60_000 + 32_000)).toBe("07:32");
  });
});
