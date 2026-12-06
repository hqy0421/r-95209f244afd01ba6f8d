import { chip, dye } from "./swatch.mjs";
import { byId, commandStatus, dimensions, make, metric, metrics, readInput, request, saveJSON, status, table } from "./widgets.mjs";

const rangeFields = ["left", "right", "first_pick", "last_pick"];

function bars(result) {
  const group = make("ul", null, { class: "sample-bars", "aria-label": "所选色面占比" });
  for (const entry of result.colors) {
    const total = entry.total_cells / result.total_cells;
    const row = make("li");
    const indicator = make("span", null, { class: "measure-bar", "aria-hidden": "true" });
    const width = make("span");
    width.style.width = 100 * total + "%";
    width.style.backgroundColor = dye(entry.color);
    indicator.append(width);
    row.append(chip(entry.color), indicator, make("span", dimensions(total * 100) + "%"));
    group.append(row);
  }
  return group;
}

function series(label, element, rows) {
  const details = make("details", null, { class: "report-list" });
  details.append(make("summary", label),
    table([element, "正面露经格数", "上下关系变化次数"],
      rows.map(row => [row.coordinate, row.warp_on_face, row.face_changes])));
  return details;
}

function show(report) {
  const region = report.range;
  const stats = metrics(metric("统计经号", region.left + " 至 " + region.right),
    metric("统计纬号", region.first_pick + " 至 " + region.last_pick),
    metric("正面露经占比", dimensions(100 * report.warp_on_face / report.total_cells) + "%"),
    metric("横向交错最多", "纬 " + report.peak_across.coordinate),
    metric("纵向交错最多", "经 " + report.peak_along.coordinate));
  const colors = table(["正面用色", "来自经纱", "来自纬纱", "合计"],
    report.colors.map(row => [chip(row.color), row.warp_cells, row.weft_cells, row.total_cells]));
  byId("finish-result").replaceChildren(stats, bars(report), colors,
    series("各道纬的横向变化", "纬号", report.across),
    series("各根经的纵向变化", "经号", report.along));
}

export function finishDesk(readDraft, modelChanged) {
  const form = byId("finish-form");
  const yes = form.elements.namedItem("partial");
  const range = form.elements.namedItem("range");
  const output = byId("save-finish");
  const run = form.querySelector("button[type=submit]");
  let result;
  let sequence = 0;

  function stale() {
    sequence++;
    if (result) status("finish", "统计范围或花稿已变化，请重新计算。");
    result = null;
    output.disabled = true;
  }

  yes.addEventListener("change", () => {
    range.disabled = !yes.checked;
    if (!yes.checked) return;
    try {
      const window = readDraft().window;
      const defaults = { left: window.left, right: window.left + window.width - 1, first_pick: window.first_pick,
        last_pick: window.first_pick + window.picks - 1 };
      for (const key of rangeFields) {
        const item = form.elements.namedItem(key);
        if (!item.value) item.value = defaults[key];
      }
    } catch (error) {
      commandStatus("finish", error);
    }
  });
  modelChanged.addEventListener("input", stale);
  form.addEventListener("input", stale);
  form.addEventListener("submit", async event => {
    event.preventDefault();
    const ticket = ++sequence;
    run.disabled = true;
    try {
      const value = await request("/v1/finish", { job: readDraft(), range: yes.checked ? readInput(form, rangeFields) : null });
      if (ticket !== sequence) return;
      result = value;
      show(result);
      output.disabled = false;
      status("finish", "统计了 " + result.total_cells + " 个可见交点。");
    } catch (error) {
      if (ticket === sequence) commandStatus("finish", error);
    } finally {
      run.disabled = false;
    }
  });
  output.addEventListener("click", () => {
    if (result) saveJSON(result, "ribbonrelay-finish.json");
  });
}
