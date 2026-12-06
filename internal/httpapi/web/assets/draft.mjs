import { byId, readInput, selectValue } from "./widgets.mjs";

export function readDraft() {
  const form = byId("draft");
  if (!form.reportValidity()) throw new Error("先补齐花稿与经纬尺寸。");
  const groups = readInput(form, ["left", "width", "first", "picks", "limit"]);
  const colors = field => selectValue(form, field).split(/[,，]/u).map(value => value.trim());
  return {
    chart: { warp: colors("warp"), weft: colors("weft"),
      rows: selectValue(form, "rows").trim().split(/\r?\n/u).map(value => value.trim()) },
    window: { left: groups.left, width: groups.width, first_pick: groups.first, picks: groups.picks },
    start_side: selectValue(form, "side"),
    float_limit: groups.limit,
  };
}

export function loadDraft(model) {
  const form = byId("draft");
  const values = {
    warp: model.chart.warp.join(", "),
    weft: model.chart.weft.join(", "),
    rows: model.chart.rows.join("\n"),
    left: model.window.left,
    width: model.window.width,
    first: model.window.first_pick,
    picks: model.window.picks,
    side: model.start_side,
    limit: model.float_limit,
  };
  for (const [key, value] of Object.entries(values)) form.elements.namedItem(key).value = value;
  form.dispatchEvent(new Event("input", { bubbles: true }));
}

export const sample = {
  chart: { warp: ["indigo", "linen", "rust"], weft: ["sand", "moss"], rows: ["UUDD", "UUDD", "DDUU"] },
  window: { left: -1, width: 5, first_pick: 0, picks: 8 },
  start_side: "right",
  float_limit: 1,
};
