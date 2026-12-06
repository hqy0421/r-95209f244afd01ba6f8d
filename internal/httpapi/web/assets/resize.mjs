import { miniature } from "./swatch.mjs";
import { byId, commandStatus, make, metric, metrics, numbers, request, saveJSON, selectValue, status, table } from "./widgets.mjs";

const anchors = { left: "左侧", center: "中线", right: "右侧" };

function windowLabel(window) {
  return window.left + " 至 " + (window.left + window.width - 1);
}

function span(entries) {
  if (!entries?.length) return "无";
  return entries.map(item => item.first === item.last ? String(item.first) : item.first + " 至 " + item.last).join("、");
}

function card(title, proof, window, maximum) {
  const panel = make("section", null, { class: "width-card" });
  const sample = maximum > 0 ? proof.rows.slice(0, maximum) : proof.rows;
  const item = make("p", "点击织纹查看经纬号和正面用色。", { "aria-live": "polite" });
  const board = miniature(sample, window, (end, pick, cell) => {
    item.textContent = "纬 " + pick + " 经 " + end + " · " + cell.color + " · " + (cell.raised ? "经浮面" : "纬浮面");
  });
  panel.append(make("h3", title), board, item,
    make("p", sample.length + " / " + proof.rows.length + " 道 · 长浮线 " + numbers(proof.floats).length + " 条"));
  return panel;
}

function display(difference, original, anchor, limit) {
  const { change, proof } = difference;
  const axes = change.new_period;
  const facts = metrics(metric("固定位置", anchors[anchor]), metric("原经数", change.before.width),
    metric("新经数", change.after.width), metric("共同重复周期", axes.combined));
  const sections = table(["改幅项目", "实际经号"], [
    ["旧幅", windowLabel(change.before)], ["新幅", windowLabel(change.after)],
    ["保留区", change.retained ? span([change.retained]) : "无"],
    ["裁去", span(change.removed)], ["加经", span(change.added)],
  ]);
  const repeats = table(["幅面", "起点相位", "整循环", "剩余经数"], [
    ["原幅", change.old_period.start_phase, change.old_period.complete_repeats, change.old_period.trailing_ends],
    ["新幅", axes.start_phase, axes.complete_repeats, axes.trailing_ends],
  ]);
  const sides = make("div", null, { class: "width-comparison" });
  sides.append(card("原幅织纹", original, change.before, limit), card("新幅织纹", proof, change.after, limit));
  byId("resize-numbers").replaceChildren(facts, sections, repeats);
  byId("resize-comparison").replaceChildren(sides);
}

export function resizeDesk(readDraft, changeEvents, adopt) {
  const form = byId("width-form");
  const width = form.elements.namedItem("width");
  const field = form.elements.namedItem("count");
  const apply = byId("adopt-width");
  const save = byId("save-width");
  const run = form.querySelector("button[type=submit]");
  let sequence = 0;
  let current;
  let typed = false;

  function stale() {
    sequence++;
    if (current) status("resize", "尺寸或花稿已改动，重新试算后可以采用。");
    current = null;
    apply.disabled = save.disabled = true;
  }

  function show() {
    if (current) display(current.result, current.original, current.anchor, Number(field.value));
  }

  form.addEventListener("input", event => {
    if (event.target === field) return;
    if (event.target === width) typed = true;
    stale();
  });
  field.addEventListener("change", show);
  changeEvents.addEventListener("input", () => {
    typed = false;
    stale();
  });
  form.addEventListener("submit", async event => {
    event.preventDefault();
    const ticket = ++sequence;
    run.disabled = true;
    try {
      const job = readDraft();
      const anchor = selectValue(form, "anchor");
      const observed = await request("/v1/compile", job);
      const [original, result] = await Promise.all([
        request("/v1/inspect", { target: job, observed }),
        request("/v1/resize", { job, width: width.valueAsNumber, anchor }),
      ]);
      if (ticket !== sequence) return;
      current = { job, anchor, original, result };
      show();
      apply.disabled = save.disabled = false;
      status("resize", "已从 " + changeSize(result.change.before) + " 试算到 " + changeSize(result.change.after) + "。");
    } catch (error) {
      if (ticket === sequence) commandStatus("resize", error);
    } finally {
      run.disabled = false;
    }
  });
  apply.addEventListener("click", () => {
    if (current) adopt({ ...current.job, window: current.result.change.after });
  });
  save.addEventListener("click", () => {
    if (current) saveJSON(current.result, "ribbonrelay-width.json");
  });
  return () => {
    if (typed) return;
    try {
      width.value = readDraft().window.width;
    } catch (error) {
      commandStatus("resize", error);
    }
  };
}

function changeSize(window) {
  return window.width + " 经";
}
