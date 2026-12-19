export const timezoneOptions = [
  { value: "UTC", label: "协调世界时 · UTC" },
  { value: "Asia/Shanghai", label: "中国标准时间 · Asia/Shanghai" },
  { value: "Asia/Hong_Kong", label: "香港 · Asia/Hong_Kong" },
  { value: "Asia/Tokyo", label: "东京 · Asia/Tokyo" },
  { value: "Asia/Singapore", label: "新加坡 · Asia/Singapore" },
  { value: "Europe/London", label: "伦敦 · Europe/London" },
  { value: "Europe/Berlin", label: "柏林 · Europe/Berlin" },
  { value: "America/New_York", label: "纽约 · America/New_York" },
  { value: "America/Los_Angeles", label: "洛杉矶 · America/Los_Angeles" },
  { value: "Australia/Sydney", label: "悉尼 · Australia/Sydney" },
  { value: "Local", label: "服务端本地时区 · Local" },
];

export const durationUnits = [
  { value: "d", label: "天", nanoseconds: 86_400_000_000_000n },
  { value: "h", label: "小时", nanoseconds: 3_600_000_000_000n },
  { value: "m", label: "分钟", nanoseconds: 60_000_000_000n },
];

const timestampResolutions: Record<string, bigint> = {
  s: 1_000_000_000n,
  ms: 1_000_000n,
  us: 1_000n,
  ns: 1n,
};

export function newDatabaseForm() {
  return {
    name: "", precision: "ms", timezone: "UTC",
    retention: "0", retentionValue: 7 as number | undefined, retentionUnit: "d",
    compressionWindow: "1h", compressionValue: 1 as number | undefined, compressionUnit: "h",
  };
}

export function databaseDuration(preset: string, value: number | undefined, unit: string, precision?: string) {
  if (preset === "0" && !precision) return "0";
  let count = value;
  let selectedUnit = unit;
  if (preset !== "custom") {
    const match = /^(\d+)([a-z]+)$/.exec(preset);
    count = match ? Number(match[1]) : undefined;
    selectedUnit = match?.[2] ?? "";
  }
  if (count === undefined || !Number.isSafeInteger(count) || count <= 0) {
    throw new Error("请输入大于 0 的整数");
  }
  const durationUnit = durationUnits.find((item) => item.value === selectedUnit);
  if (!durationUnit) throw new Error("请选择时长单位");
  const nanoseconds = BigInt(count) * durationUnit.nanoseconds;
  if (nanoseconds > 9_223_372_036_854_775_807n) throw new Error("时长超出支持范围，请减小数值");
  if (precision) {
    const resolution = timestampResolutions[precision];
    if (!resolution || nanoseconds % resolution !== 0n) {
      throw new Error("压缩窗口须为所选时间精度的整数倍");
    }
  }
  // The HTTP API accepts Go duration strings, so express days as fixed 24-hour periods.
  return selectedUnit === "d" ? `${BigInt(count) * 24n}h` : `${count}${selectedUnit}`;
}
