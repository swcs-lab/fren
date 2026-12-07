import { describe, expect, it } from "vitest";
import { chartConfig, donutConfig } from "./chart.js";

describe("chartConfig", () => {
  it("memetakan labels dan values", () => {
    const cfg = chartConfig({ labels: ["a", "b"], values: [3, 5] });
    expect(cfg.type).toBe("bar");
    expect(cfg.data.labels).toEqual(["a", "b"]);
    expect(cfg.data.datasets[0].data).toEqual([3, 5]);
  });

  it("aman untuk data kosong", () => {
    const cfg = chartConfig(null);
    expect(cfg.data.labels).toEqual([]);
    expect(cfg.data.datasets[0].data).toEqual([]);
  });
});

describe("donutConfig", () => {
  it("memetakan match/unknown", () => {
    const cfg = donutConfig(3, 1);
    expect(cfg.data.datasets[0].data).toEqual([3, 1]);
  });
});
