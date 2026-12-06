import { chip } from "./swatch.mjs";
import { byId, commandStatus, dimensions, download, make, metric, metrics, readInput, request, status, table } from "./widgets.mjs";

const allowances = ["ends_per_cm", "picks_per_cm", "warp_waste_mm", "weft_tails_mm", "warp_take_up_pct",
  "weft_take_up_pct", "length_shrink_pct", "width_shrink_pct", "run"];

function field(name, label, min, step) {
  return make("input", null, { type: "number", name, "aria-label": label, min, step });
}

function fillViews(result, report) {
  const measures = metrics(metric("上机幅宽 mm", dimensions(report.on_loom_width_mm)),
    metric("上机长度 mm", dimensions(report.on_loom_length_mm)),
    metric("洗后幅宽 mm", dimensions(report.finished_width_mm)),
    metric("洗后长度 mm", dimensions(report.finished_length_mm)),
    metric("整批总用量 m", dimensions(report.metres)),
    metric("已知规格部分克数", dimensions(report.known_grams)),
    metric("已知规格部分估价", dimensions(report.known_cost)));
  const values = report.materials.map(row => [chip(row.color), row.warp_ends, row.picks,
    dimensions(row.warp_metres), dimensions(row.weft_metres), dimensions(row.total_metres),
    row.grams === null ? "—" : dimensions(row.grams), row.price === null ? "—" : dimensions(row.price)]);
  result.replaceChildren(measures, table(["色", "单条经数", "单条纬数", "整批经米数", "整批纬米数", "合计米数", "克", "估价"], values));
  if (report.missing_specifications.length) {
    result.append(make("p", "待补线密度和价格的颜色：" + report.missing_specifications.join("、")));
  }
}

export function materialDesk(readDraft, modelChanged) {
  const form = byId("estimator");
  const mounts = byId("prices");
  const result = byId("material-result");
  const file = byId("save-materials");
  const compute = form.querySelector("[type=submit]");
  let fields = new Map();
  let payload;
  let sequence = 0;

  function dirty() {
    sequence++;
    if (payload) status("materials", "织稿或用料设置已变化，请重新计算。");
    file.disabled = true;
    payload = null;
  }

  function refreshYarn() {
    const job = readDraft();
    const colors = [...new Set([...job.chart.warp, ...job.chart.weft])].sort();
    const next = new Map();
    for (const [index, color] of colors.entries()) {
      const prior = fields.get(color);
      const loom = field("yarn-tex-" + index, color + " 线密度 tex", ".1", "any");
      const price = field("yarn-price-" + index, color + " 每公斤价格", "0", "any");
      loom.value = prior?.loom.value ?? "";
      price.value = prior?.price.value ?? "";
      next.set(color, { loom, price });
    }
    const specs = [...next.entries()].map(([key, item]) => [chip(key), item.loom, item.price]);
    mounts.replaceChildren(table(["色纱", "线密度 tex", "每公斤价格"], specs));
    fields = next;
    return job;
  }

  function pack(job) {
    const yarns = [];
    for (const [name, { loom, price }] of fields) {
      if (!loom.value && !price.value) continue;
      if (!loom.value || !price.value) throw new Error("请同时填写 " + name + " 的线密度和价格，可为免费赠线填 0 价格。");
      yarns.push({ name, tex: loom.valueAsNumber, price_per_kg: price.valueAsNumber });
    }
    return { job, allowances: readInput(form, allowances), yarns };
  }

  byId("refresh-yarn").addEventListener("click", () => {
    try {
      refreshYarn();
      dirty();
      status("materials", "已列出花稿用色。实际消耗按当前经纬范围计算。");
    } catch (error) {
      commandStatus("materials", error);
    }
  });
  modelChanged.addEventListener("input", dirty);
  form.addEventListener("input", dirty);
  form.addEventListener("submit", async event => {
    event.preventDefault();
    const ticket = ++sequence;
    compute.disabled = true;
    try {
      const value = pack(refreshYarn());
      const report = await request("/v1/materials", value);
      if (ticket !== sequence) return;
      payload = value;
      file.disabled = false;
      fillViews(result, report);
      status("materials", "已完成 " + report.run + " 条织带的用量估算。");
    } catch (error) {
      if (ticket === sequence) commandStatus("materials", error);
    } finally {
      compute.disabled = false;
    }
  });
  file.addEventListener("click", async () => {
    if (!payload) return;
    const ticket = sequence;
    try {
      const content = await request("/v1/materials/sheet", payload, "blob");
      if (ticket === sequence) download(content, "ribbonrelay-yarn.csv");
    } catch (error) {
      if (ticket === sequence) commandStatus("materials", error);
    }
  });
}
