import { readDraft, loadDraft, sample } from "./draft.mjs";
import { libraryDesk } from "./library.mjs";
import { materialDesk } from "./materials.mjs";
import { finishDesk } from "./finish.mjs";
import { resizeDesk } from "./resize.mjs";
import { swatchSheet } from "./print-swatch.mjs";
import { listFloats, listSteps, miniature } from "./swatch.mjs";
import { byId, button, commandStatus, download, make, metric, metrics, numbers, request, saveJSON, sideText, status } from "./widgets.mjs";

const studio = byId("draft");
const working = byId("work");
const planView = byId("plan-view");
const rows = byId("row-view");
const orderView = byId("order-view");
const count = working.elements.namedItem("count");
const compile = studio.querySelector("[type=submit]");
const advance = byId("advance");
const exportPlan = byId("save-plan");
const transcript = byId("transcript");
const createOrder = byId("create-order");
const modelChanged = new EventTarget();
let plan;
let order;
let reading = 0;
let activeWork = false;
let pageToken = 0;

function openPane(id) {
  for (const trigger of document.querySelectorAll("[data-panel]")) {
    const selected = trigger.dataset.panel === id;
    trigger.setAttribute("aria-pressed", String(selected));
    byId(trigger.dataset.panel).hidden = !selected;
  }
  if (id === "library") library.refresh();
  else if (id === "resize") resizeDeskOpen();
}

function inspectCell(el) {
  return (end, pick, cell) => {
    el.textContent = "经 " + end + " / 纬 " + pick + " · " + cell.color +
      " · " + (cell.raised ? "经在上" : "纬在上");
  };
}

function showPlan(job, instructions, proof) {
  const detail = make("p", "点选校样上的交点可查看真实经纬位置。", { "aria-live": "polite" });
  const stepList = make("details", null, { class: "report-list" });
  stepList.append(make("summary", "生成的挑线 · " + instructions.steps.length + " 道"), listSteps(instructions.steps));
  const totals = metrics(metric("实际纬数", proof.rows.length), metric("超限浮线", numbers(proof.floats).length),
    metric("色面差异", numbers(proof.differences).length));
  const paper = button("下载织纹校样 SVG", () => {
    const content = new Blob([swatchSheet(job, proof)], { type: "image/svg+xml" });
    download(content, "ribbonrelay-swatch.svg");
  });
  planView.replaceChildren(totals, miniature(proof.rows, job.window, inspectCell(detail)), detail,
    paper, listFloats(proof.floats, "长浮线"), stepList);
}

function dirty() {
  reading++;
  plan = null;
  exportPlan.disabled = true;
  planView.replaceChildren(make("p", "生成校样后在这里查看织纹。"));
  modelChanged.dispatchEvent(new Event("input"));
}

studio.addEventListener("input", dirty);
byId("sample").addEventListener("click", () => {
  loadDraft(sample);
  status("studio", "已载入练习花稿。");
});
studio.addEventListener("submit", async event => {
  event.preventDefault();
  const ticket = ++reading;
  compile.disabled = true;
  try {
    const job = readDraft();
    const observed = await request("/v1/compile", job);
    const proof = await request("/v1/inspect", { target: job, observed });
    if (ticket !== reading) return;
    plan = observed;
    exportPlan.disabled = false;
    showPlan(job, observed, proof);
    status("studio", "已校对 " + proof.rows.length + " 道纬。");
  } catch (error) {
    if (ticket === reading) commandStatus("studio", error);
  } finally {
    compile.disabled = false;
  }
});

exportPlan.addEventListener("click", () => {
  if (plan) saveJSON(plan, "ribbonrelay-plan.json");
});

function showOrder(next) {
  order = next;
  archiveActions();
  const label = make("p", next.id + " · " + (next.complete ? "已织完" : "待续织"), { class: "order-name" });
  const figures = metrics(metric("已织道数", next.cursor + " / " + next.total),
    metric("当前梭位", sideText(next.position.side)),
    metric("抬起的经", next.position.raised.join("、") || "无"));
  orderView.replaceChildren(label, figures, listFloats(next.open_floats, "仍在延续的长浮线"));
}

function archiveActions() {
  advance.disabled = activeWork || !order || order.complete;
  transcript.disabled = activeWork || !order || !order.cursor;
  createOrder.disabled = activeWork;
}

async function workOnce(action) {
  if (activeWork) return;
  activeWork = true;
  archiveActions();
  try {
    await action();
  } catch (error) {
    commandStatus("studio", error);
  } finally {
    activeWork = false;
    archiveActions();
  }
}

createOrder.addEventListener("click", () => workOnce(async () => {
  const job = readDraft();
  const opened = await request("/v1/orders", job);
  workWindow = job.window;
  pageToken++;
  showOrder(opened);
  rows.replaceChildren();
  status("studio", "已开工作单 " + opened.id + "。");
}));

let workWindow;
working.addEventListener("submit", event => {
  event.preventDefault();
  if (!order || order.complete) return;
  workOnce(async () => {
    const difference = await request("/v1/orders/" + order.id + "/advance", { cursor: order.cursor, count: count.valueAsNumber });
    pageToken++;
    showOrder(difference.status);
    const details = make("p", "", { "aria-live": "polite" });
    rows.replaceChildren(make("h3", "本批实织"), miniature(difference.proof.rows, workWindow, inspectCell(details)),
      details, listFloats(difference.proof.floats, "本批闭合浮线"), listSteps(difference.steps));
    status("studio", "已确认本批 " + difference.steps.length + " 道纬。");
  });
});

async function showTranscript(offset) {
  if (!order) return;
  const ticket = ++pageToken;
  try {
    const path = "/v1/orders/" + order.id + "/transcript?offset=" + offset + "&limit=16";
    const page = await request(path);
    if (ticket !== pageToken) return;
    const controls = make("div", null, { class: "actions" });
    const previous = button("前 16 道", () => showTranscript(Math.max(0, offset - 16)));
    const next = button("后 16 道", () => showTranscript(offset + 16));
    previous.disabled = !offset;
    next.disabled = page.offset + page.steps.length >= page.status.cursor;
    controls.append(previous, next);
    rows.replaceChildren(make("h3", "实织确认记录"), controls, listSteps(page.steps));
  } catch (error) {
    if (ticket === pageToken) commandStatus("studio", error);
  }
}

transcript.addEventListener("click", () => showTranscript(0));
const library = libraryDesk(readDraft, job => {
  openPane("studio");
  loadDraft(job);
  status("studio", "已载入选定的历史织稿。");
});
const resizeDeskOpen = resizeDesk(readDraft, modelChanged, job => {
  openPane("studio");
  loadDraft(job);
  status("studio", "已采用试算的经数和固定位置。");
});
materialDesk(readDraft, modelChanged);
finishDesk(readDraft, modelChanged);
for (const trigger of document.querySelectorAll("[data-panel]")) {
  trigger.addEventListener("click", () => openPane(trigger.dataset.panel));
}
loadDraft(sample);
